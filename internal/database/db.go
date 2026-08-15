package database

import (
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/quinton-8/project/internal/models"
)

// DataStore represents our in-memory database with mutex protection implementing the Store interface
type DataStore struct {
	mu           sync.RWMutex
	Doctors      map[string]models.Doctor
	Clients      map[string]models.Client
	Appointments map[string]models.Appointment
	Hospitals    map[string]models.Hospital
	Pharmacies   map[string]models.Pharmacy
	Waitlist     map[string]models.WaitlistEntry
	Payments     map[string]models.PaymentTransaction
	Rides        map[string]models.TransportRide
}

// NewDataStore initializes the store with seed data
func NewDataStore() *DataStore {
	store := &DataStore{
		Doctors:      make(map[string]models.Doctor),
		Clients:      make(map[string]models.Client),
		Appointments: make(map[string]models.Appointment),
		Hospitals:    make(map[string]models.Hospital),
		Pharmacies:   make(map[string]models.Pharmacy),
		Waitlist:     make(map[string]models.WaitlistEntry),
		Payments:     make(map[string]models.PaymentTransaction),
		Rides:        make(map[string]models.TransportRide),
	}

	// Seed Data: Hospitals in Kisumu
	store.Hospitals["hosp-1"] = models.Hospital{
		ID:           "hosp-1",
		Name:         "Aga Khan Hospital Kisumu",
		City:         "Kisumu",
		ContactPhone: "+254700111222",
		Lat:          -0.1035,
		Lng:          34.7550,
	}
	store.Hospitals["hosp-2"] = models.Hospital{
		ID:           "hosp-2",
		Name:         "Jaramogi Oginga Odinga Teaching and Referral Hospital",
		City:         "Kisumu",
		ContactPhone: "+254700222333",
		Lat:          -0.0900,
		Lng:          34.7700,
	}
	store.Hospitals["hosp-3"] = models.Hospital{
		ID:           "hosp-3",
		Name:         "Milimani Independent Clinic",
		City:         "Kisumu",
		ContactPhone: "+254700333444",
		Lat:          -0.1100,
		Lng:          34.7500,
	}

	// Seed Data: Pharmacies in Kisumu
	store.Pharmacies["pharm-1"] = models.Pharmacy{
		ID:          "pharm-1",
		Name:        "Kisumu Mega Plaza Chemist",
		Address:     "Oginga Odinga St",
		City:        "Kisumu",
		Phone:       "+254711100200",
		Lat:         -0.1020,
		Lng:         34.7530,
		IsOpen24hrs: true,
	}
	store.Pharmacies["pharm-2"] = models.Pharmacy{
		ID:          "pharm-2",
		Name:        "Milimani Pediatrics Pharmacy",
		Address:     "Milimani Road",
		City:        "Kisumu",
		Phone:       "+254711200300",
		Lat:         -0.1090,
		Lng:         34.7510,
		IsOpen24hrs: false,
	}

	// Seed Data: Doctors
	store.Doctors["doc-1"] = models.Doctor{
		ID:             "doc-1",
		Name:           "Dr. Sarah Ochieng",
		Specialty:      "Pediatrician",
		Hospital:       "Aga Khan Hospital Kisumu",
		IsContractual:  true,
		City:           "Kisumu",
		IsEnrolled:     true,
		AvailableTime:  []time.Time{time.Now().Add(2 * time.Hour)},
		Lat:            -0.1035,
		Lng:            34.7550,
		CurrentQueue:   12,
		AvgConsultTime: 15,
		Rating:         4.8,
	}

	store.Doctors["doc-2"] = models.Doctor{
		ID:             "doc-2",
		Name:           "Dr. David Kamau",
		Specialty:      "Pediatric Surgeon",
		Hospital:       "Independent Clinic - Milimani",
		IsContractual:  false,
		City:           "Kisumu",
		IsEnrolled:     true,
		AvailableTime:  []time.Time{time.Now().Add(1 * time.Hour)},
		Lat:            -0.1100,
		Lng:            34.7500,
		CurrentQueue:   1,
		AvgConsultTime: 20,
		Rating:         4.9,
	}

	store.Doctors["doc-3"] = models.Doctor{
		ID:             "doc-3",
		Name:           "Dr. Amina Hassan",
		Specialty:      "Pediatrician",
		Hospital:       "Independent Clinic - Nyalenda",
		IsContractual:  false,
		City:           "Kisumu",
		IsEnrolled:     true,
		AvailableTime:  []time.Time{time.Now().Add(30 * time.Minute)},
		Lat:            -0.1200,
		Lng:            34.7650,
		CurrentQueue:   4,
		AvgConsultTime: 15,
		Rating:         4.6,
	}

	return store
}

// GetAvailableDoctors filters doctors by city and enrollment status with thread safety
func (ds *DataStore) GetAvailableDoctors(city string) ([]models.Doctor, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	var available []models.Doctor
	for _, doc := range ds.Doctors {
		if doc.City == city && doc.IsEnrolled && len(doc.AvailableTime) > 0 {
			available = append(available, doc)
		}
	}
	return available, nil
}

// GetAllDoctors returns a copy of all doctors in the store with thread safety
func (ds *DataStore) GetAllDoctors() ([]models.Doctor, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	doctors := make([]models.Doctor, 0, len(ds.Doctors))
	for _, doc := range ds.Doctors {
		doctors = append(doctors, doc)
	}
	return doctors, nil
}

// GetDoctor retrieves a doctor by ID with thread safety
func (ds *DataStore) GetDoctor(id string) (models.Doctor, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	doc, exists := ds.Doctors[id]
	if !exists {
		return models.Doctor{}, errors.New("doctor not found")
	}
	return doc, nil
}

// CreateDoctor inserts a new doctor into the in-memory store
func (ds *DataStore) CreateDoctor(doc models.Doctor) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Doctors[doc.ID]; exists {
		return errors.New("doctor already exists")
	}
	ds.Doctors[doc.ID] = doc
	return nil
}

// UpdateDoctor updates a doctor's profile details
func (ds *DataStore) UpdateDoctor(doc models.Doctor) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	existing, exists := ds.Doctors[doc.ID]
	if !exists {
		return errors.New("doctor not found")
	}
	if len(doc.AvailableTime) == 0 {
		doc.AvailableTime = existing.AvailableTime
	}
	ds.Doctors[doc.ID] = doc
	return nil
}

// UpdateDoctorQueue updates a doctor's live queue count
func (ds *DataStore) UpdateDoctorQueue(id string, queue int) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	doc, exists := ds.Doctors[id]
	if !exists {
		return errors.New("doctor not found")
	}
	doc.CurrentQueue = queue
	ds.Doctors[id] = doc
	return nil
}

// AdjustDoctorQueue modifies queue count by delta atomically
func (ds *DataStore) AdjustDoctorQueue(doctorID string, delta int) (int, error) {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	doc, exists := ds.Doctors[doctorID]
	if !exists {
		return 0, errors.New("doctor not found")
	}
	newQueue := doc.CurrentQueue + delta
	if newQueue < 0 {
		newQueue = 0
	}
	doc.CurrentQueue = newQueue
	ds.Doctors[doctorID] = doc
	return newQueue, nil
}

// SetDoctorAvailability updates a doctor's available slots
func (ds *DataStore) SetDoctorAvailability(doctorID string, times []time.Time) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	doc, exists := ds.Doctors[doctorID]
	if !exists {
		return errors.New("doctor not found")
	}
	doc.AvailableTime = times
	ds.Doctors[doctorID] = doc
	return nil
}

// GetAllHospitals returns a copy of all hospitals in the store with thread safety
func (ds *DataStore) GetAllHospitals() ([]models.Hospital, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	hospitals := make([]models.Hospital, 0, len(ds.Hospitals))
	for _, hosp := range ds.Hospitals {
		hospitals = append(hospitals, hosp)
	}
	return hospitals, nil
}

// GetHospital retrieves a hospital by ID
func (ds *DataStore) GetHospital(id string) (models.Hospital, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	hosp, exists := ds.Hospitals[id]
	if !exists {
		return models.Hospital{}, errors.New("hospital not found")
	}
	return hosp, nil
}

// CreateHospital inserts a new hospital
func (ds *DataStore) CreateHospital(hosp models.Hospital) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Hospitals[hosp.ID]; exists {
		return errors.New("hospital already exists")
	}
	ds.Hospitals[hosp.ID] = hosp
	return nil
}

// CreatePharmacy registers a new pharmacy in memory
func (ds *DataStore) CreatePharmacy(pharm models.Pharmacy) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Pharmacies[pharm.ID]; exists {
		return errors.New("pharmacy already exists")
	}
	ds.Pharmacies[pharm.ID] = pharm
	return nil
}

// GetAllPharmacies returns all pharmacies in memory
func (ds *DataStore) GetAllPharmacies() ([]models.Pharmacy, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	pharmacies := make([]models.Pharmacy, 0, len(ds.Pharmacies))
	for _, p := range ds.Pharmacies {
		pharmacies = append(pharmacies, p)
	}
	return pharmacies, nil
}

// GetAllAppointments returns a copy of all appointments with thread safety
func (ds *DataStore) GetAllAppointments() ([]models.Appointment, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	appointments := make([]models.Appointment, 0, len(ds.Appointments))
	for _, app := range ds.Appointments {
		appointments = append(appointments, app)
	}
	return appointments, nil
}

// CreateAppointment saves a new booking with thread safety
func (ds *DataStore) CreateAppointment(app models.Appointment) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Appointments[app.ID]; exists {
		return errors.New("appointment ID already exists")
	}
	ds.Appointments[app.ID] = app
	return nil
}

// GetAppointment retrieves an appointment by its ID with thread safety
func (ds *DataStore) GetAppointment(id string) (models.Appointment, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	app, exists := ds.Appointments[id]
	if !exists {
		return models.Appointment{}, errors.New("appointment not found")
	}
	return app, nil
}

// UpdateAppointment replaces an existing appointment with updated data with thread safety
func (ds *DataStore) UpdateAppointment(app models.Appointment) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Appointments[app.ID]; !exists {
		return errors.New("appointment not found")
	}
	ds.Appointments[app.ID] = app
	return nil
}

// GetClient retrieves a client by ID
func (ds *DataStore) GetClient(id string) (models.Client, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	client, exists := ds.Clients[id]
	if !exists {
		return models.Client{}, errors.New("client not found")
	}
	return client, nil
}

// CreateClient inserts a client record
func (ds *DataStore) CreateClient(client models.Client) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Clients[client.ID]; exists {
		return errors.New("client already exists")
	}
	ds.Clients[client.ID] = client
	return nil
}

// UpdateClient updates an existing client record
func (ds *DataStore) UpdateClient(client models.Client) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Clients[client.ID]; !exists {
		return errors.New("client not found")
	}
	ds.Clients[client.ID] = client
	return nil
}

// CreateWaitlistEntry inserts an entry in waitlist
func (ds *DataStore) CreateWaitlistEntry(entry models.WaitlistEntry) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Waitlist[entry.ID]; exists {
		return errors.New("waitlist entry already exists")
	}
	ds.Waitlist[entry.ID] = entry
	return nil
}

// GetNextWaitlistEntry finds earliest waiting patient for doctor
func (ds *DataStore) GetNextWaitlistEntry(doctorID string) (models.WaitlistEntry, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	var matching []models.WaitlistEntry
	for _, entry := range ds.Waitlist {
		if entry.DoctorID == doctorID && entry.Status == "waiting" {
			matching = append(matching, entry)
		}
	}
	if len(matching) == 0 {
		return models.WaitlistEntry{}, errors.New("no waitlist entry found")
	}

	sort.Slice(matching, func(i, j int) bool {
		return matching[i].CreatedAt.Before(matching[j].CreatedAt)
	})
	return matching[0], nil
}

// UpdateWaitlistEntry updates status of waitlist entry
func (ds *DataStore) UpdateWaitlistEntry(entry models.WaitlistEntry) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Waitlist[entry.ID]; !exists {
		return errors.New("waitlist entry not found")
	}
	ds.Waitlist[entry.ID] = entry
	return nil
}

// GetWaitlistByDoctor retrieves all waitlist items for a doctor
func (ds *DataStore) GetWaitlistByDoctor(doctorID string) ([]models.WaitlistEntry, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	var list []models.WaitlistEntry
	for _, entry := range ds.Waitlist {
		if entry.DoctorID == doctorID {
			list = append(list, entry)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.Before(list[j].CreatedAt)
	})
	return list, nil
}

// CreatePaymentTransaction inserts payment in memory
func (ds *DataStore) CreatePaymentTransaction(tx models.PaymentTransaction) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Payments[tx.CheckoutRequestID]; exists {
		return errors.New("transaction with checkout_request_id already exists")
	}
	ds.Payments[tx.CheckoutRequestID] = tx
	return nil
}

// GetPaymentTransaction retrieves payment by checkoutRequestID
func (ds *DataStore) GetPaymentTransaction(checkoutRequestID string) (models.PaymentTransaction, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	tx, exists := ds.Payments[checkoutRequestID]
	if !exists {
		return models.PaymentTransaction{}, errors.New("payment transaction not found")
	}
	return tx, nil
}

// UpdatePaymentTransaction updates payment status and receipt in memory
func (ds *DataStore) UpdatePaymentTransaction(tx models.PaymentTransaction) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	existing, exists := ds.Payments[tx.CheckoutRequestID]
	if !exists {
		return errors.New("payment transaction not found")
	}
	existing.Status = tx.Status
	if tx.MpesaReceiptNumber != "" {
		existing.MpesaReceiptNumber = tx.MpesaReceiptNumber
	}
	if tx.ResultDesc != "" {
		existing.ResultDesc = tx.ResultDesc
	}
	if tx.Amount > 0 {
		existing.Amount = tx.Amount
	}
	if tx.PhoneNumber != "" {
		existing.PhoneNumber = tx.PhoneNumber
	}
	existing.UpdatedAt = time.Now()
	ds.Payments[tx.CheckoutRequestID] = existing
	return nil
}

// CreateTransportRide stores a ride assignment
func (ds *DataStore) CreateTransportRide(ride models.TransportRide) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	if _, exists := ds.Rides[ride.ID]; exists {
		return errors.New("ride ID already exists")
	}
	ds.Rides[ride.ID] = ride
	return nil
}

// GetTransportRide retrieves ride by appointment ID
func (ds *DataStore) GetTransportRide(appointmentID string) (models.TransportRide, error) {
	ds.mu.RLock()
	defer ds.mu.RUnlock()

	for _, r := range ds.Rides {
		if r.AppointmentID == appointmentID {
			return r, nil
		}
	}
	return models.TransportRide{}, errors.New("transport ride not found")
}

// UpdateTransportRide updates ride details
func (ds *DataStore) UpdateTransportRide(ride models.TransportRide) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	existing, exists := ds.Rides[ride.ID]
	if !exists {
		return errors.New("transport ride not found")
	}
	existing.Status = ride.Status
	existing.DepartedAt = ride.DepartedAt
	ds.Rides[ride.ID] = existing
	return nil
}

// Close is a no-op for in-memory store
func (ds *DataStore) Close() error {
	return nil
}