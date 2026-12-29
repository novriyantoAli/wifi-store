// Package tripay is the Tripay merchant gateway client the wallet domain uses to
// open a closed QRIS transaction and to verify the signature Tripay puts on a
// callback over the raw body. It owns the transport representation only: what a
// paid transaction means for the ledger stays in the wallet service.
package tripay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultBaseURL is the production Tripay merchant API origin.
const DefaultBaseURL = "https://tripay.co.id"

// Config holds the merchant credentials and transport knobs a client needs.
// The private key signs both the create request and every callback body, so it
// is never logged or placed in an error message.
type Config struct {
	APIKey       string
	PrivateKey   string
	MerchantCode string
	BaseURL      string
	// CallbackURL is sent as callback_url when set; empty lets Tripay use the
	// merchant dashboard's default callback URL.
	CallbackURL string
	HTTPClient  *http.Client
}

// CreateRequest opens one closed payment transaction for a Top-Up.
type CreateRequest struct {
	MerchantRef   string
	Amount        int64
	ExpiresAt     time.Time
	CustomerName  string
	CustomerEmail string
	CustomerPhone string
}

// Transaction is what the create call returns: Tripay's own reference, the
// payload the page renders as a QR image, and the merchant reference echoed back.
type Transaction struct {
	Reference   string
	MerchantRef string
	QRString    string
	Amount      int64
	Status      string
}

// Client is the narrow gateway port the wallet service depends on. Verification
// is bound to the same configured private key as the create call, so a caller
// cannot verify a callback against a different secret.
type Client interface {
	CreateClosedTransaction(ctx context.Context, req CreateRequest) (*Transaction, error)
	VerifyCallbackSignature(body []byte, signature string) bool
}

type client struct {
	apiKey       string
	privateKey   string
	merchantCode string
	baseURL      string
	callbackURL  string
	httpClient   *http.Client
}

// NewClient builds the Tripay client. Empty base URL falls back to the production
// origin; a nil HTTP client gets one with a bounded timeout.
func NewClient(cfg Config) Client {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &client{
		apiKey:       cfg.APIKey,
		privateKey:   cfg.PrivateKey,
		merchantCode: cfg.MerchantCode,
		baseURL:      baseURL,
		callbackURL:  cfg.CallbackURL,
		httpClient:   httpClient,
	}
}

type createBody struct {
	Method        string            `json:"method"`
	MerchantRef   string            `json:"merchant_ref"`
	Amount        int64             `json:"amount"`
	CustomerName  string            `json:"customer_name,omitempty"`
	CustomerEmail string            `json:"customer_email,omitempty"`
	CustomerPhone string            `json:"customer_phone,omitempty"`
	OrderItems    []createOrderItem `json:"order_items"`
	CallbackURL   string            `json:"callback_url,omitempty"`
	ExpiredTime   int64             `json:"expired_time"`
}

type createOrderItem struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
}

type createResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		Reference   string `json:"reference"`
		MerchantRef string `json:"merchant_ref"`
		QRString    string `json:"qr_string"`
		Amount      int64  `json:"amount"`
		Status      string `json:"status"`
	} `json:"data"`
}

// CreateClosedTransaction posts one closed QRIS transaction. Any transport
// failure, non-success body, or empty QR payload is an error so the wallet service
// can answer PROVIDER_UNAVAILABLE without creating a Top-Up row.
func (c *client) CreateClosedTransaction(
	ctx context.Context, req CreateRequest,
) (*Transaction, error) {
	body := createBody{
		Method:        "QRIS",
		MerchantRef:   req.MerchantRef,
		Amount:        req.Amount,
		CustomerName:  req.CustomerName,
		CustomerEmail: req.CustomerEmail,
		CustomerPhone: req.CustomerPhone,
		OrderItems: []createOrderItem{{
			SKU:      req.MerchantRef,
			Name:     "Wallet Top-Up",
			Price:    req.Amount,
			Quantity: 1,
		}},
		CallbackURL: c.callbackURL,
		ExpiredTime: req.ExpiresAt.Unix(),
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("tripay: encode create request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+"/api/transaction/create", bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("tripay: build create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("X-Tripay-Signature", c.createSignature(req))

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("tripay: create transaction transport: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("tripay: read create response: %w", err)
	}

	var decoded createResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("tripay: decode create response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices || !decoded.Success {
		message := strings.TrimSpace(decoded.Message)
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return nil, fmt.Errorf("tripay: create transaction refused (%d): %s", resp.StatusCode, message)
	}
	if decoded.Data.Reference == "" || decoded.Data.QRString == "" {
		return nil, errors.New("tripay: create transaction returned no QR payload")
	}

	merchantRef := decoded.Data.MerchantRef
	if merchantRef == "" {
		merchantRef = req.MerchantRef
	}
	return &Transaction{
		Reference:   decoded.Data.Reference,
		MerchantRef: merchantRef,
		QRString:    decoded.Data.QRString,
		Amount:      decoded.Data.Amount,
		Status:      decoded.Data.Status,
	}, nil
}

// createSignature is HMAC-SHA256 over merchant_code + merchant_ref + amount with
// the private key, hex encoded, as Tripay's create transaction requires.
func (c *client) createSignature(req CreateRequest) string {
	payload := c.merchantCode + req.MerchantRef + fmt.Sprintf("%d", req.Amount)
	return sign(c.privateKey, []byte(payload))
}

// VerifyCallbackSignature verifies X-Callback-Signature: HMAC-SHA256 over the raw
// callback body with the merchant private key. It fails closed when no private
// key is configured, so an unconfigured deployment cannot accept a forged body.
func (c *client) VerifyCallbackSignature(body []byte, signature string) bool {
	if strings.TrimSpace(c.privateKey) == "" {
		return false
	}
	provided := strings.ToLower(strings.TrimSpace(signature))
	if provided == "" {
		return false
	}
	expected := sign(c.privateKey, body)
	return hmac.Equal([]byte(expected), []byte(provided))
}

func sign(privateKey string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(privateKey))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}
