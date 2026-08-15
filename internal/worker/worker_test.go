package worker

import (
	"testing"
	"time"

	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/models"
)

func TestCheckAndSendReminders(t *testing.T) {
	store := database.NewDataStore()

	// 1. Appointment ready for reminder (ReminderTime in the past)
	readyApp := models.Appointment{
		ID:           "apt-ready",
		DoctorID:     "doc-1",
		ClientID:     "client-1",
		Status:       "confirmed",
		ReminderTime: time.Now().Add(-5 * time.Minute),
		ReminderSent: false,
	}
	_ = store.CreateAppointment(readyApp)

	// 2. Appointment not ready yet (ReminderTime in the future)
	futureApp := models.Appointment{
		ID:           "apt-future",
		DoctorID:     "doc-2",
		ClientID:     "client-2",
		Status:       "confirmed",
		ReminderTime: time.Now().Add(30 * time.Minute),
		ReminderSent: false,
	}
	_ = store.CreateAppointment(futureApp)

	// 3. Appointment cancelled (should be ignored)
	cancelledApp := models.Appointment{
		ID:           "apt-cancelled",
		DoctorID:     "doc-3",
		ClientID:     "client-3",
		Status:       "cancelled",
		ReminderTime: time.Now().Add(-5 * time.Minute),
		ReminderSent: false,
	}
	_ = store.CreateAppointment(cancelledApp)

	// Run reminder check
	CheckAndSendReminders(store)

	// Verify readyApp has ReminderSent = true
	app1, _ := store.GetAppointment("apt-ready")
	if !app1.ReminderSent {
		t.Error("expected readyApp ReminderSent to be true")
	}

	// Verify futureApp has ReminderSent = false
	app2, _ := store.GetAppointment("apt-future")
	if app2.ReminderSent {
		t.Error("expected futureApp ReminderSent to remain false")
	}

	// Verify cancelledApp has ReminderSent = false
	app3, _ := store.GetAppointment("apt-cancelled")
	if app3.ReminderSent {
		t.Error("expected cancelledApp ReminderSent to remain false")
	}
}
