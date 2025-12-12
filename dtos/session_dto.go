package dtos

import (
	"time"

	"github.com/google/uuid"
)

type SessionResponse struct {
	ID         uuid.UUID `json:"id"`
	DeviceInfo string    `json:"device_info"`
	Location   string    `json:"location"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	IsCurrent  bool      `json:"is_current"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type TokenMetadata struct {
	UserAgent string
	IPAddress string
	DeviceID  string
}
