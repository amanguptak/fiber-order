package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type RedisRepository struct {
	Client *redis.Client
}

func NewRedisRepository(client *redis.Client) CacheRepository {
	return &RedisRepository{Client: client}
}

func ResetHashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func (r *RedisRepository) StoreResetToken(
	ctx context.Context,
	userID uuid.UUID,
	token string,
	expiresAt time.Time,
) error {

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()

	tokenHash := ResetHashToken(token)
	key := fmt.Sprintf("user_reset:%s", tokenHash)

	ttl := time.Until(expiresAt)

	// Store USER ID as value (not the hash again)
	return r.Client.Set(ctx, key, userID.String(), ttl).Err()
}

// 1. Verify Token
func (r *RedisRepository) VerifyResetToken(ctx context.Context,token string) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	tokenHash := ResetHashToken(token)
	key := fmt.Sprintf("user_reset:%s", tokenHash)

	userIDStr, err := r.Client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return uuid.Nil, fmt.Errorf("invalid or expired token")
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return uuid.Nil, fmt.Errorf("redis lookup timed out: %w", err)
		}
		return uuid.Nil, fmt.Errorf("redis error: %w", err)
	}

	return uuid.Parse(userIDStr)
}

func (r *RedisRepository) DeleteResetToken(ctx context.Context,token string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tokenHash := ResetHashToken(token)
	key := fmt.Sprintf("user_reset:%s", tokenHash)

	if err := r.Client.Del(ctx, key).Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("redis delete timed out:%w", err)
		}
		return err
	}

	return nil
}


func (r *RedisRepository) StoreOauthState(ctx context.Context ,state string , ttl time.Duration)error{
	
	ctx , cancel := context.WithTimeout(ctx,2*time.Second)
	defer cancel()

	key := fmt.Sprintf("oauth_state:%s",state)
	return r.Client.Set(ctx , key ,"valid",ttl).Err()	
}








func (r *RedisRepository) VerifyOauthState(ctx context.Context,state string)(bool ,error){

	ctx , cancel := context.WithTimeout(ctx,2*time.Second)
	defer cancel()

	key := fmt.Sprintf("oauth_state:%s",state)

	val , err := r.Client.Get(ctx,key).Result()

	if err != nil{
		if err == redis.Nil{
			return false,nil
		}

		return false , fmt.Errorf("redis error during state verification:%w",err)
	}
	
	if err := r.Client.Del(ctx ,key).Err(); err!= nil{
		fmt.Printf("Warning:Failed to delete used OAuth state %s : %w \n",state,err)
	}

	return val == "valid" ,nil
}