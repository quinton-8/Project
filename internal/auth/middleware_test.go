package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAuthMiddlewareAndRequireRole(t *testing.T) {
	jwtMgr := NewJWTManager("secret-key", 1*time.Hour)

	// Create tokens for different roles
	doctorToken, _ := jwtMgr.SignToken(AuthClaims{
		UserID: "doc-1",
		Phone:  "+254711001122",
		Role:   "doctor",
	})

	patientToken, _ := jwtMgr.SignToken(AuthClaims{
		UserID: "patient-1",
		Phone:  "+254722334455",
		Role:   "patient",
	})

	// Protected handler for doctors only
	protectedDoctorHandler := RequireRole(jwtMgr, "doctor", "admin")(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("doctor area"))
	})

	// 1. Unauthenticated Request -> 401 Unauthorized
	reqUnauth := httptest.NewRequest(http.MethodGet, "/doctors/queue", nil)
	recUnauth := httptest.NewRecorder()
	protectedDoctorHandler(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized for unauth request, got %d", recUnauth.Code)
	}

	// 2. Patient Request -> 403 Forbidden
	reqPatient := httptest.NewRequest(http.MethodGet, "/doctors/queue", nil)
	reqPatient.Header.Set("Authorization", "Bearer "+patientToken)
	recPatient := httptest.NewRecorder()
	protectedDoctorHandler(recPatient, reqPatient)
	if recPatient.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for patient accessing doctor area, got %d", recPatient.Code)
	}

	// 3. Doctor Request -> 200 OK
	reqDoc := httptest.NewRequest(http.MethodGet, "/doctors/queue", nil)
	reqDoc.Header.Set("Authorization", "Bearer "+doctorToken)
	recDoc := httptest.NewRecorder()
	protectedDoctorHandler(recDoc, reqDoc)
	if recDoc.Code != http.StatusOK {
		t.Errorf("expected 200 OK for doctor accessing doctor area, got %d", recDoc.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter(3, 100*time.Millisecond)

	dummyHandler := rl.LimitHandler(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/auth/request-otp", nil)
		req.RemoteAddr = "192.168.1.100:12345"
		rec := httptest.NewRecorder()
		dummyHandler(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("expected 200 on request %d, got %d", i+1, rec.Code)
		}
	}

	// 4th request should be 429 Too Many Requests
	reqBlocked := httptest.NewRequest(http.MethodPost, "/auth/request-otp", nil)
	reqBlocked.RemoteAddr = "192.168.1.100:12345"
	recBlocked := httptest.NewRecorder()
	dummyHandler(recBlocked, reqBlocked)
	if recBlocked.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 Too Many Requests, got %d", recBlocked.Code)
	}

	// Verify security headers
	if recBlocked.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing security header X-Content-Type-Options")
	}
	if recBlocked.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("missing security header X-Frame-Options")
	}
}
