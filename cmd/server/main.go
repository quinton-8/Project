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
	"github.com/quinton-8/project/internal/auth"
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

	// Initialize Security & Authentication Services (Sprint 6)
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "taifacare-pediatric-safety-jwt-secret-key-2026"
	}
	jwtManager := auth.NewJWTManager(jwtSecret, 7*24*time.Hour)
	otpManager := auth.NewOTPManager(5 * time.Minute)
	rateLimiter := auth.NewRateLimiter(60, 1*time.Minute)

	// Initialize handlers with all injected dependencies
	appHandlers := handlers.NewAppHandlerWithServices(store, smsProvider, paymentService, jwtManager, otpManager, rateLimiter)

	mux := http.NewServeMux()

	// Core / Discovery Routes (Public)
	mux.HandleFunc("GET /health", appHandlers.HealthCheck)
	mux.HandleFunc("GET /doctors", appHandlers.GetDoctors)
	mux.HandleFunc("GET /hospitals/nearest", appHandlers.GetNearestHospitals)
	mux.HandleFunc("GET /doctors/smart-match", appHandlers.SmartMatchDoctors)

	// Static Web Application Frontend (Sprint 7)
	fs := http.FileServer(http.Dir("web/public"))
	mux.Handle("GET /app.css", fs)
	mux.Handle("GET /app.js", fs)
	mux.Handle("GET /doctor.html", fs)
	mux.Handle("GET /doctor.js", fs)
	mux.Handle("GET /qr-generator.html", fs)
	mux.Handle("GET /qr-generator.js", fs)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.ServeFile(w, r, "web/public/index.html")
			return
		}
		fs.ServeHTTP(w, r)
	})

	// Passwordless Phone OTP Authentication & RBAC (Sprint 6)
	mux.HandleFunc("POST /auth/request-otp", rateLimiter.LimitHandler(appHandlers.RequestOTP))
	mux.HandleFunc("POST /auth/verify-otp", appHandlers.VerifyOTP)
	mux.HandleFunc("GET /auth/me", appHandlers.GetCurrentUser)

	// Provider & Pharmacy Onboarding
	mux.HandleFunc("POST /doctors/enroll", auth.RequireRole(jwtManager, "admin")(appHandlers.EnrollDoctor))
	mux.HandleFunc("PUT /doctors/availability", auth.RequireRole(jwtManager, "doctor", "admin")(appHandlers.UpdateDoctorAvailability))
	mux.HandleFunc("PUT /doctors/profile", auth.RequireRole(jwtManager, "doctor", "admin")(appHandlers.UpdateDoctorProfile))
	mux.HandleFunc("POST /pharmacies", appHandlers.RegisterPharmacy)
	mux.HandleFunc("GET /pharmacies/nearest", appHandlers.GetNearestPharmacies)

	// Client Onboarding & Saved Locations
	mux.HandleFunc("POST /clients/register", appHandlers.RegisterClient)
	mux.HandleFunc("PUT /clients/pickup-point", appHandlers.UpdateClientPickupPoint)

	// Dynamic Queue Management & Congestion Metrics
	mux.HandleFunc("PATCH /doctors/queue", auth.RequireRole(jwtManager, "doctor", "admin")(appHandlers.AdjustDoctorQueue))
	mux.HandleFunc("POST /doctors/walk-in", appHandlers.RegisterWalkInPatient)
	mux.HandleFunc("GET /doctors/congestion", appHandlers.GetDoctorCongestion)
	mux.HandleFunc("GET /hospitals/congestion", appHandlers.GetHospitalCongestion)

	// Waitlist Management & Spot Reallocation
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

	// Apply Auth Middleware and Security Headers
	authenticatedHandler := auth.AuthMiddleware(jwtManager)(mux)

	server := &http.Server{
		Addr:    ":" + port,
		Handler: authenticatedHandler,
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
