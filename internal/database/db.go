package database

import (
	"errors"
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
}

// NewDataStore initializes the store with seed data
func NewDataStore() *DataStore {
	store := &DataStore{
		Doctors:      make(map[string]models.Doctor),
		Clients:      make(map[string]models.Client),
		Appointments: make(map[string]models.Appointment),
		Hospitals:    make(map[string]models.Hospital),
	}

	// Seed Data: Hospitals in Kisumu
	store.Hospitals["hosp-1"] = models.Hospital{
		ID:   "hosp-1",
		Name: "Aga Khan Hospital Kisumu",
		Lat:  -0.1035,
		Lng:  34.7550,
	}
	store.Hospitals["hosp-2"] = models.Hospital{
		ID:   "hosp-2",
		Name: "Jaramogi Oginga Odinga Teaching and Referral Hospital",
		Lat:  -0.0900,
		Lng:  34.7700,
	}
	store.Hospitals["hosp-3"] = models.Hospital{
		ID:   "hosp-3",
		Name: "Milimani Independent Clinic",
		Lat:  -0.1100,
		Lng:  34.7500,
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

// Close is a no-op for in-memory store
func (ds *DataStore) Close() error {
	return nil
}