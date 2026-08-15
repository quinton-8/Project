package models

import "time"

// Doctor represents pediatricians and contractual surgeons.
type Doctor struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	Specialty      string      `json:"specialty"` // e.g., "Pediatrician", "Pediatric Surgeon"
	Hospital       string      `json:"hospital"`  // Independent clinic or associated hospital
	IsContractual  bool        `json:"is_contractual"`
	City           string      `json:"city"` // e.g., "Kisumu"
	IsEnrolled     bool        `json:"is_enrolled"`
	AvailableTime  []time.Time `json:"available_time"`
	Lat            float64     `json:"lat"`
	Lng            float64     `json:"lng"`
	CurrentQueue   int         `json:"current_queue"`    // Number of patients currently waiting
	AvgConsultTime int         `json:"avg_consult_time"` // Average minutes spent per patient
	Rating         float64     `json:"rating"`           // Rating (e.g. 4.8)
}

// Client represents the parent/patient using the app.
type Client struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	PhoneNumber      string  `json:"phone_number,omitempty"`
	Email            string  `json:"email,omitempty"`
	ChildName        string  `json:"child_name,omitempty"`
	LocationLat      float64 `json:"location_lat"`
	LocationLong     float64 `json:"location_long"`
	SavedPickupPoint string  `json:"saved_pickup_point,omitempty"`
	Registered       bool    `json:"registered"`
}

// Appointment handles the booking, transport, and scheduling logic.
type Appointment struct {
	ID             string    `json:"id"`
	DoctorID       string    `json:"doctor_id"`
	ClientID       string    `json:"client_id"`
	ScheduledTime  time.Time `json:"scheduled_time"`
	NeedsTransport bool      `json:"needs_transport"`
	PickupPoint    string    `json:"pickup_point,omitempty"`
	TransportCost  float64   `json:"transport_cost,omitempty"`
	Status         string    `json:"status"` // "pending_confirmation", "confirmed", "cancelled"
	DepartureTime  time.Time `json:"departure_time,omitempty"`
	ReminderTime   time.Time `json:"reminder_time,omitempty"`
	ReminderSent   bool      `json:"reminder_sent"`
}

// Hospital represents a physical hospital or medical center
type Hospital struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	City         string  `json:"city,omitempty"`
	ContactPhone string  `json:"contact_phone,omitempty"`
	Lat          float64 `json:"lat"`
	Lng          float64 `json:"lng"`
}

// Pharmacy represents partner pharmacies for medication referrals
type Pharmacy struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Address     string  `json:"address,omitempty"`
	City        string  `json:"city"`
	Phone       string  `json:"phone,omitempty"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	IsOpen24hrs bool    `json:"is_open_24hrs"`
}

// WaitlistEntry represents patients waiting for an earlier or cancelled consultation slot
type WaitlistEntry struct {
	ID            string    `json:"id"`
	DoctorID      string    `json:"doctor_id"`
	ClientID      string    `json:"client_id"`
	PreferredDate time.Time `json:"preferred_date"`
	Status        string    `json:"status"` // "waiting", "allocated", "cancelled"
	CreatedAt     time.Time `json:"created_at"`
}

// WalkInRegistration represents a physical walk-in patient arrival at clinic
type WalkInRegistration struct {
	ID               string    `json:"id"`
	DoctorID         string    `json:"doctor_id"`
	PatientName      string    `json:"patient_name"`
	Notes            string    `json:"notes,omitempty"`
	QueuePosition    int       `json:"queue_position"`
	EstConsultTime   time.Time `json:"est_consult_time"`
	EstWaitTimeMins  int       `json:"est_wait_time_mins"`
	RegisteredAt     time.Time `json:"registered_at"`
}
