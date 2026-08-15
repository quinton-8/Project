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
		lat REAL NOT NULL,
		lng REAL NOT NULL,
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
		location_lat REAL NOT NULL DEFAULT 0.0,
		location_long REAL NOT NULL DEFAULT 0.0,
		registered BOOLEAN NOT NULL DEFAULT 0,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS appointments (
		id TEXT PRIMARY KEY,
		doctor_id TEXT NOT NULL,
		client_id TEXT NOT NULL,
		scheduled_time TIMESTAMP NOT NULL,
		needs_transport BOOLEAN NOT NULL DEFAULT 0,
		pickup_point TEXT,
		transport_cost REAL NOT NULL DEFAULT 0.0,
		status TEXT NOT NULL DEFAULT 'pending_confirmation',
		departure_time TIMESTAMP,
		reminder_time TIMESTAMP,
		reminder_sent BOOLEAN NOT NULL DEFAULT 0,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (doctor_id) REFERENCES doctors(id)
	);
	`
	_, err := s.db.Exec(schema)
	return err
}

// seed populates initial Kisumu clinics, hospitals, and pediatricians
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
		{ID: "hosp-1", Name: "Aga Khan Hospital Kisumu", Lat: -0.1035, Lng: 34.7550},
		{ID: "hosp-2", Name: "Jaramogi Oginga Odinga Teaching and Referral Hospital", Lat: -0.0900, Lng: 34.7700},
		{ID: "hosp-3", Name: "Milimani Independent Clinic", Lat: -0.1100, Lng: 34.7500},
	}
	for _, h := range hospitals {
		if err := s.CreateHospital(h); err != nil {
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
	rows, err := s.db.Query("SELECT id, name, lat, lng FROM hospitals")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hospitals []models.Hospital
	for rows.Next() {
		var h models.Hospital
		if err := rows.Scan(&h.ID, &h.Name, &h.Lat, &h.Lng); err != nil {
			return nil, err
		}
		hospitals = append(hospitals, h)
	}
	return hospitals, rows.Err()
}

// GetHospital retrieves a single hospital by ID
func (s *SQLStore) GetHospital(id string) (models.Hospital, error) {
	var h models.Hospital
	err := s.db.QueryRow("SELECT id, name, lat, lng FROM hospitals WHERE id = ?", id).Scan(&h.ID, &h.Name, &h.Lat, &h.Lng)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Hospital{}, errors.New("hospital not found")
	}
	return h, err
}

// CreateHospital inserts a new hospital record
func (s *SQLStore) CreateHospital(hosp models.Hospital) error {
	_, err := s.db.Exec("INSERT INTO hospitals (id, name, lat, lng) VALUES (?, ?, ?, ?)",
		hosp.ID, hosp.Name, hosp.Lat, hosp.Lng)
	return err
}

// CreateAppointment inserts a new appointment booking
func (s *SQLStore) CreateAppointment(app models.Appointment) error {
	query := `
	INSERT INTO appointments (
		id, doctor_id, client_id, scheduled_time, needs_transport,
		pickup_point, transport_cost, status, departure_time, reminder_time, reminder_sent
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := s.db.Exec(query,
		app.ID, app.DoctorID, app.ClientID, app.ScheduledTime, app.NeedsTransport,
		app.PickupPoint, app.TransportCost, app.Status, app.DepartureTime, app.ReminderTime, app.ReminderSent,
	)
	return err
}

// GetAppointment retrieves an appointment by ID
func (s *SQLStore) GetAppointment(id string) (models.Appointment, error) {
	query := `
	SELECT id, doctor_id, client_id, scheduled_time, needs_transport,
	       COALESCE(pickup_point, ''), transport_cost, status,
	       departure_time, reminder_time, reminder_sent
	FROM appointments
	WHERE id = ?
	`
	var app models.Appointment
	var depTime, remTime sql.NullTime
	err := s.db.QueryRow(query, id).Scan(
		&app.ID, &app.DoctorID, &app.ClientID, &app.ScheduledTime, &app.NeedsTransport,
		&app.PickupPoint, &app.TransportCost, &app.Status, &depTime, &remTime, &app.ReminderSent,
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
	    pickup_point = ?, transport_cost = ?, status = ?, departure_time = ?,
	    reminder_time = ?, reminder_sent = ?, updated_at = CURRENT_TIMESTAMP
	WHERE id = ?
	`
	result, err := s.db.Exec(query,
		app.DoctorID, app.ClientID, app.ScheduledTime, app.NeedsTransport,
		app.PickupPoint, app.TransportCost, app.Status, app.DepartureTime,
		app.ReminderTime, app.ReminderSent, app.ID,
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
	       COALESCE(pickup_point, ''), transport_cost, status,
	       departure_time, reminder_time, reminder_sent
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
			&app.PickupPoint, &app.TransportCost, &app.Status, &depTime, &remTime, &app.ReminderSent,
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
	err := s.db.QueryRow("SELECT id, name, location_lat, location_long, registered FROM clients WHERE id = ?", id).
		Scan(&c.ID, &c.Name, &c.LocationLat, &c.LocationLong, &c.Registered)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Client{}, errors.New("client not found")
	}
	return c, err
}

// CreateClient inserts a new client record
func (s *SQLStore) CreateClient(client models.Client) error {
	_, err := s.db.Exec("INSERT INTO clients (id, name, location_lat, location_long, registered) VALUES (?, ?, ?, ?, ?)",
		client.ID, client.Name, client.LocationLat, client.LocationLong, client.Registered)
	return err
}

// Close closes the underlying database connection
func (s *SQLStore) Close() error {
	return s.db.Close()
}
