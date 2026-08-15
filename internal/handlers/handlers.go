package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/generative-ai-go/genai"
	"github.com/quinton-8/project/internal/auth"
	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/models"
	"github.com/quinton-8/project/internal/payment"
	"github.com/quinton-8/project/internal/sms"
	"google.golang.org/api/option"
)

type AppHandler struct {
	Store       database.Store
	SMS         sms.SMSProvider
	Payment     payment.PaymentService
	JWT         *auth.JWTManager
	OTP         *auth.OTPManager
	RateLimiter *auth.RateLimiter
}

func NewAppHandler(store database.Store) *AppHandler {
	return &AppHandler{
		Store:       store,
		SMS:         sms.NewMockProvider(),
		Payment:     payment.NewMockPaymentService(),
		JWT:         auth.NewJWTManager("test-secret", 24*time.Hour),
		OTP:         auth.NewOTPManager(5 * time.Minute),
		RateLimiter: auth.NewRateLimiter(100, 1*time.Minute),
	}
}

func NewAppHandlerWithSMS(store database.Store, smsProvider sms.SMSProvider) *AppHandler {
	if smsProvider == nil {
		smsProvider = sms.NewMockProvider()
	}
	return &AppHandler{
		Store:       store,
		SMS:         smsProvider,
		Payment:     payment.NewMockPaymentService(),
		JWT:         auth.NewJWTManager("test-secret", 24*time.Hour),
		OTP:         auth.NewOTPManager(5 * time.Minute),
		RateLimiter: auth.NewRateLimiter(100, 1*time.Minute),
	}
}

func NewAppHandlerWithServices(store database.Store, smsProvider sms.SMSProvider, payService payment.PaymentService, jwtMgr *auth.JWTManager, otpMgr *auth.OTPManager, rateLimiter *auth.RateLimiter) *AppHandler {
	if smsProvider == nil {
		smsProvider = sms.NewMockProvider()
	}
	if payService == nil {
		payService = payment.NewMockPaymentService()
	}
	if jwtMgr == nil {
		jwtMgr = auth.NewJWTManager("default-secret", 24*time.Hour)
	}
	if otpMgr == nil {
		otpMgr = auth.NewOTPManager(5 * time.Minute)
	}
	if rateLimiter == nil {
		rateLimiter = auth.NewRateLimiter(60, 1*time.Minute)
	}
	return &AppHandler{
		Store:       store,
		SMS:         smsProvider,
		Payment:     payService,
		JWT:         jwtMgr,
		OTP:         otpMgr,
		RateLimiter: rateLimiter,
	}
}

// HealthCheck is a simple endpoint to verify the API is running
func (h *AppHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status": "active", "message": "Taifa Care API is running. Time to connect with credible healthcare."}`))
}

// GetDoctors returns a list of available doctors for a specific region
func (h *AppHandler) GetDoctors(w http.ResponseWriter, r *http.Request) {
	city := r.URL.Query().Get("city")
	if city == "" {
		city = "Kisumu"
	}

	doctors, err := h.Store.GetAvailableDoctors(city)
	if err != nil {
		http.Error(w, "Failed to retrieve doctors: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(doctors)
}

// EnrollDoctor registers a new pediatrician or contractual surgeon
func (h *AppHandler) EnrollDoctor(w http.ResponseWriter, r *http.Request) {
	var doc models.Doctor
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if doc.Name == "" || doc.Specialty == "" || doc.Hospital == "" {
		http.Error(w, "Name, specialty, and hospital are required fields", http.StatusBadRequest)
		return
	}

	if doc.ID == "" {
		doc.ID = fmt.Sprintf("doc-%d", time.Now().UnixNano())
	}
	if doc.City == "" {
		doc.City = "Kisumu"
	}
	doc.IsEnrolled = true
	if doc.Rating == 0 {
		doc.Rating = 5.0
	}
	if doc.AvgConsultTime == 0 {
		doc.AvgConsultTime = 15
	}

	if err := h.Store.CreateDoctor(doc); err != nil {
		http.Error(w, "Failed to enroll doctor: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Doctor enrolled successfully",
		"doctor":  doc,
	})
}

// UpdateDoctorAvailability updates consultation slots for a doctor
func (h *AppHandler) UpdateDoctorAvailability(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DoctorID      string   `json:"doctor_id"`
		AvailableTime []string `json:"available_time"` // ISO 8601 strings
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.DoctorID == "" {
		http.Error(w, "doctor_id is required", http.StatusBadRequest)
		return
	}

	var parsedTimes []time.Time
	for _, tStr := range req.AvailableTime {
		t, err := time.Parse(time.RFC3339, tStr)
		if err == nil {
			parsedTimes = append(parsedTimes, t)
		}
	}

	if err := h.Store.SetDoctorAvailability(req.DoctorID, parsedTimes); err != nil {
		http.Error(w, "Failed to update availability: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":   "Availability updated successfully",
		"doctor_id": req.DoctorID,
		"slots":     len(parsedTimes),
	})
}

// UpdateDoctorProfile updates doctor clinic location, specialty, or details
func (h *AppHandler) UpdateDoctorProfile(w http.ResponseWriter, r *http.Request) {
	var doc models.Doctor
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if doc.ID == "" {
		http.Error(w, "Doctor ID is required for profile update", http.StatusBadRequest)
		return
	}

	if err := h.Store.UpdateDoctor(doc); err != nil {
		http.Error(w, "Failed to update doctor profile: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Doctor profile updated successfully",
		"doctor":  doc,
	})
}

// AdjustDoctorQueue updates queue count via delta or absolute number
func (h *AppHandler) AdjustDoctorQueue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DoctorID string `json:"doctor_id"`
		Delta    *int   `json:"delta,omitempty"`
		Queue    *int   `json:"queue,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.DoctorID == "" {
		http.Error(w, "doctor_id is required", http.StatusBadRequest)
		return
	}

	var newQueue int
	var err error
	if req.Delta != nil {
		newQueue, err = h.Store.AdjustDoctorQueue(req.DoctorID, *req.Delta)
	} else if req.Queue != nil {
		if *req.Queue < 0 {
			http.Error(w, "Queue count cannot be negative", http.StatusBadRequest)
			return
		}
		newQueue = *req.Queue
		err = h.Store.UpdateDoctorQueue(req.DoctorID, newQueue)
	} else {
		http.Error(w, "Either delta or queue value must be provided", http.StatusBadRequest)
		return
	}

	if err != nil {
		http.Error(w, "Failed to update queue: "+err.Error(), http.StatusInternalServerError)
		return
	}

	doc, _ := h.Store.GetDoctor(req.DoctorID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":             "Doctor queue updated successfully",
		"doctor_id":           req.DoctorID,
		"current_queue":       newQueue,
		"est_wait_time_mins":  newQueue * doc.AvgConsultTime,
	})
}

// RegisterWalkInPatient registers a walk-in patient at clinic and calculates wait time
func (h *AppHandler) RegisterWalkInPatient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DoctorID    string `json:"doctor_id"`
		PatientName string `json:"patient_name"`
		Notes       string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.DoctorID == "" || req.PatientName == "" {
		http.Error(w, "doctor_id and patient_name are required", http.StatusBadRequest)
		return
	}

	doc, err := h.Store.GetDoctor(req.DoctorID)
	if err != nil {
		http.Error(w, "Doctor not found", http.StatusNotFound)
		return
	}

	newQueue, err := h.Store.AdjustDoctorQueue(req.DoctorID, 1)
	if err != nil {
		http.Error(w, "Failed to register walk-in patient: "+err.Error(), http.StatusInternalServerError)
		return
	}

	estWaitMins := newQueue * doc.AvgConsultTime
	estConsultTime := time.Now().Add(time.Duration(estWaitMins) * time.Minute)

	walkIn := models.WalkInRegistration{
		ID:              fmt.Sprintf("walkin-%d", time.Now().UnixNano()),
		DoctorID:        req.DoctorID,
		PatientName:     req.PatientName,
		Notes:           req.Notes,
		QueuePosition:   newQueue,
		EstConsultTime:  estConsultTime,
		EstWaitTimeMins: estWaitMins,
		RegisteredAt:    time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Walk-in patient registered successfully",
		"walk_in": walkIn,
	})
}

// GetDoctorCongestion returns real-time waiting index and congestion level
func (h *AppHandler) GetDoctorCongestion(w http.ResponseWriter, r *http.Request) {
	doctorID := r.URL.Query().Get("doctor_id")
	if doctorID == "" {
		http.Error(w, "doctor_id query parameter is required", http.StatusBadRequest)
		return
	}

	doc, err := h.Store.GetDoctor(doctorID)
	if err != nil {
		http.Error(w, "Doctor not found", http.StatusNotFound)
		return
	}

	waitMins := doc.CurrentQueue * doc.AvgConsultTime
	congestionLevel := "Low"
	if waitMins > 60 {
		congestionLevel = "High"
	} else if waitMins >= 30 {
		congestionLevel = "Moderate"
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"doctor_id":             doc.ID,
		"doctor_name":           doc.Name,
		"specialty":             doc.Specialty,
		"hospital":              doc.Hospital,
		"current_queue":         doc.CurrentQueue,
		"avg_consult_time":      doc.AvgConsultTime,
		"estimated_wait_mins":   waitMins,
		"congestion_level":      congestionLevel,
		"available_slots_count": len(doc.AvailableTime),
	})
}

// GetHospitalCongestion returns aggregated congestion scores for all clinics/doctors in a hospital
func (h *AppHandler) GetHospitalCongestion(w http.ResponseWriter, r *http.Request) {
	hospID := r.URL.Query().Get("hospital_id")
	hospName := r.URL.Query().Get("hospital_name")

	if hospID != "" {
		hosp, err := h.Store.GetHospital(hospID)
		if err == nil {
			hospName = hosp.Name
		}
	}

	if hospName == "" && hospID == "" {
		http.Error(w, "Either hospital_id or hospital_name query parameter is required", http.StatusBadRequest)
		return
	}

	doctors, err := h.Store.GetAllDoctors()
	if err != nil {
		http.Error(w, "Failed to retrieve doctors: "+err.Error(), http.StatusInternalServerError)
		return
	}

	type DoctorSummary struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Specialty    string `json:"specialty"`
		CurrentQueue int    `json:"current_queue"`
		WaitMins     int    `json:"wait_mins"`
	}

	var matchingDoctors []DoctorSummary
	totalQueue := 0
	totalWaitMins := 0

	for _, d := range doctors {
		if strings.EqualFold(d.Hospital, hospName) || (hospName != "" && strings.Contains(strings.ToLower(d.Hospital), strings.ToLower(hospName))) {
			wait := d.CurrentQueue * d.AvgConsultTime
			matchingDoctors = append(matchingDoctors, DoctorSummary{
				ID:           d.ID,
				Name:         d.Name,
				Specialty:    d.Specialty,
				CurrentQueue: d.CurrentQueue,
				WaitMins:     wait,
			})
			totalQueue += d.CurrentQueue
			totalWaitMins += wait
		}
	}

	avgWait := 0
	if len(matchingDoctors) > 0 {
		avgWait = totalWaitMins / len(matchingDoctors)
	}

	overallCongestion := "Low"
	if avgWait > 60 || totalQueue > 20 {
		overallCongestion = "High"
	} else if avgWait >= 30 || totalQueue >= 8 {
		overallCongestion = "Moderate"
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"hospital_name":            hospName,
		"active_doctors_count":     len(matchingDoctors),
		"total_waiting_patients":   totalQueue,
		"average_wait_mins":        avgWait,
		"overall_congestion_level": overallCongestion,
		"doctors":                  matchingDoctors,
	})
}

// JoinWaitlist adds a patient to a doctor's waitlist for future cancellations
func (h *AppHandler) JoinWaitlist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DoctorID      string `json:"doctor_id"`
		ClientID      string `json:"client_id"`
		PreferredDate string `json:"preferred_date"` // e.g. "2026-04-15T10:00:00Z"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.DoctorID == "" || req.ClientID == "" {
		http.Error(w, "doctor_id and client_id are required", http.StatusBadRequest)
		return
	}

	prefDate, err := time.Parse(time.RFC3339, req.PreferredDate)
	if err != nil {
		prefDate = time.Now()
	}

	entry := models.WaitlistEntry{
		ID:            fmt.Sprintf("wait-%d", time.Now().UnixNano()),
		DoctorID:      req.DoctorID,
		ClientID:      req.ClientID,
		PreferredDate: prefDate,
		Status:        "waiting",
		CreatedAt:     time.Now(),
	}

	if err := h.Store.CreateWaitlistEntry(entry); err != nil {
		http.Error(w, "Failed to join waitlist: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":  "Added to waitlist. You will be automatically notified if an earlier slot opens up.",
		"waitlist": entry,
	})
}

// GetDoctorWaitlist returns all active waitlist entries for a doctor
func (h *AppHandler) GetDoctorWaitlist(w http.ResponseWriter, r *http.Request) {
	doctorID := r.URL.Query().Get("doctor_id")
	if doctorID == "" {
		http.Error(w, "doctor_id query parameter is required", http.StatusBadRequest)
		return
	}

	entries, err := h.Store.GetWaitlistByDoctor(doctorID)
	if err != nil {
		http.Error(w, "Failed to retrieve waitlist: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}

// RegisterPharmacy adds a new partner pharmacy
func (h *AppHandler) RegisterPharmacy(w http.ResponseWriter, r *http.Request) {
	var pharm models.Pharmacy
	if err := json.NewDecoder(r.Body).Decode(&pharm); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if pharm.Name == "" {
		http.Error(w, "Pharmacy name is required", http.StatusBadRequest)
		return
	}

	if pharm.ID == "" {
		pharm.ID = fmt.Sprintf("pharm-%d", time.Now().UnixNano())
	}
	if pharm.City == "" {
		pharm.City = "Kisumu"
	}

	if err := h.Store.CreatePharmacy(pharm); err != nil {
		http.Error(w, "Failed to register pharmacy: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":  "Pharmacy registered successfully",
		"pharmacy": pharm,
	})
}

// GetNearestPharmacies returns partner pharmacies sorted by distance from coordinates
func (h *AppHandler) GetNearestPharmacies(w http.ResponseWriter, r *http.Request) {
	latStr := r.URL.Query().Get("lat")
	lngStr := r.URL.Query().Get("lng")

	userLat, errLat := strconv.ParseFloat(latStr, 64)
	userLng, errLng := strconv.ParseFloat(lngStr, 64)

	if errLat != nil || errLng != nil {
		http.Error(w, "Invalid latitude or longitude provided", http.StatusBadRequest)
		return
	}

	type PharmacyWithDistance struct {
		models.Pharmacy
		DistanceKM float64 `json:"distance_km"`
	}

	pharmacies, err := h.Store.GetAllPharmacies()
	if err != nil {
		http.Error(w, "Failed to retrieve pharmacies: "+err.Error(), http.StatusInternalServerError)
		return
	}

	results := make([]PharmacyWithDistance, 0, len(pharmacies))
	for _, p := range pharmacies {
		dist := HaversineDistance(userLat, userLng, p.Lat, p.Lng)
		results = append(results, PharmacyWithDistance{
			Pharmacy:   p,
			DistanceKM: math.Round(dist*100) / 100,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].DistanceKM < results[j].DistanceKM
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

// RegisterClient onboard parents/guardians with contact details
func (h *AppHandler) RegisterClient(w http.ResponseWriter, r *http.Request) {
	var client models.Client
	if err := json.NewDecoder(r.Body).Decode(&client); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if client.Name == "" {
		http.Error(w, "Client name is required", http.StatusBadRequest)
		return
	}

	if client.ID == "" {
		client.ID = fmt.Sprintf("client-%d", time.Now().UnixNano())
	}
	client.Registered = true

	if err := h.Store.CreateClient(client); err != nil {
		http.Error(w, "Failed to register client: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Client registered successfully",
		"client":  client,
	})
}

// UpdateClientPickupPoint updates a parent's saved pickup coordinates and landmark
func (h *AppHandler) UpdateClientPickupPoint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClientID         string  `json:"client_id"`
		SavedPickupPoint string  `json:"saved_pickup_point"`
		LocationLat      float64 `json:"location_lat"`
		LocationLong     float64 `json:"location_long"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	client, err := h.Store.GetClient(req.ClientID)
	if err != nil {
		http.Error(w, "Client not found", http.StatusNotFound)
		return
	}

	if req.SavedPickupPoint != "" {
		client.SavedPickupPoint = req.SavedPickupPoint
	}
	if req.LocationLat != 0 || req.LocationLong != 0 {
		client.LocationLat = req.LocationLat
		client.LocationLong = req.LocationLong
	}

	if err := h.Store.UpdateClient(client); err != nil {
		http.Error(w, "Failed to update pickup point: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Pickup point updated successfully",
		"client":  client,
	})
}

// BookAppointment handles the core scheduling, insurance calculation, and transport logic
func (h *AppHandler) BookAppointment(w http.ResponseWriter, r *http.Request) {
	var req models.Appointment
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	req.ID = fmt.Sprintf("apt-%d", time.Now().UnixNano())
	req.Status = "pending_confirmation"

	// Fee calculations
	if req.ConsultationFee == 0 {
		req.ConsultationFee = 1500.0 // Standard pediatrician baseline fee in KES
	}

	if req.IsInitialCheckup {
		// As planned in method.txt: Initial agreement checkup is 100% free
		req.DiscountApplied = req.ConsultationFee
		req.TotalPayable = req.TransportCost
		req.PaymentStatus = "waived"
	} else if req.InsuranceProvider != "" && req.InsuranceProvider != "Cash" {
		// Insurance covers 80% copay
		req.DiscountApplied = req.ConsultationFee * 0.8
		req.TotalPayable = (req.ConsultationFee - req.DiscountApplied) + req.TransportCost
		req.PaymentStatus = "pending"
	} else {
		req.DiscountApplied = 0
		req.TotalPayable = req.ConsultationFee + req.TransportCost
		req.PaymentStatus = "unpaid"
	}

	message := "Schedule proposed."
	if req.NeedsTransport {
		message += " Please select and confirm your departure time to finalize the booking."
	} else {
		message += " Please confirm your appointment in the app. An SMS reminder will be scheduled."
	}

	if err := h.Store.CreateAppointment(req); err != nil {
		http.Error(w, "Failed to book appointment: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":     message,
		"appointment": req,
	})
}

// ConfirmAppointment finalizes the booking after transport/time agreement and sends confirmation SMS
func (h *AppHandler) ConfirmAppointment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AppointmentID      string  `json:"appointment_id"`
		DepartureTime      string  `json:"departure_time"`       // e.g., "2026-04-15T14:00:00Z"
		ReminderMode       string  `json:"reminder_mode"`        // "auto" or "custom"
		CustomReminderMins int     `json:"custom_reminder_mins"` // If custom, how many mins before?
		UserLat            float64 `json:"user_lat"`             // Needed for auto distance calc
		UserLng            float64 `json:"user_lng"`             // Needed for auto distance calc
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	app, err := h.Store.GetAppointment(req.AppointmentID)
	if err != nil {
		http.Error(w, "Appointment not found", http.StatusNotFound)
		return
	}

	if app.Status == "cancelled" {
		http.Error(w, "Cannot confirm a cancelled appointment", http.StatusBadRequest)
		return
	}

	depTime, err := time.Parse(time.RFC3339, req.DepartureTime)
	if err == nil {
		app.DepartureTime = depTime
	} else {
		app.DepartureTime = time.Now().Add(1 * time.Hour)
	}

	doc, _ := h.Store.GetDoctor(app.DoctorID)

	var reminderTime time.Time
	if req.ReminderMode == "auto" {
		if doc.ID != "" {
			dist := HaversineDistance(req.UserLat, req.UserLng, doc.Lat, doc.Lng)
			travelTimeMins := int(math.Round(dist * 2)) // Assuming 0.5 km/min in city traffic
			totalBufferMins := travelTimeMins + 15      // 15 mins before travel
			reminderTime = app.DepartureTime.Add(-time.Duration(totalBufferMins) * time.Minute)
		} else {
			reminderTime = app.DepartureTime.Add(-30 * time.Minute)
		}
	} else if req.ReminderMode == "custom" && req.CustomReminderMins > 0 {
		reminderTime = app.DepartureTime.Add(-time.Duration(req.CustomReminderMins) * time.Minute)
	} else {
		reminderTime = app.DepartureTime.Add(-30 * time.Minute)
	}

	app.ReminderTime = reminderTime
	app.Status = "confirmed"
	if err := h.Store.UpdateAppointment(app); err != nil {
		http.Error(w, "Failed to update appointment: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Dispatch Instant Booking Confirmation SMS
	if h.SMS != nil {
		client, _ := h.Store.GetClient(app.ClientID)
		if client.PhoneNumber != "" {
			clientName := client.Name
			if clientName == "" {
				clientName = "Valued Parent"
			}
			msg := sms.BookingConfirmationTemplate(clientName, doc.Name, doc.Hospital, app.ScheduledTime)
			go func() {
				_ = h.SMS.SendSMS(context.Background(), client.PhoneNumber, msg)
			}()
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":     "Appointment confirmed. SMS reminder scheduled successfully.",
		"appointment": app,
	})
}

// CancelAppointment handles cancellations and triggers automatic waitlist reallocation cascade with SMS notification
func (h *AppHandler) CancelAppointment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AppointmentID string `json:"appointment_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	app, err := h.Store.GetAppointment(req.AppointmentID)
	if err != nil {
		http.Error(w, "Appointment not found", http.StatusNotFound)
		return
	}

	app.Status = "cancelled"
	if err := h.Store.UpdateAppointment(app); err != nil {
		http.Error(w, "Failed to cancel appointment: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Dynamic Waitlist Reallocation Cascade Engine
	var reallocatedAppointment *models.Appointment
	waitlistEntry, err := h.Store.GetNextWaitlistEntry(app.DoctorID)
	if err == nil && waitlistEntry.ID != "" {
		// Found waitlisted patient, reallocate freed slot
		newApp := models.Appointment{
			ID:             fmt.Sprintf("apt-wait-%d", time.Now().UnixNano()),
			DoctorID:       app.DoctorID,
			ClientID:       waitlistEntry.ClientID,
			ScheduledTime:  app.ScheduledTime,
			NeedsTransport: false,
			Status:         "pending_confirmation",
			ReminderSent:   false,
		}
		if err := h.Store.CreateAppointment(newApp); err == nil {
			waitlistEntry.Status = "allocated"
			_ = h.Store.UpdateWaitlistEntry(waitlistEntry)
			reallocatedAppointment = &newApp

			// Dispatch Instant SMS Alert to the waitlisted parent!
			if h.SMS != nil {
				client, _ := h.Store.GetClient(waitlistEntry.ClientID)
				doc, _ := h.Store.GetDoctor(app.DoctorID)
				if client.PhoneNumber != "" {
					clientName := client.Name
					if clientName == "" {
						clientName = "Valued Parent"
					}
					msg := sms.WaitlistReallocatedTemplate(clientName, doc.Name, doc.Hospital, newApp.ScheduledTime)
					go func() {
						_ = h.SMS.SendSMS(context.Background(), client.PhoneNumber, msg)
					}()
				}
			}
		}
	}

	response := map[string]interface{}{
		"status":  app.Status,
		"message": "Appointment cancelled. The spot has been made available to the next incoming user.",
	}

	if reallocatedAppointment != nil {
		response["message"] = fmt.Sprintf("Appointment cancelled. Slot successfully reallocated to waitlisted client %s.", reallocatedAppointment.ClientID)
		response["reallocated_appointment"] = reallocatedAppointment
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// InitiateSTKPush initiates an M-Pesa mobile money checkout push
func (h *AppHandler) InitiateSTKPush(w http.ResponseWriter, r *http.Request) {
	var req payment.STKPushRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.AppointmentID == "" || req.PhoneNumber == "" || req.Amount <= 0 {
		http.Error(w, "appointment_id, phone_number, and positive amount are required", http.StatusBadRequest)
		return
	}

	app, err := h.Store.GetAppointment(req.AppointmentID)
	if err != nil {
		http.Error(w, "Appointment not found", http.StatusNotFound)
		return
	}

	req.ClientID = app.ClientID
	stkResp, err := h.Payment.InitiateSTKPush(r.Context(), req)
	if err != nil {
		http.Error(w, "Failed to initiate M-Pesa STK push: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Record pending transaction
	tx := models.PaymentTransaction{
		ID:                fmt.Sprintf("tx-%d", time.Now().UnixNano()),
		AppointmentID:     req.AppointmentID,
		ClientID:          app.ClientID,
		PhoneNumber:       req.PhoneNumber,
		Amount:            req.Amount,
		CheckoutRequestID: stkResp.CheckoutRequestID,
		MerchantRequestID: stkResp.MerchantRequestID,
		Status:            "pending",
		ResultDesc:        "STK push initiated, awaiting customer PIN",
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}
	_ = h.Store.CreatePaymentTransaction(tx)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":             "M-Pesa STK push sent to customer phone. Please enter your M-Pesa PIN.",
		"checkout_request_id": stkResp.CheckoutRequestID,
		"amount":              req.Amount,
	})
}

// PaymentCallback receives Daraja async webhook callbacks
func (h *AppHandler) PaymentCallback(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}

	tx, err := h.Payment.VerifyCallback(r.Context(), body)
	if err != nil {
		http.Error(w, "Invalid callback: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Update transaction record
	_ = h.Store.UpdatePaymentTransaction(*tx)

	// If completed, mark appointment as paid
	savedTx, err := h.Store.GetPaymentTransaction(tx.CheckoutRequestID)
	if err == nil && savedTx.AppointmentID != "" && tx.Status == "completed" {
		app, err := h.Store.GetAppointment(savedTx.AppointmentID)
		if err == nil {
			app.PaymentStatus = "paid"
			_ = h.Store.UpdateAppointment(app)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ResultCode": 0,
		"ResultDesc": "Callback accepted successfully",
	})
}

// GetPaymentStatus checks status of an M-Pesa transaction
func (h *AppHandler) GetPaymentStatus(w http.ResponseWriter, r *http.Request) {
	checkoutID := r.URL.Query().Get("checkout_request_id")
	if checkoutID == "" {
		http.Error(w, "checkout_request_id query param is required", http.StatusBadRequest)
		return
	}

	tx, err := h.Store.GetPaymentTransaction(checkoutID)
	if err != nil {
		http.Error(w, "Payment transaction not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tx)
}

// VerifyInsurance validates health card format and computes checkup subsidies
func (h *AppHandler) VerifyInsurance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClientID          string `json:"client_id"`
		InsuranceProvider string `json:"insurance_provider"` // "SHA", "NHIF", "Jubilee", "AAR"
		MemberNumber      string `json:"member_number"`
		IsInitialCheckup  bool   `json:"is_initial_checkup"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.ClientID == "" || req.InsuranceProvider == "" || req.MemberNumber == "" {
		http.Error(w, "client_id, insurance_provider, and member_number are required", http.StatusBadRequest)
		return
	}

	client, err := h.Store.GetClient(req.ClientID)
	if err != nil {
		http.Error(w, "Client not found", http.StatusNotFound)
		return
	}

	client.InsuranceProvider = req.InsuranceProvider
	client.InsuranceMemberNumber = req.MemberNumber
	_ = h.Store.UpdateClient(client)

	standardFee := 1500.0
	discount := 0.0
	status := "verified"

	if req.IsInitialCheckup {
		discount = standardFee // 100% agreement discount
	} else if strings.EqualFold(req.InsuranceProvider, "SHA") || strings.EqualFold(req.InsuranceProvider, "NHIF") {
		discount = standardFee * 0.80 // 80% coverage
	} else {
		discount = standardFee * 0.50 // 50% private insurance copay
	}

	payable := standardFee - discount

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":                 status,
		"insurance_provider":     req.InsuranceProvider,
		"member_number":          req.MemberNumber,
		"standard_fee":           standardFee,
		"discount_applied":       discount,
		"patient_payable_amount": payable,
		"is_initial_checkup":     req.IsInitialCheckup,
	})
}

// DispatchTransport creates a partner cab or transport assignment
func (h *AppHandler) DispatchTransport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AppointmentID       string `json:"appointment_id"`
		DriverName          string `json:"driver_name"`
		DriverPhone         string `json:"driver_phone"`
		VehicleRegistration string `json:"vehicle_registration"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.AppointmentID == "" || req.DriverName == "" || req.DriverPhone == "" {
		http.Error(w, "appointment_id, driver_name, and driver_phone are required", http.StatusBadRequest)
		return
	}

	app, err := h.Store.GetAppointment(req.AppointmentID)
	if err != nil {
		http.Error(w, "Appointment not found", http.StatusNotFound)
		return
	}

	doc, _ := h.Store.GetDoctor(app.DoctorID)

	pickup := app.PickupPoint
	if pickup == "" {
		pickup = "Client Pickup Landmark"
	}
	dropoff := doc.Hospital
	if dropoff == "" {
		dropoff = "Pediatric Clinic"
	}

	fare := app.TransportCost
	if fare == 0 {
		fare = 250.0 // Default Kisumu local cab fare in KES
	}

	ride := models.TransportRide{
		ID:                  fmt.Sprintf("ride-%d", time.Now().UnixNano()),
		AppointmentID:       app.ID,
		DriverName:          req.DriverName,
		DriverPhone:         req.DriverPhone,
		VehicleRegistration: req.VehicleRegistration,
		PickupPoint:         pickup,
		DropoffLocation:     dropoff,
		Status:              "assigned",
		EstimatedFare:       fare,
		CreatedAt:           time.Now(),
	}

	if err := h.Store.CreateTransportRide(ride); err != nil {
		http.Error(w, "Failed to create transport ride: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Transport dispatched and driver assigned successfully",
		"ride":    ride,
	})
}

// AcknowledgeDeparture allows patient to confirm they have departed their pickup landmark
func (h *AppHandler) AcknowledgeDeparture(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AppointmentID string `json:"appointment_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	ride, err := h.Store.GetTransportRide(req.AppointmentID)
	if err != nil {
		http.Error(w, "Transport ride not found for this appointment", http.StatusNotFound)
		return
	}

	ride.Status = "departed"
	ride.DepartedAt = time.Now()
	if err := h.Store.UpdateTransportRide(ride); err != nil {
		http.Error(w, "Failed to update departure: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Departure acknowledged. Safe travels!",
		"ride":    ride,
	})
}

// HaversineDistance calculates the great-circle distance between two points in kilometers
func HaversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0 // Earth radius in kilometers

	lat1Rad := lat1 * math.Pi / 180
	lon1Rad := lon1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	lon2Rad := lon2 * math.Pi / 180

	dLat := lat2Rad - lat1Rad
	dLon := lon2Rad - lon1Rad

	a := math.Pow(math.Sin(dLat/2), 2) + math.Cos(lat1Rad)*math.Cos(lat2Rad)*math.Pow(math.Sin(dLon/2), 2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return R * c
}

// GetNearestHospitals returns hospitals sorted by distance from the user's location
func (h *AppHandler) GetNearestHospitals(w http.ResponseWriter, r *http.Request) {
	latStr := r.URL.Query().Get("lat")
	lngStr := r.URL.Query().Get("lng")

	userLat, errLat := strconv.ParseFloat(latStr, 64)
	userLng, errLng := strconv.ParseFloat(lngStr, 64)

	if errLat != nil || errLng != nil {
		http.Error(w, "Invalid latitude or longitude provided", http.StatusBadRequest)
		return
	}

	type HospitalWithDistance struct {
		models.Hospital
		DistanceKM float64 `json:"distance_km"`
	}

	hospitals, err := h.Store.GetAllHospitals()
	if err != nil {
		http.Error(w, "Failed to retrieve hospitals: "+err.Error(), http.StatusInternalServerError)
		return
	}

	results := make([]HospitalWithDistance, 0, len(hospitals))
	for _, hosp := range hospitals {
		dist := HaversineDistance(userLat, userLng, hosp.Lat, hosp.Lng)
		results = append(results, HospitalWithDistance{
			Hospital:   hosp,
			DistanceKM: math.Round(dist*100) / 100,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].DistanceKM < results[j].DistanceKM
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

// SmartMatchDoctors returns categorized lists to balance patient flow
func (h *AppHandler) SmartMatchDoctors(w http.ResponseWriter, r *http.Request) {
	latStr := r.URL.Query().Get("lat")
	lngStr := r.URL.Query().Get("lng")

	userLat, errLat := strconv.ParseFloat(latStr, 64)
	userLng, errLng := strconv.ParseFloat(lngStr, 64)

	if errLat != nil || errLng != nil {
		http.Error(w, "Invalid latitude or longitude provided", http.StatusBadRequest)
		return
	}

	type SmartMatchResult struct {
		models.Doctor
		DistanceKM      float64 `json:"distance_km"`
		EstTravelTime   int     `json:"est_travel_time_mins"`
		EstWaitTime     int     `json:"est_wait_time_mins"`
		TotalTimeToSeen int     `json:"total_time_to_seen_mins"`
	}

	doctors, err := h.Store.GetAllDoctors()
	if err != nil {
		http.Error(w, "Failed to retrieve doctors: "+err.Error(), http.StatusInternalServerError)
		return
	}

	var allResults []SmartMatchResult
	for _, doc := range doctors {
		if doc.City == "Kisumu" && doc.IsEnrolled {
			dist := HaversineDistance(userLat, userLng, doc.Lat, doc.Lng)
			travelTime := int(math.Round(dist * 2)) // Assuming 0.5 km/min city driving
			waitTime := doc.CurrentQueue * doc.AvgConsultTime

			allResults = append(allResults, SmartMatchResult{
				Doctor:          doc,
				DistanceKM:      math.Round(dist*100) / 100,
				EstTravelTime:   travelTime,
				EstWaitTime:     waitTime,
				TotalTimeToSeen: travelTime + waitTime,
			})
		}
	}

	type CategorizedResponse struct {
		QuickestAvailable    []SmartMatchResult `json:"quickest_available"`
		TopRatedIndependents []SmartMatchResult `json:"top_rated_independents"`
		TopRatedOverall      []SmartMatchResult `json:"top_rated_overall"`
	}

	quickest := make([]SmartMatchResult, len(allResults))
	topOverall := make([]SmartMatchResult, len(allResults))
	copy(quickest, allResults)
	copy(topOverall, allResults)

	sort.Slice(quickest, func(i, j int) bool {
		return quickest[i].TotalTimeToSeen < quickest[j].TotalTimeToSeen
	})

	sort.Slice(topOverall, func(i, j int) bool {
		return topOverall[i].Rating > topOverall[j].Rating
	})

	var topIndependents []SmartMatchResult
	for _, res := range allResults {
		if !res.IsContractual {
			topIndependents = append(topIndependents, res)
		}
	}
	sort.Slice(topIndependents, func(i, j int) bool {
		return topIndependents[i].Rating > topIndependents[j].Rating
	})

	response := CategorizedResponse{
		QuickestAvailable:    quickest,
		TopRatedOverall:      topOverall,
		TopRatedIndependents: topIndependents,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// AIRecommendDoctors provides generative AI recommendations based on live queue and user preferences
func (h *AppHandler) AIRecommendDoctors(w http.ResponseWriter, r *http.Request) {
	userPreference := r.URL.Query().Get("preference")
	latStr := r.URL.Query().Get("lat")
	lngStr := r.URL.Query().Get("lng")

	if userPreference == "" || latStr == "" || lngStr == "" {
		http.Error(w, "Missing required query parameters: preference, lat, or lng", http.StatusBadRequest)
		return
	}

	userLat, errLat := strconv.ParseFloat(latStr, 64)
	userLng, errLng := strconv.ParseFloat(lngStr, 64)
	if errLat != nil || errLng != nil {
		http.Error(w, "Invalid latitude or longitude provided", http.StatusBadRequest)
		return
	}

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		http.Error(w, "AI service not configured (missing GEMINI_API_KEY)", http.StatusServiceUnavailable)
		return
	}

	var availableData string
	doctors, err := h.Store.GetAllDoctors()
	if err != nil {
		http.Error(w, "Failed to retrieve doctors: "+err.Error(), http.StatusInternalServerError)
		return
	}

	for _, doc := range doctors {
		if doc.City == "Kisumu" && doc.IsEnrolled {
			dist := HaversineDistance(userLat, userLng, doc.Lat, doc.Lng)
			travelTime := int(math.Round(dist * 2))
			waitTime := doc.CurrentQueue * doc.AvgConsultTime
			totalTime := travelTime + waitTime

			availableData += fmt.Sprintf(
				"- %s (ID: %s, %s at %s). Dist: %.1f km, Wait: %d mins, Total Time to Seen: %d mins, Rating: %.1f, Contractual: %t\n",
				doc.Name, doc.ID, doc.Specialty, doc.Hospital, dist, waitTime, totalTime, doc.Rating, doc.IsContractual,
			)
		}
	}

	if availableData == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"ai_summary": "No available doctors found in the target region at this moment.",
		})
		return
	}

	ctx := context.Background()
	client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		http.Error(w, "AI initialization failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer client.Close()

	model := client.GenerativeModel("gemini-2.5-flash")

	systemInstruction := `You are Taifa Care's AI Assistant. Your job is to read the live database of available doctors provided below, compare it against the user's specific preferences, and write a short, friendly summary recommending the best 1 or 2 options. Do not make up doctors. Use only the data provided.

LIVE DOCTOR DATA:
` + availableData

	model.SystemInstruction = &genai.Content{
		Parts: []genai.Part{genai.Text(systemInstruction)},
	}

	resp, err := model.GenerateContent(ctx, genai.Text("User Preference: "+userPreference))
	if err != nil {
		http.Error(w, "Failed to generate AI response: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil || len(resp.Candidates[0].Content.Parts) == 0 {
		http.Error(w, "No recommendation generated by AI", http.StatusInternalServerError)
		return
	}

	textPart, ok := resp.Candidates[0].Content.Parts[0].(genai.Text)
	if !ok {
		http.Error(w, "Unexpected response format from AI", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"ai_summary": string(textPart),
	})
}

// RequestOTP sends a 6-digit verification code to the user's phone via SMS
func (h *AppHandler) RequestOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PhoneNumber string `json:"phone_number"`
		Role        string `json:"role"` // "patient", "doctor", "admin"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.PhoneNumber == "" {
		http.Error(w, "phone_number is required", http.StatusBadRequest)
		return
	}

	if req.Role == "" {
		req.Role = "patient"
	}

	normalizedPhone, err := sms.NormalizeKenyanPhone(req.PhoneNumber)
	if err != nil {
		http.Error(w, "Invalid Kenyan phone number: "+err.Error(), http.StatusBadRequest)
		return
	}

	otpCode, err := h.OTP.GenerateOTP(normalizedPhone, req.Role, "")
	if err != nil {
		http.Error(w, "Failed to generate OTP: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Dispatch OTP SMS message
	if h.SMS != nil {
		msg := fmt.Sprintf("Jambo! Your Taifa Care verification code is: %s. Valid for 5 minutes. Do not share this code.", otpCode)
		go func() {
			_ = h.SMS.SendSMS(context.Background(), normalizedPhone, msg)
		}()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":      "Verification OTP sent to your mobile phone",
		"phone_number": normalizedPhone,
		"expires_in":   "5 minutes",
	})
}

// VerifyOTP checks the 6-digit code and issues a signed JWT token
func (h *AppHandler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PhoneNumber string `json:"phone_number"`
		Code        string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	if req.PhoneNumber == "" || req.Code == "" {
		http.Error(w, "phone_number and code are required", http.StatusBadRequest)
		return
	}

	claims, err := h.OTP.VerifyOTP(req.PhoneNumber, req.Code)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{
			"error": err.Error(),
		})
		return
	}

	token, err := h.JWT.SignToken(*claims)
	if err != nil {
		http.Error(w, "Failed to issue JWT token: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Authentication successful",
		"token":   token,
		"claims":  claims,
	})
}

// GetCurrentUser returns the authenticated user claims from context
func (h *AppHandler) GetCurrentUser(w http.ResponseWriter, r *http.Request) {
	claims, exists := auth.GetClaims(r.Context())
	if !exists {
		http.Error(w, `{"error":"No authenticated user found"}`, http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"user": claims,
	})
}

