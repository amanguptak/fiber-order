package dtos

type UserRegisteredEventDTO struct{
	UserID string `json:"user_id"`
	Email string `json:"email"`
	Name string `json:"name"`
}