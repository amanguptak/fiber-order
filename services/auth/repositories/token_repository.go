package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	apperrors "github.com/amanguptak/fiber-api/errors"
	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])

}

func hashIP(ip string) string {
	hash := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(hash[:])
}

type tokenRepo struct {
	db *gorm.DB
}

func NewTokenRepository(db *gorm.DB) TokenRepository {
	return &tokenRepo{db: db}
}

func (r *tokenRepo) StoreRefreshToken(ctx context.Context,userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error {
	refreshToken := models.RefreshToken{
		UserID:         userID,
		TokenHash:      HashToken(token),
		ExpiresAt:      expiresAt,
		UserAgent:      metadata.UserAgent,
		IPAddress:      hashIP(metadata.IPAddress),
		DeviceID:       metadata.DeviceID,
		AbsoluteExpiry: time.Now().Add(30 * 24 * time.Hour),
	}

	// return helpers.DB().Create(&refreshToken).Error

	return r.db.WithContext(ctx).Create(&refreshToken).Error
}

func (r *tokenRepo) RevokeRefreshToken(ctx context.Context,token string) error {
	hash := HashToken(token)

	return r.db.WithContext(ctx).Model(&models.RefreshToken{}).Where("token_hash = ?", hash).Update("is_revoked", true).Error

}

func (r *tokenRepo) RotateRefreshToken(ctx context.Context,oldTokenString string) (string, string, error) {

	tx := r.db.WithContext(ctx).Begin()

	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	var dbToken models.RefreshToken
	hash := HashToken(oldTokenString)

	if err := tx.Where("token_hash = ?", hash).First(&dbToken).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", "", apperrors.ErrNotFound
		}
		return "", "", err
	}

	//rolling expiry

	if time.Now().After(dbToken.ExpiresAt) {
		tx.Rollback()
		return "", "", fmt.Errorf("token has expired")
	}

	if time.Now().After(dbToken.AbsoluteExpiry) {
		tx.Rollback()

		return "", "", fmt.Errorf("session expired after 30 days please login again")
	}

	// if one token is compramised than revoked all tokens of that user
	if dbToken.IsRevoked {
		tx.Model(&models.RefreshToken{}).Where("user_id=?", dbToken.UserID).Update("is_revoked", true)
		tx.Commit()
		return "", "", fmt.Errorf("token reuse detected")
	}

	dbToken.IsRevoked = true

	if err := tx.Save(&dbToken).Error; err != nil {
		tx.Rollback()
		return "", "", err
	}

	//  Generate NEW Access Token (7 mins)
	newAccessToken, err := helpers.GenerateAccessToken(dbToken.UserID.String())
	if err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Generate NEW Refresh Token (7 days)
	newRefreshToken, err := helpers.GenerateRandomString(32)
	if err != nil {
		tx.Rollback()
		return "", "", err
	}

	newDbToken := models.RefreshToken{
		UserID:         dbToken.UserID,
		TokenHash:      HashToken(newRefreshToken),
		ExpiresAt:      time.Now().Add(7 * 24 * time.Hour),
		UserAgent:      dbToken.UserAgent,
		IPAddress:      dbToken.IPAddress,
		DeviceID:       dbToken.DeviceID,
		AbsoluteExpiry: dbToken.AbsoluteExpiry,
	}
	if err := tx.Create(&newDbToken).Error; err != nil {
		tx.Rollback()
		return "", "", err
	}
	if err := tx.Commit().Error; err != nil {
		log.Printf("while commiting transaction in rotateRefreshToken: %v", err)
		return "", "", err
	}
	return newAccessToken, newRefreshToken, nil
}

func (r *tokenRepo) GetUserSessions(ctx context.Context,userID uuid.UUID) ([]models.RefreshToken, error) {
	var sessions []models.RefreshToken

	  err := r.db.WithContext(ctx).Where("user_id = ? AND is_revoked = false", userID).Order("last_used_at DESC").Find(&sessions).Error
	return sessions, err
}

func (r *tokenRepo) RevokeSession(ctx context.Context,tokenID uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&models.RefreshToken{}).Where("id = ?", tokenID).Update("is_revoked", true).Error
}

/// ********** explaination of above function line by line  in token_repository.md---------



