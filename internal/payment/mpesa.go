package payment

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/quinton-8/project/internal/models"
	"github.com/quinton-8/project/internal/sms"
)

// STKPushRequest parameters for initiating an M-Pesa push
type STKPushRequest struct {
	AppointmentID    string  `json:"appointment_id"`
	ClientID         string  `json:"client_id"`
	PhoneNumber      string  `json:"phone_number"`
	Amount           float64 `json:"amount"`
	AccountReference string  `json:"account_reference"`
	Description      string  `json:"description"`
}

// STKPushResponse from Daraja API
type STKPushResponse struct {
	MerchantRequestID   string `json:"MerchantRequestID"`
	CheckoutRequestID   string `json:"CheckoutRequestID"`
	ResponseCode        string `json:"ResponseCode"`
	ResponseDescription string `json:"ResponseDescription"`
	CustomerMessage     string `json:"CustomerMessage"`
}

// PaymentService defines contract for mobile money processing
type PaymentService interface {
	InitiateSTKPush(ctx context.Context, req STKPushRequest) (*STKPushResponse, error)
	VerifyCallback(ctx context.Context, payload []byte) (*models.PaymentTransaction, error)
}

// DarajaClient implements PaymentService for Safaricom Daraja API
type DarajaClient struct {
	ConsumerKey    string
	ConsumerSecret string
	Passkey        string
	ShortCode      string
	BaseURL        string
	CallbackURL    string
	HTTPClient     *http.Client
}

// NewDarajaClient initializes a Daraja client
func NewDarajaClient(consumerKey, consumerSecret, passkey, shortCode, callbackURL string, isSandbox bool) *DarajaClient {
	baseURL := "https://api.safaricom.co.ke"
	if isSandbox {
		baseURL = "https://sandbox.safaricom.co.ke"
	}

	return &DarajaClient{
		ConsumerKey:    consumerKey,
		ConsumerSecret: consumerSecret,
		Passkey:        passkey,
		ShortCode:      shortCode,
		BaseURL:        baseURL,
		CallbackURL:    callbackURL,
		HTTPClient:     &http.Client{Timeout: 15 * time.Second},
	}
}

// getAccessToken fetches the OAuth token from Daraja
func (d *DarajaClient) getAccessToken(ctx context.Context) (string, error) {
	url := fmt.Sprintf("%s/oauth/v1/generate?grant_type=client_credentials", d.BaseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}

	auth := base64.StdEncoding.EncodeToString([]byte(d.ConsumerKey + ":" + d.ConsumerSecret))
	req.Header.Set("Authorization", "Basic "+auth)

	resp, err := d.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to reach Daraja auth: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("daraja auth failed (status %d): %s", resp.StatusCode, string(body))
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   string `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", err
	}

	return tokenResp.AccessToken, nil
}

// GeneratePassword creates the Base64 security string for STK Push
func GeneratePassword(shortCode, passkey, timestamp string) string {
	raw := shortCode + passkey + timestamp
	return base64.StdEncoding.EncodeToString([]byte(raw))
}

// InitiateSTKPush triggers a Daraja Express STK push
func (d *DarajaClient) InitiateSTKPush(ctx context.Context, req STKPushRequest) (*STKPushResponse, error) {
	phone, err := sms.NormalizeKenyanPhone(req.PhoneNumber)
	if err != nil {
		return nil, err
	}
	// Strip "+" for Daraja API (requires 254...)
	darajaPhone := strings.TrimPrefix(phone, "+")

	token, err := d.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("auth error: %w", err)
	}

	timestamp := time.Now().Format("20060102150405")
	password := GeneratePassword(d.ShortCode, d.Passkey, timestamp)

	if req.AccountReference == "" {
		req.AccountReference = "TaifaCare"
	}
	if req.Description == "" {
		req.Description = "Consultation & Transport Booking"
	}

	payload := map[string]interface{}{
		"BusinessShortCode": d.ShortCode,
		"Password":          password,
		"Timestamp":         timestamp,
		"TransactionType":   "CustomerPayBillOnline",
		"Amount":            int(req.Amount),
		"PartyA":            darajaPhone,
		"PartyB":            d.ShortCode,
		"PhoneNumber":       darajaPhone,
		"CallBackURL":       d.CallbackURL,
		"AccountReference":  req.AccountReference,
		"TransactionDesc":   req.Description,
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/mpesa/stkpush/v1/processrequest", d.BaseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(jsonBytes))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := d.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send STK push: %w", err)
	}
	defer resp.Body.Close()

	var stkResp STKPushResponse
	if err := json.NewDecoder(resp.Body).Decode(&stkResp); err != nil {
		return nil, err
	}

	if stkResp.ResponseCode != "0" {
		return &stkResp, fmt.Errorf("STK push error (code %s): %s", stkResp.ResponseCode, stkResp.ResponseDescription)
	}

	log.Printf("[MPESA STK PUSH SENT] CheckoutRequestID: %s to %s for KES %.2f\n",
		stkResp.CheckoutRequestID, darajaPhone, req.Amount)

	return &stkResp, nil
}

// VerifyCallback parses and validates Daraja webhook callback payloads
func (d *DarajaClient) VerifyCallback(ctx context.Context, payload []byte) (*models.PaymentTransaction, error) {
	type CallbackItem struct {
		Name  string      `json:"Name"`
		Value interface{} `json:"Value"`
	}
	type StkCallback struct {
		MerchantRequestID string `json:"MerchantRequestID"`
		CheckoutRequestID string `json:"CheckoutRequestID"`
		ResultCode        int    `json:"ResultCode"`
		ResultDesc        string `json:"ResultDesc"`
		CallbackMetadata  struct {
			Item []CallbackItem `json:"Item"`
		} `json:"CallbackMetadata"`
	}
	type CallbackBody struct {
		Body struct {
			StkCallback StkCallback `json:"stkCallback"`
		} `json:"Body"`
	}

	var cb CallbackBody
	if err := json.Unmarshal(payload, &cb); err != nil {
		return nil, fmt.Errorf("invalid callback payload: %w", err)
	}

	stk := cb.Body.StkCallback
	tx := &models.PaymentTransaction{
		ID:                fmt.Sprintf("tx-%d", time.Now().UnixNano()),
		CheckoutRequestID: stk.CheckoutRequestID,
		MerchantRequestID: stk.MerchantRequestID,
		ResultDesc:        stk.ResultDesc,
		UpdatedAt:         time.Now(),
	}

	if stk.ResultCode == 0 {
		tx.Status = "completed"
		for _, item := range stk.CallbackMetadata.Item {
			switch item.Name {
			case "Amount":
				if val, ok := item.Value.(float64); ok {
					tx.Amount = val
				}
			case "MpesaReceiptNumber":
				if val, ok := item.Value.(string); ok {
					tx.MpesaReceiptNumber = val
				}
			case "PhoneNumber":
				if val, ok := item.Value.(float64); ok {
					tx.PhoneNumber = fmt.Sprintf("%.0f", val)
				}
			}
		}
	} else {
		tx.Status = "failed"
	}

	return tx, nil
}

// MockPaymentService provides an in-memory payment provider for testing and sandbox simulation
type MockPaymentService struct {
	mu           sync.Mutex
	Transactions map[string]models.PaymentTransaction
	SimulateFail bool
}

// NewMockPaymentService initializes an in-memory mock payment service
func NewMockPaymentService() *MockPaymentService {
	return &MockPaymentService{
		Transactions: make(map[string]models.PaymentTransaction),
	}
}

// InitiateSTKPush simulates sending an STK push
func (m *MockPaymentService) InitiateSTKPush(ctx context.Context, req STKPushRequest) (*STKPushResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.SimulateFail {
		return nil, errors.New("simulated M-Pesa connection error")
	}

	phone, err := sms.NormalizeKenyanPhone(req.PhoneNumber)
	if err != nil {
		return nil, err
	}

	checkoutID := fmt.Sprintf("ws_CO_%d", time.Now().UnixNano())
	merchantID := fmt.Sprintf("mr_%d", time.Now().UnixNano())

	tx := models.PaymentTransaction{
		ID:                 fmt.Sprintf("tx-%d", time.Now().UnixNano()),
		AppointmentID:      req.AppointmentID,
		ClientID:           req.ClientID,
		PhoneNumber:        phone,
		Amount:             req.Amount,
		MpesaReceiptNumber: fmt.Sprintf("QK%d", time.Now().Unix()%100000000),
		CheckoutRequestID:  checkoutID,
		MerchantRequestID:  merchantID,
		Status:             "completed", // Auto-complete for mock test ease
		ResultDesc:         "The service request is processed successfully.",
		CreatedAt:          time.Now(),
		UpdatedAt:          time.Now(),
	}

	m.Transactions[checkoutID] = tx
	log.Printf("[MOCK MPESA STK] Dispatched to %s for KES %.2f (CheckoutID: %s)\n", phone, req.Amount, checkoutID)

	return &STKPushResponse{
		MerchantRequestID:   merchantID,
		CheckoutRequestID:   checkoutID,
		ResponseCode:        "0",
		ResponseDescription: "Success. Request accepted for processing",
		CustomerMessage:     "Success. Request accepted for processing",
	}, nil
}

// VerifyCallback processes mock webhook callback
func (m *MockPaymentService) VerifyCallback(ctx context.Context, payload []byte) (*models.PaymentTransaction, error) {
	d := &DarajaClient{}
	return d.VerifyCallback(ctx, payload)
}

// GetTransaction retrieves a mock transaction
func (m *MockPaymentService) GetTransaction(checkoutID string) (models.PaymentTransaction, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	tx, exists := m.Transactions[checkoutID]
	return tx, exists
}
