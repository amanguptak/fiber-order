# Reset Password Implementation Guide (Auth Service)

## Overview
This document guides the implementation of the **Reset Password** endpoint in the **Auth Service**. It follows the **"Single Topic, Multiple Event Types"** pattern for Kafka messaging.

## Architecture Flow

```
┌──────┐        ┌──────────────┐        ┌──────────────┐
│ User │───────>│ Auth Service │───────>│ Kafka Broker │
└──────┘  POST  │              │Publish │(user.events) │
        /reset  └──────────────┘        └──────────────┘
                       │
                  1. Verify Token (Redis)
                  2. Update Pass (PG)
                  3. Delete Token (Redis)
                  4. Publish "PASSWORD_RESET"
```

---

## Step 0: Configuration Update

### File: `services/auth/.env`
Update your topic configuration to be generic.

```env
KAFKA_USER_TOPIC=user.events
```

---

## Step 1: Add DTOs

### 1A. Request DTO
**File:** `services/auth/dtos/auth_dto.go`

```go
type ResetPasswordRequest struct {
	Token       string `json:"token" validate:"required"`
	NewPassword string `json:"newPassword" validate:"required,min=6,max=128"`
}
```

### 1B. Event DTO (New)
**File:** `services/auth/dtos/user_event_dto.go`

```go
type UserPasswordResetEvent struct {
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	EventType string    `json:"event_type"` // Crucial for single-topic routing
	Timestamp time.Time `json:"timestamp"`
}
```

---

## Step 2: Update Repository Interface

### File: `services/auth/repositories/interfaces.go`

```go
type EventRepository interface {
	PublishUserRegistered(user *models.User) error
	PublishForgotPassword(user *models.User, resetToken string) error
	PublishPasswordReset(user *models.User) error // New Method
	Close() error
}

type ResetTokenRepository interface {
	StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error
	VerifyResetToken(token string) (uuid.UUID, error)
	DeleteResetToken(token string) error // Ensure this exists
}
```

---

## Step 3: Implement Token Use & Deletion

### File: `services/auth/repositories/redis_token_repository.go`

```go
// 1. Verify Token
func (r *RedisTokenRepository) VerifyResetToken(token string) (uuid.UUID, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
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

// 2. Delete Token (Prevent Reuse)
func (r *RedisTokenRepository) DeleteResetToken(token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tokenHash := ResetHashToken(token)
	key := fmt.Sprintf("user_reset:%s", tokenHash)

	if err := r.Client.Del(ctx, key).Err(); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("redis delete timed out: %w", err)
		}
		return err
	}
	return nil
}
```

---

## Step 4: Implement Event Publisher

### File: `services/auth/repositories/event_repositories_imp.go`

```go
func (r *KafkaEventRepository) PublishPasswordReset(user *models.User) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	event := dtos.UserPasswordResetEvent{
		UserID:    user.ID.String(),
		Email:     user.Email,
		Name:      user.FirstName + " " + user.LastName,
		EventType: "PASSWORD_RESET", // Explicit EventType
		Timestamp: time.Now(),
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}

	return r.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(user.ID.String()),
		Value: payload,
	})
}
```

---

## Step 5: Implement ResetHandler

### File: `services/auth/handlers/auth.go`

```go
func (h *AuthHandler) ResetPassword(c *fiber.Ctx) error {
	var data dtos.ResetPasswordRequest
	
	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid JSON"})
	}

	// Use package-level validator
	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// 1. Verify Token
	userID, err := h.ResetRepo.VerifyResetToken(data.Token)
	if err != nil {
		// Log error internally, return generic error to user
		log.Printf("Token verification failed: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid or expired reset token"})
	}

	// 2. Hash New Password
	hashedPw, err := bcrypt.GenerateFromPassword([]byte(data.NewPassword), 12)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Processing failed"})
	}

	// 3. Update User
	user, err := h.UserRepo.FindById(userID.String())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Processing failed"})
	}
	user.Password = hashedPw
	
	if err := h.UserRepo.Update(user); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to update password"})
	}

	// 4. Delete Token (Best Practice)
	// We log the error but do not fail the request because the critical action (password update) succeeded.
	if err := h.ResetRepo.DeleteResetToken(data.Token); err != nil {
		log.Printf("Warning: Failed to delete reset token after password reset: %v", err)
	}

	// 5. Async Notification
	go func(u models.User) {
		h.EventRepo.PublishPasswordReset(&u)
	}(*user)

	return c.JSON(fiber.Map{"message": "Password reset successfully"})
}
```

---

## Step 6: Route Registration

### File: `services/auth/routes/routes.go`

```go
app.Post("/api/reset-password", authHandler.ResetPassword)
```
