package repositories

import (
	"context"
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	"github.com/amanguptak/fiber-api/models"
	"github.com/google/uuid"
)

type UserRepository interface {
	Create(ctx context.Context, user *models.User) error
	FindByEmail(ctx context.Context, email string) (*models.User, error)
	FindById(ctx context.Context, id string) (*models.User, error)
	List(ctx context.Context) ([]models.User, error)
	Update(ctx context.Context, user *models.User) error
	Delete(ctx context.Context, user *models.User) error
	FindByGoogleID(ctx context.Context, googleID string) (*models.User, error)
}

type TokenRepository interface {
	StoreRefreshToken(ctx context.Context,userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error
	RotateRefreshToken(ctx context.Context,oldToken string) (string, string, error)
	RevokeRefreshToken(ctx context.Context,token string) error
	GetUserSessions(ctx context.Context,userID uuid.UUID) ([]models.RefreshToken, error)
	RevokeSession(ctx context.Context,tokenID uuid.UUID) error
}

type EventRepository interface {
	PublishUserRegistered(ctx context.Context,user *models.User) error
	PublishForgotPassword(ctx context.Context,user *models.User, resetToken string) error
	PublishPasswordReset(ctx context.Context,user *models.User) error
	Close() error
}

type CacheRepository interface {
	StoreResetToken(ctx context.Context,userID uuid.UUID, token string, expiresAt time.Time) error
	VerifyResetToken(ctx context.Context,token string) (uuid.UUID, error)
	DeleteResetToken(ctx context.Context,token string) error

	// for google oauth
	StoreOauthState(ctx context.Context, state string, ttl time.Duration) error
	VerifyOauthState(ctx context.Context , state string) (bool, error)
}
