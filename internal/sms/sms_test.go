package sms

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNormalizeKenyanPhone(t *testing.T) {
	testCases := []struct {
		input    string
		expected string
		hasErr   bool
	}{
		{"0712345678", "+254712345678", false},
		{"0112345678", "+254112345678", false},
		{"254712345678", "+254712345678", false},
		{"+254712345678", "+254712345678", false},
		{" 0712-345-678 ", "+254712345678", false},
		{"+254 (0712) 345678", "", true}, // invalid inner zero
		{"0812345678", "", true},          // invalid prefix 8
		{"12345", "", true},               // too short
		{"", "", true},                    // empty
	}

	for _, tc := range testCases {
		res, err := NormalizeKenyanPhone(tc.input)
		if (err != nil) != tc.hasErr {
			t.Errorf("NormalizeKenyanPhone(%q) error = %v, expected error %t", tc.input, err, tc.hasErr)
		}
		if res != tc.expected {
			t.Errorf("NormalizeKenyanPhone(%q) = %q, expected %q", tc.input, res, tc.expected)
		}
	}
}

func TestSMSTemplates(t *testing.T) {
	schedTime := time.Date(2026, 4, 15, 14, 30, 0, 0, time.UTC)

	// Booking template
	bookMsg := BookingConfirmationTemplate("Alice", "Dr. Ochieng", "Aga Khan Kisumu", schedTime)
	if !strings.Contains(bookMsg, "Alice") || !strings.Contains(bookMsg, "Dr. Ochieng") || !strings.Contains(bookMsg, "Aga Khan Kisumu") {
		t.Errorf("unexpected booking message: %s", bookMsg)
	}

	// Departure template
	depMsg := DepartureReminderTemplate("Alice", "Dr. Ochieng", "Aga Khan Kisumu", "Milimani Gate", schedTime)
	if !strings.Contains(depMsg, "Milimani Gate") || !strings.Contains(depMsg, "time to leave") {
		t.Errorf("unexpected departure message: %s", depMsg)
	}

	// Waitlist template
	waitMsg := WaitlistReallocatedTemplate("Alice", "Dr. Ochieng", "Aga Khan Kisumu", schedTime)
	if !strings.Contains(waitMsg, "slot just opened up") {
		t.Errorf("unexpected waitlist message: %s", waitMsg)
	}
}

func TestMockSMSProvider(t *testing.T) {
	mock := NewMockProvider()
	ctx := context.Background()

	err := mock.SendSMS(ctx, "0712345678", "Test notification")
	if err != nil {
		t.Fatalf("expected nil err from mock, got %v", err)
	}

	msgs := mock.GetSentMessages()
	if len(msgs) != 1 {
		t.Fatalf("expected 1 sent message, got %d", len(msgs))
	}
	if msgs[0].To != "+254712345678" || msgs[0].Message != "Test notification" {
		t.Errorf("unexpected recorded message: %+v", msgs[0])
	}
}

func TestAfricasTalkingProvider(t *testing.T) {
	// Mock AT HTTP Server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apiKey") != "test-api-key" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		if r.FormValue("username") != "sandbox" || r.FormValue("to") != "+254712345678" {
			http.Error(w, "Invalid params", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{
			"SMSMessageData": {
				"Message": "Sent to 1/1 Total Cost: KES 0.8000",
				"Recipients": [{
					"number": "+254712345678",
					"status": "Success",
					"cost": "KES 0.8000"
				}]
			}
		}`))
	}))
	defer server.Close()

	provider := NewAfricasTalkingProvider("test-api-key", "sandbox", "TAIFACARE")
	provider.BaseURL = server.URL
	provider.HTTPClient = server.Client()

	err := provider.SendSMS(context.Background(), "0712345678", "Hello from Taifa Care")
	if err != nil {
		t.Fatalf("expected successful send, got %v", err)
	}
}
