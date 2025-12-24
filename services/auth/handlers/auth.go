package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/amanguptak/fiber-api/config"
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

var validate = validator.New()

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
	CacheRepo repositories.CacheRepository
}

func NewAuthHandler(u repositories.UserRepository, t repositories.TokenRepository, e repositories.EventRepository, r repositories.CacheRepository) *AuthHandler {
	return &AuthHandler{
		UserRepo:  u,
		TokenRepo: t,
		EventRepo: e,
		CacheRepo: r,
	}
}

func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var data dtos.RegisterRequest

	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid JSON"})
	}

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

	if err := h.UserRepo.Create(c.UserContext(), &user); err != nil {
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
	if err := h.TokenRepo.StoreRefreshToken(c.UserContext(), user.ID, refreshToken, time.Now().Add(7*24*time.Hour), metadata); err != nil {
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
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		publishErr := h.EventRepo.PublishUserRegistered(ctx, &user)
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

func (h *AuthHandler) GoogleLogin(c *fiber.Ctx) error {
	state, _ := helpers.GenerateRandomString(32)
	//passed 15 minute so this state can wait till user click on google login from frontend and if they  type google password and others and login in gouth
	if err := h.CacheRepo.StoreOauthState(c.UserContext(), state, 15*time.Minute); err != nil {
		log.Printf("[CRITICAL] Redis failure:%v", err)
		return c.Status(500).JSON(fiber.Map{
			"error": "Authentication system unavailable",
		})
	}

	return c.Redirect(config.GoogleOAuthConfig.AuthCodeURL(state))

}

func (h *AuthHandler) GoogleCallback(c *fiber.Ctx) error {
	state := c.Query("state")
	code := c.Query("code")

	isValid, err := h.CacheRepo.VerifyOauthState(c.UserContext(), state)

	if err != nil || !isValid {
		log.Printf("[SECURITY] Blocking invalid/replayed state: %s", state)
		return c.Status(400).JSON(fiber.Map{"error": "Session expired or invalid. Please try again."})
	}
	// 2. SECURE EXCHANGE: Swap 'code' for User Identity.
	// This happens backend-to-backend. Code is never exposed to JS
	token, err := config.GoogleOAuthConfig.Exchange(c.UserContext(), code)
	if err != nil {
		log.Printf("[Auth] Google callback exchange failed : %v", err)
		return c.Status(401).JSON(fiber.Map{"error": "Failed to verify identity with Google"})
	}
	// 3. FETCH DATA: Get the user's name and email.
	client := config.GoogleOAuthConfig.Client(c.UserContext(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "Google Api timeout"})

	}
	defer resp.Body.Close()
	var gUser struct{ ID, Email, Name string }
	_ = json.NewDecoder(resp.Body).Decode(&gUser)
	// 4. ATOMIC ACCOUNT LINKING: Prevent Duplicate Accounts.
	user, err := h.UserRepo.FindByGoogleID(c.UserContext(), gUser.ID)
	if err != nil {
		// here userBye mean user with normal email login
		if userBye, eErr := h.UserRepo.FindByEmail(c.UserContext(), gUser.Email); eErr == nil {
			userBye.GoogleID = &gUser.ID
			_ = h.UserRepo.Update(c.UserContext(), userBye)
			user = userBye
		} else {
			user = &models.User{Email: gUser.Email, FirstName: gUser.Name, GoogleID: &gUser.ID}
			_ = h.UserRepo.Create(c.UserContext(), user)

			// 1. Create the local snapshot
			userCopy := *user

			// 2. Start background event
			go func(u models.User) {
				// IMPORTANT: Use context.Background() here when we fix our context issues part
				// If you use c.UserContext(), the event will FAIL because
				// the request ends before Kafka finishes.
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = h.EventRepo.PublishUserRegistered(ctx, &u)
			}(userCopy)

		}
	}

	accessToken, _ := helpers.GenerateAccessToken(user.ID.String())
	refreshToken, _ := helpers.GenerateRandomString(32)
	_ = h.TokenRepo.StoreRefreshToken(c.UserContext(),user.ID, refreshToken, time.Now().Add(7*24*time.Hour), extractMetaData(c))

	c.Cookie(&fiber.Cookie{
		Name: "refresh_token", Value: refreshToken, HTTPOnly: true, SameSite: "Lax", Secure: false, // TRUE for Prod
	})

	return c.Redirect(os.Getenv("FRONTEND_AUTH_SUCCESS_URL") + "?token=" + accessToken)
}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var data dtos.LoginRequest

	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid data",
		})
	}

	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	user, err := h.UserRepo.FindByEmail(c.UserContext(), data.Email)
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
	if err := h.TokenRepo.StoreRefreshToken(c.UserContext(), user.ID, refreshToken, time.Now().Add(7*24*time.Hour), metadata); err != nil {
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
	if err := h.TokenRepo.RevokeRefreshToken(c.UserContext(),cookie); err != nil {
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

	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	user, err := h.UserRepo.FindByEmail(c.UserContext(), data.Email)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.JSON(fiber.Map{"message": "If this email exists,a reset link has been sent."})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Internal Error"})

	}

	resetToken := uuid.New().String()

	err = h.CacheRepo.StoreResetToken(c.UserContext(),user.ID, resetToken, time.Now().Add(15*time.Minute))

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
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        defer cancel()
		err := h.EventRepo.PublishForgotPassword(ctx,&u, t)
		if err != nil {
			log.Printf("publish error: %v", err)
		}
	}(userCopy, tokenCopy) // Passing copies by value here is the key!

	return c.JSON(fiber.Map{
		"message": "If this email exists, a reset link has been sent.",
	})
}

func (h *AuthHandler) ResetPassword(c *fiber.Ctx) error {
	var data dtos.ResetPasswordRequest
	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// verify token

	userID, err := h.CacheRepo.VerifyResetToken(c.UserContext(),data.Token)
	if err != nil {
		log.Printf("Token verification failed : %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid or expired reset token",
		})
	}

	//hash password

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(data.NewPassword), 12)
	if err != nil {
		log.Printf("User retrieval error:%v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to reset password"})
	}

	//find user

	user, err := h.UserRepo.FindById(c.UserContext(), userID.String())
	if err != nil {
		log.Printf("User retrieval error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to reset password"})
	}

	// update user with new password
	user.Password = hashedPassword
	if err := h.UserRepo.Update(c.UserContext(), user); err != nil {
		log.Printf("DB Update error: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to reset password"})
	}

	if err := h.CacheRepo.DeleteResetToken(c.UserContext(),data.Token); err != nil {
		log.Printf("Warning : Failed to delete reset token : %v", err)
	}

	userCopy := *user
	go func(u models.User) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        defer cancel()
		if err := h.EventRepo.PublishPasswordReset(ctx,&u); err != nil {
			log.Printf("failed to publish event: %v", err)
		}
	}(userCopy)

	return c.JSON(fiber.Map{"message": "Password reset successfully"})

}

func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	cookie := c.Cookies("refresh_token")
	if cookie == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "unauthenticated",
		})
	}

	newAccessToken, newRefreshToken, err := h.TokenRepo.RotateRefreshToken(c.UserContext(),cookie)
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

	sessions, err := h.TokenRepo.GetUserSessions(c.UserContext(),uid)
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

	if err := h.TokenRepo.RevokeSession(c.UserContext(),sid); err != nil {
		log.Printf("Error revoking session:%v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to revoke session",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Session revoked successfully",
	})
}
