package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"ispbill/internal/store"
)

// KCBBuniConfig configures the KCB Buni M-Pesa STK provider. Buni is KCB Bank's
// API gateway; "Lipa na KCB" rides on KCB's own M-Pesa shortcode, so a reseller
// collects M-Pesa without its own Safaricom Paybill. The STK result callback is
// the same Body.stkCallback shape Safaricom (Daraja) posts, so the inbound side
// is handled by the existing STK callback route and Mpesa.HandleSTKCallback —
// this provider owns only the outbound push.
//
// NOTE (verify before production): the request field names below are taken from
// KCB's community-documented spec. Confirm them against your own Buni app's
// Swagger/Postman before you rely on them with real money, and test end to end
// against the Buni sandbox first. Buni has no transaction-status query, so the
// callback is the only confirmation — do not enable ConfirmReceipts for a site
// that collects through Buni.
type KCBBuniConfig struct {
	Enabled bool
	// TokenURL is the OAuth2 token endpoint (all environments share one):
	// https://accounts.buni.kcbgroup.com/oauth2/token
	TokenURL string
	// BaseURL is the API host: https://uat.buni.kcbgroup.com (UAT) or the
	// production host KCB gives you. STK push is POSTed to
	// {BaseURL}/mm/api/request/1.0.0/stkpush.
	BaseURL        string
	ConsumerKey    string
	ConsumerSecret string
	// OrgShortCode is KCB's collection shortcode (e.g. 522522 for the shared
	// code). SharedShortCode true means the shared code; OrgPassKey is then "".
	OrgShortCode    string
	SharedShortCode bool
	OrgPassKey      string
}

// KCBBuni is a payments.Provider that starts an M-Pesa STK push through KCB
// Buni. Completion arrives at the shared STK callback (see callbackURL), which
// credits the order through the same idempotent path Daraja uses.
type KCBBuni struct {
	c  Completer
	st *store.Store
	// callbackURL returns the public STK callback URL (the secret token is in
	// its path). Buni posts the Body.stkCallback result there. Injected so the
	// provider reuses the existing stk route rather than owning a second one.
	callbackURL func() string
	log         *slog.Logger
	hc          *http.Client
	now         func() time.Time

	mu   sync.Mutex
	cfg  KCBBuniConfig
	tok  string
	tokX time.Time
}

// NewKCBBuni builds the provider. callbackURL must return the same STK callback
// URL the Mpesa provider registers, so Buni's stkCallback is credited by the
// existing handler.
func NewKCBBuni(cfg KCBBuniConfig, c Completer, st *store.Store, callbackURL func() string, log *slog.Logger) *KCBBuni {
	return &KCBBuni{
		cfg: cfg, c: c, st: st, callbackURL: callbackURL, log: log,
		now: time.Now, hc: &http.Client{Timeout: 20 * time.Second},
	}
}

// SetConfig replaces the live configuration (settings changes).
func (k *KCBBuni) SetConfig(cfg KCBBuniConfig) {
	k.mu.Lock()
	k.cfg = cfg
	k.tok, k.tokX = "", time.Time{} // credentials may have changed
	k.mu.Unlock()
}

// SetClock overrides the clock (tests).
func (k *KCBBuni) SetClock(f func() time.Time) { k.now = f }

func (k *KCBBuni) Name() string { return "kcbbuni" }

func (k *KCBBuni) conf() KCBBuniConfig {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.cfg
}

// Enabled reports whether the provider is configured enough to send a push.
func (k *KCBBuni) Enabled() bool {
	c := k.conf()
	return c.Enabled && c.ConsumerKey != "" && c.ConsumerSecret != "" && c.OrgShortCode != ""
}

// scrub hides the credentials from an error or log line.
func (k *KCBBuni) scrub(s string) string {
	c := k.conf()
	for _, secret := range []string{c.ConsumerSecret, c.ConsumerKey} {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "***")
		}
	}
	return s
}

// token returns a cached OAuth2 access token, refreshing 30s before expiry.
func (k *KCBBuni) token(ctx context.Context) (string, error) {
	k.mu.Lock()
	if k.tok != "" && k.now().Before(k.tokX) {
		t := k.tok
		k.mu.Unlock()
		return t, nil
	}
	k.mu.Unlock()
	tok, _, err := k.fetchToken(ctx, true)
	return tok, err
}

// TestOAuth fetches a fresh token, bypassing the cache, and reports its TTL.
// Used by the Settings "test credentials" button.
func (k *KCBBuni) TestOAuth(ctx context.Context) (time.Duration, error) {
	_, ttl, err := k.fetchToken(ctx, false)
	return ttl, err
}

func (k *KCBBuni) fetchToken(ctx context.Context, keep bool) (string, time.Duration, error) {
	c := k.conf()
	if c.ConsumerKey == "" || c.ConsumerSecret == "" {
		return "", 0, errors.New("kcb buni oauth: the consumer key and secret are not set")
	}
	tokenURL := c.TokenURL
	if tokenURL == "" {
		tokenURL = DefaultBuniTokenURL
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.SetBasicAuth(c.ConsumerKey, c.ConsumerSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := k.hc.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("kcb buni oauth: %s", k.scrub(err.Error()))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != 200 {
		return "", 0, fmt.Errorf("kcb buni oauth: HTTP %d (check the consumer key and secret, and that the environment matches the app)", resp.StatusCode)
	}
	var r struct {
		AccessToken string          `json:"access_token"`
		ExpiresIn   json.RawMessage `json:"expires_in"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.AccessToken == "" {
		return "", 0, errors.New("kcb buni oauth: bad response")
	}
	secs, _ := strconv.Atoi(rawString(r.ExpiresIn))
	if secs <= 0 {
		secs = 3600
	}
	ttl := time.Duration(secs) * time.Second
	if keep {
		k.mu.Lock()
		if k.cfg.ConsumerKey == c.ConsumerKey && k.cfg.ConsumerSecret == c.ConsumerSecret {
			k.tok = r.AccessToken
			k.tokX = k.now().Add(ttl - 30*time.Second)
		}
		k.mu.Unlock()
	}
	return r.AccessToken, ttl, nil
}

// Start sends an STK push to the customer's phone through Buni. Like the Daraja
// provider, it detaches from the visitor's request so a slow push does not die
// with the browser, and stores the CheckoutRequestID so the callback matches
// the order.
func (k *KCBBuni) Start(ctx context.Context, o store.Order) error {
	if !k.Enabled() {
		return errors.New("KCB Buni is not configured")
	}
	if o.Phone == "" {
		return errors.New("phone number required")
	}
	phone, err := NormalizePhone(o.Phone)
	if err != nil {
		return err
	}
	var acct store.Account
	var okAcct bool
	k.st.View(func(d *store.Data) { acct, okAcct = d.Accounts[o.AccountID] })
	if !okAcct {
		return errors.New("unknown account")
	}
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultPushTimeout)
	defer cancel()
	id, err := k.stkPush(pctx, phone, o.AmountKES, acct.Code)
	if err != nil {
		return err
	}
	if err := k.c.SetCheckoutID(o.ID, id); err != nil {
		k.log.Error("kcb buni stk push accepted but its checkout id could not be stored; the payment will be matched by phone and amount", "order", o.ID, "checkout", id, "err", err)
		return fmt.Errorf("%w: %v", ErrPushUncertain, err)
	}
	return nil
}

// stkPush sends one STK push and returns its CheckoutRequestID.
func (k *KCBBuni) stkPush(ctx context.Context, phone string, amount int, accountRef string) (string, error) {
	tok, err := k.token(ctx)
	if err != nil {
		return "", err
	}
	c := k.conf()
	body := map[string]any{
		"phoneNumber":            phone,
		"amount":                 strconv.Itoa(amount), // Buni wants the amount as a string, no decimals
		"invoiceNumber":          accountRef,           // account/reference the callback echoes back
		"sharedShortCode":        c.SharedShortCode,
		"orgShortCode":           c.OrgShortCode,
		"orgPassKey":             c.OrgPassKey, // "" with the shared short code
		"callbackUrl":            k.callbackURL(),
		"transactionDescription": "Internet",
	}
	b, _ := json.Marshal(body)
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/mm/api/request/1.0.0/stkpush"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := k.hc.Do(req)
	if err != nil {
		if isDialError(err) {
			return "", fmt.Errorf("kcb buni stk push: %s", k.scrub(err.Error()))
		}
		return "", fmt.Errorf("%w: kcb buni stk push: %s", ErrPushUncertain, k.scrub(err.Error()))
	}
	defer resp.Body.Close()
	rb, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	// Buni wraps the STK answer; both the flat and the response/header shapes
	// are documented, so read either.
	var r struct {
		CheckoutRequestID   string `json:"CheckoutRequestID"`
		ResponseCode        string `json:"ResponseCode"`
		ResponseDescription string `json:"ResponseDescription"`
		Response            struct {
			CheckoutRequestID   string          `json:"CheckoutRequestID"`
			ResponseCode        json.RawMessage `json:"ResponseCode"`
			ResponseDescription string          `json:"ResponseDescription"`
		} `json:"response"`
		Header struct {
			StatusCode        json.RawMessage `json:"statusCode"`
			StatusDescription string          `json:"statusDescription"`
		} `json:"header"`
		ErrorMessage string `json:"errorMessage"`
	}
	jerr := json.Unmarshal(rb, &r)
	checkout := r.CheckoutRequestID
	if checkout == "" {
		checkout = r.Response.CheckoutRequestID
	}
	code := r.ResponseCode
	if code == "" {
		code = rawString(r.Response.ResponseCode)
	}
	if resp.StatusCode == 200 && (rerr != nil || jerr != nil || (code == "0" && checkout == "")) {
		return "", fmt.Errorf("%w: kcb buni stk push: unreadable answer", ErrPushUncertain)
	}
	if resp.StatusCode != 200 || (code != "0" && code != "") || checkout == "" {
		msg := firstNonEmpty(r.ErrorMessage, r.ResponseDescription, r.Response.ResponseDescription, r.Header.StatusDescription)
		if msg == "" {
			msg = "HTTP " + strconv.Itoa(resp.StatusCode)
		}
		if resp.StatusCode >= 500 && r.ErrorMessage == "" {
			return "", fmt.Errorf("%w: kcb buni stk push rejected: %s", ErrPushUncertain, k.scrub(msg))
		}
		return "", fmt.Errorf("kcb buni stk push rejected: %s", k.scrub(msg))
	}
	return checkout, nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// Default Buni endpoints. The token endpoint is shared across environments; the
// API host differs (UAT vs the production host KCB issues at go-live).
const (
	DefaultBuniTokenURL   = "https://accounts.buni.kcbgroup.com/oauth2/token"
	DefaultBuniBaseURLUAT = "https://uat.buni.kcbgroup.com"
)
