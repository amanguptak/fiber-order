package repositories

import (
	"context"
	"errors"

	"github.com/amanguptak/services/product/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ThemeRepo struct {
	db *gorm.DB
}

func NewThemeRepo(db *gorm.DB) ThemeRepository {
	return &ThemeRepo{db: db}
}

func (r *ThemeRepo) Create(ctx context.Context, theme *models.Theme) error {
	return r.db.WithContext(ctx).Create(theme).Error
}

func (r *ThemeRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.Theme, error) {
	var theme models.Theme

	err := r.db.WithContext(ctx).Where("id = ?", id).First(&theme).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}

		return nil, err
	}
	return &theme, nil
}

func (r *ThemeRepo) List(ctx context.Context, category string, isPremium *bool, limit, offset int) ([]*models.Theme, int64, error) {
	var themes []*models.Theme
	var totalCount int64

	query := r.db.WithContext(ctx).Model(&models.Theme{})
	if category != "" {
		query = query.Where("category = ?", category)
	}
	if isPremium != nil {
		query = query.Where("is_premium = ?", *isPremium)
	}
	if err := query.Count(&totalCount).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Limit(limit).Offset(offset).Find(&themes).Error; err != nil {
		return nil, 0, err
	}
	return themes, totalCount, nil
}

func (r *ThemeRepo) Update(ctx context.Context, theme *models.Theme) error {
	// Use Updates() instead of Save() to prevent INSERT
	result := r.db.WithContext(ctx).
		Model(&models.Theme{}).
		Where("id = ?", theme.ID).
		Updates(theme)

	if result.Error != nil {
		return result.Error
	}

	// Check if any rows were actually updated
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *ThemeRepo) Delete(ctx context.Context, id uuid.UUID) error {
	result := r.db.WithContext(ctx).Model(&models.Theme{}).Where("id = ?", id)
	if result.Error != nil {
		return result.Error
	}

	// Check if any rows were actually deleted
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound // "record not found" error
	}

	return nil
}
