package worker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/models"
	"github.com/quinton-8/project/internal/sms"
)

func TestCheckAndSendReminders(t *testing.T) {
	store := database.NewDataStore()
	mockSMS := sms.NewMockProvider()
	ctx := context.Background()

	// 1. Seed Client
	_ = store.CreateClient(models.Client{
		ID:          "client-test-1",
		Name:        "Mama Ethan",
		PhoneNumber: "0712345678",
	})

	// 2. Add due appointment
	dueApp := models.Appointment{
		ID:             "apt-due-1",
		DoctorID:       "doc-1",
		ClientID:       "client-test-1",
		ScheduledTime:  time.Now().Add(1 * time.Hour),
		NeedsTransport: true,
		PickupPoint:    "Kondele Flyover",
		Status:         "confirmed",
		ReminderTime:   time.Now().Add(-5 * time.Minute), // in past (due)
		ReminderSent:   false,
	}
	_ = store.CreateAppointment(dueApp)

	// 3. Add future appointment (not due)
	futureApp := models.Appointment{
		ID:             "apt-future-2",
		DoctorID:       "doc-1",
		ClientID:       "client-test-1",
		ScheduledTime:  time.Now().Add(5 * time.Hour),
		Status:         "confirmed",
		ReminderTime:   time.Now().Add(4 * time.Hour), // in future
		ReminderSent:   false,
	}
	_ = store.CreateAppointment(futureApp)

	// 4. Run Check
	CheckAndSendReminders(ctx, store, mockSMS)

	// 5. Verify SMS was sent for due appointment only
	sent := mockSMS.GetSentMessages()
	if len(sent) != 1 {
		t.Fatalf("expected exactly 1 SMS sent, got %d", len(sent))
	}
	if sent[0].To != "+254712345678" {
		t.Errorf("expected destination +254712345678, got %s", sent[0].To)
	}
	if !strings.Contains(sent[0].Message, "Mama Ethan") || !strings.Contains(sent[0].Message, "Kondele Flyover") {
		t.Errorf("expected personalized reminder message, got: %s", sent[0].Message)
	}

	// 6. Verify database updated reminder_sent = true
	updatedDueApp, _ := store.GetAppointment("apt-due-1")
	if !updatedDueApp.ReminderSent {
		t.Error("expected reminder_sent to be true in store")
	}

	// 7. Re-running should NOT send duplicate SMS
	CheckAndSendReminders(ctx, store, mockSMS)
	if len(mockSMS.GetSentMessages()) != 1 {
		t.Errorf("expected still 1 SMS sent (no duplicates), got %d", len(mockSMS.GetSentMessages()))
	}
}

func TestWorkerRetryLogic(t *testing.T) {
	store := database.NewDataStore()
	mockSMS := sms.NewMockProvider()
	mockSMS.SimulateErr = errors.New("temporary telecom network error")
	ctx := context.Background()

	_ = store.CreateClient(models.Client{
		ID:          "client-retry-1",
		Name:        "Mama Liam",
		PhoneNumber: "0722001122",
	})

	_ = store.CreateAppointment(models.Appointment{
		ID:            "apt-retry-1",
		DoctorID:      "doc-1",
		ClientID:      "client-retry-1",
		Status:        "confirmed",
		ReminderTime:  time.Now().Add(-10 * time.Minute),
		ReminderSent:  false,
		ScheduledTime: time.Now().Add(1 * time.Hour),
	})

	// Run Check
	CheckAndSendReminders(ctx, store, mockSMS)

	// Should have retried 3 times
	if mockSMS.CallCount != 3 {
		t.Errorf("expected 3 retry attempts, got %d", mockSMS.CallCount)
	}

	// State should remain ReminderSent = false since all retries failed
	app, _ := store.GetAppointment("apt-retry-1")
	if app.ReminderSent {
		t.Error("expected reminder_sent to remain false after send failure")
	}
}

func TestWorkerGracefulShutdown(t *testing.T) {
	store := database.NewDataStore()
	mockSMS := sms.NewMockProvider()

	ctx, cancel := context.WithCancel(context.Background())

	stoppedChan := make(chan struct{})
	go func() {
		StartReminderJobWithContext(ctx, store, mockSMS, 50*time.Millisecond)
		close(stoppedChan)
	}()

	time.Sleep(80 * time.Millisecond)
	cancel() // Trigger shutdown

	select {
	case <-stoppedChan:
		// Clean exit
	case <-time.After(500 * time.Millisecond):
		t.Fatal("worker did not shutdown cleanly within timeout")
	}
}
