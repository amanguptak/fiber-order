package dtos

type UserRegisteredEvent struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	
}

type UserForgotPasswordEvent struct {
    Email      string `json:"email"`
    Name       string `json:"name"`
    ResetToken string `json:"reset_token"`
    ResetLink  string `json:"reset_link"` // Helpful pre-built link
}