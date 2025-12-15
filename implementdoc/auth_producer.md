# Phase 3 (Part 2): The Auth Service (The Shouting Producer)

We have the **Mailman** (Notification Service) listening. Now we need the **Receptionist** (Auth Service) to actually shout "New User!" when someone registers.

We will follow **Clean Architecture** by adding an `EventRepository`.

---

## 🏗️ Architecture Changes

We are adding a new responsibility to the Auth Service: **Tracking Events**.

**Current Flow:**
`Handler` -> `UserRepository` -> `Postgres`

**New Flow:**
`Handler` -> `UserRepository` -> `Postgres`
          -> `EventRepository` -> `Kafka`

---

## 🛠️ Implementation Steps

### Step 1: Install Kafka Library
Run this in `services/auth` folder (where your `go.mod` is):

```bash
cd services/auth
go get github.com/segmentio/kafka-go
```

### Step 2: Define the Interface (`services/auth/repositories/interfaces.go`)
We modify the existing interface file to add the new contract. This keeps our code decoupled. The Handler doesn't know *how* we publish, just *that* we publish.

```go
package repositories

import (
	"github.com/amanguptak/fiber-api/models"
    // ... other imports
)

// ... existing UserRepository ...
// ... existing TokenRepository ...

// EventRepository defines the methods for publishing domain events.
// Ideally, this should use a DTO, but for simplicity in this phase, 
// we will pass the User model and map it internally.
type EventRepository interface {
	PublishUserRegistered(user *models.User) error
}
```

### Step 3: Implement Kafka Producer (`services/auth/repositories/event_repository_impl.go`)
This file handles the messy details of connecting to Kafka.

```go
package repositories

import (
	"context" // Used for timeouts
	"encoding/json" // Used to convert struct to bytes
	"log" // Standard logger
	"time" // Used to set timeout duration

	"github.com/amanguptak/fiber-api/models" // Import our User model
	"github.com/segmentio/kafka-go" // Import Kafka library
)

// KafkaEventRepository is the concrete implementation of EventRepository.
type KafkaEventRepository struct {
	writer *kafka.Writer // The actual Kafka connection object (acts like a connection pool)
}

// NewKafkaEventRepository initializes a new Kafka writer.
// brokerUrl: The address of the Kafka server (e.g., "localhost:9092")
// topic: The default topic to write to (e.g., "user.registered")
func NewKafkaEventRepository(brokerUrl string, topic string) EventRepository {
	// kafka.Writer is thread-safe and manages connections for us.
	// We configure it to write to a specific broker and topic.
	w := &kafka.Writer{
		Addr:     kafka.TCP(brokerUrl), // Network address
		Topic:    topic,                // Default topic
		Balancer: &kafka.LeastBytes{},  // Algorithm to distribute messages across partitions (Load Balancing)
	}

	// Return the struct pointer as the interface
	return &KafkaEventRepository{writer: w}
}

// UserRegisteredEvent is the JSON structure we send to the outside world.
// It acts as a DTO (Data Transfer Object).
type UserRegisteredEvent struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
}

// PublishUserRegistered takes a user and sends a message to Kafka.
func (r *KafkaEventRepository) PublishUserRegistered(user *models.User) error {
	// 1. Map Model to Event DTO
	// We don't send the password hash or internal flags. Just what's needed.
	event := UserRegisteredEvent{
		UserID: user.ID.String(), // Convert UUID to string
		Email:  user.Email,
		Name:   user.Name, 
	}

	// 2. Serialize to JSON
	// Kafka only understands Bytes. We must convert our struct to []byte.
	payload, err := json.Marshal(event)
	if err != nil {
		return err // Should almost never happen unless struct is invalid
	}

	// 3. Create a Context with Timeout
	// We don't want to block forever if Kafka is down. 
	// If 10 seconds pass, we cancel the operation.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel() // specific cleanup function to release resources

	// 4. Write Message
	// We send the message to Kafka.
	err = r.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(user.ID.String()), // Key ensures ordering. Events for same user go to same partition.
		Value: payload,                  // The actual JSON data
	})

	// 5. Handle Errors
	if err != nil {
		log.Printf("❌ Failed to publish event: %v", err)
		return err // Return error so the handler knows something went wrong
	}

	log.Printf("📢 Published Event: user.registered for %s", user.Email)
	return nil
}
```

### Step 4: Update the Handler (`services/auth/handlers/auth.go`)
We need to inject the `EventRepository` into the handler and use it.

**Changes required:**
1.  Update `AuthHandler` struct.
2.  Update `NewAuthHandler` factory.
3.  Update `Register` method.

```go
package handlers

// ... imports

type AuthHandler struct {
    UserRepo  repositories.UserRepository
    TokenRepo repositories.TokenRepository
    EventRepo repositories.EventRepository // <--- ADD THIS LINE
}

// NewAuthHandler factory function now takes a 3rd argument.
func NewAuthHandler(userRepo repositories.UserRepository, tokenRepo repositories.TokenRepository, eventRepo repositories.EventRepository) *AuthHandler {
    return &AuthHandler{
        UserRepo:  userRepo,
        TokenRepo: tokenRepo,
        EventRepo: eventRepo, // <--- Assign it here
    }
}

// ... Login handler stays the same ...

func (h *AuthHandler) Register(c *fiber.Ctx) error {
    // ... [Validation Logic] ...
    // ... [Password Hashing Logic] ...
    
    // 1. Create User in Postgres (Existing Code)
    // This is the "Source of Truth". If this fails, we stop.
    err := h.UserRepo.Create(&user)
    if err != nil {
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
            "error": "Failed to create user",
        })
    }

    // 2. Publish Event to Kafka (New Code)
    // We launch this is a separate Go Routine ("Fire and Forget").
    // Why? We don't want the User to wait for Kafka if it's slow.
    // The User is created successfully, so we return 201 immediately.
    go func() {
        // Calling the repository method to publish the event.
        publishErr := h.EventRepo.PublishUserRegistered(&user)
        if publishErr != nil {
            // In Production, you might report this to Sentry/NewRelic.
            // For now, we just log it to stdout.
            log.Printf("⚠️ Warning: Failed to publish user_registered event: %v", publishErr)
        }
    }()

    // 3. Return Success Response
    return c.Status(fiber.StatusCreated).JSON(fiber.Map{
        "message": "User registered successfully",
        "user": user,
    })
}
```

### Step 5: Wire It Up (`services/auth/main.go`)
Finally, we update `main.go` to create the event repository and pass it to the handler.

```go
func main() {
    // ... Database Connection Code ...

    // 1. Initialize Postres Repositories (Existing)
    userRepo := repositories.NewUserRepository(db)
    tokenRepo := repositories.NewTokenRepository(db)
    
    // 2. Initialize Kafka Repository (New)
    // We point it to our local Kafka broker and the topic name.
    eventRepo := repositories.NewKafkaEventRepository("localhost:9092", "user.registered")

    // 3. Initialize Handler (Updated)
    // We now pass 3 arguments instead of 2.
    authHandler := handlers.NewAuthHandler(userRepo, tokenRepo, eventRepo)

    // ... Routes and App Start ...
}
```
