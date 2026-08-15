package sms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// SMSProvider defines the contract for sending SMS notifications
type SMSProvider interface {
	SendSMS(ctx context.Context, to, message string) error
}

// NormalizeKenyanPhone validates and converts Kenyan numbers to international E.164 format (+254...)
func NormalizeKenyanPhone(phone string) (string, error) {
	// Strip spaces, dashes, and parentheses
	re := regexp.MustCompile(`[\s\-\(\)]+`)
	cleaned := re.ReplaceAllString(strings.TrimSpace(phone), "")

	if cleaned == "" {
		return "", errors.New("phone number cannot be empty")
	}

	if strings.HasPrefix(cleaned, "+254") {
		cleaned = cleaned[4:]
	} else if strings.HasPrefix(cleaned, "254") {
		cleaned = cleaned[3:]
	} else if strings.HasPrefix(cleaned, "0") {
		cleaned = cleaned[1:]
	}

	// Kenyan numbers after prefix should have 9 digits starting with 7 or 1 (e.g. 712345678 or 112345678)
	match, _ := regexp.MatchString(`^[17][0-9]{8}$`, cleaned)
	if !match {
		return "", fmt.Errorf("invalid Kenyan phone number format: %s", phone)
	}

	return "+254" + cleaned, nil
}

// AfricasTalkingProvider implements SMSProvider for Africa's Talking API
type AfricasTalkingProvider struct {
	APIKey     string
	Username   string
	SenderID   string
	BaseURL    string
	HTTPClient *http.Client
}

// NewAfricasTalkingProvider initializes an Africa's Talking SMS client
func NewAfricasTalkingProvider(apiKey, username, senderID string) *AfricasTalkingProvider {
	baseURL := "https://api.africastalking.com/version1/messaging"
	if strings.EqualFold(username, "sandbox") {
		baseURL = "https://api.sandbox.africastalking.com/version1/messaging"
	}

	return &AfricasTalkingProvider{
		APIKey:     apiKey,
		Username:   username,
		SenderID:   senderID,
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// SendSMS dispatches an SMS message through Africa's Talking gateway
func (p *AfricasTalkingProvider) SendSMS(ctx context.Context, to, message string) error {
	normalizedTo, err := NormalizeKenyanPhone(to)
	if err != nil {
		return err
	}

	formData := url.Values{}
	formData.Set("username", p.Username)
	formData.Set("to", normalizedTo)
	formData.Set("message", message)
	if p.SenderID != "" {
		formData.Set("from", p.SenderID)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL, strings.NewReader(formData.Encode()))
	if err != nil {
		return fmt.Errorf("failed to create SMS request: %w", err)
	}

	req.Header.Set("apiKey", p.APIKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := p.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to dispatch SMS via Africa's Talking: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("SMS gateway error (status %d): %s", resp.StatusCode, string(body))
	}

	type ATRecipient struct {
		Number string `json:"number"`
		Status string `json:"status"`
		Cost   string `json:"cost"`
	}
	type ATResponse struct {
		SMSMessageData struct {
			Message    string        `json:"Message"`
			Recipients []ATRecipient `json:"Recipients"`
		} `json:"SMSMessageData"`
	}

	var atResp ATResponse
	if err := json.Unmarshal(body, &atResp); err == nil && len(atResp.SMSMessageData.Recipients) > 0 {
		status := atResp.SMSMessageData.Recipients[0].Status
		if strings.EqualFold(status, "Failed") {
			return fmt.Errorf("Africa's Talking dispatch failed for %s", normalizedTo)
		}
	}

	log.Printf("[SMS SENT] To: %s | Message: %s\n", normalizedTo, message)
	return nil
}

// SentMessage stores an outgoing SMS message in test and mock providers
type SentMessage struct {
	To        string
	Message   string
	Timestamp time.Time
}

// MockProvider implements SMSProvider for unit testing and local development
type MockProvider struct {
	mu           sync.Mutex
	Messages     []SentMessage
	SimulateErr  error
	CallCount    int
}

// NewMockProvider creates an in-memory test SMS provider
func NewMockProvider() *MockProvider {
	return &MockProvider{
		Messages: make([]SentMessage, 0),
	}
}

// SendSMS records sent message in memory and returns configured mock errors if any
func (m *MockProvider) SendSMS(ctx context.Context, to, message string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.CallCount++

	if m.SimulateErr != nil {
		return m.SimulateErr
	}

	normalizedTo, err := NormalizeKenyanPhone(to)
	if err != nil {
		normalizedTo = to
	}

	m.Messages = append(m.Messages, SentMessage{
		To:        normalizedTo,
		Message:   message,
		Timestamp: time.Now(),
	})
	log.Printf("[MOCK SMS SENT] To: %s | Message: %s\n", normalizedTo, message)
	return nil
}

// GetSentMessages returns a thread-safe copy of sent messages
func (m *MockProvider) GetSentMessages() []SentMessage {
	m.mu.Lock()
	defer m.mu.Unlock()

	copyList := make([]SentMessage, len(m.Messages))
	copy(copyList, m.Messages)
	return copyList
}

// Reset clears the mock state
func (m *MockProvider) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.Messages = make([]SentMessage, 0)
	m.SimulateErr = nil
	m.CallCount = 0
}

// --- Healthcare SMS Templates ---

// BookingConfirmationTemplate generates SMS text on appointment booking
func BookingConfirmationTemplate(clientName, doctorName, clinicName string, scheduledTime time.Time) string {
	timeStr := scheduledTime.Format("02 Jan 2006 at 3:04 PM")
	return fmt.Sprintf("Jambo %s! Your Taifa Care pediatric consultation with %s at %s is booked for %s. We will notify you when it is time to leave.",
		clientName, doctorName, clinicName, timeStr)
}

// DepartureReminderTemplate generates SMS text for departure countdown
func DepartureReminderTemplate(clientName, doctorName, clinicName, pickupPoint string, scheduledTime time.Time) string {
	timeStr := scheduledTime.Format("3:04 PM")
	pickupStr := ""
	if pickupPoint != "" {
		pickupStr = fmt.Sprintf(" from %s", pickupPoint)
	}
	return fmt.Sprintf("Jambo %s! It is time to leave%s for your %s consultation with %s at %s. Safe travels!",
		clientName, pickupStr, timeStr, doctorName, clinicName)
}

// WaitlistReallocatedTemplate generates SMS text when a cancelled slot is given to a waitlisted patient
func WaitlistReallocatedTemplate(clientName, doctorName, clinicName string, scheduledTime time.Time) string {
	timeStr := scheduledTime.Format("02 Jan at 3:04 PM")
	return fmt.Sprintf("Habari %s! A slot just opened up with %s at %s on %s. Your appointment is reserved! Please open Taifa Care app to confirm.",
		clientName, doctorName, clinicName, timeStr)
}
