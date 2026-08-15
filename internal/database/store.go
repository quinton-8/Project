package database

import (
	"time"

	"github.com/quinton-8/project/internal/models"
)

// Store defines the persistent storage contract for Taifa Care
type Store interface {
	// Doctors
	GetAvailableDoctors(city string) ([]models.Doctor, error)
	GetAllDoctors() ([]models.Doctor, error)
	GetDoctor(id string) (models.Doctor, error)
	CreateDoctor(doc models.Doctor) error
	UpdateDoctor(doc models.Doctor) error
	UpdateDoctorQueue(id string, queue int) error
	AdjustDoctorQueue(doctorID string, delta int) (int, error)
	SetDoctorAvailability(doctorID string, times []time.Time) error

	// Hospitals
	GetAllHospitals() ([]models.Hospital, error)
	GetHospital(id string) (models.Hospital, error)
	CreateHospital(hosp models.Hospital) error

	// Pharmacies
	CreatePharmacy(pharm models.Pharmacy) error
	GetAllPharmacies() ([]models.Pharmacy, error)

	// Appointments
	CreateAppointment(app models.Appointment) error
	GetAppointment(id string) (models.Appointment, error)
	UpdateAppointment(app models.Appointment) error
	GetAllAppointments() ([]models.Appointment, error)

	// Clients
	GetClient(id string) (models.Client, error)
	CreateClient(client models.Client) error
	UpdateClient(client models.Client) error

	// Waitlist (Sprint 3)
	CreateWaitlistEntry(entry models.WaitlistEntry) error
	GetNextWaitlistEntry(doctorID string) (models.WaitlistEntry, error)
	UpdateWaitlistEntry(entry models.WaitlistEntry) error
	GetWaitlistByDoctor(doctorID string) ([]models.WaitlistEntry, error)

	// Lifecycle
	Close() error
}
