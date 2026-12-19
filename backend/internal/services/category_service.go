package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"snow/backend/db/sqlc"
)

var validCategoryTypes = map[string]struct{}{
	"ingreso": {},
	"gasto":   {},
}

type CategoryService struct {
	queries sqlc.Querier
}

type CreateCategoryInput struct {
	UserID       uuid.UUID
	Name         string
	Type         string
	ParentID     uuid.NullUUID
	IsAntExpense bool
}

type UpdateCategoryInput struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Name         string
	Type         string
	ParentID     uuid.NullUUID
	IsAntExpense bool
}

func NewCategoryService(queries sqlc.Querier) *CategoryService {
	return &CategoryService{queries: queries}
}

func (s *CategoryService) Create(ctx context.Context, input CreateCategoryInput) (sqlc.Category, error) {
	name := strings.TrimSpace(input.Name)
	catType := strings.ToLower(strings.TrimSpace(input.Type))

	if name == "" {
		return sqlc.Category{}, validationError("category name is required")
	}
	if _, ok := validCategoryTypes[catType]; !ok {
		return sqlc.Category{}, validationError("invalid category type: must be ingreso or gasto")
	}
	if catType == "ingreso" && input.IsAntExpense {
		return sqlc.Category{}, validationError("is_ant_expense can only be true for gasto categories")
	}

	if input.ParentID.Valid {
		parent, err := s.queries.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
			ID:     input.ParentID.UUID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return sqlc.Category{}, validationError("parent category not found")
			}
			return sqlc.Category{}, fmt.Errorf("get parent category: %w", err)
		}
		if parent.Type != catType {
			return sqlc.Category{}, validationError("parent category must have the same type")
		}
	}

	cat, err := s.queries.CreateCategory(ctx, sqlc.CreateCategoryParams{
		UserID:       input.UserID,
		Name:         name,
		Type:         catType,
		ParentID:     input.ParentID,
		IsAntExpense: input.IsAntExpense,
	})
	if err != nil {
		return sqlc.Category{}, fmt.Errorf("create category: %w", err)
	}

	return cat, nil
}

func (s *CategoryService) GetByID(ctx context.Context, userID, categoryID uuid.UUID) (sqlc.Category, error) {
	cat, err := s.queries.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
		ID:     categoryID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Category{}, ErrNotFound
		}
		return sqlc.Category{}, fmt.Errorf("get category: %w", err)
	}
	return cat, nil
}

func (s *CategoryService) List(ctx context.Context, userID uuid.UUID, categoryType string) ([]sqlc.Category, error) {
	params := sqlc.ListCategoriesByUserParams{
		UserID: userID,
	}
	if t := strings.ToLower(strings.TrimSpace(categoryType)); t != "" {
		if _, ok := validCategoryTypes[t]; !ok {
			return nil, validationError("invalid category type filter: must be ingreso or gasto")
		}
		params.Type = pgtype.Text{String: t, Valid: true}
	}

	categories, err := s.queries.ListCategoriesByUser(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	return categories, nil
}

func (s *CategoryService) Update(ctx context.Context, input UpdateCategoryInput) (sqlc.Category, error) {
	name := strings.TrimSpace(input.Name)
	catType := strings.ToLower(strings.TrimSpace(input.Type))

	if name == "" {
		return sqlc.Category{}, validationError("category name is required")
	}
	if _, ok := validCategoryTypes[catType]; !ok {
		return sqlc.Category{}, validationError("invalid category type: must be ingreso or gasto")
	}
	if catType == "ingreso" && input.IsAntExpense {
		return sqlc.Category{}, validationError("is_ant_expense can only be true for gasto categories")
	}

	if input.ParentID.Valid {
		if input.ParentID.UUID == input.ID {
			return sqlc.Category{}, validationError("category cannot be its own parent")
		}
		parent, err := s.queries.GetCategoryByID(ctx, sqlc.GetCategoryByIDParams{
			ID:     input.ParentID.UUID,
			UserID: input.UserID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return sqlc.Category{}, validationError("parent category not found")
			}
			return sqlc.Category{}, fmt.Errorf("get parent category: %w", err)
		}
		if parent.Type != catType {
			return sqlc.Category{}, validationError("parent category must have the same type")
		}
	}

	updated, err := s.queries.UpdateCategory(ctx, sqlc.UpdateCategoryParams{
		ID:           input.ID,
		UserID:       input.UserID,
		Name:         name,
		Type:         catType,
		ParentID:     input.ParentID,
		IsAntExpense: input.IsAntExpense,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Category{}, ErrNotFound
		}
		return sqlc.Category{}, fmt.Errorf("update category: %w", err)
	}
	return updated, nil
}

func (s *CategoryService) Delete(ctx context.Context, userID, categoryID uuid.UUID) error {
	rows, err := s.queries.DeleteCategory(ctx, sqlc.DeleteCategoryParams{
		ID:     categoryID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
