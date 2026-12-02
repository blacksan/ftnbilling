package payments

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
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
	// The token endpoint is issued by the identity server, not the API gateway,
	// so it is a different host from the API base URL (see DefaultBuniTokenURL).
	// grant_type goes in both the query string and the form body, Basic-authed
	// with the consumer key/secret (per KCB's spec).
	tokenURL := c.TokenURL
	if tokenURL == "" {
		tokenURL = DefaultBuniTokenURL
	}
	if !strings.Contains(tokenURL, "grant_type=") {
		if strings.Contains(tokenURL, "?") {
			tokenURL += "&grant_type=client_credentials"
		} else {
			tokenURL += "?grant_type=client_credentials"
		}
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, err
	}
	req.SetBasicAuth(c.ConsumerKey, c.ConsumerSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	// Some gateways sit behind a WAF that 403s requests with Go's default
	// user-agent; send an explicit one.
	req.Header.Set("User-Agent", "ftnbilling")
	resp, err := k.hc.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("kcb buni oauth: %s", k.scrub(err.Error()))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != 200 {
		// Surface what KCB actually said — a 401/invalid_client points at the
		// key/secret, an HTML body usually means a WAF blocked the request.
		if detail := oauthErrDetail(b); detail != "" {
			return "", 0, fmt.Errorf("kcb buni oauth: HTTP %d: %s", resp.StatusCode, k.scrub(detail))
		}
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

// oauthErrDetail pulls a short, human-useful reason out of a non-200 token
// response: the OAuth error fields when it is JSON, otherwise a trimmed
// one-line snippet (enough to tell a WAF HTML page from an API error).
func oauthErrDetail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if s == "" {
		return ""
	}
	if s[0] == '{' {
		var e struct {
			Error       string `json:"error"`
			ErrorDesc   string `json:"error_description"`
			Description string `json:"description"`
			Message     string `json:"message"`
		}
		if json.Unmarshal([]byte(s), &e) == nil {
			switch {
			case e.Error != "" && e.ErrorDesc != "":
				return e.Error + ": " + e.ErrorDesc
			case e.Error != "":
				return e.Error
			case e.Description != "":
				return e.Description
			case e.Message != "":
				return e.Message
			}
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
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
	if id == "" {
		// KCB accepted the push but did not return a usable CheckoutRequestID in
		// the sync response; the callback carries the real id and is matched to
		// this order by phone and amount.
		k.log.Info("kcb buni stk push accepted without a sync checkout id; the callback will match by phone and amount", "order", o.ID)
		return nil
	}
	if err := k.c.SetCheckoutID(o.ID, id); err != nil {
		k.log.Error("kcb buni stk push accepted but its checkout id could not be stored; the payment will be matched by phone and amount", "order", o.ID, "checkout", id, "err", err)
		return fmt.Errorf("%w: %v", ErrPushUncertain, err)
	}
	return nil
}

// stkPush sends one STK push and returns the sync CheckoutRequestID, which may
// be empty: KCB's accepted-for-processing response can carry CheckoutRequestID
// as boolean false, with the real id arriving only in the callback. An empty
// return on success is not an error — the caller then relies on phone+amount
// matching in the callback. A non-empty error means the push was rejected (or,
// wrapped in ErrPushUncertain, that it may or may not have been sent).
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
	req.Header.Set("accept", "application/json")
	// Gateway routing headers required by the KCB Buni STK endpoint.
	req.Header.Set("routeCode", "207")
	req.Header.Set("operation", "STKPush")
	req.Header.Set("messageId", newMessageID())
	resp, err := k.hc.Do(req)
	if err != nil {
		if isDialError(err) {
			return "", fmt.Errorf("kcb buni stk push: %s", k.scrub(err.Error()))
		}
		return "", fmt.Errorf("%w: kcb buni stk push: %s", ErrPushUncertain, k.scrub(err.Error()))
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var r struct {
		Response struct {
			MerchantRequestID   string          `json:"MerchantRequestID"`
			ResponseCode        json.RawMessage `json:"ResponseCode"`
			CustomerMessage     string          `json:"CustomerMessage"`
			CheckoutRequestID   json.RawMessage `json:"CheckoutRequestID"` // may be a string OR boolean false
			ResponseDescription string          `json:"ResponseDescription"`
		} `json:"response"`
		Header struct {
			StatusCode        json.RawMessage `json:"statusCode"`
			StatusDescription string          `json:"statusDescription"`
		} `json:"header"`
		Fault struct {
			Code        json.RawMessage `json:"code"`
			Message     string          `json:"message"`
			Description string          `json:"description"`
		} `json:"fault"`
	}
	_ = json.Unmarshal(rb, &r)
	statusCode := rawString(r.Header.StatusCode)
	respCode := rawString(r.Response.ResponseCode)
	// Success: HTTP 200 and the gateway or M-Pesa reports code 0.
	if resp.StatusCode == 200 && (statusCode == "0" || respCode == "0") {
		return checkoutString(r.Response.CheckoutRequestID), nil
	}
	// Rejected. A fault (bad/missing token) or any non-200 that is a server
	// error is uncertain; a plain bad request is a definite rejection.
	msg := firstNonEmpty(r.Fault.Message, r.Fault.Description, r.Header.StatusDescription, r.Response.ResponseDescription, r.Response.CustomerMessage)
	if msg == "" {
		msg = "HTTP " + strconv.Itoa(resp.StatusCode)
	}
	if resp.StatusCode >= 500 || resp.StatusCode == 0 {
		return "", fmt.Errorf("%w: kcb buni stk push: %s", ErrPushUncertain, k.scrub(msg))
	}
	return "", fmt.Errorf("kcb buni stk push rejected: %s", k.scrub(msg))
}

// checkoutString returns the CheckoutRequestID when the field is a JSON string,
// or "" when it is absent or the boolean false KCB sends while a push is still
// being processed.
func checkoutString(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return ""
}

// newMessageID returns a unique id for the STK request's messageId header.
func newMessageID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("ODIN-%d", time.Now().UnixNano())
	}
	return "ODIN-" + hex.EncodeToString(buf[:])
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// Default Buni endpoints. The token endpoint is issued by the identity server
// and shared across environments; the API host differs (UAT vs the production
// host KCB issues at go-live).
//
// DefaultBuniBaseURLUAT is KCB Buni's UAT API host. STK push is POSTed to
// {base}/mm/api/request/1.0.0/stkpush; the production host is issued by KCB at
// go-live.
const DefaultBuniBaseURLUAT = "https://uat.buni.kcbgroup.com"

// DefaultBuniTokenURL is KCB Buni's OAuth2 token endpoint. It lives on the
// identity server, a different host from the API base URL, and is shared across
// UAT and production — the key type (sandbox vs production) decides the
// environment, not the host. The Buni portal shows it on the application's key
// page as "Token Endpoint". Overridable via the Token URL setting / KCB_BUNI_TOKEN_URL.
const DefaultBuniTokenURL = "https://accounts.buni.kcbgroup.com/oauth2/token"
