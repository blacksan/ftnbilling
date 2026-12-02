package payments_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"ispbill/internal/payments"
)

// fakeBuni is a stand-in for KCB Buni: an OAuth2 token endpoint and the STK
// push endpoint, on one test server, answering with the shapes from KCB's spec.
type fakeBuni struct {
	mu            sync.Mutex
	oauth         int
	tokAuth       string // Authorization header on the token request
	tokGrant      string // grant_type form value
	stkBody       map[string]any
	stkAuth       string
	stkOperation  string
	reject        bool // STK answers header.statusCode "1" (bad request)
	checkoutFalse bool // success, but CheckoutRequestID is boolean false (id only in callback)
}

func (f *fakeBuni) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/token"):
		f.oauth++
		f.tokAuth = r.Header.Get("Authorization")
		_ = r.ParseForm()
		f.tokGrant = r.Form.Get("grant_type")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"TESTTOK","token_type":"Bearer","expires_in":3600}`)
	case strings.HasSuffix(r.URL.Path, "/stkpush"):
		f.stkAuth = r.Header.Get("Authorization")
		f.stkOperation = r.Header.Get("operation")
		b, _ := io.ReadAll(r.Body)
		f.stkBody = map[string]any{}
		json.Unmarshal(b, &f.stkBody)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case f.reject:
			io.WriteString(w, `{"response":{},"header":{"statusDescription":"STK Push Backend Posting Failure: Bad Request","statusCode":"1"}}`)
		case f.checkoutFalse:
			io.WriteString(w, `{"response":{"MerchantRequestID":"7432-920544-1","ResponseCode":"0","CustomerMessage":"Success. Request accepted for processing","CheckoutRequestID":false,"ResponseDescription":"Success. Request accepted for processing"},"header":{"statusDescription":"Success","statusCode":"0"}}`)
		default:
			io.WriteString(w, `{"response":{"MerchantRequestID":"7432-920544-1","ResponseCode":"0","CustomerMessage":"Success","CheckoutRequestID":"ws_CO_KCB","ResponseDescription":"Success"},"header":{"statusDescription":"Success","statusCode":"0"}}`)
		}
	default:
		http.NotFound(w, r)
	}
}

func newBuni(t *testing.T, r *rig, fb *fakeBuni) *payments.KCBBuni {
	t.Helper()
	srv := httptest.NewServer(fb)
	t.Cleanup(srv.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	k := payments.NewKCBBuni(payments.KCBBuniConfig{
		Enabled:         true,
		BaseURL:         srv.URL,
		TokenURL:        srv.URL + "/token", // point the token call at the fake server
		ConsumerKey:     "ckey",
		ConsumerSecret:  "csecret",
		OrgShortCode:    "522533",
		SharedShortCode: true,
	}, r.svc, r.st, func() string { return "https://example.org/pay/cb/t/tok/stk" }, log)
	k.SetClock(r.clock)
	return k
}

func TestKCBBuniSTKPushRequestShape(t *testing.T) {
	r := newRig(t)
	fb := &fakeBuni{}
	k := newBuni(t, r, fb)
	o := r.order(t, "1 Day")
	if err := k.Start(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	// OAuth: client-credentials with Basic auth.
	if fb.tokGrant != "client_credentials" {
		t.Errorf("grant_type = %q", fb.tokGrant)
	}
	if !strings.HasPrefix(fb.tokAuth, "Basic ") {
		t.Errorf("token auth = %q, want Basic", fb.tokAuth)
	}
	// STK push body.
	checks := map[string]any{
		"phoneNumber":     "254712345678",
		"amount":          "50", // string, no decimals
		"invoiceNumber":   r.acct.Code,
		"orgShortCode":    "522533",
		"sharedShortCode": true,
		"callbackUrl":     "https://example.org/pay/cb/t/tok/stk",
	}
	for key, want := range checks {
		if fb.stkBody[key] != want {
			t.Errorf("stk body %s = %v, want %v", key, fb.stkBody[key], want)
		}
	}
	if fb.stkAuth != "Bearer TESTTOK" {
		t.Errorf("stk auth = %q", fb.stkAuth)
	}
	if fb.stkOperation != "STKPush" {
		t.Errorf("operation header = %q, want STKPush", fb.stkOperation)
	}
	// A string CheckoutRequestID is stored so the callback matches directly.
	got, _ := r.svc.GetOrder(o.ID)
	if got.CheckoutRequestID != "ws_CO_KCB" {
		t.Errorf("checkout id = %q, want ws_CO_KCB", got.CheckoutRequestID)
	}
	// The token is cached: a second push does not re-authenticate.
	if err := k.Start(context.Background(), r.order(t, "1 Day")); err != nil {
		t.Fatal(err)
	}
	if fb.oauth != 1 {
		t.Errorf("oauth called %d times, want 1 (token should be cached)", fb.oauth)
	}
}

// KCB can accept the push (code 0) but return CheckoutRequestID as boolean
// false; the push still succeeded, and no checkout id is stored (the callback
// will match by phone and amount).
func TestKCBBuniSTKPushCheckoutFalse(t *testing.T) {
	r := newRig(t)
	fb := &fakeBuni{checkoutFalse: true}
	k := newBuni(t, r, fb)
	o := r.order(t, "1 Day")
	if err := k.Start(context.Background(), o); err != nil {
		t.Fatalf("push with a false checkout id should succeed: %v", err)
	}
	got, _ := r.svc.GetOrder(o.ID)
	if got.CheckoutRequestID != "" {
		t.Errorf("checkout id = %q, want empty (none in the sync response)", got.CheckoutRequestID)
	}
}

func TestKCBBuniSTKPushRejected(t *testing.T) {
	r := newRig(t)
	fb := &fakeBuni{reject: true}
	k := newBuni(t, r, fb)
	o := r.order(t, "1 Day")
	if err := k.Start(context.Background(), o); err == nil {
		t.Fatal("expected an error when the push is rejected")
	}
	got, _ := r.svc.GetOrder(o.ID)
	if got.CheckoutRequestID != "" {
		t.Errorf("checkout id %q stored for a rejected push", got.CheckoutRequestID)
	}
}

func TestKCBBuniDisabledWithoutCreds(t *testing.T) {
	r := newRig(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	k := payments.NewKCBBuni(payments.KCBBuniConfig{Enabled: true, OrgShortCode: "522533"}, r.svc, r.st,
		func() string { return "" }, log)
	if k.Enabled() {
		t.Error("provider reports enabled without consumer key/secret")
	}
	if err := k.Start(context.Background(), r.order(t, "1 Day")); err == nil {
		t.Error("Start should fail when not configured")
	}
}
