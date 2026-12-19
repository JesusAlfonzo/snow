package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("supersecret123")
	if err != nil {
		t.Fatalf("expected no error hashing valid password, got %v", err)
	}
	if hash == "supersecret123" {
		t.Fatal("password hash must not equal plaintext password")
	}

	if err := CheckPassword(hash, "supersecret123"); err != nil {
		t.Fatalf("expected valid password check to succeed, got %v", err)
	}

	if err := CheckPassword(hash, "wrongpassword"); err == nil {
		t.Fatal("expected wrong password check to fail")
	}

	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected short password to fail validation")
	}
}

func TestTokenManager(t *testing.T) {
	tm, err := NewTokenManager("test-secret-key-12345", time.Hour)
	if err != nil {
		t.Fatalf("unexpected error creating TokenManager: %v", err)
	}

	userID := uuid.New()
	email := "user@example.com"

	token, err := tm.Generate(userID, email)
	if err != nil {
		t.Fatalf("unexpected error generating token: %v", err)
	}

	claims, err := tm.Parse(token)
	if err != nil {
		t.Fatalf("unexpected error parsing valid token: %v", err)
	}
	if claims.UserID != userID {
		t.Fatalf("expected userID %s, got %s", userID, claims.UserID)
	}
	if claims.Email != email {
		t.Fatalf("expected email %s, got %s", email, claims.Email)
	}

	otherTM, err := NewTokenManager("different-secret", time.Hour)
	if err != nil {
		t.Fatalf("unexpected error creating other TokenManager: %v", err)
	}
	if _, err := otherTM.Parse(token); err == nil {
		t.Fatal("expected token signed with different secret to fail")
	}
}

func TestAuthMiddleware(t *testing.T) {
	tm, err := NewTokenManager("middleware-secret", time.Hour)
	if err != nil {
		t.Fatalf("unexpected error creating TokenManager: %v", err)
	}

	userID := uuid.New()
	validToken, err := tm.Generate(userID, "tester@example.com")
	if err != nil {
		t.Fatalf("unexpected error generating token: %v", err)
	}

	var capturedUserID uuid.UUID
	protected := Middleware(tm, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := UserIDFromContext(r.Context())
		if !ok {
			t.Error("expected user ID in context")
		}
		capturedUserID = id
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name       string
		authHeader string
		wantStatus int
	}{
		{name: "missing header", authHeader: "", wantStatus: http.StatusUnauthorized},
		{name: "invalid scheme", authHeader: "Basic abc", wantStatus: http.StatusUnauthorized},
		{name: "invalid token", authHeader: "Bearer not-a-jwt", wantStatus: http.StatusUnauthorized},
		{name: "valid bearer token", authHeader: "Bearer " + validToken, wantStatus: http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			rec := httptest.NewRecorder()
			protected.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}
		})
	}

	if capturedUserID != userID {
		t.Fatalf("expected captured userID %s, got %s", userID, capturedUserID)
	}
}
