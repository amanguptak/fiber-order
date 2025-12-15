# Forgot Password Feature - Auth Service (Producer)

This document outlines the changes required in the **Auth Service** to support the "Forgot Password" feature.

We strictly follow **Clean Architecture**:
`Handler` -> `Service/Repo` -> `Infra (Redis/Kafka)`

---

## 🏗️ Architectural Flow

1.  **User** requests password reset (POST `/forgot-password`).
2.  **Auth Handler** checks if user exists.
3.  **Token Repo (Redis)** stores a secure, random 6-digit code or UUID (TTL: 15 mins).
4.  **Event Repo (Kafka)** publishes `user.forgot_password` event.
5.  **Response** returns 200 OK (Security: Always return OK to prevent Email Enumeration).

---

## 🛠️ Step-by-Step Implementation

### Step 1: Define DTO (`services/auth/dtos/auth_dto.go`)
Add the request structure.

```go
package dtos

// ForgotPasswordRequest matches the JSON body from the frontend
type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email"`
}
```

### Step 2: Create New Interface (`services/auth/repositories/interfaces.go`)
We create a **New** interface. We do NOT touch the existing `TokenRepository` (which is for Postgres).

```go
// ResetTokenRepository handles ephemeral tokens (Redis)
type ResetTokenRepository interface {
    StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error
}
```

### Step 3: Implement Redis Logic (`services/auth/repositories/redis_token_repository.go`)
**Create this NEW file.**

```go
package repositories

import (
    "context"
    "fmt"
    "time"
    "github.com/google/uuid"
    "github.com/redis/go-redis/v9"
)

// RedisTokenRepository implements ResetTokenRepository
type RedisTokenRepository struct {
    Client *redis.Client
}

func NewRedisTokenRepository(client *redis.Client) ResetTokenRepository {
    return &RedisTokenRepository{Client: client}
}

// StoreResetToken saves the token with a short expiration (e.g. 15 mins)
func (r *RedisTokenRepository) StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error {
    ctx := context.Background()
    // Key: "reset_token:<random_uuid>" -> Value: "user_uuid"
    key := fmt.Sprintf("reset_token:%s", token)
    
    ttl := time.Until(expiresAt)
    
    return r.Client.Set(ctx, key, userID.String(), ttl).Err()
}
```

### Step 3.5: Update Handler Factory (`services/auth/handlers/auth.go`)
You need to inject this new repository.

```go
type AuthHandler struct {
    UserRepo      repositories.UserRepository
    TokenRepo     repositories.TokenRepository
    EventRepo     repositories.EventRepository
    ResetRepo     repositories.ResetTokenRepository // <--- NEW DEPENDENCY
}

func NewAuthHandler(u repositories.UserRepository, t repositories.TokenRepository, e repositories.EventRepository, r repositories.ResetTokenRepository) *AuthHandler {
    return &AuthHandler{
        UserRepo:  u,
        TokenRepo: t,
        EventRepo: e,
        ResetRepo: r,
    }
}
```

### Step 4: Update Event Repository (`services/auth/repositories/interfaces.go`)
We need a method to publish the event.

```go
type EventRepository interface {
    PublishUserRegistered(user *models.User) error
    
    // [NEW] PublishForgotPassword sends the event to Kafka
    PublishForgotPassword(user *models.User, resetToken string) error
    Close() error
}
```

### Step 5: Implement Kafka Logic (`services/auth/repositories/event_repository_impl.go`)

### Step 4.5: Add App Configuration (`services/auth/config/config.go`)
Since we don't have a central config file yet, let's create one to load the Frontend URL.

```go
package config

import "os"

type AppConfig struct {
    FrontendURL string
}

func LoadAppConfig() AppConfig {
    return AppConfig{
        FrontendURL: getEnv("FRONTEND_URL", "http://localhost:3000"),
    }
}

// Helper to read env with fallback
func getEnv(key, fallback string) string {
    if value, exists := os.LookupEnv(key); exists {
        return value
    }
    return fallback
}
```

### Step 5: Implement Kafka Logic (`services/auth/repositories/event_repository_impl.go`)

```go
// [NEW] Struct for the Kafka Message
type UserForgotPasswordEvent struct {
    Email      string `json:"email"`
    Name       string `json:"name"`
    ResetToken string `json:"reset_token"`
    ResetLink  string `json:"reset_link"`
}

func (r *KafkaEventRepository) PublishForgotPassword(user *models.User, resetToken string) error {
    // 1. Get Frontend URL from Config
    cfg := config.LoadAppConfig()
    frontendURL := cfg.FrontendURL
    
    resetLink := fmt.Sprintf("%s/reset-password?token=%s", frontendURL, resetToken)
    
    event := UserForgotPasswordEvent{
        Email:      user.Email,
        Name:       user.FirstName,
        ResetToken: resetToken,
        ResetLink:  resetLink,
    }

    payload, err := json.Marshal(event)
    if err != nil {
        return err
    }

    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    err = r.writer.WriteMessages(ctx, kafka.Message{
        Key:   []byte(user.ID.String()),
        Value: payload,
    })

    if err != nil {
        log.Printf("failed to publish forgot password event: %v", err)
        return err
    }
    
    log.Printf("Published ForgotPassword Event for %s", user.Email)
    return nil
}
```

### Step 6: Update Handler (`services/auth/handlers/auth.go`)
Implement the logic using the **ResetRepo** (Redis).

```go
func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
    var data dtos.ForgotPasswordRequest
    if err := c.BodyParser(&data); err != nil {
         return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid JSON"})
    }

    // [NEW] Validate Input
    validate := validator.New()
    if err := validate.Struct(data); err != nil {
        return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
    }

    // 1. Find User (Postgres)
    user, err := h.UserRepo.FindByEmail(data.Email)
    if err != nil {
        if errors.Is(err, apperrors.ErrNotFound) {
             return c.JSON(fiber.Map{"message": "If this email exists, a reset link has been sent."})
        }
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Internal Error"})
    }

    // 2. Generate Reset Token (Random UUID)
    resetToken := uuid.New().String()

    // 3. Store in Redis (15 Minutes)
    // CORRECT: Use h.ResetRepo, NOT h.TokenRepo
    err = h.ResetRepo.StoreResetToken(user.ID, resetToken, time.Now().Add(15*time.Minute))
    if err != nil {
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to process request"})
    }

    // 4. Publish Event
    go func() {
        err := h.EventRepo.PublishForgotPassword(user, resetToken)
        if err != nil {
            log.Printf("Failed to publish forgot password event: %v", err)
        }
    }()

    // 5. Return Success
    return c.JSON(fiber.Map{
        "message": "If this email exists, a reset link has been sent.",
    })
}
```

### Step 7: Register Route (`services/auth/routes/routes.go`)

```go
auth.Post("/forgot-password", authHandler.ForgotPassword)
```

### Step 8: Update Main Wiring (`services/auth/main.go`)
You must update how `AuthHandler` is initialized to include the new `ResetRepo`.

```go
// ... inside main() function ...

// 1. Ensure Redis is initialized BEFORE creating repositories
if err := config.InitRedis(); err != nil {
    log.Fatal("Failed to initialize Redis:", err)
}
defer config.CloseRedis()

// 2. Initialize Repositories
userRepo := repositories.NewUserRepository(db)
tokenRepo := repositories.NewTokenRepository(db)
eventRepo := repositories.NewKafkaEventRepository(kafkaConfig.BrokerURL, kafkaConfig.Topic)

// [NEW] Initialize Redis Repo
// config.RedisClient is exported from the config package
resetRepo := repositories.NewRedisTokenRepository(config.RedisClient)

// 3. Inject Dependencies (Now includes resetRepo)
authHandler := handlers.NewAuthHandler(userRepo, tokenRepo, eventRepo, resetRepo)
```
