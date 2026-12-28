package tripay_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vibe-ddd-golang/internal/pkg/tripay"
)

func signature(key string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// The callback signature is checked over the exact raw body, so a changed body or
// a wrong key is refused; an empty configured key fails closed.
func TestClient_VerifyCallbackSignature(t *testing.T) {
	const privateKey = "tripay-private-key-for-tests"
	client := tripay.NewClient(tripay.Config{PrivateKey: privateKey})

	body := []byte(`{"reference":"T1","merchant_ref":"tu_1","status":"PAID","total_amount":50000}`)
	valid := signature(privateKey, body)

	if !client.VerifyCallbackSignature(body, valid) {
		t.Fatal("a valid signature over the raw body must verify")
	}
	if client.VerifyCallbackSignature(body, valid[:len(valid)-2]+"00") {
		t.Fatal("an altered signature must not verify")
	}
	if client.VerifyCallbackSignature(append(body, ' '), valid) {
		t.Fatal("a signature over a different body must not verify")
	}
	if client.VerifyCallbackSignature(body, signature("other-key", body)) {
		t.Fatal("a signature made with another key must not verify")
	}

	unconfigured := tripay.NewClient(tripay.Config{})
	if unconfigured.VerifyCallbackSignature(body, signature("", body)) {
		t.Fatal("an empty private key must fail closed")
	}
}

// The create call is a signed POST to Tripay's transaction endpoint. The test
// asserts the request Tripay receives (auth header, create signature, method,
// merchant_ref, amount, expiry) and that the decoded QR payload is returned.
func TestClient_CreateClosedTransaction(t *testing.T) {
	const (
		apiKey       = "merchant-api-key"
		privateKey   = "merchant-private-key"
		merchantCode = "T0123"
	)
	var seen struct {
		auth, sig, ref, bodyMethod           string
		callback, customerName, customerMail string
		amount                               int64
		expiredTime                          int64
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/transaction/create" {
			t.Errorf("path = %q, want /api/transaction/create", r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			Method        string `json:"method"`
			MerchantRef   string `json:"merchant_ref"`
			Amount        int64  `json:"amount"`
			ExpiredTime   int64  `json:"expired_time"`
			CallbackURL   string `json:"callback_url"`
			CustomerName  string `json:"customer_name"`
			CustomerEmail string `json:"customer_email"`
		}
		_ = json.Unmarshal(raw, &body)
		seen.auth = r.Header.Get("Authorization")
		seen.sig = r.Header.Get("X-Tripay-Signature")
		seen.bodyMethod = body.Method
		seen.ref = body.MerchantRef
		seen.amount = body.Amount
		seen.expiredTime = body.ExpiredTime
		seen.callback = body.CallbackURL
		seen.customerName = body.CustomerName
		seen.customerMail = body.CustomerEmail

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":{"reference":"T98765","merchant_ref":"tu_abc","qr_string":"00020101021126","amount":50000,"status":"UNPAID"}}`))
	}))
	defer server.Close()

	expires := time.Unix(1_800_000_000, 0).UTC()
	client := tripay.NewClient(tripay.Config{
		APIKey:       apiKey,
		PrivateKey:   privateKey,
		MerchantCode: merchantCode,
		BaseURL:      server.URL,
		CallbackURL:  "https://api.example.test/api/v1/payments/tripay/callback",
	})
	tx, err := client.CreateClosedTransaction(context.Background(), tripay.CreateRequest{
		MerchantRef:   "tu_abc",
		Amount:        50000,
		ExpiresAt:     expires,
		CustomerName:  "Test Customer",
		CustomerEmail: "customer@example.com",
		CustomerPhone: "+628123456789",
	})
	if err != nil {
		t.Fatalf("CreateClosedTransaction() error = %v", err)
	}

	if seen.auth != "Bearer "+apiKey {
		t.Errorf("Authorization = %q, want Bearer api key", seen.auth)
	}
	wantSig := signature(privateKey, []byte(merchantCode+"tu_abc"+"50000"))
	if seen.sig != wantSig {
		t.Errorf("X-Tripay-Signature = %q, want %q", seen.sig, wantSig)
	}
	if seen.bodyMethod != "QRIS" {
		t.Errorf("method = %q, want QRIS", seen.bodyMethod)
	}
	if seen.ref != "tu_abc" || seen.amount != 50000 || seen.expiredTime != expires.Unix() {
		t.Errorf("request body = %+v, want merchant_ref tu_abc, amount 50000, expiry %d", seen, expires.Unix())
	}
	if seen.callback == "" || seen.customerName != "Test Customer" ||
		seen.customerMail != "customer@example.com" {
		t.Errorf("request body = %+v, want callback_url and the customer fields Tripay requires", seen)
	}
	if tx.Reference != "T98765" || tx.QRString != "00020101021126" || tx.Amount != 50000 {
		t.Errorf("transaction = %+v, want decoded gateway payload", tx)
	}
}

// A refused or malformed Tripay answer is an error the wallet service maps to
// PROVIDER_UNAVAILABLE, never an empty transaction that would look paid-ready.
func TestClient_CreateClosedTransaction_Refused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"success":false,"message":"invalid signature"}`))
	}))
	defer server.Close()

	client := tripay.NewClient(tripay.Config{BaseURL: server.URL})
	tx, err := client.CreateClosedTransaction(context.Background(), tripay.CreateRequest{
		MerchantRef: "tu_abc", Amount: 50000, ExpiresAt: time.Now().UTC(),
	})
	if err == nil || tx != nil {
		t.Fatalf("CreateClosedTransaction() = (%v, %v), want error and nil transaction", tx, err)
	}
}
