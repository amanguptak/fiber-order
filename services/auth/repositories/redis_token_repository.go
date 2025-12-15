package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type RedisTokenRepository struct {
	Client *redis.Client
}

func NewRedisTokenRepository(client *redis.Client) ResetTokenRepository {
	return &RedisTokenRepository{Client: client}
}

func ResetHashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func (r *RedisTokenRepository) StoreResetToken(
	userID uuid.UUID,
	token string,
	expiresAt time.Time,
) error {

	ctx := context.Background()

	tokenHash := ResetHashToken(token)
	key := fmt.Sprintf("user_reset:%s", tokenHash)

	ttl := time.Until(expiresAt)

	// Store USER ID as value (not the hash again)
	return r.Client.Set(ctx, key, userID.String(), ttl).Err()
}

func (r *RedisTokenRepository) VerifyResetToken(token string) (uuid.UUID,error){
	ctx := context.Background()

	tokenHash := ResetHashToken(token)

	key:= fmt.Sprintf("user_reset:%s",tokenHash)


	userIDstr , err := r.Client.Get(ctx,key).Result()
	if err != nil {
		if err == redis.Nil {
			
			return uuid.Nil, fmt.Errorf("invalid or expired token")
		}
		return uuid.Nil, err
	}
	userID, err := uuid.Parse(userIDstr)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid user ID format in redis: %w", err)
	}
	//  One-time use: delete token after successful verification
	_ = r.Client.Del(ctx, key)
	return userID, nil
	
}