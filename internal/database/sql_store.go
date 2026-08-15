package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/quinton-8/project/internal/models"
	_ "modernc.org/sqlite"
)

// SQLStore implements the Store interface using a relational SQLite/SQL database
type SQLStore struct {
	db *sql.DB
}

// NewSQLStore creates a new SQLStore, runs schema migrations, and seeds default records
func NewSQLStore(dataSourceName string) (*SQLStore, error) {
	db, err := sql.Open("sqlite", dataSourceName)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Optimize SQLite connection pool and enable busy timeout
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	pragmaQuery := `
	PRAGMA foreign_keys = ON;
	PRAGMA journal_mode = WAL;
	PRAGMA busy_timeout = 5000;
	PRAGMA synchronous = NORMAL;
	`
	if _, err := db.Exec(pragmaQuery); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to configure sqlite pragma: %w", err)
	}

	store := &SQLStore{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	if err := store.seed(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to seed initial data: %w", err)
	}

	return store, nil
}

// migrate creates the required database tables if they do not already exist
func (s *SQLStore) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS hospitals (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		city TEXT NOT NULL DEFAULT 'Kisumu',
		contact_phone TEXT,
		lat REAL NOT NULL,
		lng REAL NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS pharmacies (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		address TEXT,
		city TEXT NOT NULL DEFAULT 'Kisumu',
		phone TEXT,
		lat REAL NOT NULL,
		lng REAL NOT NULL,
		is_open_24hrs BOOLEAN NOT NULL DEFAULT 0,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS doctors (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		specialty TEXT NOT NULL,
		hospital TEXT NOT NULL,
		is_contractual BOOLEAN NOT NULL DEFAULT 0,
		city TEXT NOT NULL DEFAULT 'Kisumu',
		is_enrolled BOOLEAN NOT NULL DEFAULT 1,
		lat REAL NOT NULL,
		lng REAL NOT NULL,
		current_queue INTEGER NOT NULL DEFAULT 0,
		avg_consult_time INTEGER NOT NULL DEFAULT 15,
		rating REAL NOT NULL DEFAULT 5.0,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS doctor_schedules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		doctor_id TEXT NOT NULL,
		available_time TIMESTAMP NOT NULL,
		is_booked BOOLEAN NOT NULL DEFAULT 0,
		FOREIGN KEY (doctor_id) REFERENCES doctors(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS clients (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		phone_number TEXT,
		email TEXT,
		child_name TEXT,
		location_lat REAL NOT NULL DEFAULT 0.0,
		location_long REAL NOT NULL DEFAULT 0.0,
		saved_pickup_point TEXT,
		insurance_provider TEXT,
		insurance_member_number TEXT,
		registered BOOLEAN NOT NULL DEFAULT 0,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS appointments (
		id TEXT PRIMARY KEY,
		doctor_id TEXT NOT NULL,
		client_id TEXT NOT NULL,
		scheduled_time TIMESTAMP NOT NULL,
		needs_transport BOOLEAN NOT NULL DEFAULT 0,
		pickup_point TEXT,
		transport_cost REAL NOT NULL DEFAULT 0.0,
		consultation_fee REAL NOT NULL DEFAULT 0.0,
		discount_applied REAL NOT NULL DEFAULT 0.0,
		total_payable REAL NOT NULL DEFAULT 0.0,
		insurance_provider TEXT,
		insurance_member_number TEXT,
		is_initial_checkup BOOLEAN NOT NULL DEFAULT 0,
		payment_status TEXT NOT NULL DEFAULT 'unpaid',
		status TEXT NOT NULL DEFAULT 'pending_confirmation',
		departure_time TIMESTAMP,
		reminder_time TIMESTAMP,
		reminder_sent BOOLEAN NOT NULL DEFAULT 0,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (doctor_id) REFERENCES doctors(id)
	);

	CREATE TABLE IF NOT EXISTS waitlist (
		id TEXT PRIMARY KEY,
		doctor_id TEXT NOT NULL,
		client_id TEXT NOT NULL,
		preferred_date TIMESTAMP NOT NULL,
		status TEXT NOT NULL DEFAULT 'waiting',
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (doctor_id) REFERENCES doctors(id)
	);

	CREATE TABLE IF NOT EXISTS payments (
		id TEXT PRIMARY KEY,
		appointment_id TEXT NOT NULL,
		client_id TEXT NOT NULL,
		phone_number TEXT NOT NULL,
		amount REAL NOT NULL,
		mpesa_receipt_number TEXT,
		checkout_request_id TEXT UNIQUE NOT NULL,
		merchant_request_id TEXT,
		status TEXT NOT NULL DEFAULT 'pending',
		result_desc TEXT,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS transport_rides (
		id TEXT PRIMARY KEY,
		appointment_id TEXT NOT NULL,
		driver_name TEXT NOT NULL,
		driver_phone TEXT NOT NULL,
		vehicle_registration TEXT NOT NULL,
		pickup_point TEXT NOT NULL,
		dropoff_location TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'requested',
		estimated_fare REAL NOT NULL DEFAULT 0.0,
		departed_at TIMESTAMP,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (appointment_id) REFERENCES appointments(id)
	);
	`
	_, err := s.db.Exec(schema)
	return err
}

// seed populates initial Kisumu clinics, hospitals, pharmacies, and pediatricians
func (s *SQLStore) seed() error {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM hospitals").Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil // Already seeded
	}

	// Seed Hospitals
	hospitals := []models.Hospital{
		{ID: "hosp-1", Name: "Aga Khan Hospital Kisumu", City: "Kisumu", ContactPhone: "+254700111222", Lat: -0.1035, Lng: 34.7550},
		{ID: "hosp-2", Name: "Jaramogi Oginga Odinga Teaching and Referral Hospital", City: "Kisumu", ContactPhone: "+254700222333", Lat: -0.0900, Lng: 34.7700},
		{ID: "hosp-3", Name: "Milimani Independent Clinic", City: "Kisumu", ContactPhone: "+254700333444", Lat: -0.1100, Lng: 34.7500},
	}
	for _, h := range hospitals {
		if err := s.CreateHospital(h); err != nil {
			return err
		}
	}

	// Seed Pharmacies
	pharmacies := []models.Pharmacy{
		{ID: "pharm-1", Name: "Kisumu Mega Plaza Chemist", Address: "Oginga Odinga St", City: "Kisumu", Phone: "+254711100200", Lat: -0.1020, Lng: 34.7530, IsOpen24hrs: true},
		{ID: "pharm-2", Name: "Milimani Pediatrics Pharmacy", Address: "Milimani Road", City: "Kisumu", Phone: "+254711200300", Lat: -0.1090, Lng: 34.7510, IsOpen24hrs: false},
	}
	for _, p := range pharmacies {
		if err := s.CreatePharmacy(p); err != nil {
			return err
		}
	}

	// Seed Doctors
	now := time.Now()
	doctors := []models.Doctor{
		{
			ID:             "doc-1",
			Name:           "Dr. Sarah Ochieng",
			Specialty:      "Pediatrician",
			Hospital:       "Aga Khan Hospital Kisumu",
			IsContractual:  true,
			City:           "Kisumu",
			IsEnrolled:     true,
			AvailableTime:  []time.Time{now.Add(2 * time.Hour)},
			Lat:            -0.1035,
			Lng:            34.7550,
			CurrentQueue:   12,
			AvgConsultTime: 15,
			Rating:         4.8,
		},
		{
			ID:             "doc-2",
			Name:           "Dr. David Kamau",
			Specialty:      "Pediatric Surgeon",
			Hospital:       "Independent Clinic - Milimani",
			IsContractual:  false,
			City:           "Kisumu",
			IsEnrolled:     true,
			AvailableTime:  []time.Time{now.Add(1 * time.Hour)},
			Lat:            -0.1100,
			Lng:            34.7500,
			CurrentQueue:   1,
			AvgConsultTime: 20,
			Rating:         4.9,
		},
		{
			ID:             "doc-3",
			Name:           "Dr. Amina Hassan",
			Specialty:      "Pediatrician",
			Hospital:       "Independent Clinic - Nyalenda",
			IsContractual:  false,
			City:           "Kisumu",
			IsEnrolled:     true,
			AvailableTime:  []time.Time{now.Add(30 * time.Minute)},
			Lat:            -0.1200,
			Lng:            34.7650,
			CurrentQueue:   4,
			AvgConsultTime: 15,
			Rating:         4.6,
		},
	}

	for _, d := range doctors {
		if err := s.CreateDoctor(d); err != nil {
			return err
		}
	}

	return nil
}

// GetAvailableDoctors returns enrolled doctors in a city with active availability
func (s *SQLStore) GetAvailableDoctors(city string) ([]models.Doctor, error) {
	query := `
	SELECT id, name, specialty, hospital, is_contractual, city, is_enrolled, lat, lng, current_queue, avg_consult_time, rating
	FROM doctors
	WHERE city = ? AND is_enrolled = 1
	`
	rows, err := s.db.Query(query, city)
	if err != nil {
		return nil, err
	}

	var doctors []models.Doctor
	for rows.Next() {
		var d models.Doctor
		if err := rows.Scan(
			&d.ID, &d.Name, &d.Specialty, &d.Hospital, &d.IsContractual,
			&d.City, &d.IsEnrolled, &d.Lat, &d.Lng, &d.CurrentQueue,
			&d.AvgConsultTime, &d.Rating,
		); err != nil {
			rows.Close()
			return nil, err
		}
		doctors = append(doctors, d)
	}
	rows.Close()

	if err := rows.Err(); err != nil {
		return nil, err
	}

	schedulesMap, err := s.getAllDoctorSchedules()
	if err != nil {
		return nil, err
	}

	var available []models.Doctor
	for _, d := range doctors {
		d.AvailableTime = schedulesMap[d.ID]
		if len(d.AvailableTime) > 0 {
			available = append(available, d)
		}
	}
	return available, nil
}

// GetAllDoctors retrieves all doctors regardless of availability
func (s *SQLStore) GetAllDoctors() ([]models.Doctor, error) {
	query := `
	SELECT id, name, specialty, hospital, is_contractual, city, is_enrolled, lat, lng, current_queue, avg_consult_time, rating
	FROM doctors
	`
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}

	var doctors []models.Doctor
	for rows.Next() {
		var d models.Doctor
		if err := rows.Scan(
			&d.ID, &d.Name, &d.Specialty, &d.Hospital, &d.IsContractual,
			&d.City, &d.IsEnrolled, &d.Lat, &d.Lng, &d.CurrentQueue,
			&d.AvgConsultTime, &d.Rating,
		); err != nil {
			rows.Close()
			return nil, err
		}
		doctors = append(doctors, d)
	}
	rows.Close()

	if err := rows.Err(); err != nil {
		return nil, err
	}

	schedulesMap, err := s.getAllDoctorSchedules()
	if err != nil {
		return nil, err
	}

	for i := range doctors {
		doctors[i].AvailableTime = schedulesMap[doctors[i].ID]
	}
	return doctors, nil
}

// GetDoctor retrieves a doctor by ID
func (s *SQLStore) GetDoctor(id string) (models.Doctor, error) {
	query := `
	SELECT id, name, specialty, hospital, is_contractual, city, is_enrolled, lat, lng, current_queue, avg_consult_time, rating
	FROM doctors
	WHERE id = ?
	`
	var d models.Doctor
	err := s.db.QueryRow(query, id).Scan(
		&d.ID, &d.Name, &d.Specialty, &d.Hospital, &d.IsContractual,
		&d.City, &d.IsEnrolled, &d.Lat, &d.Lng, &d.CurrentQueue,
		&d.AvgConsultTime, &d.Rating,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Doctor{}, errors.New("doctor not found")
	}
	if err != nil {
		return models.Doctor{}, err
	}

	schedules, err := s.getDoctorAvailableTimes(d.ID)
	if err != nil {
		return models.Doctor{}, err
	}
	d.AvailableTime = schedules
	return d, nil
}

// CreateDoctor inserts a new doctor and their schedules
func (s *SQLStore) CreateDoctor(doc models.Doctor) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `
	INSERT INTO doctors (id, name, specialty, hospital, is_contractual, city, is_enrolled, lat, lng, current_queue, avg_consult_time, rating)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = tx.Exec(query,
		doc.ID, doc.Name, doc.Specialty, doc.Hospital, doc.IsContractual,
		doc.City, doc.IsEnrolled, doc.Lat, doc.Lng, doc.CurrentQueue,
		doc.AvgConsultTime, doc.Rating,
	)
	if err != nil {
		return fmt.Errorf("failed to insert doctor: %w", err)
	}

	for _, t := range doc.AvailableTime {
		_, err := tx.Exec("INSERT INTO doctor_schedules (doctor_id, available_time, is_booked) VALUES (?, ?, 0)", doc.ID, t)
		if err != nil {
			return fmt.Errorf("failed to insert schedule: %w", err)
		}
	}

	return tx.Commit()
}

// UpdateDoctor updates an existing doctor profile
func (s *SQLStore) UpdateDoctor(doc models.Doctor) error {
	query := `
	UPDATE doctors
	SET name = ?, specialty = ?, hospital = ?, is_contractual = ?,
	    city = ?, is_enrolled = ?, lat = ?, lng = ?,
	    avg_consult_time = ?, rating = ?
	WHERE id = ?
	`
	result, err := s.db.Exec(query,
		doc.Name, doc.Specialty, doc.Hospital, doc.IsContractual,
		doc.City, doc.IsEnrolled, doc.Lat, doc.Lng,
		doc.AvgConsultTime, doc.Rating, doc.ID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("doctor not found")
	}
	return nil
}

// UpdateDoctorQueue updates a doctor's live waiting queue
func (s *SQLStore) UpdateDoctorQueue(id string, queue int) error {
	result, err := s.db.Exec("UPDATE doctors SET current_queue = ? WHERE id = ?", queue, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("doctor not found")
	}
	return nil
}

// AdjustDoctorQueue modifies queue by a delta value atomically
func (s *SQLStore) AdjustDoctorQueue(doctorID string, delta int) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var currentQueue int
	err = tx.QueryRow("SELECT current_queue FROM doctors WHERE id = ?", doctorID).Scan(&currentQueue)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.New("doctor not found")
	}
	if err != nil {
		return 0, err
	}

	newQueue := currentQueue + delta
	if newQueue < 0 {
		newQueue = 0
	}

	_, err = tx.Exec("UPDATE doctors SET current_queue = ? WHERE id = ?", newQueue, doctorID)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newQueue, nil
}

// SetDoctorAvailability replaces a doctor's active availability slots
func (s *SQLStore) SetDoctorAvailability(doctorID string, times []time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Clear unbooked future slots
	if _, err := tx.Exec("DELETE FROM doctor_schedules WHERE doctor_id = ? AND is_booked = 0", doctorID); err != nil {
		return err
	}

	for _, t := range times {
		if _, err := tx.Exec("INSERT INTO doctor_schedules (doctor_id, available_time, is_booked) VALUES (?, ?, 0)", doctorID, t); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *SQLStore) getAllDoctorSchedules() (map[string][]time.Time, error) {
	rows, err := s.db.Query("SELECT doctor_id, available_time FROM doctor_schedules WHERE is_booked = 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	schedules := make(map[string][]time.Time)
	for rows.Next() {
		var docID string
		var t time.Time
		if err := rows.Scan(&docID, &t); err != nil {
			return nil, err
		}
		schedules[docID] = append(schedules[docID], t)
	}
	return schedules, rows.Err()
}

func (s *SQLStore) getDoctorAvailableTimes(doctorID string) ([]time.Time, error) {
	rows, err := s.db.Query("SELECT available_time FROM doctor_schedules WHERE doctor_id = ? AND is_booked = 0", doctorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var times []time.Time
	for rows.Next() {
		var t time.Time
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		times = append(times, t)
	}
	return times, rows.Err()
}

// GetAllHospitals retrieves all hospitals from the database
func (s *SQLStore) GetAllHospitals() ([]models.Hospital, error) {
	rows, err := s.db.Query("SELECT id, name, city, COALESCE(contact_phone, ''), lat, lng FROM hospitals")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hospitals []models.Hospital
	for rows.Next() {
		var h models.Hospital
		if err := rows.Scan(&h.ID, &h.Name, &h.City, &h.ContactPhone, &h.Lat, &h.Lng); err != nil {
			return nil, err
		}
		hospitals = append(hospitals, h)
	}
	return hospitals, rows.Err()
}

// GetHospital retrieves a single hospital by ID
func (s *SQLStore) GetHospital(id string) (models.Hospital, error) {
	var h models.Hospital
	err := s.db.QueryRow("SELECT id, name, city, COALESCE(contact_phone, ''), lat, lng FROM hospitals WHERE id = ?", id).
		Scan(&h.ID, &h.Name, &h.City, &h.ContactPhone, &h.Lat, &h.Lng)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Hospital{}, errors.New("hospital not found")
	}
	return h, err
}

// CreateHospital inserts a new hospital record
func (s *SQLStore) CreateHospital(hosp models.Hospital) error {
	if hosp.City == "" {
		hosp.City = "Kisumu"
	}
	_, err := s.db.Exec("INSERT INTO hospitals (id, name, city, contact_phone, lat, lng) VALUES (?, ?, ?, ?, ?, ?)",
		hosp.ID, hosp.Name, hosp.City, hosp.ContactPhone, hosp.Lat, hosp.Lng)
	return err
}

// CreatePharmacy inserts a new pharmacy record
func (s *SQLStore) CreatePharmacy(pharm models.Pharmacy) error {
	if pharm.City == "" {
		pharm.City = "Kisumu"
	}
	query := `
	INSERT INTO pharmacies (id, name, address, city, phone, lat, lng, is_open_24hrs)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := s.db.Exec(query,
		pharm.ID, pharm.Name, pharm.Address, pharm.City, pharm.Phone, pharm.Lat, pharm.Lng, pharm.IsOpen24hrs,
	)
	return err
}

// GetAllPharmacies retrieves all registered pharmacies
func (s *SQLStore) GetAllPharmacies() ([]models.Pharmacy, error) {
	rows, err := s.db.Query("SELECT id, name, COALESCE(address, ''), city, COALESCE(phone, ''), lat, lng, is_open_24hrs FROM pharmacies")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pharmacies []models.Pharmacy
	for rows.Next() {
		var p models.Pharmacy
		if err := rows.Scan(&p.ID, &p.Name, &p.Address, &p.City, &p.Phone, &p.Lat, &p.Lng, &p.IsOpen24hrs); err != nil {
			return nil, err
		}
		pharmacies = append(pharmacies, p)
	}
	return pharmacies, rows.Err()
}

// CreateAppointment inserts a new appointment booking
func (s *SQLStore) CreateAppointment(app models.Appointment) error {
	query := `
	INSERT INTO appointments (
		id, doctor_id, client_id, scheduled_time, needs_transport,
		pickup_point, transport_cost, consultation_fee, discount_applied, total_payable,
		insurance_provider, insurance_member_number, is_initial_checkup, payment_status,
		status, departure_time, reminder_time, reminder_sent
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := s.db.Exec(query,
		app.ID, app.DoctorID, app.ClientID, app.ScheduledTime, app.NeedsTransport,
		app.PickupPoint, app.TransportCost, app.ConsultationFee, app.DiscountApplied, app.TotalPayable,
		app.InsuranceProvider, app.InsuranceMemberNumber, app.IsInitialCheckup, app.PaymentStatus,
		app.Status, app.DepartureTime, app.ReminderTime, app.ReminderSent,
	)
	return err
}

// GetAppointment retrieves an appointment by ID
func (s *SQLStore) GetAppointment(id string) (models.Appointment, error) {
	query := `
	SELECT id, doctor_id, client_id, scheduled_time, needs_transport,
	       COALESCE(pickup_point, ''), transport_cost, consultation_fee, discount_applied, total_payable,
	       COALESCE(insurance_provider, ''), COALESCE(insurance_member_number, ''), is_initial_checkup, payment_status,
	       status, departure_time, reminder_time, reminder_sent
	FROM appointments
	WHERE id = ?
	`
	var app models.Appointment
	var depTime, remTime sql.NullTime
	err := s.db.QueryRow(query, id).Scan(
		&app.ID, &app.DoctorID, &app.ClientID, &app.ScheduledTime, &app.NeedsTransport,
		&app.PickupPoint, &app.TransportCost, &app.ConsultationFee, &app.DiscountApplied, &app.TotalPayable,
		&app.InsuranceProvider, &app.InsuranceMemberNumber, &app.IsInitialCheckup, &app.PaymentStatus,
		&app.Status, &depTime, &remTime, &app.ReminderSent,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Appointment{}, errors.New("appointment not found")
	}
	if err != nil {
		return models.Appointment{}, err
	}
	if depTime.Valid {
		app.DepartureTime = depTime.Time
	}
	if remTime.Valid {
		app.ReminderTime = remTime.Time
	}
	return app, nil
}

// UpdateAppointment updates appointment details and status
func (s *SQLStore) UpdateAppointment(app models.Appointment) error {
	query := `
	UPDATE appointments
	SET doctor_id = ?, client_id = ?, scheduled_time = ?, needs_transport = ?,
	    pickup_point = ?, transport_cost = ?, consultation_fee = ?, discount_applied = ?, total_payable = ?,
	    insurance_provider = ?, insurance_member_number = ?, is_initial_checkup = ?, payment_status = ?,
	    status = ?, departure_time = ?, reminder_time = ?, reminder_sent = ?, updated_at = CURRENT_TIMESTAMP
	WHERE id = ?
	`
	result, err := s.db.Exec(query,
		app.DoctorID, app.ClientID, app.ScheduledTime, app.NeedsTransport,
		app.PickupPoint, app.TransportCost, app.ConsultationFee, app.DiscountApplied, app.TotalPayable,
		app.InsuranceProvider, app.InsuranceMemberNumber, app.IsInitialCheckup, app.PaymentStatus,
		app.Status, app.DepartureTime, app.ReminderTime, app.ReminderSent, app.ID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("appointment not found")
	}
	return nil
}

// GetAllAppointments retrieves all appointments
func (s *SQLStore) GetAllAppointments() ([]models.Appointment, error) {
	query := `
	SELECT id, doctor_id, client_id, scheduled_time, needs_transport,
	       COALESCE(pickup_point, ''), transport_cost, consultation_fee, discount_applied, total_payable,
	       COALESCE(insurance_provider, ''), COALESCE(insurance_member_number, ''), is_initial_checkup, payment_status,
	       status, departure_time, reminder_time, reminder_sent
	FROM appointments
	`
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var apps []models.Appointment
	for rows.Next() {
		var app models.Appointment
		var depTime, remTime sql.NullTime
		if err := rows.Scan(
			&app.ID, &app.DoctorID, &app.ClientID, &app.ScheduledTime, &app.NeedsTransport,
			&app.PickupPoint, &app.TransportCost, &app.ConsultationFee, &app.DiscountApplied, &app.TotalPayable,
			&app.InsuranceProvider, &app.InsuranceMemberNumber, &app.IsInitialCheckup, &app.PaymentStatus,
			&app.Status, &depTime, &remTime, &app.ReminderSent,
		); err != nil {
			return nil, err
		}
		if depTime.Valid {
			app.DepartureTime = depTime.Time
		}
		if remTime.Valid {
			app.ReminderTime = remTime.Time
		}
		apps = append(apps, app)
	}
	return apps, rows.Err()
}

// GetClient retrieves client by ID
func (s *SQLStore) GetClient(id string) (models.Client, error) {
	var c models.Client
	query := `
	SELECT id, name, COALESCE(phone_number, ''), COALESCE(email, ''),
	       COALESCE(child_name, ''), location_lat, location_long,
	       COALESCE(saved_pickup_point, ''), COALESCE(insurance_provider, ''), COALESCE(insurance_member_number, ''), registered
	FROM clients
	WHERE id = ?
	`
	err := s.db.QueryRow(query, id).
		Scan(&c.ID, &c.Name, &c.PhoneNumber, &c.Email, &c.ChildName, &c.LocationLat, &c.LocationLong, &c.SavedPickupPoint, &c.InsuranceProvider, &c.InsuranceMemberNumber, &c.Registered)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Client{}, errors.New("client not found")
	}
	return c, err
}

// CreateClient inserts a new client record
func (s *SQLStore) CreateClient(client models.Client) error {
	query := `
	INSERT INTO clients (id, name, phone_number, email, child_name, location_lat, location_long, saved_pickup_point, insurance_provider, insurance_member_number, registered)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := s.db.Exec(query,
		client.ID, client.Name, client.PhoneNumber, client.Email, client.ChildName,
		client.LocationLat, client.LocationLong, client.SavedPickupPoint, client.InsuranceProvider, client.InsuranceMemberNumber, client.Registered,
	)
	return err
}

// UpdateClient updates an existing client record
func (s *SQLStore) UpdateClient(client models.Client) error {
	query := `
	UPDATE clients
	SET name = ?, phone_number = ?, email = ?, child_name = ?,
	    location_lat = ?, location_long = ?, saved_pickup_point = ?,
	    insurance_provider = ?, insurance_member_number = ?,
	    registered = ?, updated_at = CURRENT_TIMESTAMP
	WHERE id = ?
	`
	result, err := s.db.Exec(query,
		client.Name, client.PhoneNumber, client.Email, client.ChildName,
		client.LocationLat, client.LocationLong, client.SavedPickupPoint,
		client.InsuranceProvider, client.InsuranceMemberNumber,
		client.Registered, client.ID,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("client not found")
	}
	return nil
}

// CreateWaitlistEntry inserts a client into doctor waitlist
func (s *SQLStore) CreateWaitlistEntry(entry models.WaitlistEntry) error {
	query := `
	INSERT INTO waitlist (id, doctor_id, client_id, preferred_date, status)
	VALUES (?, ?, ?, ?, ?)
	`
	_, err := s.db.Exec(query, entry.ID, entry.DoctorID, entry.ClientID, entry.PreferredDate, entry.Status)
	return err
}

// GetNextWaitlistEntry fetches the earliest waiting patient for a doctor
func (s *SQLStore) GetNextWaitlistEntry(doctorID string) (models.WaitlistEntry, error) {
	query := `
	SELECT id, doctor_id, client_id, preferred_date, status, created_at
	FROM waitlist
	WHERE doctor_id = ? AND status = 'waiting'
	ORDER BY created_at ASC
	LIMIT 1
	`
	var entry models.WaitlistEntry
	err := s.db.QueryRow(query, doctorID).Scan(
		&entry.ID, &entry.DoctorID, &entry.ClientID, &entry.PreferredDate, &entry.Status, &entry.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.WaitlistEntry{}, errors.New("no waitlist entry found")
	}
	return entry, err
}

// UpdateWaitlistEntry updates waitlist entry status
func (s *SQLStore) UpdateWaitlistEntry(entry models.WaitlistEntry) error {
	query := "UPDATE waitlist SET status = ? WHERE id = ?"
	result, err := s.db.Exec(query, entry.Status, entry.ID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("waitlist entry not found")
	}
	return nil
}

// GetWaitlistByDoctor retrieves all active waitlist entries for a doctor
func (s *SQLStore) GetWaitlistByDoctor(doctorID string) ([]models.WaitlistEntry, error) {
	query := `
	SELECT id, doctor_id, client_id, preferred_date, status, created_at
	FROM waitlist
	WHERE doctor_id = ?
	ORDER BY created_at ASC
	`
	rows, err := s.db.Query(query, doctorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []models.WaitlistEntry
	for rows.Next() {
		var e models.WaitlistEntry
		if err := rows.Scan(&e.ID, &e.DoctorID, &e.ClientID, &e.PreferredDate, &e.Status, &e.CreatedAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// CreatePaymentTransaction inserts a new payment record
func (s *SQLStore) CreatePaymentTransaction(tx models.PaymentTransaction) error {
	query := `
	INSERT INTO payments (
		id, appointment_id, client_id, phone_number, amount,
		mpesa_receipt_number, checkout_request_id, merchant_request_id,
		status, result_desc
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := s.db.Exec(query,
		tx.ID, tx.AppointmentID, tx.ClientID, tx.PhoneNumber, tx.Amount,
		tx.MpesaReceiptNumber, tx.CheckoutRequestID, tx.MerchantRequestID,
		tx.Status, tx.ResultDesc,
	)
	return err
}

// GetPaymentTransaction retrieves a payment by CheckoutRequestID
func (s *SQLStore) GetPaymentTransaction(checkoutRequestID string) (models.PaymentTransaction, error) {
	query := `
	SELECT id, appointment_id, client_id, phone_number, amount,
	       COALESCE(mpesa_receipt_number, ''), checkout_request_id, COALESCE(merchant_request_id, ''),
	       status, COALESCE(result_desc, ''), created_at, updated_at
	FROM payments
	WHERE checkout_request_id = ?
	`
	var tx models.PaymentTransaction
	err := s.db.QueryRow(query, checkoutRequestID).Scan(
		&tx.ID, &tx.AppointmentID, &tx.ClientID, &tx.PhoneNumber, &tx.Amount,
		&tx.MpesaReceiptNumber, &tx.CheckoutRequestID, &tx.MerchantRequestID,
		&tx.Status, &tx.ResultDesc, &tx.CreatedAt, &tx.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.PaymentTransaction{}, errors.New("payment transaction not found")
	}
	return tx, err
}

// UpdatePaymentTransaction updates status and receipt of payment
func (s *SQLStore) UpdatePaymentTransaction(tx models.PaymentTransaction) error {
	query := `
	UPDATE payments
	SET status = ?, mpesa_receipt_number = ?, result_desc = ?, updated_at = CURRENT_TIMESTAMP
	WHERE checkout_request_id = ?
	`
	result, err := s.db.Exec(query, tx.Status, tx.MpesaReceiptNumber, tx.ResultDesc, tx.CheckoutRequestID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("payment transaction not found")
	}
	return nil
}

// CreateTransportRide inserts a new transport assignment
func (s *SQLStore) CreateTransportRide(ride models.TransportRide) error {
	query := `
	INSERT INTO transport_rides (
		id, appointment_id, driver_name, driver_phone, vehicle_registration,
		pickup_point, dropoff_location, status, estimated_fare
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := s.db.Exec(query,
		ride.ID, ride.AppointmentID, ride.DriverName, ride.DriverPhone, ride.VehicleRegistration,
		ride.PickupPoint, ride.DropoffLocation, ride.Status, ride.EstimatedFare,
	)
	return err
}

// GetTransportRide retrieves ride by appointment ID
func (s *SQLStore) GetTransportRide(appointmentID string) (models.TransportRide, error) {
	query := `
	SELECT id, appointment_id, driver_name, driver_phone, vehicle_registration,
	       pickup_point, dropoff_location, status, estimated_fare, departed_at, created_at
	FROM transport_rides
	WHERE appointment_id = ?
	ORDER BY created_at DESC
	LIMIT 1
	`
	var r models.TransportRide
	var depTime sql.NullTime
	err := s.db.QueryRow(query, appointmentID).Scan(
		&r.ID, &r.AppointmentID, &r.DriverName, &r.DriverPhone, &r.VehicleRegistration,
		&r.PickupPoint, &r.DropoffLocation, &r.Status, &r.EstimatedFare, &depTime, &r.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.TransportRide{}, errors.New("transport ride not found")
	}
	if err != nil {
		return models.TransportRide{}, err
	}
	if depTime.Valid {
		r.DepartedAt = depTime.Time
	}
	return r, nil
}

// UpdateTransportRide updates ride status and timestamps
func (s *SQLStore) UpdateTransportRide(ride models.TransportRide) error {
	query := `
	UPDATE transport_rides
	SET status = ?, departed_at = ?
	WHERE id = ?
	`
	result, err := s.db.Exec(query, ride.Status, ride.DepartedAt, ride.ID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("transport ride not found")
	}
	return nil
}

// Close closes the underlying database connection
func (s *SQLStore) Close() error {
	return s.db.Close()
}
