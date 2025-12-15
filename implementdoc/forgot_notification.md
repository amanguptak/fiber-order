# Forgot Password Feature - Notification Service (Consumer)

This document outlines the changes required in the **Notification Service** to listen for the "Forgot Password" event and send the email.

We strict follow **Clean Architecture**.

---

## 🛠️ Step-by-Step Implementation

### Step 1: Define DTO (`services/notification/dtos/forgot_password_dto.go`)
We define the structure of the JSON message coming from Kafka.

```go
package dtos

type UserForgotPasswordEventDTO struct {
	Email      string `json:"email"`
	Name       string `json:"name"`
	ResetToken string `json:"reset_token"`
	ResetLink  string `json:"reset_link"`
}
```

### Step 2: Update Repository Interface (`services/notification/repositories/interfaces.go`)
Contract: The email sender must know how to send a reset email.

```go
type EmailRepository interface {
    SendWelcomeEmail(toEmail string, name string) error
    
    // [NEW] SendPasswordResetEmail sends the recovery link
    SendPasswordResetEmail(toEmail string, resetLink string) error
}
```

### Step 3: Implement AWS Logic (`services/notification/repositories/email_repository.go`)

```go
func (r *AwsEmailRepository) SendPasswordResetEmail(toEmail string, resetLink string) error {
    subject := "Reset Your Password"
    body := fmt.Sprintf("Click here to reset your password: %s\n\nThis link expires in 15 minutes.", resetLink)

    input := &sesv2.SendEmailInput{
        FromEmailAddress: aws.String(r.senderEmail),
        Destination: &types.Destination{
            ToAddresses: []string{toEmail},
        },
        Content: &types.EmailContent{
            Simple: &types.Message{
                Subject: &types.Content{Data: aws.String(subject)},
                Body: &types.Body{
                    Text: &types.Content{Data: aws.String(body)},
                },
            },
        },
    }

    _, err := r.client.SendEmail(context.TODO(), input)
    if err != nil {
        log.Printf("❌ AWS Error (Forgot Password): %v", err)
        return err
    }
    log.Printf("✅ Reset Email Sent to %s", toEmail)
    return nil
}
```

### Step 4: Update Handler Logic (`services/notification/handlers/event_handler.go`)
We need to handle the new message type.

**Challenge:** If both events come on the same topic (`auth.events`), we simply unmarshal. If they come on different topics, we need to ensure our reader subscribes to it.
**Assumption:** For this guide, we assume we are reusing the existing `user.registered` topic OR effectively listening to the `user.forgot_password` topic.

If we use a **Single Consumer** for multiple topics:

```go
// In handlers/event_handler.go

func (h *EventHandler) Start(ctx context.Context) {
    for {
        m, err := h.reader.ReadMessage(ctx)
        // ... err check ...

        // Switch based on Topic Name? 
        // Or try to unmarshal into different structs?
        // Or use a Header to distinguish?
        
        // SIMPLE APPROACH for now: 
        // We will try to unmarshal into the ForgotPassword struct if needed, 
        // or assumes separate Readers for separate topics.
        
        // RECOMMENDATION: Create a NEW, separate handler for Forgot Password 
        // inside `main.go` and run it in a separate Goroutine.
        // This keeps code clean and isolated.
    }
}
```

**Cleanest Approach:** Create `ForgotPasswordHandler` separate from `EventHandler`.

**New File:** `services/notification/handlers/forgot_password_handler.go`

```go
package handlers

import (
    "context"
    "encoding/json"
    "log"
    "github.com/segmentio/kafka-go"
    "github.com/amanguptak/services/notification/repositories"
    "github.com/amanguptak/services/notification/dtos"
)

type ForgotPasswordHandler struct {
    emailRepo repositories.EmailRepository
    reader    *kafka.Reader
}

func NewForgotPasswordHandler(repo repositories.EmailRepository, brokerUrl string) *ForgotPasswordHandler {
    r := kafka.NewReader(kafka.ReaderConfig{
        Brokers: []string{brokerUrl},
        Topic:   "user.forgot_password", // Listening to the specific topic
        GroupID: "notification-service-forgot",
    })
    return &ForgotPasswordHandler{emailRepo: repo, reader: r}
}

func (h *ForgotPasswordHandler) Start(ctx context.Context) {
    log.Println("👂 Listening for Forgot Password events...")
    for {
        m, err := h.reader.ReadMessage(ctx)
        if err != nil {
            log.Printf("Read error: %v", err)
            break
        }

        var event dtos.UserForgotPasswordEventDTO
        if err := json.Unmarshal(m.Value, &event); err != nil {
            continue
        }

        h.emailRepo.SendPasswordResetEmail(event.Email, event.ResetLink)
    }
}
```

### Step 5: Wire it up in Main (`services/notification/main.go`)

```go
func main() {
    cfg := config.LoadConfig()
    emailRepo := repositories.NewAwsEmailRepository(cfg)

    // Handler 1: User Registered
    regHandler := handlers.NewEventHandler(emailRepo, cfg.KafkaBroker)
    
    // Handler 2: Forgot Password
    forgotHandler := handlers.NewForgotPasswordHandler(emailRepo, cfg.KafkaBroker)

    // Run both in parallel
    go regHandler.Start(context.Background())
    forgotHandler.Start(context.Background()) // Blocking call keeps main alive
}
```
