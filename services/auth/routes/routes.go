// package routes

// import (
//     "github.com/amanguptak/fiber-api/handlers"
//     "github.com/amanguptak/fiber-api/middleware"
//     "github.com/gofiber/fiber/v2"
// )

// func SetupRoutes(app *fiber.App) {
//     // Public routes (no authentication required)
//     app.Post("/api/register", handlers.Register)
//     app.Post("/api/login", handlers.Login)
//     app.Post("/api/logout", handlers.Logout)
//     app.Post("/api/refresh", handlers.Refresh)

//     // Protected routes (authentication required)
//     api := app.Group("/api", middleware.IsAuthenticated)
//     api.Get("/users/:id", handlers.GetUser)
//     api.Patch("/users/:id", handlers.UpdateUser)
//     api.Delete("/users/:id", handlers.DeleteUser)
// }

package routes

import (
	"github.com/amanguptak/fiber-api/handlers"
	"github.com/amanguptak/fiber-api/middleware"
	"github.com/gofiber/fiber/v2"
)

// SetupRoutes configures all application routes
func SetupRoutes(app *fiber.App, authHandler *handlers.AuthHandler, userHandler *handlers.UserHandler) {
	// Public routes (no authentication required)
	app.Post("/api/register", authHandler.Register)
	app.Post("/api/login", authHandler.Login)
	app.Post("/api/logout", authHandler.Logout)
	app.Post("/api/refresh", authHandler.Refresh)
	app.Post("/api/forgot-password", authHandler.ForgotPassword)
	app.Post("/api/reset-password", authHandler.ResetPassword)

	// Google OAuth routes
	app.Get("/auth/google", authHandler.GoogleLogin)
	app.Get("/auth/google/callback", authHandler.GoogleCallback)

	// Protected routes (authentication required)
	api := app.Group("/api", middleware.IsAuthenticated)
	api.Get("/users", userHandler.GetUsers)
	api.Get("/users/:id", userHandler.GetUser)
	api.Patch("/users/:id", userHandler.UpdateUser)
	api.Get("/sessions", authHandler.GetSessions)
	api.Delete("/users/:id", userHandler.DeleteUser)
}
