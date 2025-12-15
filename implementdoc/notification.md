# Phase 3: The Notification Service (AWS SES Edition)

This guide provides the **Blueprint** for building the Notification Service.

We will strictly follow the **Same Folder Structure** as your Auth Service (`handlers` -> `repositories` -> `dtos`).

---

## 🏗️ Project Structure (Clean Architecture)

```text
services/notification/
├── config/                  # Load Env Vars
│   └── config.go
├── dtos/                    # INPUT: Defines the shape of data coming from Kafka
│   └── user_event_dto.go
├── handlers/                # CONTROLLER: Kafka Consumers
│   └── event_handler.go
├── repositories/            # ADAPTER: External Systems (AWS SES)
│   ├── interfaces.go        # Contract
│   └── email_repository.go  # Implementation
├── main.go                  # Entry Point
└── go.mod
```

---

## 🛠️ Step-by-Step Implementation (Logical Order)

We build from the **Bottom Up** (Dependencies first, then logic).

### Step 1: Initialize Module
First, we create the project and install libraries.
```bash
cd services/notification
go mod init github.com/amanguptak/fiber-order/services/notification
go get github.com/segmentio/kafka-go
go get github.com/aws/aws-sdk-go-v2
go get github.com/aws/aws-sdk-go-v2/config
go get github.com/aws/aws-sdk-go-v2/service/sesv2
```

### Step 2: Define Configuration (`config/config.go`)
We start here because other files need `config.Config`.

```go
package config

import "os" // Import OS package to read environment variables

// Config holds all the settings our app needs to run.
type Config struct {
	KafkaBroker string // Address of the Kafka Server (e.g., "localhost:9092")
	AwsRegion   string // AWS Region (e.g., "us-east-1")
	AwsKey      string // AWS Access Key ID
	AwsSecret   string // AWS Secret Access Key
	SenderEmail string // The "From" address (e.g., "no-reply@myapp.com")
}

// LoadConfig reads env vars and returns a Config struct.
func LoadConfig() Config {
	return Config{
		// getEnv checks if "KAFKA_BROKER" is set in .env or OS. 
		// If not, it defaults to "localhost:9092" (Safety Net).
		KafkaBroker: getEnv("KAFKA_BROKER", "localhost:9092"),
		
		// Check for AWS_REGION env var. Default to "us-east-1".
		AwsRegion:   getEnv("AWS_REGION", "us-east-1"),
		
		// AWS Keys are usually auto-loaded by SDK, but we read them here for clarity.
		AwsKey:      os.Getenv("AWS_ACCESS_KEY_ID"),
		AwsSecret:   os.Getenv("AWS_SECRET_ACCESS_KEY"),
		
		// The email address verified in AWS SES to send emails from.
		SenderEmail: getEnv("SENDER_EMAIL", "no-reply@myapp.com"),
	}
}

// getEnv is a helper function.
func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
```

### Step 3: Define the DTO (`dtos/user_event_dto.go`)
next, we define the data shape. The Handler will need this to parse JSON.

```go
package dtos

// UserRegisteredEventDTO is the structure of the message we expect from Kafka.
// We tag fields with `json:"..."` so the JSON parser knows how to map the data.
type UserRegisteredEventDTO struct {
	UserID string `json:"user_id"` // Matches {"user_id": "123"}
	Email  string `json:"email"`   // Matches {"email": "bob@example.com"}
	Name   string `json:"name"`    // Matches {"name": "Bob"}
}
```

### Step 4: Define Repository Interface (`repositories/interfaces.go`)
We define the **Contract** before the implementation. The Handler depends on this *Interface*, not the struct.

```go
package repositories

// EmailRepository defines the contract.
// It says: "Any struct that implements SendWelcomeEmail is valid."
type EmailRepository interface {
	SendWelcomeEmail(toEmail string, name string) error
}
```

### Step 5: Implement AWS Repository (`repositories/email_repository.go`)
Now we implement the interface using AWS SES.

```go
package repositories

import (
	"context" // Used for managing request lifetimes
	"fmt"     // Used for string formatting
	"log"     // Used for logging errors

	"github.com/amanguptak/fiber-order/services/notification/config"
	"github.com/aws/aws-sdk-go-v2/aws"           // Core AWS SDK types
	cf "github.com/aws/aws-sdk-go-v2/config"     // Config loader helper
	"github.com/aws/aws-sdk-go-v2/service/sesv2" // The specific service client
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types" // Specific types for SES
)

// AwsEmailRepository implements EmailRepository using AWS.
type AwsEmailRepository struct {
	client      *sesv2.Client // The actual AWS connection object
	senderEmail string        // The verified sender email address
}

// NewAwsEmailRepository initializes the connection to AWS.
func NewAwsEmailRepository(cfg config.Config) EmailRepository {
	// 1. Load AWS Configuration.
	// 'LoadDefaultConfig' searches for credentials in Env Vars, ~/.aws/config, etc.
	awsCfg, err := cf.LoadDefaultConfig(context.TODO(), 
		cf.WithRegion(cfg.AwsRegion),
	)
	
	if err != nil {
		log.Fatalf("unable to load SDK config, %v", err)
	}

	// 2. Return the struct pointer.
	return &AwsEmailRepository{
		client:      sesv2.NewFromConfig(awsCfg),
		senderEmail: cfg.SenderEmail,
	}
}

// SendWelcomeEmail is the method that actually sends the email.
func (r *AwsEmailRepository) SendWelcomeEmail(toEmail string, name string) error {
	// 1. Prepare the Input structure required by AWS SESv2.
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(r.senderEmail),
		Destination: &types.Destination{
			ToAddresses: []string{toEmail},
		},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{
					Data: aws.String("Welcome to the App!"),
				},
				Body: &types.Body{
					Text: &types.Content{
						Data: aws.String(fmt.Sprintf("Hello %s,\n\nWelcome on board!", name)),
					},
				},
			},
		},
	}

	// 2. Execute the Request.
	_, err := r.client.SendEmail(context.TODO(), input)
	
	// 3. Handle Errors
	if err != nil {
		log.Printf("❌ AWS Error: %v", err)
		return err
	}
	
	// 4. Success!
	log.Printf("✅ Email Sent to %s", toEmail)
	return nil
}
```

### Step 6: The Event Handler (`handlers/event_handler.go`)
Now that we have the Config, DTO, and Repository, we can build the Handler that uses them.

```go
package handlers

import (
	"context"
	"encoding/json"
	"log"

	"github.com/amanguptak/fiber-order/services/notification/dtos"
	"github.com/amanguptak/fiber-order/services/notification/repositories"
	"github.com/segmentio/kafka-go" // Our Kafka library
)

// EventHandler holds the dependencies we need.
type EventHandler struct {
	emailRepo repositories.EmailRepository // The tool to send emails
	reader    *kafka.Reader                // The connection to Kafka
}

// NewEventHandler creates a new instance of our handler.
func NewEventHandler(repo repositories.EmailRepository, brokerUrl string) *EventHandler {
	// kafka.NewReader configures the consumer.
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers: []string{brokerUrl},    // The list of Kafka servers
		Topic:   "user.registered",      // The specific topic we want to listen to
		GroupID: "notification-service", // The Consumer Group ID (Load Balancing)
	})
	
	return &EventHandler{emailRepo: repo, reader: r}
}

// Start runs the infinite loop.
func (h *EventHandler) Start(ctx context.Context) {
	log.Println("👂 Listening for events...")
	
	// 1. Infinite Loop.
	for {
		// 2. ReadMessage (Blocking).
		m, err := h.reader.ReadMessage(ctx)
		
		if err != nil {
			log.Printf("Read error: %v", err)
			break
		}

		// 3. Unmarshal (Decode) into DTO.
		var event dtos.UserRegisteredEventDTO
		if err := json.Unmarshal(m.Value, &event); err != nil {
			log.Printf("Skipping invalid message: %v", err)
			continue
		}

		// 4. Execute Business Logic.
		h.emailRepo.SendWelcomeEmail(event.Email, event.Name)
	}
}
```

### Step 7: Main Entry (`main.go`)
Finally, the entry point wires everything together.

```go
package main

import (
	"context"

	"github.com/amanguptak/fiber-order/services/notification/config"
	"github.com/amanguptak/fiber-order/services/notification/handlers"
	"github.com/amanguptak/fiber-order/services/notification/repositories"
)

func main() {
	// 1. Load Configuration
	cfg := config.LoadConfig()

	// 2. Initialize Infrastructure (Dependency Injection)
	// We create the REAL AWS component.
	emailRepo := repositories.NewAwsEmailRepository(cfg)

	// 3. Initialize Controller/Handler
	// We plug the AWS component into our Kafka Handler.
	handler := handlers.NewEventHandler(emailRepo, cfg.KafkaBroker)

	// 4. Run the Service
	handler.Start(context.Background())
}
```
