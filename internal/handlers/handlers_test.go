package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/models"
)

func setupTestHandler() (*AppHandler, database.Store) {
	store := database.NewDataStore()
	handler := NewAppHandler(store)
	return handler, store
}

func TestHaversineDistance(t *testing.T) {
	dist := HaversineDistance(-0.1035, 34.7550, -0.0900, 34.7700)
	if dist <= 0 {
		t.Errorf("expected positive distance, got %f", dist)
	}

	zeroDist := HaversineDistance(0, 0, 0, 0)
	if zeroDist != 0 {
		t.Errorf("expected 0 distance for identical coordinates, got %f", zeroDist)
	}
}

func TestHealthCheck(t *testing.T) {
	handler, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.HealthCheck(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var res map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if res["status"] != "active" {
		t.Errorf("expected status 'active', got '%s'", res["status"])
	}
}

func TestGetDoctors(t *testing.T) {
	handler, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/doctors?city=Kisumu", nil)
	rec := httptest.NewRecorder()

	handler.GetDoctors(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var doctors []models.Doctor
	if err := json.NewDecoder(rec.Body).Decode(&doctors); err != nil {
		t.Fatalf("failed to decode doctors: %v", err)
	}
	if len(doctors) == 0 {
		t.Error("expected at least one doctor returned")
	}
}

func TestDoctorOnboardingAndManagement(t *testing.T) {
	handler, store := setupTestHandler()

	// 1. Enroll Doctor
	enrollDoc := models.Doctor{
		ID:             "doc-new-1",
		Name:           "Dr. Victor Ouma",
		Specialty:      "Pediatric Cardiologist",
		Hospital:       "Victoria Hospital Clinic",
		IsContractual:  false,
		City:           "Kisumu",
		Lat:            -0.1010,
		Lng:            34.7520,
		AvgConsultTime: 20,
		Rating:         4.9,
	}
	body, _ := json.Marshal(enrollDoc)
	req := httptest.NewRequest(http.MethodPost, "/doctors/enroll", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.EnrollDoctor(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on enroll, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Set Availability Slots
	availPayload := map[string]interface{}{
		"doctor_id": "doc-new-1",
		"available_time": []string{
			time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
			time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339),
		},
	}
	availBody, _ := json.Marshal(availPayload)
	availReq := httptest.NewRequest(http.MethodPut, "/doctors/availability", bytes.NewReader(availBody))
	availRec := httptest.NewRecorder()
	handler.UpdateDoctorAvailability(availRec, availReq)

	if availRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on update availability, got %d", availRec.Code)
	}

	// Verify doctor is now returned in GetDoctors
	doc, err := store.GetDoctor("doc-new-1")
	if err != nil || len(doc.AvailableTime) != 2 {
		t.Errorf("doctor availability not saved properly: %+v", doc)
	}

	// 3. Update Doctor Profile
	doc.Specialty = "Chief Pediatric Cardiologist"
	profBody, _ := json.Marshal(doc)
	profReq := httptest.NewRequest(http.MethodPut, "/doctors/profile", bytes.NewReader(profBody))
	profRec := httptest.NewRecorder()
	handler.UpdateDoctorProfile(profRec, profReq)

	if profRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on profile update, got %d", profRec.Code)
	}
}

func TestPharmacyOnboardingAndLookup(t *testing.T) {
	handler, _ := setupTestHandler()

	// 1. Register Pharmacy
	pharm := models.Pharmacy{
		ID:          "pharm-test-1",
		Name:        "Lake Basin Chemist",
		Address:     "Kondele Market",
		City:        "Kisumu",
		Phone:       "+254700999888",
		Lat:         -0.0950,
		Lng:         34.7600,
		IsOpen24hrs: true,
	}
	body, _ := json.Marshal(pharm)
	req := httptest.NewRequest(http.MethodPost, "/pharmacies", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.RegisterPharmacy(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on pharmacy register, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Get Nearest Pharmacies
	nearReq := httptest.NewRequest(http.MethodGet, "/pharmacies/nearest?lat=-0.1000&lng=34.7500", nil)
	nearRec := httptest.NewRecorder()
	handler.GetNearestPharmacies(nearRec, nearReq)

	if nearRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on nearest pharmacies, got %d: %s", nearRec.Code, nearRec.Body.String())
	}

	type PharmacyDistanceResult struct {
		models.Pharmacy
		DistanceKM float64 `json:"distance_km"`
	}
	var results []PharmacyDistanceResult
	if err := json.NewDecoder(nearRec.Body).Decode(&results); err != nil {
		t.Fatalf("failed to decode pharmacies: %v", err)
	}

	if len(results) < 2 {
		t.Fatalf("expected at least 2 pharmacies, got %d", len(results))
	}

	for i := 0; i < len(results)-1; i++ {
		if results[i].DistanceKM > results[i+1].DistanceKM {
			t.Errorf("pharmacies not sorted by distance: %f > %f", results[i].DistanceKM, results[i+1].DistanceKM)
		}
	}
}

func TestClientOnboardingAndPickupPoints(t *testing.T) {
	handler, _ := setupTestHandler()

	// 1. Register Client
	client := models.Client{
		ID:               "client-parent-1",
		Name:             "Alice Wambui",
		PhoneNumber:      "+254722334455",
		Email:            "alice@example.com",
		ChildName:        "Baby Brian",
		LocationLat:      -0.1080,
		LocationLong:     34.7510,
		SavedPickupPoint: "Milimani Suites Gate",
	}
	body, _ := json.Marshal(client)
	req := httptest.NewRequest(http.MethodPost, "/clients/register", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.RegisterClient(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on client register, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Update Saved Pickup Point
	updatePayload := map[string]interface{}{
		"client_id":          "client-parent-1",
		"saved_pickup_point": "Kisumu West Junior Academy Gate",
		"location_lat":       -0.1095,
		"location_long":      34.7525,
	}
	updateBody, _ := json.Marshal(updatePayload)
	updateReq := httptest.NewRequest(http.MethodPut, "/clients/pickup-point", bytes.NewReader(updateBody))
	updateRec := httptest.NewRecorder()
	handler.UpdateClientPickupPoint(updateRec, updateReq)

	if updateRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on update pickup point, got %d: %s", updateRec.Code, updateRec.Body.String())
	}
}

func TestGetNearestHospitals(t *testing.T) {
	handler, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/hospitals/nearest?lat=-0.1000&lng=34.7500", nil)
	rec := httptest.NewRecorder()

	handler.GetNearestHospitals(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	type HospitalResult struct {
		models.Hospital
		DistanceKM float64 `json:"distance_km"`
	}
	var results []HospitalResult
	if err := json.NewDecoder(rec.Body).Decode(&results); err != nil {
		t.Fatalf("failed to decode hospitals: %v", err)
	}

	if len(results) < 2 {
		t.Fatalf("expected at least 2 hospitals, got %d", len(results))
	}

	for i := 0; i < len(results)-1; i++ {
		if results[i].DistanceKM > results[i+1].DistanceKM {
			t.Errorf("hospitals are not sorted by distance: %f > %f", results[i].DistanceKM, results[i+1].DistanceKM)
		}
	}
}

func TestSmartMatchDoctors(t *testing.T) {
	handler, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/doctors/smart-match?lat=-0.1000&lng=34.7500", nil)
	rec := httptest.NewRecorder()

	handler.SmartMatchDoctors(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	type SmartMatchResult struct {
		models.Doctor
		DistanceKM      float64 `json:"distance_km"`
		EstTravelTime   int     `json:"est_travel_time_mins"`
		EstWaitTime     int     `json:"est_wait_time_mins"`
		TotalTimeToSeen int     `json:"total_time_to_seen_mins"`
	}

	type CategorizedResponse struct {
		QuickestAvailable    []SmartMatchResult `json:"quickest_available"`
		TopRatedIndependents []SmartMatchResult `json:"top_rated_independents"`
		TopRatedOverall      []SmartMatchResult `json:"top_rated_overall"`
	}

	var res CategorizedResponse
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode smart match response: %v", err)
	}

	if len(res.QuickestAvailable) == 0 {
		t.Error("expected non-empty quickest available doctors")
	}

	if len(res.TopRatedOverall) == 0 {
		t.Error("expected non-empty top rated overall doctors")
	}

	for i := 0; i < len(res.QuickestAvailable)-1; i++ {
		if res.QuickestAvailable[i].TotalTimeToSeen > res.QuickestAvailable[i+1].TotalTimeToSeen {
			t.Errorf("quickest available not sorted properly: %d > %d",
				res.QuickestAvailable[i].TotalTimeToSeen, res.QuickestAvailable[i+1].TotalTimeToSeen)
		}
	}
}

func TestAppointmentLifecycle(t *testing.T) {
	handler, _ := setupTestHandler()

	// 1. Book Appointment
	bookPayload := models.Appointment{
		DoctorID:       "doc-2",
		ClientID:       "parent-123",
		ScheduledTime:  time.Now().Add(3 * time.Hour),
		NeedsTransport: true,
		PickupPoint:    "Kisumu Girls High School Gate",
	}
	body, _ := json.Marshal(bookPayload)

	req := httptest.NewRequest(http.MethodPost, "/appointments/book", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.BookAppointment(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d on booking, got %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
	}

	var bookRes struct {
		Message     string             `json:"message"`
		Appointment models.Appointment `json:"appointment"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&bookRes); err != nil {
		t.Fatalf("failed to decode booking response: %v", err)
	}
	aptID := bookRes.Appointment.ID

	// 2. Confirm Appointment (Auto mode)
	depTime := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	confirmPayload := map[string]interface{}{
		"appointment_id": aptID,
		"departure_time": depTime,
		"reminder_mode":  "auto",
		"user_lat":       -0.1000,
		"user_lng":       34.7500,
	}
	confirmBody, _ := json.Marshal(confirmPayload)
	confirmReq := httptest.NewRequest(http.MethodPost, "/appointments/confirm", bytes.NewReader(confirmBody))
	confirmRec := httptest.NewRecorder()
	handler.ConfirmAppointment(confirmRec, confirmReq)

	if confirmRec.Code != http.StatusOK {
		t.Fatalf("expected status %d on confirm, got %d: %s", http.StatusOK, confirmRec.Code, confirmRec.Body.String())
	}

	var confirmRes struct {
		Message     string             `json:"message"`
		Appointment models.Appointment `json:"appointment"`
	}
	if err := json.NewDecoder(confirmRec.Body).Decode(&confirmRes); err != nil {
		t.Fatalf("failed to decode confirm response: %v", err)
	}
	if confirmRes.Appointment.Status != "confirmed" {
		t.Errorf("expected confirmed status, got '%s'", confirmRes.Appointment.Status)
	}

	// 3. Cancel Appointment
	cancelPayload := map[string]string{"appointment_id": aptID}
	cancelBody, _ := json.Marshal(cancelPayload)
	cancelReq := httptest.NewRequest(http.MethodPost, "/appointments/cancel", bytes.NewReader(cancelBody))
	cancelRec := httptest.NewRecorder()
	handler.CancelAppointment(cancelRec, cancelReq)

	if cancelRec.Code != http.StatusOK {
		t.Fatalf("expected status %d on cancel, got %d: %s", http.StatusOK, cancelRec.Code, cancelRec.Body.String())
	}
}

func TestAIRecommendDoctorsValidation(t *testing.T) {
	handler, _ := setupTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/ai/recommend", nil)
	rec := httptest.NewRecorder()
	handler.AIRecommendDoctors(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d for missing query params, got %d", http.StatusBadRequest, rec.Code)
	}
}
