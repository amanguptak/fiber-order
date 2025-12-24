package repositories

import (
	"context"

	"github.com/amanguptak/services/product/models"
	"github.com/google/uuid"
)

type ThemeRepository interface {
	Create(ctx context.Context , theme *models.Theme) error
	GetByID(ctx context.Context,id uuid.UUID)(*models.Theme,error)
	List(ctx context.Context, category string, isPremium *bool, limit, offset int) ([]*models.Theme, int64, error)
	Update(ctx context.Context, theme *models.Theme) error
	Delete(ctx context.Context, id uuid.UUID) error

}