package worker

import (
	"fmt"
	"time"

	"github.com/quinton-8/project/internal/database"
)

// StartReminderJob runs infinitely in the background
func StartReminderJob(store database.Store) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	fmt.Println("[WORKER] Background SMS reminder job started...")

	for range ticker.C {
		CheckAndSendReminders(store)
	}
}

// CheckAndSendReminders checks confirmed appointments and triggers departure SMS alerts
func CheckAndSendReminders(store database.Store) {
	now := time.Now()
	appointments, err := store.GetAllAppointments()
	if err != nil {
		fmt.Printf("[WORKER ERROR] Failed to fetch appointments: %v\n", err)
		return
	}

	for _, app := range appointments {
		// Only look at confirmed appointments that haven't received an SMS yet
		if app.Status == "confirmed" && !app.ReminderSent {
			// If the current time has passed the target ReminderTime
			if now.After(app.ReminderTime) || now.Equal(app.ReminderTime) {

				// TODO: Integrate Africa's Talking or Twilio API here
				fmt.Printf("\n[SMS TRIGGERED] -> Sending to Client %s: Time to leave for Doctor %s!\n", app.ClientID, app.DoctorID)

				// Mark as sent so we don't spam the user on the next tick
				app.ReminderSent = true
				_ = store.UpdateAppointment(app)
			}
		}
	}
}
