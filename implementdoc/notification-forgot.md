# Notification Service Implementation Guide (Forgot & Reset Password)

## Overview
This document guides the upgrade of the Notification Service.
**Goal:** Enable "Single Topic, Multi-Event" processing (`user.events`) for Password Reset flow.
**Standard:** Production-Ready, Panic-Safe, Memory-Safe.

---

## 1. Visual Architecture

```mermaid
sequenceDiagram
    participant K as Kafka Broker (user.events)
    participant C as Consumer (Notification Svc)
    participant E as Email Service

    Note over K, C: Topic: user.events

    K->>C: {"event_type": "...", ...}
    
    C->>C: 🛡️ Panic Recovery (defer recover)
    C->>C: 🔍 Inspect "event_type"
    
    alt USER_REGISTERED (Update)
        C->>E: SendWelcomeEmail
    else FORGOT_PASSWORD (New)
        C->>E: SendResetLink
    else PASSWORD_RESET (New)
        C->>E: SendPasswordChanged
    end
```

---

## 2. DTO Changes (CRITICAL UPDATE)

### File: `services/notification/dtos/user_event_dto.go`

**Context:**
The current `UserRegisteredEventDTO` is **missing** the `EventType` field. We need to normalize all events to have this field to support our routing logic.

### Step A: Update Existing Struct
**Action:** Add `EventType` to the existing struct so it can be routed correctly.

```go
package dtos

import "time" // <--- [CRITICAL ADDITION] Required for the new 'UserPasswordResetEvent' struct

// [UPDATE EXISTING] 
// We add EventType here so the new switch-case logic can handle legacy "Welcome" events consistently.
type UserRegisteredEventDTO struct {
	UserID    string `json:"user_id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	EventType string `json:"event_type"` // <--- [ADD THIS] Distincts this event from others
}
```

### Step B: Append New Structs
**Action:** Add the DTOs for the new password flow to the **same file** (do not delete the old one).

```go
// [ADD NEW] - For "Forgot Password" flow
// This matches the payload sent by Auth Service when user requests a reset.
type UserForgotPasswordEvent struct {
	Email      string `json:"email"`
	Name       string `json:"name"`
	ResetToken string `json:"reset_token"`
	ResetLink  string `json:"reset_link"` // Pre-generated link for convenience
	EventType  string `json:"event_type"` // Value: "FORGOT_PASSWORD"
}

// [ADD NEW] - For "Password Reset" flow
// This matches payload sent when password is successfully changed.
type UserPasswordResetEvent struct {
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	EventType string    `json:"event_type"` // Value: "PASSWORD_RESET"
	Timestamp time.Time `json:"timestamp"`  // When the change happened
}
```

---

## 3. Event Handler Logic (The "Brain")

### File: `services/notification/handlers/event_handler.go`

**Critical Config Change:**
Change `Topic: "user.registered"` to `Topic: "user.events"`.

**Logic Replacement:**
Replace the `Start` loop with this production-ready version.

```go
func (h *EventHandler) Start(ctx context.Context) {
    // LOGGING: Confirm startup and topic to aid debugging in logs.
    log.Println("...Listening for events on topic: user.events...")
    
    for {
        // BLOCKING CALL: The Reader waits here until a new message arrives from Kafka.
        // It respects the 'ctx' cancellation (e.g., on app shutdown).
        m, err := h.reader.ReadMessage(ctx)
        if err != nil { 
            // If the connection breaks or context is cancelled, log and exit the loop.
            log.Printf("Reader Error (Stopping Consumer): %v", err)
            break 
        }

        // 🛡️ PANIC RECOVERY WRAPPER 
        // WHY: We wrap message processing in an anonymous function with 'defer recover()'.
        // REASON: If this specific message is malformed or causes a Nil Pointer Panic,
        // we capture it here. This ensures the main 'for' loop continues running
        // and one bad message doesn't crash the entire Notification Service.
        func() {
            defer func() {
                if r := recover(); r != nil {
                     log.Printf("CRITICAL: Panic recovered handling message offset %d: %v", m.Offset, r)
                }
            }()

            // ─────────────────────────────────────────────────────────────────
            // STEP 1: INSPECT "event_type"
            // ─────────────────────────────────────────────────────────────────
            // WHY: We don't know which struct to use yet. We unmarshal into 
            // a generic map first to safely "peek" at the "event_type" field.
            var eventMap map[string]interface{}
            if err := json.Unmarshal(m.Value, &eventMap); err != nil {
                // If JSON is totally broken, we log and skip. Retrying won't fix bad JSON.
                log.Printf("Skipping invalid JSON: %v", err)
                return
            }

            // Safely assert that event_type is a string.
            // If missing, 'ok' will be false.
            eventType, ok := eventMap["event_type"].(string)
            if !ok {
               log.Printf("Warning: Message missing 'event_type' field - skipping")
               return 
            }

            // ─────────────────────────────────────────────────────────────────
            // STEP 2: ROUTE BASED ON TYPE (Dynamic Dispatch)
            // ─────────────────────────────────────────────────────────────────
            switch eventType {
            
            case "USER_REGISTERED":
                // 1. Declare the specific DTO
                var event dtos.UserRegisteredEventDTO
                // 2. Unmarshal again into the STRONGLY TYPED struct
                // This ensures we get specific fields for this event type.
                json.Unmarshal(m.Value, &event)
                // 3. Call the specific repository method
                h.emailRepo.SendWelcomeEmail(event.Email, event.Name)

            case "FORGOT_PASSWORD":
                // Handle the Reset Link request
                var event dtos.UserForgotPasswordEvent
                json.Unmarshal(m.Value, &event)
                // ACTION: Send the email with the reset link
                h.emailRepo.SendResetLink(event.Email, event.Name, event.ResetLink)

            case "PASSWORD_RESET":
                // Handle the Success Notification
                var event dtos.UserPasswordResetEvent
                json.Unmarshal(m.Value, &event)
                // ACTION: Send the security alert
                h.emailRepo.SendPasswordChanged(event.Email, event.Name)

            default:
                // FALLBACK: Log unknown events.
                // This allows the Auth service to add new events in the future
                // without breaking this service (Forward Compatibility).
                log.Printf("Warning: Unknown event type: %s", eventType)
            }
        }()
    }
}
```

---

## 4. Repository Updates (Interface & Implementation)

### Part A: Update Interface
**File:** `services/notification/repositories/email_repository.go`

```go
// EmailRepository definition
// We add two new methods to support the Forgot/Reset flow.
type EmailRepository interface {
    SendWelcomeEmail(to string, name string) error
    
    // [ADD NEW] - Sends the email containing the magic link
    SendResetLink(to string, name string, link string) error
    
    // [ADD NEW] - Sends the security notification after password change
    SendPasswordChanged(to string, name string) error
}
```

### Part B: Update AWS Implementation (CRITICAL)
**File:** `services/notification/repositories/aws_email_repository.go` (or similar implementation file)

**Action:** You must implement the methods defined in the interface using the AWS SDK, otherwise the code won't compile due to missing methods.

```go
// [ADD NEW METHOD]
// Implementation for sending the Reset Link via AWS SES
func (r *AwsEmailRepository) SendResetLink(toEmail string, name string, link string) error {
    // 1. Construct the SES V2 Input Object
    input := &sesv2.SendEmailInput{
        FromEmailAddress: aws.String(r.senderEmail), // Validated Sender ID
        Destination: &types.Destination{
            ToAddresses: []string{toEmail}, // Target User
        },
        Content: &types.EmailContent{
            Simple: &types.Message{
                Subject: &types.Content{
                    Data: aws.String("Reset Your Password"), // Email Subject
                },
                Body: &types.Body{
                    Text: &types.Content{
                        // 2. Format the Email Body
                        // We inject the Name and Link into the string.
                        Data: aws.String(fmt.Sprintf(
                            "Hello %s,\n\nClick here to reset your password: %s\n\nLink expires in 15 minutes.",
                            name, link,
                        )),
                    },
                },
            },
        },
    }

    // 3. Execute the SendEmail call to AWS
    // context.TODO() is used as the interface does not currently accept a Context argument.
    _, err := r.client.SendEmail(context.TODO(), input)
    if err != nil {
        log.Printf("Aws Error sending Reset Link: %v", err)
        return err
    }
    return nil
}

// [ADD NEW METHOD]
// Implementation for sending Password Changed Confirmation
func (r *AwsEmailRepository) SendPasswordChanged(toEmail string, name string) error {
    // 1. Construct the SES V2 Input Object
    input := &sesv2.SendEmailInput{
        FromEmailAddress: aws.String(r.senderEmail),
        Destination: &types.Destination{
            ToAddresses: []string{toEmail},
        },
        Content: &types.EmailContent{
            Simple: &types.Message{
                Subject: &types.Content{
                    Data: aws.String("Password Changed Successfully"),
                },
                Body: &types.Body{
                    Text: &types.Content{
                        // 2. Format the Email Body
                        // Security alert message found to be effective in reducing account takeovers.
                        Data: aws.String(fmt.Sprintf(
                            "Hello %s,\n\nYour password was successfully changed.\nIf this wasn't you, contact support immediately.",
                            name,
                        )),
                    },
                },
            },
        },
    }

    // 3. Execute the SendEmail call
    _, err := r.client.SendEmail(context.TODO(), input)
    if err != nil {
        log.Printf("Aws Error sending Password Changed alert: %v", err)
        return err
    }
    return nil
}
```

---

## 5. Summary of Required Code Changes

1.  **DTOs**: Add `import "time"` and new structs to `user_event_dto.go` to support new payloads.
2.  **Handler**: Update `Start` loop in `event_handler.go` with **Dynamic Routing** (Switch-Case) and **Panic Recovery**.
3.  **Config**: Update the Topic string to `user.events` so we listen to the correct Kafka stream.
4.  **Interface**: Update `EmailRepository` to include the `SendResetLink` and `SendPasswordChanged` signatures.
5.  **Implementation**: Add the actual AWS SES logic in `aws_email_repository.go` to send the emails.
