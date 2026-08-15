package payment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/quinton-8/project/internal/models"
)

func TestGeneratePassword(t *testing.T) {
	shortCode := "174379"
	passkey := "bfb279f9aa9bdbcf158e97dd71a467cd2e0c893059b10f78e6b72ada1ed2c919"
	timestamp := "20260415143000"

	pwd := GeneratePassword(shortCode, passkey, timestamp)
	if pwd == "" {
		t.Error("expected non-empty base64 password")
	}
}

func TestMockPaymentService(t *testing.T) {
	mock := NewMockPaymentService()
	ctx := context.Background()

	req := STKPushRequest{
		AppointmentID: "apt-101",
		ClientID:      "client-202",
		PhoneNumber:   "0712345678",
		Amount:        500.0,
	}

	resp, err := mock.InitiateSTKPush(ctx, req)
	if err != nil {
		t.Fatalf("expected successful mock STK push, got %v", err)
	}

	if resp.CheckoutRequestID == "" || resp.ResponseCode != "0" {
		t.Errorf("unexpected STK response: %+v", resp)
	}

	tx, found := mock.GetTransaction(resp.CheckoutRequestID)
	if !found || tx.Amount != 500.0 || tx.Status != "completed" {
		t.Errorf("unexpected saved transaction: %+v", tx)
	}
}

func TestVerifyCallbackSuccess(t *testing.T) {
	callbackJSON := `{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "29115-34620561-1",
				"CheckoutRequestID": "ws_CO_191220261025",
				"ResultCode": 0,
				"ResultDesc": "The service request is processed successfully.",
				"CallbackMetadata": {
					"Item": [
						{"Name": "Amount", "Value": 750.00},
						{"Name": "MpesaReceiptNumber", "Value": "QK12345678"},
						{"Name": "PhoneNumber", "Value": 254712345678}
					]
				}
			}
		}
	}`

	client := &DarajaClient{}
	tx, err := client.VerifyCallback(context.Background(), []byte(callbackJSON))
	if err != nil {
		t.Fatalf("failed to verify callback: %v", err)
	}

	if tx.Status != "completed" || tx.Amount != 750.0 || tx.MpesaReceiptNumber != "QK12345678" {
		t.Errorf("unexpected transaction parsed: %+v", tx)
	}
}

func TestVerifyCallbackFailure(t *testing.T) {
	callbackJSON := `{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "29115-34620561-1",
				"CheckoutRequestID": "ws_CO_191220261025",
				"ResultCode": 1032,
				"ResultDesc": "Request cancelled by user"
			}
		}
	}`

	client := &DarajaClient{}
	tx, err := client.VerifyCallback(context.Background(), []byte(callbackJSON))
	if err != nil {
		t.Fatalf("failed to parse callback: %v", err)
	}

	if tx.Status != "failed" || tx.ResultDesc != "Request cancelled by user" {
		t.Errorf("expected failed status, got %+v", tx)
	}
}

func TestDarajaClientFullFlow(t *testing.T) {
	// Mock Daraja HTTP Server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth/v1/generate" {
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "mock-access-token-12345",
				"expires_in":   "3599",
			})
			return
		}

		if r.URL.Path == "/mpesa/stkpush/v1/processrequest" {
			_ = json.NewEncoder(w).Encode(models.PaymentTransaction{
				CheckoutRequestID: "ws_CO_TEST_12345",
			})
			_ = json.NewEncoder(w).Encode(STKPushResponse{
				MerchantRequestID:   "MR_TEST_123",
				CheckoutRequestID:   "ws_CO_TEST_12345",
				ResponseCode:        "0",
				ResponseDescription: "Success",
				CustomerMessage:     "Success",
			})
			return
		}
	}))
	defer server.Close()

	client := NewDarajaClient("testKey", "testSecret", "testPasskey", "174379", "https://example.com/callback", true)
	client.BaseURL = server.URL
	client.HTTPClient = server.Client()

	token, err := client.getAccessToken(context.Background())
	if err != nil || token != "mock-access-token-12345" {
		t.Fatalf("expected token, got %s (err: %v)", token, err)
	}
}
