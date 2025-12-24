# 🏁 Context Propagation Guide: Notification Service (Production-Ready)

This document provides the **100% literal and exhaustive** replacement list for implementing systemic `context.Context` propagation across the Notification Service.

> [!IMPORTANT]
> **GOAL**: Transition from "Context Blindness" (using `context.TODO()`) to full lifecycle management.
> **RESULT**: Graceful shutdowns, strict AWS network SLAs, and observability.

---

## 📂 1. Repository Interface
### [repositories/interfaces.go](file:///c:/Projects/golang/go-fiber/services/notification/repositories/interfaces.go)

#### 🔴 Before
```go
package repositories

type EmailRepository interface {
	SendWelcomeEmail(toEmail string, name string) error
	SendResetLink(to string, name string, link string) error
	SendPasswordChanged(to string, name string) error
}
```

#### 🟢 After
```go
package repositories

import "context" // 🔍 OPERATION: Import standard context package.

type EmailRepository interface {
	// 💡 MECHANISM: All methods now accept 'ctx' as the first argument.
	// 💡 ADVANTAGE: Allows callers (handlers) to enforce timeouts and cancellation.
	SendWelcomeEmail(ctx context.Context, toEmail string, name string) error
	SendResetLink(ctx context.Context, to string, name string, link string) error
	SendPasswordChanged(ctx context.Context, to string, name string) error
}
```

---

## 📂 2. AWS Email Repository Implementation
### [repositories/email_repository.go](file:///c:/Projects/golang/go-fiber/services/notification/repositories/email_repository.go)

#### 🔴 Before (Partial: SendWelcomeEmail)
```go
func (r *AwsEmailRepository) SendWelcomeEmail(toEmail string, name string) error {
    // ... input construction ...
    _, err := r.client.SendEmail(context.TODO(), input) // ❌ RISK: context.TODO() is a placeholder.
    if err != nil { ... }
    return nil
}
```

#### 🟢 After (Full Replacement)
```go
func (r *AwsEmailRepository) SendWelcomeEmail(ctx context.Context, toEmail string, name string) error {
	// 🔍 OPERATION: Input setup for AWS SES V2.
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(r.senderEmail),
		Destination: &types.Destination{
			ToAddresses: []string{toEmail},
		},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{Data: aws.String("Welcome to KanjiSan!")},
				Body: &types.Body{
					Text: &types.Content{
						Data: aws.String(fmt.Sprintf("Hello %s,\n\nWelcome on board!", name)),
					},
				},
			},
		},
	}

	// 🟢 WITH CONTEXT: Apply a strict 10s timeout to this specific network call.
	// 💡 WHY: AWS SES might experience latency or networking issues.
	// ⚠️ RISK (NO CONTEXT): Without a timeout, this call could hang for minutes, blocking your background worker.
	// ❌ CONSEQUENCE: "Consumer Lag" - Kafka messages pile up, and new users never get welcome emails.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// 💡 ADVANTAGE: We pass 'ctx' to the AWS SDK. If 10s pass, the SDK kills the connection.
	_, err := r.client.SendEmail(ctx, input)
	if err != nil {
		log.Printf("Aws Error:%v", err)
		return err
	}
	log.Printf("Email sent to %s", toEmail)
	return nil
}

// 🟢 AFTER PATTERN (SendResetLink)
func (r *AwsEmailRepository) SendResetLink(ctx context.Context, toEmail string, name string, link string) error {
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(r.senderEmail),
		Destination: &types.Destination{ToAddresses: []string{toEmail}},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{Data: aws.String("Reset Your Password")},
				Body: &types.Body{
					Text: &types.Content{
						Data: aws.String(fmt.Sprintf("Hello %s, \n\nClick here: %s", name, link)),
					},
				},
			},
		},
	}

	// 🔍 OPERATION: 10s Network Guard.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	_, err := r.client.SendEmail(ctx, input)
	if err != nil {
		log.Printf("Aws Error sending Reset Link: %v", err)
		return err
	}
	log.Printf("Reset Link email sent to %s", toEmail)
	return nil
}

// 🟢 AFTER PATTERN (SendPasswordChanged)
func (r *AwsEmailRepository) SendPasswordChanged(ctx context.Context, toEmail string, name string) error {
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(r.senderEmail),
		Destination: &types.Destination{ToAddresses: []string{toEmail}},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{Data: aws.String("Password changed Successfully")},
				Body: &types.Body{
					Text: &types.Content{
						Data: aws.String(fmt.Sprintf("Hello %s,\n\nYour password was changed.", name)),
					},
				},
			},
		},
	}

	// 🔍 OPERATION: 10s Network Guard.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	_, err := r.client.SendEmail(ctx, input)
	if err != nil {
		return err
	}
	log.Printf("Password change confirmation sent to %s", toEmail)
	return nil
}
```

---

## 📂 3. Kafka Event Handler
### [handlers/event_handler.go](file:///c:/Projects/golang/go-fiber/services/notification/handlers/event_handler.go)

#### 🔴 Before
```go
func (h *EventHandler) Start(ctx context.Context) {
    for {
        m, err := h.reader.ReadMessage(ctx)
        // ... switch ...
        case "USER_REGISTERED":
            h.emailRepo.SendWelcomeEmail(event.Email, event.Name) // ❌ RISK: No context passed.
    }
}
```

#### 🟢 After
```go
func (h *EventHandler) Start(ctx context.Context) {
	log.Println("...Listening for events on topic: user.events...")
	for {
		// 🔍 OPERATION: Wait for a message from Kafka.
		// 💡 MECHANISM: If the main program stops (SIGTERM), 'ctx' is cancelled, and ReadMessage returns error.
		// 💡 ADVANTAGE: Graceful Shutdown. The loop exits cleanly.
		m, err := h.reader.ReadMessage(ctx)
		if err != nil {
			log.Printf("Read error: %v", err)
			break
		}

		func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("CRITICAL:Panic recovered handling message offset %d: %v", m.Offset, r)
				}
			}()

			var eventMap map[string]interface{}
			if err := json.Unmarshal(m.Value, &eventMap); err != nil {
				log.Printf("Skipping invalid JSON: %v", err)
				return
			}

			eventType, ok := eventMap["event_type"].(string)
			if !ok { return }

			switch eventType {
			case "USER_REGISTERED":
				var event dtos.UserRegisteredEventDTO
				json.Unmarshal(m.Value, &event)
				// 🟢 WITH CONTEXT: Pass the active Kafka context down.
				// 💡 MECHANISM: Allows repository to nest its own timeout.
				h.emailRepo.SendWelcomeEmail(ctx, event.Email, event.Name)

			case "FORGOT_PASSWORD":
				var event dtos.UserForgotPasswordEvent
				json.Unmarshal(m.Value, &event)
				// 🟢 WITH CONTEXT: Pass active context.
				h.emailRepo.SendResetLink(ctx, event.Email, event.Name, event.ResetLink)

			case "PASSWORD_RESET":
				var event dtos.UserPasswordResetEvent
				json.Unmarshal(m.Value, &event)
				// 🟢 WITH CONTEXT: Pass active context.
				h.emailRepo.SendPasswordChanged(ctx, event.Email, event.Name)

			default:
				log.Printf("Warning: Unknown event type: %s", eventType)
			}
		}()
	}
}
```
