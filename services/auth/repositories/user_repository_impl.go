package repositories

import (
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

func (r *userRepo) Create(user *models.User) error {
	err := r.db.Create(user).Error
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

func (r *userRepo) FindByEmail(email string) (*models.User, error) {
	var user models.User
	err := r.db.Where("email = ?", email).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrNotFound
	}
	return &user, err
}

func (r *userRepo) FindById(id string) (*models.User, error) {
	var user models.User
	err := r.db.Where("id = ?", id).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrNotFound
	}
	return &user, err
}

func (r *userRepo) List() ([]models.User, error) {
	var users []models.User

	err := r.db.Find(&users).Error
	return users, err
}

func (r *userRepo) Update(user *models.User) error {
	return r.db.Save(user).Error
}

func (r *userRepo) Delete(user *models.User) error {
	return r.db.Delete(user).Error
}

func (r *userRepo) FindByGoogleID(googleID string) (*models.User, error) {
	var user models.User
	err := r.db.Where("google_id = ?", googleID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.ErrNotFound
	}

	return &user, err
}
