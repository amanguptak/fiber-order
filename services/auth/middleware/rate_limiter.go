package middleware

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	fiberstorage "github.com/gofiber/storage/redis/v3"
)

func RateLimiter() fiber.Handler {
	storage := fiberstorage.New(fiberstorage.Config{
		Host:      "localhost",
		Port:      6379,
		Database:  0,
		Reset:     false,
		TLSConfig: nil,
	})

	return limiter.New(limiter.Config{
		Max:        100,
		Expiration: 1 * time.Minute,
		KeyGenerator: func(c *fiber.Ctx) string {
			return c.IP()
		},
		LimitReached: func(c *fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": "Rate limit exceeded. Please try again later.",
			})
		},
		Storage: storage,
	})
}
