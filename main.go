package main

import (
	"log"

	"github.com/amanguptak/fiber-api/database"
	"github.com/amanguptak/fiber-api/handlers"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/amanguptak/fiber-api/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/joho/godotenv"
	"github.com/amanguptak/fiber-api/config"
    "github.com/amanguptak/fiber-api/middleware"

)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables...")
	}

	db := database.ConnectDb()

	userRepo := repositories.NewUserRepository(db)
	tokenRepo := repositories.NewTokenRepository(db)

	authHandler := handlers.NewAuthHandler(userRepo, tokenRepo)
	userHandler := handlers.NewUserHandler(userRepo)

	if err := config.InitRedis();err!=nil{
		log.Fatal("Failed to initialize Redis:",err)
	}

	defer config.CloseRedis()

	app := fiber.New()
	app.Use(middleware.RateLimiter())
	routes.SetupRoutes(app, authHandler, userHandler)

	log.Fatal(app.Listen(":8000"))
}
