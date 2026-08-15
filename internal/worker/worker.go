package worker

import (
	"context"
	"log"
	"time"

	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/sms"
)

// StartReminderJob runs the background reminder checker with a default mock provider (backwards compatibility)
func StartReminderJob(store database.Store) {
	StartReminderJobWithContext(context.Background(), store, sms.NewMockProvider(), 1*time.Minute)
}

// StartReminderJobWithContext runs a resilient background worker with graceful shutdown and telecom SMS integration
func StartReminderJobWithContext(ctx context.Context, store database.Store, smsProvider sms.SMSProvider, interval time.Duration) {
	log.Printf("[WORKER] Started SMS Reminder Worker (interval: %v)\n", interval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Run initial check immediately
	CheckAndSendReminders(ctx, store, smsProvider)

	for {
		select {
		case <-ctx.Done():
			log.Println("[WORKER] SMS Reminder Worker stopped gracefully.")
			return
		case <-ticker.C:
			CheckAndSendReminders(ctx, store, smsProvider)
		}
	}
}

// CheckAndSendReminders queries due appointments and dispatches rich departure countdown SMS notifications
func CheckAndSendReminders(ctx context.Context, store database.Store, smsProvider sms.SMSProvider) {
	appointments, err := store.GetAllAppointments()
	if err != nil {
		log.Printf("[WORKER ERROR] Failed to fetch appointments: %v\n", err)
		return
	}

	now := time.Now()

	for _, app := range appointments {
		// Only send if confirmed, not yet sent, and reminder time has arrived
		if app.Status == "confirmed" && !app.ReminderSent && !app.ReminderTime.IsZero() && now.After(app.ReminderTime) {
			client, err := store.GetClient(app.ClientID)
			clientName := app.ClientID
			phoneNumber := "0700000000"
			if err == nil {
				if client.Name != "" {
					clientName = client.Name
				}
				if client.PhoneNumber != "" {
					phoneNumber = client.PhoneNumber
				}
			}

			doc, err := store.GetDoctor(app.DoctorID)
			docName := "your pediatrician"
			clinicName := "the clinic"
			if err == nil {
				if doc.Name != "" {
					docName = doc.Name
				}
				if doc.Hospital != "" {
					clinicName = doc.Hospital
				}
			}

			message := sms.DepartureReminderTemplate(clientName, docName, clinicName, app.PickupPoint, app.ScheduledTime)

			// Dispatch SMS with retry logic
			sendErr := sendWithRetry(ctx, smsProvider, phoneNumber, message, 3)
			if sendErr != nil {
				log.Printf("[WORKER ERROR] Failed to send SMS to %s (%s) after retries: %v\n", clientName, phoneNumber, sendErr)
				continue
			}

			// Mark as sent and persist state
			app.ReminderSent = true
			if err := store.UpdateAppointment(app); err != nil {
				log.Printf("[WORKER ERROR] Failed to update appointment %s reminder state: %v\n", app.ID, err)
			} else {
				log.Printf("[WORKER] Successfully sent departure reminder for appointment %s to %s\n", app.ID, phoneNumber)
			}
		}
	}
}

// sendWithRetry attempts SMS delivery with exponential backoff
func sendWithRetry(ctx context.Context, provider sms.SMSProvider, to, message string, maxRetries int) error {
	var lastErr error
	backoff := 50 * time.Millisecond

	for attempt := 1; attempt <= maxRetries; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		err := provider.SendSMS(ctx, to, message)
		if err == nil {
			return nil
		}

		lastErr = err
		if attempt < maxRetries {
			time.Sleep(backoff)
			backoff *= 2
		}
	}
	return lastErr
}
