package services

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"snow/backend/db/sqlc"
	"snow/backend/internal/auth"
)

type AuthService struct {
	queries      sqlc.Querier
	tokenManager *auth.TokenManager
}

type RegisterInput struct {
	Email           string
	Password        string
	Name            string
	DefaultCurrency string
}

type LoginInput struct {
	Email    string
	Password string
}

type AuthResult struct {
	Token string
	User  UserProfile
}

type UserProfile struct {
	ID              uuid.UUID `json:"id"`
	Email           string    `json:"email"`
	Name            string    `json:"name"`
	DefaultCurrency string    `json:"default_currency"`
}

func NewAuthService(queries sqlc.Querier, tokenManager *auth.TokenManager) *AuthService {
	return &AuthService{
		queries:      queries,
		tokenManager: tokenManager,
	}
}

func (s *AuthService) Register(ctx context.Context, input RegisterInput) (AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if _, err := mail.ParseAddress(email); err != nil {
		return AuthResult{}, validationError("invalid email format")
	}

	if len(input.Password) < 8 {
		return AuthResult{}, validationError("password must be at least 8 characters long")
	}

	defaultCurrency := strings.ToUpper(strings.TrimSpace(input.DefaultCurrency))
	if defaultCurrency == "" {
		defaultCurrency = "USD"
	}

	passwordHash, err := auth.HashPassword(input.Password)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.queries.CreateUser(ctx, sqlc.CreateUserParams{
		Email:           email,
		PasswordHash:    passwordHash,
		Name:            strings.TrimSpace(input.Name),
		DefaultCurrency: defaultCurrency,
	})
	if err != nil {
		if isPGErrorCode(err, pgCodeUniqueViolation) {
			return AuthResult{}, fmt.Errorf("%w: email already registered", ErrConflict)
		}
		if isPGErrorCode(err, pgCodeForeignKeyViolation) {
			return AuthResult{}, validationError("unsupported default_currency: %s", defaultCurrency)
		}
		return AuthResult{}, fmt.Errorf("create user: %w", err)
	}

	token, err := s.tokenManager.Generate(user.ID, user.Email)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}

	return AuthResult{
		Token: token,
		User:  toUserProfile(user),
	}, nil
}

func (s *AuthService) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" || input.Password == "" {
		return AuthResult{}, ErrInvalidCredentials
	}

	user, err := s.queries.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, fmt.Errorf("get user by email: %w", err)
	}

	if err := auth.CheckPassword(user.PasswordHash, input.Password); err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}

	token, err := s.tokenManager.Generate(user.ID, user.Email)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}

	return AuthResult{
		Token: token,
		User:  toUserProfile(user),
	}, nil
}

func (s *AuthService) GetProfile(ctx context.Context, userID uuid.UUID) (UserProfile, error) {
	user, err := s.queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserProfile{}, ErrNotFound
		}
		return UserProfile{}, fmt.Errorf("get user by id: %w", err)
	}
	return toUserProfile(user), nil
}

func toUserProfile(u sqlc.User) UserProfile {
	return UserProfile{
		ID:              u.ID,
		Email:           u.Email,
		Name:            u.Name,
		DefaultCurrency: u.DefaultCurrency,
	}
}
