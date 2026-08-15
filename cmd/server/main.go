package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/handlers"
	"github.com/quinton-8/project/internal/worker"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: No .env file found. Relying on system environment variables.")
	}
	fmt.Println("Starting Taifa Care Server...")

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "taifacare.db"
	}

	// Initialize persistent SQL database
	store, err := database.NewSQLStore(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer store.Close()

	// Initialize handlers with the store
	appHandlers := handlers.NewAppHandler(store)

	mux := http.NewServeMux()

	// Core / Discovery Routes
	mux.HandleFunc("GET /", appHandlers.HealthCheck)
	mux.HandleFunc("GET /doctors", appHandlers.GetDoctors)
	mux.HandleFunc("GET /hospitals/nearest", appHandlers.GetNearestHospitals)
	mux.HandleFunc("GET /doctors/smart-match", appHandlers.SmartMatchDoctors)

	// Provider & Pharmacy Onboarding (Sprint 2)
	mux.HandleFunc("POST /doctors/enroll", appHandlers.EnrollDoctor)
	mux.HandleFunc("PUT /doctors/availability", appHandlers.UpdateDoctorAvailability)
	mux.HandleFunc("PUT /doctors/profile", appHandlers.UpdateDoctorProfile)
	mux.HandleFunc("POST /pharmacies", appHandlers.RegisterPharmacy)
	mux.HandleFunc("GET /pharmacies/nearest", appHandlers.GetNearestPharmacies)

	// Client Onboarding & Saved Locations (Sprint 2)
	mux.HandleFunc("POST /clients/register", appHandlers.RegisterClient)
	mux.HandleFunc("PUT /clients/pickup-point", appHandlers.UpdateClientPickupPoint)

	// Dynamic Queue Management & Congestion Metrics (Sprint 3)
	mux.HandleFunc("PATCH /doctors/queue", appHandlers.AdjustDoctorQueue)
	mux.HandleFunc("POST /doctors/walk-in", appHandlers.RegisterWalkInPatient)
	mux.HandleFunc("GET /doctors/congestion", appHandlers.GetDoctorCongestion)
	mux.HandleFunc("GET /hospitals/congestion", appHandlers.GetHospitalCongestion)

	// Waitlist Management & Spot Reallocation (Sprint 3)
	mux.HandleFunc("POST /waitlist/join", appHandlers.JoinWaitlist)
	mux.HandleFunc("GET /waitlist", appHandlers.GetDoctorWaitlist)

	// Appointment Routes
	mux.HandleFunc("POST /appointments/book", appHandlers.BookAppointment)
	mux.HandleFunc("POST /appointments/confirm", appHandlers.ConfirmAppointment)
	mux.HandleFunc("POST /appointments/cancel", appHandlers.CancelAppointment)

	// AI Recommendation Route
	mux.HandleFunc("GET /ai/recommend", appHandlers.AIRecommendDoctors)

	// START THE BACKGROUND WORKER
	go worker.StartReminderJob(store)

	log.Println("Server running on port 8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
