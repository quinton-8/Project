package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/quinton-8/project/internal/database"
	"github.com/quinton-8/project/internal/handlers"
	"github.com/quinton-8/project/internal/payment"
	"github.com/quinton-8/project/internal/sms"
	"github.com/quinton-8/project/internal/worker"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Notice: No .env file found. Relying on system environment variables.")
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

	// Initialize SMS Provider (Africa's Talking if credentials exist, otherwise Mock Provider)
	var smsProvider sms.SMSProvider
	atAPIKey := os.Getenv("AT_API_KEY")
	atUsername := os.Getenv("AT_USERNAME")
	atSenderID := os.Getenv("AT_SENDER_ID")

	if atAPIKey != "" && atUsername != "" {
		log.Printf("[SMS] Initializing Africa's Talking Provider (Username: %s)\n", atUsername)
		smsProvider = sms.NewAfricasTalkingProvider(atAPIKey, atUsername, atSenderID)
	} else {
		log.Println("[SMS] No Africa's Talking credentials found. Initializing in-memory Mock SMS Provider.")
		smsProvider = sms.NewMockProvider()
	}

	// Initialize M-Pesa Daraja Payment Service
	var paymentService payment.PaymentService
	darajaKey := os.Getenv("DARAJA_CONSUMER_KEY")
	darajaSecret := os.Getenv("DARAJA_CONSUMER_SECRET")
	darajaPasskey := os.Getenv("DARAJA_PASSKEY")
	darajaShortCode := os.Getenv("DARAJA_SHORTCODE")
	darajaCallback := os.Getenv("DARAJA_CALLBACK_URL")
	isSandbox := os.Getenv("DARAJA_ENV") != "production"

	if darajaKey != "" && darajaSecret != "" {
		log.Println("[PAYMENT] Initializing Safaricom Daraja M-Pesa Gateway")
		paymentService = payment.NewDarajaClient(darajaKey, darajaSecret, darajaPasskey, darajaShortCode, darajaCallback, isSandbox)
	} else {
		log.Println("[PAYMENT] No Daraja credentials found. Initializing in-memory Mock Payment Service.")
		paymentService = payment.NewMockPaymentService()
	}

	// Initialize handlers with the store, SMS provider, and Payment service
	appHandlers := handlers.NewAppHandlerWithServices(store, smsProvider, paymentService)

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

	// M-Pesa Daraja Payments (Sprint 5)
	mux.HandleFunc("POST /payments/stkpush", appHandlers.InitiateSTKPush)
	mux.HandleFunc("POST /payments/callback", appHandlers.PaymentCallback)
	mux.HandleFunc("GET /payments/status", appHandlers.GetPaymentStatus)

	// Health Card & Insurance Verification (Sprint 5)
	mux.HandleFunc("POST /insurance/verify", appHandlers.VerifyInsurance)

	// Transport Logistics & Departure Dispatch (Sprint 5)
	mux.HandleFunc("POST /transport/dispatch", appHandlers.DispatchTransport)
	mux.HandleFunc("POST /transport/acknowledge-departure", appHandlers.AcknowledgeDeparture)

	// AI Recommendation Route
	mux.HandleFunc("GET /ai/recommend", appHandlers.AIRecommendDoctors)

	// Application Context with Graceful Shutdown
	appCtx, stopApp := context.WithCancel(context.Background())
	defer stopApp()

	// START THE RESILIENT BACKGROUND WORKER
	go worker.StartReminderJobWithContext(appCtx, store, smsProvider, 1*time.Minute)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	// Server shutdown channel on SIGINT / SIGTERM
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("Server running on port %s\n", port)
		serverErrors <- server.ListenAndServe()
	}()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		log.Fatalf("Server failed to start: %v", err)
	case sig := <-shutdown:
		log.Printf("Received signal %v: shutting down gracefully...\n", sig)
		stopApp() // Signal worker to stop

		ctxTimeout, cancelTimeout := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelTimeout()

		if err := server.Shutdown(ctxTimeout); err != nil {
			log.Printf("Forced shutdown after error: %v\n", err)
			_ = server.Close()
		}
	}
}
