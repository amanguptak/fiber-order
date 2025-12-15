package handlers

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	apperrors "github.com/amanguptak/fiber-api/errors"
	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/models"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	ua "github.com/mssola/user_agent"
	"golang.org/x/crypto/bcrypt"
)

func extractMetaData(c *fiber.Ctx) dtos.TokenMetadata {
	return dtos.TokenMetadata{
		UserAgent: c.Get("User-Agent"),
		IPAddress: c.IP(),
		DeviceID:  c.Get("X-Device-ID"),
	}
}

func parseUserAgent(uaString string) string {
	if uaString == "" {
		return "Unknown Device"
	}

	parser := ua.New(uaString)

	browserName, browserVersion := parser.Browser()
	osInfo := parser.OS()

	var deviceType string

	if parser.Mobile() {
		deviceType = "Mobile"
	} else {
		deviceType = "Desktop"
	}

	return fmt.Sprintf("%s %s on %s (%s)", browserName, browserVersion, osInfo, deviceType)
}

type AuthHandler struct {
	UserRepo  repositories.UserRepository
	TokenRepo repositories.TokenRepository
	EventRepo repositories.EventRepository
	ResetRepo repositories.ResetTokenRepository
}

func NewAuthHandler(u repositories.UserRepository, t repositories.TokenRepository, e repositories.EventRepository, r repositories.ResetTokenRepository) *AuthHandler {
	return &AuthHandler{
		UserRepo:  u,
		TokenRepo: t,
		EventRepo: e,
		ResetRepo: r,
	}
}

func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var data dtos.RegisterRequest

	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid JSON"})
	}

	validate := validator.New()

	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	password, err := bcrypt.GenerateFromPassword([]byte(data.Password), 12)

	if err != nil {
		log.Printf("Password hashing error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "User registration failed",
		})
	}

	user := models.User{
		FirstName: data.FirstName,
		LastName:  data.LastName,
		Email:     data.Email,
		Password:  password,
	}

	if err := h.UserRepo.Create(&user); err != nil {
		// Check if the error is due to duplicate email
		if errors.Is(err, apperrors.ErrDuplicate) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "Email already exists",
			})
		}
		log.Printf("Database error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Could not create user",
		})
	}

	accessToken, err := helpers.GenerateAccessToken(user.ID.String())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	refreshToken, err := helpers.GenerateRandomString(32)
	if err != nil {
		log.Printf("Refresh token generation error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}
	metadata := extractMetaData(c)
	if err := h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour), metadata); err != nil {
		log.Printf("Token storage error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save token",
		})
	}

	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,  // Cannot be accessed by JavaScript
		SameSite: "Lax", // CSRF protection
		Secure:   false, // Set to true in production (requires HTTPS)
	})

	responseUser := dtos.CreateResponseUser(user)

	go func() {
		publishErr := h.EventRepo.PublishUserRegistered(&user)
		if publishErr != nil {
			log.Printf("warning failed to publish user_registered event;%v", publishErr)
		}
	}()

	return c.JSON(fiber.Map{
		"message": "Registered successfully",
		"token":   accessToken,
		"user":    responseUser,
	})

}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var data dtos.LoginRequest

	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid data",
		})
	}

	validate := validator.New()
	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	user, err := h.UserRepo.FindByEmail(data.Email)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		log.Printf("Database error in Login (FindByEmail): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	if err := bcrypt.CompareHashAndPassword(user.Password, []byte(data.Password)); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid credentials",
		})
	}
	// Step 1: Generate new tokens
	accessToken, err := helpers.GenerateAccessToken(user.ID.String())
	if err != nil {
		log.Printf("Token generation error in Login: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	refreshToken, err := helpers.GenerateRandomString(32)
	if err != nil {
		log.Printf("Refresh token generation error in Login: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	// Step 2: Store the refresh token with metadata
	metadata := extractMetaData(c)
	if err := h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour), metadata); err != nil {
		log.Printf("Token storage error in Login: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save token",
		})
	}

	// Step 3: Set the refresh token cookie
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,
		SameSite: "Lax",
	})

	// Step 4: Return success response
	return c.JSON(fiber.Map{
		"message": "Login successful",
		"token":   accessToken,
	})

}

func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	cookie := c.Cookies("refresh_token")
	// Validate cookie exists
	if cookie == "" {
		c.ClearCookie("refresh_token")
		return c.JSON(fiber.Map{"message": "Logged out successfully"})
	}
	if err := h.TokenRepo.RevokeRefreshToken(cookie); err != nil {
		log.Printf("Token revocation error in Logout: %v", err)
		// Still clear the cookie even if revocation fails
	}

	// Clear cookie
	c.ClearCookie("refresh_token")
	return c.JSON(fiber.Map{"message": "Logged out successfully"})
}

func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
	var data dtos.ForgotPasswordRequest
	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid JSON",
		})
	}

	validate := validator.New()
	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	user, err := h.UserRepo.FindByEmail(data.Email)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(fiber.Map{"message": "If this email exists,a reset link has been sent."})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Internal Error"})

	}

	resetToken := uuid.New().String() 
	
	
	err = h.ResetRepo.StoreResetToken(user.ID, resetToken, time.Now().Add(15*time.Minute))

	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to process request",
		})
	}

	// 2. Create local COPIES of the required values.
	userCopy := *user       // Make a value copy of the user struct
	tokenCopy := resetToken // The string is copied (immutable)

	// 3. Pass the copies as arguments into the goroutine.
	// The Go runtime guarantees these function arguments (u, t) are isolated.
	go func(u models.User, t string) {
		// The goroutine uses its own copies (u and t).
		err := h.EventRepo.PublishForgotPassword(&u, t)
		if err != nil {
			log.Printf("publish error: %v", err)
		}
	}(userCopy, tokenCopy) // Passing copies by value here is the key!

	return c.JSON(fiber.Map{
		"message": "If this email exists, a reset link has been sent.",
	})
}

func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	cookie := c.Cookies("refresh_token")
	if cookie == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "unauthenticated",
		})
	}

	newAccessToken, newRefreshToken, err := h.TokenRepo.RotateRefreshToken(cookie)
	if err != nil {
		// Check if token was not found

		if errors.Is(err, apperrors.ErrNotFound) {
			c.ClearCookie("refresh_token")
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "Invalid or expired token",
			})
		}

		// Other errors (expired, reused, etc.)
		log.Printf("Token rotation error in Refresh: %v", err)
		c.ClearCookie("refresh_token")
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Token refresh failed",
		})
	}

	//  Send NEW Refresh Token as HttpOnly cookie
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    newRefreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,
		SameSite: "Lax", // CSRF protection
		Secure:   false, // Set to true in production (HTTPS only)
	})

	//  Return NEW Access Token in JSON
	return c.JSON(fiber.Map{
		"token": newAccessToken,
	})
}

func (h *AuthHandler) GetSessions(c *fiber.Ctx) error {

	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		// Handle missing user ID gracefully (likely unauthorized)
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "User ID not found in context"})
	}
	uid, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user ID",
		})
	}

	sessions, err := h.TokenRepo.GetUserSessions(uid)
	if err != nil {
		log.Printf("Error fetching sessions: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch sessions",
		})
	}

	var response []dtos.SessionResponse
	currentRefreshToken := c.Cookies("refresh_token")
	// Hash it to compare with database
	currentTokenHash := repositories.HashToken(currentRefreshToken)

	for _, session := range sessions {
		// Check if this session matches the current request's token
		isCurrent := (session.TokenHash == currentTokenHash)
		response = append(response, dtos.SessionResponse{
			ID:         session.ID,
			DeviceInfo: parseUserAgent(session.UserAgent),
			Location:   "Unknown",
			CreatedAt:  session.CreatedAt,
			LastUsedAt: session.LastUsedAt,
			IsCurrent:  isCurrent,
			ExpiresAt:  session.ExpiresAt,
		})
	}

	return c.JSON(response)
}

func (h *AuthHandler) RevokeSession(c *fiber.Ctx) error {
	sessionID := c.Params("id")
	sid, err := uuid.Parse(sessionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid session ID",
		})
	}

	if err := h.TokenRepo.RevokeSession(sid); err != nil {
		log.Printf("Error revoking session:%v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to revoke session",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Session revoked successfully",
	})
}
