package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/quinton-8/project/internal/sms"
)

// AuthClaims holds the authenticated user credentials embedded in JWT
type AuthClaims struct {
	UserID string `json:"user_id"`
	Phone  string `json:"phone"`
	Role   string `json:"role"` // "patient", "doctor", "admin"
	Iat    int64  `json:"iat"`
	Exp    int64  `json:"exp"`
}

// OTPEntry holds temporary OTP state
type OTPEntry struct {
	Phone     string
	Code      string
	Role      string
	UserID    string
	Attempts  int
	ExpiresAt time.Time
}

// OTPManager manages phone verification codes
type OTPManager struct {
	mu      sync.Mutex
	entries map[string]OTPEntry
	ttl     time.Duration
}

// NewOTPManager creates an in-memory OTP manager
func NewOTPManager(ttl time.Duration) *OTPManager {
	if ttl == 0 {
		ttl = 5 * time.Minute
	}
	return &OTPManager{
		entries: make(map[string]OTPEntry),
		ttl:     ttl,
	}
}

// GenerateOTP creates a 6-digit numeric OTP and stores it
func (m *OTPManager) GenerateOTP(phone, role, userID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	normalizedPhone, err := sms.NormalizeKenyanPhone(phone)
	if err != nil {
		return "", err
	}

	// Generate 6-digit numeric code
	nBig, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", nBig.Int64()+100000)

	if userID == "" {
		userID = fmt.Sprintf("user-%d", time.Now().UnixNano())
	}
	if role == "" {
		role = "patient"
	}

	m.entries[normalizedPhone] = OTPEntry{
		Phone:     normalizedPhone,
		Code:      code,
		Role:      role,
		UserID:    userID,
		Attempts:  0,
		ExpiresAt: time.Now().Add(m.ttl),
	}

	return code, nil
}

// VerifyOTP checks if code is valid and not expired
func (m *OTPManager) VerifyOTP(phone, code string) (*AuthClaims, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	normalizedPhone, err := sms.NormalizeKenyanPhone(phone)
	if err != nil {
		return nil, err
	}

	entry, exists := m.entries[normalizedPhone]
	if !exists {
		return nil, errors.New("no OTP requested for this phone number")
	}

	if time.Now().After(entry.ExpiresAt) {
		delete(m.entries, normalizedPhone)
		return nil, errors.New("OTP has expired. Please request a new one")
	}

	entry.Attempts++
	if entry.Attempts > 3 {
		delete(m.entries, normalizedPhone)
		return nil, errors.New("too many failed attempts. Please request a new OTP")
	}
	m.entries[normalizedPhone] = entry

	if strings.TrimSpace(entry.Code) != strings.TrimSpace(code) {
		return nil, errors.New("invalid OTP code")
	}

	// Successful verification -> clear OTP and return claims
	delete(m.entries, normalizedPhone)

	now := time.Now()
	return &AuthClaims{
		UserID: entry.UserID,
		Phone:  entry.Phone,
		Role:   entry.Role,
		Iat:    now.Unix(),
		Exp:    now.Add(24 * 7 * time.Hour).Unix(), // 7 days validity
	}, nil
}

// JWTManager signs and verifies HS256 JSON Web Tokens
type JWTManager struct {
	secretKey []byte
	tokenTTL  time.Duration
}

// NewJWTManager initializes JWT manager with signing key
func NewJWTManager(secretKey string, tokenTTL time.Duration) *JWTManager {
	if secretKey == "" {
		secretKey = "taifacare-default-jwt-secret-key-for-pediatric-safety"
	}
	if tokenTTL == 0 {
		tokenTTL = 24 * 7 * time.Hour // 7 days default
	}
	return &JWTManager{
		secretKey: []byte(secretKey),
		tokenTTL:  tokenTTL,
	}
}

// SignToken generates a signed HS256 JWT
func (j *JWTManager) SignToken(claims AuthClaims) (string, error) {
	if claims.Iat == 0 {
		claims.Iat = time.Now().Unix()
	}
	if claims.Exp == 0 {
		claims.Exp = time.Now().Add(j.tokenTTL).Unix()
	}

	header := map[string]string{
		"alg": "HS256",
		"typ": "JWT",
	}

	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", err
	}

	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
	claimsB64 := base64.RawURLEncoding.EncodeToString(claimsJSON)

	unsignedToken := headerB64 + "." + claimsB64

	h := hmac.New(sha256.New, j.secretKey)
	h.Write([]byte(unsignedToken))
	sig := base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	return unsignedToken + "." + sig, nil
}

// VerifyToken validates JWT signature and expiration
func (j *JWTManager) VerifyToken(tokenString string) (*AuthClaims, error) {
	parts := strings.Split(tokenString, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed JWT token")
	}

	unsignedToken := parts[0] + "." + parts[1]
	providedSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("invalid signature encoding")
	}

	// Verify HMAC-SHA256 signature
	h := hmac.New(sha256.New, j.secretKey)
	h.Write([]byte(unsignedToken))
	expectedSig := h.Sum(nil)

	if !hmac.Equal(providedSig, expectedSig) {
		return nil, errors.New("invalid token signature")
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid claims encoding")
	}

	var claims AuthClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return nil, fmt.Errorf("failed to parse claims: %w", err)
	}

	if time.Now().Unix() > claims.Exp {
		return nil, errors.New("token has expired")
	}

	return &claims, nil
}
