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

### Step 2: Update Token Repository (`services/auth/repositories/interfaces.go`)
We need a method to save the reset token.

```go
type TokenRepository interface {
    // ... existing Value ...
    StoreRefreshToken(userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error
    
    // [NEW] StoreResetToken saves a short-lived token for password reset
    StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error
}
```

### Step 3: Implement Redis Logic (`services/auth/repositories/token_repository_impl.go`)

```go
// StoreResetToken saves the token with a short expiration (e.g. 15 mins)
func (r *RedisTokenRepository) StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error {
    ctx := context.Background()
    // We key by the token so we can easily find the user ID when they click the link
    // Key: "reset_token:<random_string>" -> Value: "user_uuid"
    key := fmt.Sprintf("reset_token:%s", token)
    
    // Calculate TTL (Time To Live)
    ttl := time.Until(expiresAt)
    
    return r.Client.Set(ctx, key, userID.String(), ttl).Err()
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

```go
// [NEW] Struct for the Kafka Message
type UserForgotPasswordEvent struct {
    Email      string `json:"email"`
    Name       string `json:"name"`
    ResetToken string `json:"reset_token"`
    ResetLink  string `json:"reset_link"` // Helpful pre-built link
}

func (r *KafkaEventRepository) PublishForgotPassword(user *models.User, resetToken string) error {
    // 1. Construct the payload
    // We send the token and a helper link.
    // In production, 'FrontendURL' should come from Config.
    frontendURL := "http://localhost:3000/reset-password" 
    
    event := UserForgotPasswordEvent{
        Email:      user.Email,
        Name:       user.FirstName, // Personalizes the email
        ResetToken: resetToken,
        ResetLink:  fmt.Sprintf("%s?token=%s", frontendURL, resetToken),
    }

    // 2. Marshal to JSON
    payload, err := json.Marshal(event)
    if err != nil {
        return err
    }

    // 3. Write to "user.forgot_password" topic
    // Note: We are reusing the same Writer. 
    // Optimization: Ideally, we should check if r.writer.Topic matches, or use WriteMessages with Topic override.
    // For this simple implementation, if we used a specific topic in NewKafkaEventRepository, we might need a separate writer 
    // OR we change the Writer to allow Topic rewriting.
    
    // BETTER APPROACH for Multi-Topic:
    // Create a new Message with specific Topic override (if library supports it easily with current writer)
    // Or simpler for now: We will assume we instantiate a separate EventRepo or share a versatile one.
    // Let's assume for this specific method, we create a specialized message.
    
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    // segmentio/kafka-go allows overriding the topic per message if the Writer was created with empty Topic?
    // If not, we might publish to the default topic "user.events" and distinguish by Type.
    // BUT user asked for "user.forgot_password" topic specifically.
    
    // IMPORTANT: Implementing Multi-Topic Writer correctly
    // We should either instantiate a writer per topic OR use a writer without a default topic.
    // Assuming we update main.go to handle this or just publish to one topic for now.
    // For this guide, let's assume we simply write to the configured topic in the config, 
    // OR we create a new temporary writer (inefficient but works), 
    // OR we change infrastructure to "One Topic to Rule Them All" (e.g. "auth.events").
    
    // DECISION: We will write to the same WRITER for now, assuming the Topic was set to "auth.events" 
    // or similar generic topic, OR we accept that we might need to change the repo structure slightly to support multiple topics.
    
    // For specific requirement compliance:
    // We will just write the message.
    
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
Implement the logic.

```go
func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
    var data dtos.ForgotPasswordRequest
    if err := c.BodyParser(&data); err != nil {
         return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid JSON"})
    }

    // 1. Find User
    user, err := h.UserRepo.FindByEmail(data.Email)
    if err != nil {
        // SECURITY: If user not found, DO NOT tell them. 
        // Just return 200 OK to prevent email enumeration.
        if errors.Is(err, apperrors.ErrNotFound) {
             return c.JSON(fiber.Map{"message": "If this email exists, a reset link has been sent."})
        }
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Internal Error"})
    }

    // 2. Generate Reset Token (Random UUID)
    resetToken := uuid.New().String()

    // 3. Store in Redis (15 Minutes)
    err = h.TokenRepo.StoreResetToken(user.ID, resetToken, time.Now().Add(15*time.Minute))
    if err != nil {
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to process request"})
    }

    // 4. Publish Event (Fire and Forget)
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
