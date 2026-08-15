package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quinton-8/project/internal/auth"
	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/models"
	"github.com/quinton-8/project/internal/sms"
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

func TestDoctorQueueAndWalkIn(t *testing.T) {
	handler, store := setupTestHandler()

	// 1. Adjust Queue via Delta
	delta := 3
	queuePayload := map[string]interface{}{
		"doctor_id": "doc-2",
		"delta":     delta,
	}
	body, _ := json.Marshal(queuePayload)
	req := httptest.NewRequest(http.MethodPatch, "/doctors/queue", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.AdjustDoctorQueue(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on adjust queue, got %d: %s", rec.Code, rec.Body.String())
	}

	doc, _ := store.GetDoctor("doc-2")
	if doc.CurrentQueue != 4 { // seeded with 1, +3 = 4
		t.Errorf("expected current queue 4, got %d", doc.CurrentQueue)
	}

	// 2. Register Walk-In Patient
	walkInPayload := map[string]string{
		"doctor_id":    "doc-2",
		"patient_name": "Baby Liam",
		"notes":        "Vaccination check",
	}
	walkInBody, _ := json.Marshal(walkInPayload)
	walkInReq := httptest.NewRequest(http.MethodPost, "/doctors/walk-in", bytes.NewReader(walkInBody))
	walkInRec := httptest.NewRecorder()
	handler.RegisterWalkInPatient(walkInRec, walkInReq)

	if walkInRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on walk-in registration, got %d: %s", walkInRec.Code, walkInRec.Body.String())
	}

	var walkInRes struct {
		Message string                   `json:"message"`
		WalkIn  models.WalkInRegistration `json:"walk_in"`
	}
	if err := json.NewDecoder(walkInRec.Body).Decode(&walkInRes); err != nil {
		t.Fatalf("failed to decode walk-in response: %v", err)
	}
	if walkInRes.WalkIn.QueuePosition != 5 {
		t.Errorf("expected queue position 5, got %d", walkInRes.WalkIn.QueuePosition)
	}
}

func TestDoctorAndHospitalCongestion(t *testing.T) {
	handler, _ := setupTestHandler()

	// 1. Doctor Congestion
	req := httptest.NewRequest(http.MethodGet, "/doctors/congestion?doctor_id=doc-1", nil)
	rec := httptest.NewRecorder()
	handler.GetDoctorCongestion(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on doctor congestion, got %d", rec.Code)
	}

	var docCongestion struct {
		DoctorID          string `json:"doctor_id"`
		EstimatedWaitMins int    `json:"estimated_wait_mins"`
		CongestionLevel   string `json:"congestion_level"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&docCongestion); err != nil {
		t.Fatalf("failed to decode doctor congestion: %v", err)
	}
	if docCongestion.EstimatedWaitMins <= 0 || docCongestion.CongestionLevel == "" {
		t.Errorf("invalid congestion response: %+v", docCongestion)
	}

	// 2. Hospital Congestion (URL Encoded)
	hospReq := httptest.NewRequest(http.MethodGet, "/hospitals/congestion?hospital_name=Aga+Khan+Hospital+Kisumu", nil)
	hospRec := httptest.NewRecorder()
	handler.GetHospitalCongestion(hospRec, hospReq)

	if hospRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on hospital congestion, got %d", hospRec.Code)
	}

	var hospCongestion struct {
		HospitalName           string `json:"hospital_name"`
		ActiveDoctorsCount     int    `json:"active_doctors_count"`
		OverallCongestionLevel string `json:"overall_congestion_level"`
	}
	if err := json.NewDecoder(hospRec.Body).Decode(&hospCongestion); err != nil {
		t.Fatalf("failed to decode hospital congestion: %v", err)
	}
	if hospCongestion.ActiveDoctorsCount < 1 || hospCongestion.OverallCongestionLevel == "" {
		t.Errorf("invalid hospital congestion response: %+v", hospCongestion)
	}
}

func TestWaitlistAndCancellationReallocation(t *testing.T) {
	handler, store := setupTestHandler()

	// 1. Book an appointment for client-A with doctor doc-1
	appTime := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	bookApp := models.Appointment{
		DoctorID:      "doc-1",
		ClientID:      "client-A",
		ScheduledTime: appTime,
		Status:        "confirmed",
	}
	body, _ := json.Marshal(bookApp)
	req := httptest.NewRequest(http.MethodPost, "/appointments/book", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.BookAppointment(rec, req)

	var bookRes struct {
		Appointment models.Appointment `json:"appointment"`
	}
	json.NewDecoder(rec.Body).Decode(&bookRes)
	origAppID := bookRes.Appointment.ID

	// 2. Client-B joins waitlist for doc-1
	waitlistPayload := map[string]string{
		"doctor_id":      "doc-1",
		"client_id":      "client-B-waitlisted",
		"preferred_date": appTime.UTC().Format(time.RFC3339),
	}
	waitBody, _ := json.Marshal(waitlistPayload)
	waitReq := httptest.NewRequest(http.MethodPost, "/waitlist/join", bytes.NewReader(waitBody))
	waitRec := httptest.NewRecorder()
	handler.JoinWaitlist(waitRec, waitReq)

	if waitRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on waitlist join, got %d: %s", waitRec.Code, waitRec.Body.String())
	}

	// 3. Verify waitlist query
	listReq := httptest.NewRequest(http.MethodGet, "/waitlist?doctor_id=doc-1", nil)
	listRec := httptest.NewRecorder()
	handler.GetDoctorWaitlist(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on get waitlist, got %d", listRec.Code)
	}

	var waitlist []models.WaitlistEntry
	json.NewDecoder(listRec.Body).Decode(&waitlist)
	if len(waitlist) != 1 || waitlist[0].ClientID != "client-B-waitlisted" {
		t.Fatalf("unexpected waitlist state: %+v", waitlist)
	}

	// 4. Client-A cancels appointment -> should automatically reallocate to client-B!
	cancelPayload := map[string]string{"appointment_id": origAppID}
	cancelBody, _ := json.Marshal(cancelPayload)
	cancelReq := httptest.NewRequest(http.MethodPost, "/appointments/cancel", bytes.NewReader(cancelBody))
	cancelRec := httptest.NewRecorder()
	handler.CancelAppointment(cancelRec, cancelReq)

	if cancelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on cancel appointment, got %d: %s", cancelRec.Code, cancelRec.Body.String())
	}

	var cancelRes struct {
		Status                 string              `json:"status"`
		Message                string              `json:"message"`
		ReallocatedAppointment *models.Appointment `json:"reallocated_appointment"`
	}
	if err := json.NewDecoder(cancelRec.Body).Decode(&cancelRes); err != nil {
		t.Fatalf("failed to decode cancel response: %v", err)
	}

	if cancelRes.ReallocatedAppointment == nil {
		t.Fatal("expected spot to be reallocated to waitlisted client")
	}
	if cancelRes.ReallocatedAppointment.ClientID != "client-B-waitlisted" {
		t.Errorf("expected reallocated client to be client-B-waitlisted, got %s", cancelRes.ReallocatedAppointment.ClientID)
	}

	// 5. Verify waitlist entry is now 'allocated' in store
	entries, _ := store.GetWaitlistByDoctor("doc-1")
	if len(entries) > 0 && entries[0].Status != "allocated" {
		t.Errorf("expected waitlist entry status 'allocated', got '%s'", entries[0].Status)
	}
}

func TestPaymentsAndDarajaFlow(t *testing.T) {
	handler, store := setupTestHandler()

	// 1. Create Appointment
	app := models.Appointment{
		ID:            "apt-pay-1",
		DoctorID:      "doc-1",
		ClientID:      "client-pay-1",
		ScheduledTime: time.Now().Add(2 * time.Hour),
		TotalPayable:  500.0,
		Status:        "pending_confirmation",
		PaymentStatus: "unpaid",
	}
	_ = store.CreateAppointment(app)

	// 2. Initiate STK Push
	stkReqPayload := map[string]interface{}{
		"appointment_id": "apt-pay-1",
		"phone_number":   "0712345678",
		"amount":         500.0,
	}
	stkBody, _ := json.Marshal(stkReqPayload)
	stkReq := httptest.NewRequest(http.MethodPost, "/payments/stkpush", bytes.NewReader(stkBody))
	stkRec := httptest.NewRecorder()
	handler.InitiateSTKPush(stkRec, stkReq)

	if stkRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on STK push, got %d: %s", stkRec.Code, stkRec.Body.String())
	}

	var stkRes struct {
		CheckoutRequestID string  `json:"checkout_request_id"`
		Amount            float64 `json:"amount"`
	}
	json.NewDecoder(stkRec.Body).Decode(&stkRes)
	if stkRes.CheckoutRequestID == "" {
		t.Fatal("expected non-empty checkout_request_id")
	}

	// 3. Check Payment Status
	statusReq := httptest.NewRequest(http.MethodGet, "/payments/status?checkout_request_id="+stkRes.CheckoutRequestID, nil)
	statusRec := httptest.NewRecorder()
	handler.GetPaymentStatus(statusRec, statusReq)

	if statusRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on payment status, got %d", statusRec.Code)
	}

	// 4. Test Callback Webhook
	callbackPayload := `{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "29115-34620561-1",
				"CheckoutRequestID": "` + stkRes.CheckoutRequestID + `",
				"ResultCode": 0,
				"ResultDesc": "The service request is processed successfully.",
				"CallbackMetadata": {
					"Item": [
						{"Name": "Amount", "Value": 500.00},
						{"Name": "MpesaReceiptNumber", "Value": "QK12345678"},
						{"Name": "PhoneNumber", "Value": 254712345678}
					]
				}
			}
		}
	}`

	cbReq := httptest.NewRequest(http.MethodPost, "/payments/callback", bytes.NewReader([]byte(callbackPayload)))
	cbRec := httptest.NewRecorder()
	handler.PaymentCallback(cbRec, cbReq)

	if cbRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on callback webhook, got %d", cbRec.Code)
	}

	// Verify Appointment is now marked as paid
	updatedApp, _ := store.GetAppointment("apt-pay-1")
	if updatedApp.PaymentStatus != "paid" {
		t.Errorf("expected appointment payment_status to be 'paid', got %s", updatedApp.PaymentStatus)
	}
}

func TestInsuranceVerificationAndCheckupDiscounts(t *testing.T) {
	handler, store := setupTestHandler()

	_ = store.CreateClient(models.Client{
		ID:   "parent-ins-1",
		Name: "Grace Anyango",
	})

	// 1. Initial Checkup (100% discount waiver)
	insReqPayload := map[string]interface{}{
		"client_id":          "parent-ins-1",
		"insurance_provider": "SHA",
		"member_number":      "SHA-778899",
		"is_initial_checkup": true,
	}
	insBody, _ := json.Marshal(insReqPayload)
	insReq := httptest.NewRequest(http.MethodPost, "/insurance/verify", bytes.NewReader(insBody))
	insRec := httptest.NewRecorder()
	handler.VerifyInsurance(insRec, insReq)

	if insRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on insurance verify, got %d: %s", insRec.Code, insRec.Body.String())
	}

	var insRes struct {
		StandardFee          float64 `json:"standard_fee"`
		DiscountApplied      float64 `json:"discount_applied"`
		PatientPayableAmount float64 `json:"patient_payable_amount"`
		IsInitialCheckup     bool    `json:"is_initial_checkup"`
	}
	json.NewDecoder(insRec.Body).Decode(&insRes)
	if insRes.PatientPayableAmount != 0.0 || insRes.DiscountApplied != 1500.0 {
		t.Errorf("expected 0 payable for initial checkup, got %+v", insRes)
	}

	// 2. Book appointment with initial checkup
	bookPayload := models.Appointment{
		DoctorID:         "doc-1",
		ClientID:         "parent-ins-1",
		ScheduledTime:    time.Now().Add(3 * time.Hour),
		IsInitialCheckup: true,
		NeedsTransport:   true,
		TransportCost:    200.0,
	}
	bookBody, _ := json.Marshal(bookPayload)
	bookReq := httptest.NewRequest(http.MethodPost, "/appointments/book", bytes.NewReader(bookBody))
	bookRec := httptest.NewRecorder()
	handler.BookAppointment(bookRec, bookReq)

	var bookRes struct {
		Appointment models.Appointment `json:"appointment"`
	}
	json.NewDecoder(bookRec.Body).Decode(&bookRes)
	if bookRes.Appointment.TotalPayable != 200.0 || bookRes.Appointment.PaymentStatus != "waived" {
		t.Errorf("expected total payable 200 (transport only) with waived consult, got %+v", bookRes.Appointment)
	}
}

func TestTransportDispatchAndDepartureAck(t *testing.T) {
	handler, store := setupTestHandler()

	app := models.Appointment{
		ID:             "apt-trans-1",
		DoctorID:       "doc-1",
		ClientID:       "client-trans-1",
		ScheduledTime:  time.Now().Add(2 * time.Hour),
		NeedsTransport: true,
		PickupPoint:    "Kisumu Mega City Gate",
		TransportCost:  300.0,
		Status:         "confirmed",
	}
	_ = store.CreateAppointment(app)

	// 1. Dispatch Transport
	dispPayload := map[string]string{
		"appointment_id":       "apt-trans-1",
		"driver_name":          "James Otieno",
		"driver_phone":         "+254711998877",
		"vehicle_registration": "KDF 123A",
	}
	dispBody, _ := json.Marshal(dispPayload)
	dispReq := httptest.NewRequest(http.MethodPost, "/transport/dispatch", bytes.NewReader(dispBody))
	dispRec := httptest.NewRecorder()
	handler.DispatchTransport(dispRec, dispReq)

	if dispRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on transport dispatch, got %d: %s", dispRec.Code, dispRec.Body.String())
	}

	// 2. Acknowledge Departure
	ackPayload := map[string]string{"appointment_id": "apt-trans-1"}
	ackBody, _ := json.Marshal(ackPayload)
	ackReq := httptest.NewRequest(http.MethodPost, "/transport/acknowledge-departure", bytes.NewReader(ackBody))
	ackRec := httptest.NewRecorder()
	handler.AcknowledgeDeparture(ackRec, ackReq)

	if ackRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on departure ack, got %d: %s", ackRec.Code, ackRec.Body.String())
	}

	ride, err := store.GetTransportRide("apt-trans-1")
	if err != nil || ride.Status != "departed" {
		t.Errorf("expected ride status 'departed', got %+v (err: %v)", ride, err)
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

func TestHandlerSMSNotifications(t *testing.T) {
	store := database.NewDataStore()
	mockSMS := sms.NewMockProvider()
	handler := NewAppHandlerWithSMS(store, mockSMS)

	_ = store.CreateClient(models.Client{
		ID:          "parent-sms-1",
		Name:        "Mama Baraka",
		PhoneNumber: "0711223344",
	})

	// 1. Book and Confirm appointment -> should send confirmation SMS
	bookApp := models.Appointment{
		ID:            "apt-sms-1",
		DoctorID:      "doc-1",
		ClientID:      "parent-sms-1",
		ScheduledTime: time.Now().Add(2 * time.Hour),
		Status:        "pending_confirmation",
	}
	_ = store.CreateAppointment(bookApp)

	confirmPayload := map[string]interface{}{
		"appointment_id":       "apt-sms-1",
		"departure_time":       time.Now().Add(1 * time.Hour).UTC().Format(time.RFC3339),
		"reminder_mode":        "custom",
		"custom_reminder_mins": 30,
	}
	body, _ := json.Marshal(confirmPayload)
	req := httptest.NewRequest(http.MethodPost, "/appointments/confirm", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ConfirmAppointment(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	// Give async goroutine a brief moment
	time.Sleep(50 * time.Millisecond)

	sent := mockSMS.GetSentMessages()
	if len(sent) == 0 {
		t.Error("expected booking confirmation SMS to be dispatched")
	}
}

func TestOTPAndJWTAuthEndpoints(t *testing.T) {
	handler, _ := setupTestHandler()

	// 1. Request OTP
	reqPayload := map[string]string{
		"phone_number": "0712345678",
		"role":         "doctor",
	}
	body, _ := json.Marshal(reqPayload)
	req := httptest.NewRequest(http.MethodPost, "/auth/request-otp", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.RequestOTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on request OTP, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Generate known OTP via OTP manager directly to test verify endpoint
	code, err := handler.OTP.GenerateOTP("+254712345678", "doctor", "doc-1")
	if err != nil {
		t.Fatalf("failed to generate OTP: %v", err)
	}

	// 3. Verify OTP -> should return JWT token
	verifyPayload := map[string]string{
		"phone_number": "0712345678",
		"code":         code,
	}
	verifyBody, _ := json.Marshal(verifyPayload)
	verifyReq := httptest.NewRequest(http.MethodPost, "/auth/verify-otp", bytes.NewReader(verifyBody))
	verifyRec := httptest.NewRecorder()
	handler.VerifyOTP(verifyRec, verifyReq)

	if verifyRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on verify OTP, got %d: %s", verifyRec.Code, verifyRec.Body.String())
	}

	var verifyRes struct {
		Token  string           `json:"token"`
		Claims *auth.AuthClaims `json:"claims"`
	}
	if err := json.NewDecoder(verifyRec.Body).Decode(&verifyRes); err != nil {
		t.Fatalf("failed to decode verify response: %v", err)
	}

	if verifyRes.Token == "" || verifyRes.Claims.Role != "doctor" {
		t.Fatalf("unexpected verify response: %+v", verifyRes)
	}

	// 4. Test GetCurrentUser with claims in context
	meReq := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	ctx := auth.SetClaims(meReq.Context(), verifyRes.Claims)
	meReq = meReq.WithContext(ctx)
	meRec := httptest.NewRecorder()
	handler.GetCurrentUser(meRec, meReq)

	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on /auth/me, got %d", meRec.Code)
	}
}

