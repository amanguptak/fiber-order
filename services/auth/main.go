package main

import (
	"log"

	"github.com/amanguptak/fiber-api/config"
	"github.com/amanguptak/fiber-api/database"
	"github.com/amanguptak/fiber-api/handlers"
	"github.com/amanguptak/fiber-api/middleware"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/amanguptak/fiber-api/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables...")
	}

	db := database.ConnectDb()

	kafkaConfig := config.LoadKafkaConfig()

	userRepo := repositories.NewUserRepository(db)
	tokenRepo := repositories.NewTokenRepository(db)
	eventRepo := repositories.NewKafkaEventRepository(kafkaConfig.BrokerURL, kafkaConfig.Topic)
	defer func() {
		if err := eventRepo.Close(); err != nil {
			log.Printf("Error closing Kafka writer: %v", err)
		}
	}()

	if err := config.InitRedis(); err != nil {
		log.Fatal("Failed to initialize Redis:", err)
	}

	config.InitOAuthConfig()

	resetRepo := repositories.NewRedisRepository(config.RedisClient)

	defer config.CloseRedis()
	authHandler := handlers.NewAuthHandler(userRepo, tokenRepo, eventRepo, resetRepo)
	userHandler := handlers.NewUserHandler(userRepo)

	app := fiber.New()
	app.Use(middleware.RateLimiter())
	routes.SetupRoutes(app, authHandler, userHandler)

	log.Fatal(app.Listen(":8000"))
}
