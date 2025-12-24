package main // 1. Defines this as an executable program (not a library).

import (
	"context" // 2. Used to manage the lifecycle of the app (Starting/Stopping).
	"log"     // <--- Add this
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"

	// 3. Import our own internal packages (Config, Handlers, Repos)
	"github.com/amanguptak/services/notification/config"
	"github.com/amanguptak/services/notification/handlers"
	"github.com/amanguptak/services/notification/repositories"
)

func main() { // 4. The Entry Point. The program starts here.

	// ---------------------------------------------------------
	// Step 1: LOAD CONFIGURATION
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables...")
	}

	// ---------------------------------------------------------
	// "Go read the .env file or Environment Variables"
	// Returns a struct: {KafkaBroker: "localhost:9092", AwsKey: "ABC...", ...}
	cfg := config.LoadConfig()

	// ---------------------------------------------------------
	// Step 2: INITIALIZE REPOSITORY (INFRASTRUCTURE)
	// ---------------------------------------------------------
	// "Create the Email Sending Tool using the AWS Keys we just loaded."
	// checking 'cfg' allows it to connect to the correct AWS Region.
	// Returns: An 'emailRepo' object that knows how to talk to AWS SES.
	emailRepo := repositories.NewAwsEmailRepository(cfg)

	// ---------------------------------------------------------
	// Step 3: INITIALIZE HANDLER (CONTROLLER)
	// ---------------------------------------------------------
	// "Create the Kafka Listener and give it the Email Tool."
	// dependency injection: The handler doesn't know HOW to send email,
	// it just holds the 'emailRepo' tool we gave it.
	// It also learns WHERE Kafka is (cfg.KafkaBroker).
	eventHandler := handlers.NewEventHandler(emailRepo, cfg.KafkaBroker)

	// ---------------------------------------------------------
	// Step 4: START THE APPLICATION
	// ---------------------------------------------------------
	// "Turn on the infinite loop."
	// handlers.Start() contains a 'for { ... }' loop.
	// The program will PAUSE on this line and run forever until you press Ctrl+C.
	// context.Background() is the root context for the whole app.

	// 	You don't need make(chan) because signal.NotifyContext creates the channel internally.

	// What happens inside signal.NotifyContext:

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	// 	You get a ctx that already has a channel inside it.

	//  signal.NotifyContext creates the channel for you. You just use ctx.Done() to access it.
	defer stop()
	log.Println("Notification Service is starting. Press Ctrl+C to stop.")

	eventHandler.Start(ctx)
	log.Println("Graceful shutdown complete. Service stopped.")
}
