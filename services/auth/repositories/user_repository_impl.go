package repositories

import (
	"context"
	"errors"
	"strings"

	apperrors "github.com/amanguptak/fiber-api/errors"
	"github.com/amanguptak/fiber-api/models"
	"gorm.io/gorm"
)

type userRepo struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepo{db: db}
}

func (r *userRepo) Create(ctx context.Context, user *models.User) error {
	err := r.db.WithContext(ctx).Create(user).Error
	if err != nil {
		// Check for unique constraint violation (duplicate email)
		if strings.Contains(err.Error(), "UNIQUE constraint") ||
			strings.Contains(err.Error(), "duplicate key") {
			return apperrors.ErrDuplicate
		}
		// Return other errors as-is
		return err
	}
	return nil
}

func (r *userRepo) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrNotFound
	}
	return &user, err
}

func (r *userRepo) FindById(ctx context.Context, id string) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrNotFound
	}
	return &user, err
}

func (r *userRepo) List(ctx context.Context) ([]models.User, error) {
	var users []models.User

	err := r.db.WithContext(ctx).Find(&users).Error
	return users, err
}

func (r *userRepo) Update(ctx context.Context,user *models.User) error {
	return r.db.WithContext(ctx).Save(user).Error
}

func (r *userRepo) Delete(ctx context.Context,user *models.User) error {
	return r.db.WithContext(ctx).Delete(user).Error
}

func (r *userRepo) FindByGoogleID(ctx context.Context,googleID string) (*models.User, error) {
	var user models.User
	 err := r.db.WithContext(ctx).Where("google_id = ?", googleID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrNotFound
	}

	return &user, err
}
