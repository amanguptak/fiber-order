package repositories

import (
	"context"
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	"github.com/amanguptak/fiber-api/models"
	"github.com/google/uuid"
)

type UserRepository interface {
	Create(user *models.User) error
	FindByEmail(email string) (*models.User, error)
	FindById(id string) (*models.User, error)
	List() ([]models.User, error)
	Update(user *models.User) error
	Delete(user *models.User) error
	FindByGoogleID(googleID string) (*models.User, error)
}

type TokenRepository interface {
	StoreRefreshToken(userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error
	RotateRefreshToken(oldToken string) (string, string, error)
	RevokeRefreshToken(token string) error
	GetUserSessions(userID uuid.UUID) ([]models.RefreshToken, error)
	RevokeSession(tokenID uuid.UUID) error
}

type EventRepository interface {
	PublishUserRegistered(user *models.User) error
	PublishForgotPassword(user *models.User, resetToken string) error
	PublishPasswordReset(user *models.User) error
	Close() error
}

type CacheRepository interface {
	StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error
	VerifyResetToken(token string) (uuid.UUID, error)
	DeleteResetToken(token string) error

	// for google oauth
	 StoreOauthState(ctx context.Context, state string, ttl time.Duration) error
	VerifyOauthState(ctx context.Context , state string) (bool, error)
}
