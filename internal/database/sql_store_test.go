package database

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/quinton-8/project/internal/models"
)

func setupTestSQLStore(t *testing.T) *SQLStore {
	store, err := NewSQLStore("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("failed to create in-memory SQLStore: %v", err)
	}
	return store
}

func TestSQLStoreSeedAndQuery(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	// 1. Verify Hospitals seeded
	hospitals, err := store.GetAllHospitals()
	if err != nil {
		t.Fatalf("failed to get hospitals: %v", err)
	}
	if len(hospitals) != 3 {
		t.Errorf("expected 3 seeded hospitals, got %d", len(hospitals))
	}

	// 2. Verify Pharmacies seeded
	pharmacies, err := store.GetAllPharmacies()
	if err != nil {
		t.Fatalf("failed to get pharmacies: %v", err)
	}
	if len(pharmacies) < 2 {
		t.Errorf("expected at least 2 seeded pharmacies, got %d", len(pharmacies))
	}

	// 3. Verify Doctors seeded & available in Kisumu
	doctors, err := store.GetAvailableDoctors("Kisumu")
	if err != nil {
		t.Fatalf("failed to get available doctors: %v", err)
	}
	if len(doctors) == 0 {
		t.Error("expected at least 1 available doctor in Kisumu")
	}

	// 4. Verify single doctor lookup
	doc, err := store.GetDoctor("doc-1")
	if err != nil {
		t.Fatalf("failed to get doc-1: %v", err)
	}
	if doc.Name != "Dr. Sarah Ochieng" {
		t.Errorf("expected Dr. Sarah Ochieng, got %s", doc.Name)
	}
}

func TestSQLStoreDoctorProfileAndAvailability(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	// 1. Update Profile
	doc, err := store.GetDoctor("doc-1")
	if err != nil {
		t.Fatalf("failed to get doctor: %v", err)
	}
	doc.Specialty = "Senior Pediatrician"
	doc.Rating = 4.95
	if err := store.UpdateDoctor(doc); err != nil {
		t.Fatalf("failed to update doctor profile: %v", err)
	}

	updatedDoc, _ := store.GetDoctor("doc-1")
	if updatedDoc.Specialty != "Senior Pediatrician" || updatedDoc.Rating != 4.95 {
		t.Errorf("unexpected updated doctor: %+v", updatedDoc)
	}

	// 2. Set Availability Slots
	newSlots := []time.Time{
		time.Now().Add(5 * time.Hour).Truncate(time.Second),
		time.Now().Add(6 * time.Hour).Truncate(time.Second),
	}
	if err := store.SetDoctorAvailability("doc-1", newSlots); err != nil {
		t.Fatalf("failed to set availability: %v", err)
	}

	docWithSlots, _ := store.GetDoctor("doc-1")
	if len(docWithSlots.AvailableTime) != 2 {
		t.Errorf("expected 2 availability slots, got %d", len(docWithSlots.AvailableTime))
	}
}

func TestSQLStorePharmacyCRUD(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	pharm := models.Pharmacy{
		ID:          "pharm-test",
		Name:        "Kondele Express Pharmacy",
		Address:     "Kondele Junction",
		City:        "Kisumu",
		Phone:       "+254799000111",
		Lat:         -0.0890,
		Lng:         34.7710,
		IsOpen24hrs: true,
	}

	if err := store.CreatePharmacy(pharm); err != nil {
		t.Fatalf("failed to create pharmacy: %v", err)
	}

	all, err := store.GetAllPharmacies()
	if err != nil {
		t.Fatalf("failed to get all pharmacies: %v", err)
	}
	found := false
	for _, p := range all {
		if p.ID == "pharm-test" {
			found = true
			if !p.IsOpen24hrs || p.Address != "Kondele Junction" {
				t.Errorf("unexpected pharmacy fields: %+v", p)
			}
		}
	}
	if !found {
		t.Error("expected to find created pharmacy")
	}
}

func TestSQLStoreAppointmentLifecycle(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	app := models.Appointment{
		ID:                    "sql-apt-1",
		DoctorID:              "doc-1",
		ClientID:              "parent-456",
		ScheduledTime:         time.Now().Add(2 * time.Hour).Truncate(time.Second),
		NeedsTransport:        true,
		PickupPoint:           "Kisumu Bus Park",
		TransportCost:         250.0,
		ConsultationFee:       1500.0,
		DiscountApplied:       300.0,
		TotalPayable:          1450.0,
		InsuranceProvider:     "SHA",
		InsuranceMemberNumber: "SHA-9988",
		IsInitialCheckup:      false,
		PaymentStatus:         "unpaid",
		Status:                "pending_confirmation",
	}

	// 1. Create Appointment
	if err := store.CreateAppointment(app); err != nil {
		t.Fatalf("failed to create appointment: %v", err)
	}

	// 2. Read Appointment
	retrieved, err := store.GetAppointment("sql-apt-1")
	if err != nil {
		t.Fatalf("failed to get appointment: %v", err)
	}
	if retrieved.ID != "sql-apt-1" || retrieved.PickupPoint != "Kisumu Bus Park" || retrieved.TotalPayable != 1450.0 {
		t.Errorf("unexpected retrieved appointment: %+v", retrieved)
	}

	// 3. Update Appointment
	retrieved.Status = "confirmed"
	retrieved.PaymentStatus = "paid"
	retrieved.ReminderTime = time.Now().Add(1 * time.Hour).Truncate(time.Second)
	retrieved.ReminderSent = false
	if err := store.UpdateAppointment(retrieved); err != nil {
		t.Fatalf("failed to update appointment: %v", err)
	}

	// 4. Verify Update
	updated, err := store.GetAppointment("sql-apt-1")
	if err != nil {
		t.Fatalf("failed to get updated appointment: %v", err)
	}
	if updated.Status != "confirmed" || updated.PaymentStatus != "paid" {
		t.Errorf("expected confirmed & paid status, got '%s', '%s'", updated.Status, updated.PaymentStatus)
	}

	// 5. Get All Appointments
	allApps, err := store.GetAllAppointments()
	if err != nil {
		t.Fatalf("failed to get all appointments: %v", err)
	}
	if len(allApps) < 1 {
		t.Errorf("expected at least 1 appointment, got %d", len(allApps))
	}
}

func TestSQLStoreQueueAndAdjustment(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	// 1. Set direct queue
	if err := store.UpdateDoctorQueue("doc-2", 5); err != nil {
		t.Fatalf("failed to update queue: %v", err)
	}

	doc, _ := store.GetDoctor("doc-2")
	if doc.CurrentQueue != 5 {
		t.Errorf("expected queue 5, got %d", doc.CurrentQueue)
	}

	// 2. Increment delta +2
	newQ, err := store.AdjustDoctorQueue("doc-2", 2)
	if err != nil || newQ != 7 {
		t.Errorf("expected new queue 7, got %d (err: %v)", newQ, err)
	}

	// 3. Decrement delta -10 (must bound at 0)
	boundedQ, err := store.AdjustDoctorQueue("doc-2", -10)
	if err != nil || boundedQ != 0 {
		t.Errorf("expected bounded queue 0, got %d (err: %v)", boundedQ, err)
	}
}

func TestSQLStoreWaitlistLifecycle(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	entry1 := models.WaitlistEntry{
		ID:            "wait-1",
		DoctorID:      "doc-1",
		ClientID:      "client-w1",
		PreferredDate: time.Now().Add(24 * time.Hour),
		Status:        "waiting",
	}
	entry2 := models.WaitlistEntry{
		ID:            "wait-2",
		DoctorID:      "doc-1",
		ClientID:      "client-w2",
		PreferredDate: time.Now().Add(48 * time.Hour),
		Status:        "waiting",
	}

	if err := store.CreateWaitlistEntry(entry1); err != nil {
		t.Fatalf("failed to create waitlist entry 1: %v", err)
	}
	if err := store.CreateWaitlistEntry(entry2); err != nil {
		t.Fatalf("failed to create waitlist entry 2: %v", err)
	}

	// Get next waitlist entry
	next, err := store.GetNextWaitlistEntry("doc-1")
	if err != nil {
		t.Fatalf("failed to get next waitlist entry: %v", err)
	}
	if next.ID != "wait-1" {
		t.Errorf("expected earliest entry wait-1, got %s", next.ID)
	}

	// Update entry status to allocated
	next.Status = "allocated"
	if err := store.UpdateWaitlistEntry(next); err != nil {
		t.Fatalf("failed to update waitlist entry: %v", err)
	}

	// Next should now be wait-2
	nextSecond, err := store.GetNextWaitlistEntry("doc-1")
	if err != nil || nextSecond.ID != "wait-2" {
		t.Errorf("expected wait-2 after allocation, got %+v (err: %v)", nextSecond, err)
	}

	// Verify all entries for doctor
	allWait, err := store.GetWaitlistByDoctor("doc-1")
	if err != nil || len(allWait) != 2 {
		t.Errorf("expected 2 waitlist entries, got %d", len(allWait))
	}
}

func TestSQLStorePaymentsAndRides(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	// 0. Seed appointment for foreign key
	_ = store.CreateAppointment(models.Appointment{
		ID:            "apt-sql-1",
		DoctorID:      "doc-1",
		ClientID:      "client-789",
		ScheduledTime: time.Now().Add(2 * time.Hour),
		Status:        "pending_confirmation",
	})

	// 1. Payment Transaction Lifecycle
	tx := models.PaymentTransaction{
		ID:                 "tx-sql-1",
		AppointmentID:      "apt-sql-1",
		ClientID:           "client-789",
		PhoneNumber:        "+254712345678",
		Amount:             1450.0,
		CheckoutRequestID:  "ws_CO_SQL_99",
		MerchantRequestID:  "mr_sql_99",
		Status:             "pending",
		ResultDesc:         "Awaiting PIN",
	}

	if err := store.CreatePaymentTransaction(tx); err != nil {
		t.Fatalf("failed to create payment transaction: %v", err)
	}

	retrievedTx, err := store.GetPaymentTransaction("ws_CO_SQL_99")
	if err != nil {
		t.Fatalf("failed to get payment transaction: %v", err)
	}
	if retrievedTx.Amount != 1450.0 || retrievedTx.Status != "pending" {
		t.Errorf("unexpected retrieved tx: %+v", retrievedTx)
	}

	retrievedTx.Status = "completed"
	retrievedTx.MpesaReceiptNumber = "QK99887766"
	retrievedTx.ResultDesc = "Success"
	if err := store.UpdatePaymentTransaction(retrievedTx); err != nil {
		t.Fatalf("failed to update payment transaction: %v", err)
	}

	updatedTx, _ := store.GetPaymentTransaction("ws_CO_SQL_99")
	if updatedTx.Status != "completed" || updatedTx.MpesaReceiptNumber != "QK99887766" {
		t.Errorf("unexpected updated tx: %+v", updatedTx)
	}

	// 2. Transport Ride Lifecycle
	ride := models.TransportRide{
		ID:                  "ride-sql-1",
		AppointmentID:       "apt-sql-1",
		DriverName:          "Geoffrey Oduor",
		DriverPhone:         "+254722001100",
		VehicleRegistration: "KDE 456Z",
		PickupPoint:         "Milimani Gate",
		DropoffLocation:     "Aga Khan Hospital",
		Status:              "assigned",
		EstimatedFare:       300.0,
	}

	if err := store.CreateTransportRide(ride); err != nil {
		t.Fatalf("failed to create transport ride: %v", err)
	}

	retrievedRide, err := store.GetTransportRide("apt-sql-1")
	if err != nil {
		t.Fatalf("failed to get transport ride: %v", err)
	}
	if retrievedRide.DriverName != "Geoffrey Oduor" || retrievedRide.Status != "assigned" {
		t.Errorf("unexpected retrieved ride: %+v", retrievedRide)
	}

	retrievedRide.Status = "departed"
	retrievedRide.DepartedAt = time.Now().Truncate(time.Second)
	if err := store.UpdateTransportRide(retrievedRide); err != nil {
		t.Fatalf("failed to update ride: %v", err)
	}

	updatedRide, _ := store.GetTransportRide("apt-sql-1")
	if updatedRide.Status != "departed" || updatedRide.DepartedAt.IsZero() {
		t.Errorf("unexpected updated ride: %+v", updatedRide)
	}
}

func TestSQLStoreClientCRUD(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	client := models.Client{
		ID:                    "client-789",
		Name:                  "John Doe",
		PhoneNumber:           "+254712345678",
		Email:                 "john@example.com",
		ChildName:             "Baby Liam",
		LocationLat:           -0.1050,
		LocationLong:          34.7520,
		SavedPickupPoint:      "Milimani Primary Gate",
		InsuranceProvider:     "SHA",
		InsuranceMemberNumber: "SHA-123456",
		Registered:            true,
	}

	if err := store.CreateClient(client); err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	retrieved, err := store.GetClient("client-789")
	if err != nil {
		t.Fatalf("failed to get client: %v", err)
	}
	if retrieved.Name != "John Doe" || retrieved.InsuranceProvider != "SHA" || !retrieved.Registered {
		t.Errorf("unexpected client: %+v", retrieved)
	}

	// Test Client Update
	retrieved.SavedPickupPoint = "Kisumu Day High Gate"
	if err := store.UpdateClient(retrieved); err != nil {
		t.Fatalf("failed to update client: %v", err)
	}

	updated, _ := store.GetClient("client-789")
	if updated.SavedPickupPoint != "Kisumu Day High Gate" {
		t.Errorf("expected updated pickup point, got %s", updated.SavedPickupPoint)
	}
}

func TestSQLStoreConcurrentOperations(t *testing.T) {
	store := setupTestSQLStore(t)
	defer store.Close()

	var wg sync.WaitGroup
	numRoutines := 30

	for i := 0; i < numRoutines; i++ {
		wg.Add(2)

		// Concurrent Appointment Creator
		go func(id int) {
			defer wg.Done()
			app := models.Appointment{
				ID:            fmt.Sprintf("concurrent-sql-%d", id),
				DoctorID:      "doc-1",
				ClientID:      fmt.Sprintf("client-%d", id),
				ScheduledTime: time.Now(),
				Status:        "pending_confirmation",
			}
			_ = store.CreateAppointment(app)
		}(i)

		// Concurrent Reader
		go func() {
			defer wg.Done()
			_, _ = store.GetAllDoctors()
			_, _ = store.GetAllHospitals()
			_, _ = store.GetAllPharmacies()
			_, _ = store.GetAvailableDoctors("Kisumu")
		}()
	}

	wg.Wait()

	apps, err := store.GetAllAppointments()
	if err != nil {
		t.Fatalf("failed to read concurrent appointments: %v", err)
	}
	if len(apps) < numRoutines {
		t.Errorf("expected at least %d appointments, got %d", numRoutines, len(apps))
	}
}
