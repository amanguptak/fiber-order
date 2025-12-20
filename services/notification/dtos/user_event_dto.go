package dtos

import "time"

type UserRegisteredEventDTO struct {
	UserID    string `json:"user_id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	EventType string `json:"event_type"`
}

type UserForgotPasswordEvent struct {
	Email      string `json:"email"`
	Name       string `json:"name"`
	ResetToken string `json:"reset_token"`
	ResetLink string `json:"reset_link"`
	EventType string `json:"event_type"`
}

type UserPasswordResetEvent struct {
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	EventType string    `json:"event_type"`
	Timestamp time.Time `json:"timestamp"`
}
