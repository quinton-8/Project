package database

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/quinton-8/project/internal/models"
)

func TestNewDataStore(t *testing.T) {
	store := NewDataStore()
	if store == nil {
		t.Fatal("expected non-nil DataStore")
	}

	if len(store.Hospitals) == 0 {
		t.Errorf("expected seeded hospitals, got %d", len(store.Hospitals))
	}

	if len(store.Doctors) == 0 {
		t.Errorf("expected seeded doctors, got %d", len(store.Doctors))
	}
}

func TestGetAvailableDoctors(t *testing.T) {
	store := NewDataStore()
	docs, err := store.GetAvailableDoctors("Kisumu")
	if err != nil {
		t.Fatalf("failed to get available doctors: %v", err)
	}
	if len(docs) == 0 {
		t.Error("expected at least one available doctor in Kisumu")
	}

	emptyDocs, err := store.GetAvailableDoctors("Nairobi")
	if err != nil {
		t.Fatalf("failed to get available doctors: %v", err)
	}
	if len(emptyDocs) != 0 {
		t.Errorf("expected 0 doctors in Nairobi, got %d", len(emptyDocs))
	}
}

func TestAppointmentCRUD(t *testing.T) {
	store := NewDataStore()

	app := models.Appointment{
		ID:             "test-apt-1",
		DoctorID:       "doc-1",
		ClientID:       "client-1",
		ScheduledTime:  time.Now().Add(2 * time.Hour),
		NeedsTransport: true,
		PickupPoint:    "Milimani",
		Status:         "pending_confirmation",
	}

	// 1. Create
	if err := store.CreateAppointment(app); err != nil {
		t.Fatalf("failed to create appointment: %v", err)
	}

	// 2. Duplicate Create should fail
	if err := store.CreateAppointment(app); err == nil {
		t.Error("expected error when creating duplicate appointment ID, got nil")
	}

	// 3. Read
	retrieved, err := store.GetAppointment("test-apt-1")
	if err != nil {
		t.Fatalf("failed to get appointment: %v", err)
	}
	if retrieved.ID != "test-apt-1" || retrieved.PickupPoint != "Milimani" {
		t.Errorf("unexpected retrieved appointment: %+v", retrieved)
	}

	// 4. Update
	retrieved.Status = "confirmed"
	if err := store.UpdateAppointment(retrieved); err != nil {
		t.Fatalf("failed to update appointment: %v", err)
	}

	updated, _ := store.GetAppointment("test-apt-1")
	if updated.Status != "confirmed" {
		t.Errorf("expected status 'confirmed', got '%s'", updated.Status)
	}
}

// TestDataStoreConcurrentAccess verifies that concurrent reads and writes do NOT cause a race panic
func TestDataStoreConcurrentAccess(t *testing.T) {
	store := NewDataStore()
	var wg sync.WaitGroup
	numRoutines := 50

	for i := 0; i < numRoutines; i++ {
		wg.Add(3)

		// Concurrent Writer
		go func(id int) {
			defer wg.Done()
			app := models.Appointment{
				ID:            fmt.Sprintf("concurrent-apt-%d", id),
				DoctorID:      "doc-1",
				ClientID:      fmt.Sprintf("client-%d", id),
				ScheduledTime: time.Now(),
				Status:        "pending_confirmation",
			}
			_ = store.CreateAppointment(app)
		}(i)

		// Concurrent Reader (Doctors & Hospitals)
		go func() {
			defer wg.Done()
			_, _ = store.GetAllDoctors()
			_, _ = store.GetAllHospitals()
			_, _ = store.GetAvailableDoctors("Kisumu")
		}()

		// Concurrent Reader (Appointments)
		go func() {
			defer wg.Done()
			_, _ = store.GetAllAppointments()
		}()
	}

	wg.Wait()

	appointments, err := store.GetAllAppointments()
	if err != nil {
		t.Fatalf("failed to get all appointments: %v", err)
	}
	if len(appointments) < numRoutines {
		t.Errorf("expected at least %d appointments, got %d", numRoutines, len(appointments))
	}
}
