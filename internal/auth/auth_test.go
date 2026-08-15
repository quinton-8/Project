package auth

import (
	"testing"
	"time"
)

func TestOTPGenerationAndVerification(t *testing.T) {
	otpMgr := NewOTPManager(2 * time.Minute)

	phone := "0712345678"
	code, err := otpMgr.GenerateOTP(phone, "patient", "client-101")
	if err != nil {
		t.Fatalf("failed to generate OTP: %v", err)
	}

	if len(code) != 6 {
		t.Errorf("expected 6-digit OTP code, got %s", code)
	}

	// Verify with wrong code -> should fail
	_, err = otpMgr.VerifyOTP(phone, "000000")
	if err == nil {
		t.Error("expected failure on incorrect OTP code")
	}

	// Verify with correct code -> should succeed
	claims, err := otpMgr.VerifyOTP(phone, code)
	if err != nil {
		t.Fatalf("expected success with correct OTP code, got: %v", err)
	}

	if claims.Phone != "+254712345678" || claims.Role != "patient" || claims.UserID != "client-101" {
		t.Errorf("unexpected claims: %+v", claims)
	}

	// Verify again -> should fail because OTP was consumed
	_, err = otpMgr.VerifyOTP(phone, code)
	if err == nil {
		t.Error("expected failure after OTP is already consumed")
	}
}

func TestOTPExpiration(t *testing.T) {
	otpMgr := NewOTPManager(10 * time.Millisecond)

	phone := "0722001122"
	code, err := otpMgr.GenerateOTP(phone, "doctor", "doc-1")
	if err != nil {
		t.Fatalf("failed to generate OTP: %v", err)
	}

	time.Sleep(20 * time.Millisecond)

	_, err = otpMgr.VerifyOTP(phone, code)
	if err == nil {
		t.Error("expected error for expired OTP")
	}
}

func TestJWTSigningAndVerification(t *testing.T) {
	jwtMgr := NewJWTManager("test-super-secret-key-1234567890", 1*time.Hour)

	claims := AuthClaims{
		UserID: "doc-1",
		Phone:  "+254712345678",
		Role:   "doctor",
	}

	token, err := jwtMgr.SignToken(claims)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}

	if token == "" {
		t.Fatal("expected non-empty JWT token string")
	}

	// Verify valid token
	verified, err := jwtMgr.VerifyToken(token)
	if err != nil {
		t.Fatalf("failed to verify token: %v", err)
	}

	if verified.UserID != "doc-1" || verified.Role != "doctor" {
		t.Errorf("unexpected verified claims: %+v", verified)
	}

	// Verify tampered token fails
	tampered := token + "tampered"
	_, err = jwtMgr.VerifyToken(tampered)
	if err == nil {
		t.Error("expected error on tampered token")
	}
}

func TestJWTExpiredToken(t *testing.T) {
	jwtMgr := NewJWTManager("test-key", 1*time.Hour)

	claims := AuthClaims{
		UserID: "patient-1",
		Phone:  "+254799887766",
		Role:   "patient",
		Exp:    time.Now().Add(-5 * time.Second).Unix(), // Expired 5 seconds ago
	}

	token, err := jwtMgr.SignToken(claims)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}

	_, err = jwtMgr.VerifyToken(token)
	if err == nil {
		t.Error("expected error for expired JWT token")
	}
}
