# Production-Level Handler Implementation Guide

This document contains **production-ready** handler code with:
- ✅ Custom error handling (database-agnostic)
- ✅ Proper logging for debugging
- ✅ Secure error messages for clients
- ✅ Repository pattern with interfaces
- ✅ Dependency injection

---

## Architecture Overview

```
errors/
  └── errors.go           (Custom error definitions)
      ↓
repositories/
  ├── interfaces.go       (Interface contracts)
  ├── user_repository_impl.go    (GORM implementation)
  └── token_repository_impl.go   (GORM implementation)
      ↓
handlers/
  ├── auth.go            (Authentication handlers)
  └── user.go            (User CRUD handlers)
      ↓
main.go                  (Dependency injection & routing)
```

---

## 1. [NEW FILE] `errors/errors.go`

**Purpose**: Define custom application errors that are independent of any database library.

```go
package errors

import "errors"

// Custom application errors that are database-agnostic.
// These errors allow handlers to respond appropriately without knowing
// which database library (GORM, SQLx, MongoDB, etc.) is being used.

var (
	// ErrNotFound indicates that a requested record was not found in the database.
	// Repositories should return this when a query returns no results.
	ErrNotFound = errors.New("record not found")

	// ErrDuplicate indicates that a record already exists (e.g., unique constraint violation).
	// Repositories should return this when trying to create a duplicate record.
	ErrDuplicate = errors.New("duplicate record")

	// ErrInvalidInput indicates that the provided input is invalid.
	// Repositories can return this for validation errors at the data layer.
	ErrInvalidInput = errors.New("invalid input")

	// ErrUnauthorized indicates that the user is not authorized to perform the action.
	ErrUnauthorized = errors.New("unauthorized")
)
```

**Why This Matters**:
- Handlers don't need to import `gorm.io/gorm`
- Easy to swap databases (GORM → MongoDB → SQLx)
- Centralized error definitions
- Testable with mock repositories

---

## 2. [UPDATED FILE] `handlers/auth.go`

**Purpose**: Handle authentication routes (Register, Login, Logout, Refresh) using repositories and custom errors.

```go
package handlers

import (
	"errors"
	"log"
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	apperrors "github.com/amanguptak/fiber-api/errors"  // Custom errors
	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/models"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
)

// AuthHandler holds the repository dependencies for authentication.
// It uses interfaces, not concrete types, for flexibility and testability.
type AuthHandler struct {
	UserRepo  repositories.UserRepository   // Interface for user operations
	TokenRepo repositories.TokenRepository  // Interface for token operations
}

// NewAuthHandler is the constructor that injects dependencies.
// This is called from main.go during application startup.
func NewAuthHandler(u repositories.UserRepository, t repositories.TokenRepository) *AuthHandler {
	return &AuthHandler{
		UserRepo:  u,
		TokenRepo: t,
	}
}

// Register handles user registration.
// POST /api/register
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	// Step 1: Parse the request body
	var data dtos.RegisterRequest
	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid JSON format",
		})
	}

	// Step 2: Validate the input data
	validate := validator.New()
	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// Step 3: Hash the password (never store plain text!)
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(data.Password), 12)
	if err != nil {
		log.Printf("Password hashing error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "User registration failed",
		})
	}

	// Step 4: Create the user model
	user := models.User{
		FirstName: data.FirstName,
		LastName:  data.LastName,
		Email:     data.Email,
		Password:  hashedPassword,
	}

	// Step 5: Save the user using the repository
	// The repository will translate GORM errors to custom errors
	if err := h.UserRepo.Create(&user); err != nil {
		// Check if it's a duplicate email error (expected error)
		if errors.Is(err, apperrors.ErrDuplicate) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "Email already exists",
			})
		}
		// Unexpected database error - log it for debugging
		log.Printf("Database error in Register (Create): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Could not create user. Please try again later.",
		})
	}

	// Step 6: Generate access token (short-lived, 15 minutes)
	accessToken, err := helpers.GenerateAccessToken(user.ID.String())
	if err != nil {
		log.Printf("Token generation error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	// Step 7: Generate refresh token (long-lived, 7 days)
	refreshToken, err := helpers.GenerateRefreshToken(user.ID.String())
	if err != nil {
		log.Printf("Refresh token generation error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	// Step 8: Store the refresh token in the database (hashed)
	if err := h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour)); err != nil {
		log.Printf("Token storage error in Register: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save token",
		})
	}

	// Step 9: Set the refresh token as an HTTP-only cookie
	// HTTP-only prevents JavaScript access (XSS protection)
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,    // Cannot be accessed by JavaScript
		SameSite: "Lax",   // CSRF protection
		Secure:   false,   // Set to true in production with HTTPS
	})

	// Step 10: Return success response
	responseUser := dtos.CreateResponseUser(user)
	return c.JSON(fiber.Map{
		"message": "Registered successfully",
		"token":   accessToken,
		"user":    responseUser,
	})
}

// Login handles user authentication.
// POST /api/login
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	// Step 1: Parse the login request
	var data dtos.LoginRequest
	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request data",
		})
	}

	// Step 2: Validate the input
	validate := validator.New()
	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// Step 3: Find the user by email using the repository
	user, err := h.UserRepo.FindByEmail(data.Email)
	if err != nil {
		// Check if it's a "not found" error (expected)
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		// Unexpected database error - log it
		log.Printf("Database error in Login (FindByEmail): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	// Step 4: Compare the provided password with the hashed password
	if err := bcrypt.CompareHashAndPassword(user.Password, []byte(data.Password)); err != nil {
		// Password doesn't match
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid credentials",
		})
	}

	// Step 5: Generate new tokens
	accessToken, err := helpers.GenerateAccessToken(user.ID.String())
	if err != nil {
		log.Printf("Token generation error in Login: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	refreshToken, err := helpers.GenerateRefreshToken(user.ID.String())
	if err != nil {
		log.Printf("Refresh token generation error in Login: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	// Step 6: Store the refresh token
	if err := h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour)); err != nil {
		log.Printf("Token storage error in Login: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save token",
		})
	}

	// Step 7: Set the refresh token cookie
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,
		SameSite: "Lax",
	})

	// Step 8: Return success response
	return c.JSON(fiber.Map{
		"message": "Login successful",
		"token":   accessToken,
	})
}

// Refresh handles token refresh requests.
// POST /api/refresh
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	// Step 1: Get the refresh token from the cookie
	cookie := c.Cookies("refresh_token")
	if cookie == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "No refresh token provided",
		})
	}

	// Step 2: Rotate the token (invalidate old, create new)
	// All the complex logic (expiry check, reuse detection) is in the repository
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

	// Step 3: Set the new refresh token cookie
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    newRefreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,
		SameSite: "Lax",
	})

	// Step 4: Return the new access token
	return c.JSON(fiber.Map{
		"token": newAccessToken,
	})
}

// Logout handles user logout.
// POST /api/logout
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	// Step 1: Get the refresh token from the cookie
	cookie := c.Cookies("refresh_token")
	if cookie == "" {
		// No token to revoke, just clear the cookie
		c.ClearCookie("refresh_token")
		return c.JSON(fiber.Map{
			"message": "Logged out successfully",
		})
	}

	// Step 2: Revoke the token in the database
	// This prevents the token from being used again, even if stolen
	if err := h.TokenRepo.RevokeRefreshToken(cookie); err != nil {
		log.Printf("Token revocation error in Logout: %v", err)
		// Still clear the cookie even if revocation fails
	}

	// Step 3: Clear the cookie from the client
	c.ClearCookie("refresh_token")

	return c.JSON(fiber.Map{
		"message": "Logged out successfully",
	})
}
```

---

## 3. [UPDATED FILE] `handlers/user.go`

**Purpose**: Handle user CRUD operations using the UserRepository.

```go
package handlers

import (
	"errors"
	"log"

	"github.com/amanguptak/fiber-api/dtos"
	apperrors "github.com/amanguptak/fiber-api/errors"  // Custom errors
	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
)

// UserHandler handles user-related HTTP requests.
// It only depends on UserRepository (single responsibility principle).
type UserHandler struct {
	UserRepo repositories.UserRepository
}

// NewUserHandler is the constructor for UserHandler.
// Called from main.go during application startup.
func NewUserHandler(u repositories.UserRepository) *UserHandler {
	return &UserHandler{UserRepo: u}
}

// GetUsers retrieves all users.
// GET /api/users
func (h *UserHandler) GetUsers(c *fiber.Ctx) error {
	// Step 1: Fetch all users from the repository
	users, err := h.UserRepo.List()
	if err != nil {
		// Log the actual error for debugging
		log.Printf("Database error in GetUsers: %v", err)
		// Return generic error to client (don't expose internal details)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred while fetching users",
		})
	}

	// Step 2: Convert models to DTOs (hide sensitive fields like password)
	// Pre-allocate slice with exact capacity for efficiency
	responseUsers := make([]dtos.User, 0, len(users))
	for _, user := range users {
		responseUsers = append(responseUsers, dtos.CreateResponseUser(user))
	}

	// Step 3: Return the user list
	return c.Status(fiber.StatusOK).JSON(responseUsers)
}

// GetUser retrieves a single user by ID.
// GET /api/users/:id
func (h *UserHandler) GetUser(c *fiber.Ctx) error {
	// Step 1: Get the user ID from the URL parameter
	id := c.Params("id")

	// Step 2: Find the user using the repository
	user, err := h.UserRepo.FindByID(id)
	if err != nil {
		// Check if it's a "not found" error (expected)
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		// Unexpected database error
		log.Printf("Database error in GetUser: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	// Step 3: Convert to DTO and return
	return c.Status(fiber.StatusOK).JSON(dtos.CreateResponseUser(*user))
}

// UpdateUser updates an existing user.
// PATCH /api/users/:id
func (h *UserHandler) UpdateUser(c *fiber.Ctx) error {
	// Step 1: Get the user ID from URL
	id := c.Params("id")

	// Step 2: Parse the request body
	var updatedUser dtos.UpdateUser
	if err := c.BodyParser(&updatedUser); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request data",
		})
	}

	// Step 3: Validate the update data
	validate := validator.New()
	if err := validate.Struct(updatedUser); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// Step 4: Find the existing user
	user, err := h.UserRepo.FindByID(id)
	if err != nil {
		// Check if user doesn't exist
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		// Unexpected database error
		log.Printf("Database error in UpdateUser (FindByID): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	// Step 5: Update only the fields that were provided
	// UpdateUser DTO uses pointers so we can detect which fields were sent
	if updatedUser.FirstName != nil {
		user.FirstName = *updatedUser.FirstName
	}
	if updatedUser.LastName != nil {
		user.LastName = *updatedUser.LastName
	}

	// Step 6: Save the changes using the repository
	if err := h.UserRepo.Update(user); err != nil {
		log.Printf("Database error in UpdateUser (Update): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update user",
		})
	}

	// Step 7: Return the updated user
	return c.Status(fiber.StatusOK).JSON(dtos.CreateResponseUser(*user))
}

// DeleteUser removes a user.
// DELETE /api/users/:id
func (h *UserHandler) DeleteUser(c *fiber.Ctx) error {
	// Step 1: Get the user ID from URL
	id := c.Params("id")

	// Step 2: Find the user first (to verify it exists)
	user, err := h.UserRepo.FindByID(id)
	if err != nil {
		// Check if user doesn't exist
		if errors.Is(err, apperrors.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		// Unexpected database error
		log.Printf("Database error in DeleteUser (FindByID): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	// Step 3: Delete the user using the repository
	if err := h.UserRepo.Delete(user); err != nil {
		log.Printf("Database error in DeleteUser (Delete): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete user",
		})
	}

	// Step 4: Return success message
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "User deleted successfully",
	})
}
```

---

## Key Production-Level Features

### 1. **Database-Agnostic Error Handling**
```go
// ✅ GOOD: Handler doesn't know about GORM
if errors.Is(err, apperrors.ErrNotFound) {
    return 404
}

// ❌ BAD: Handler depends on GORM
if errors.Is(err, gorm.ErrRecordNotFound) {
    return 404
}
```

### 2. **Proper Logging**
```go
// Always log unexpected errors for debugging
log.Printf("Database error in Login: %v", err)

// But return generic message to client (security)
return c.Status(500).JSON(fiber.Map{
    "error": "An error occurred. Please try again later.",
})
```

### 3. **Error Type Differentiation**
```go
if errors.Is(err, apperrors.ErrNotFound) {
    // Expected error - safe to show user
    return 404 with specific message
}
// Unexpected error - log details, show generic message
log.Printf("Error: %v", err)
return 500 with generic message
```

### 4. **Dependency Injection**
```go
// Handlers receive dependencies through constructors
authHandler := handlers.NewAuthHandler(userRepo, tokenRepo)

// NOT creating dependencies inside handlers
// ❌ BAD: db := helpers.DB()
```

---

## Testing Benefits

With this architecture, you can easily test handlers:

```go
// Create a mock repository
type MockUserRepo struct{}

func (m *MockUserRepo) FindByEmail(email string) (*models.User, error) {
    // Return test data
    return &models.User{Email: email}, nil
}

// Test the handler without a real database
func TestLogin(t *testing.T) {
    mockRepo := &MockUserRepo{}
    handler := handlers.NewAuthHandler(mockRepo, mockTokenRepo)
    // Test handler logic...
}
```

---

## Summary

**What Makes This Production-Ready:**

✅ **Database-agnostic** - Can swap GORM for any other DB  
✅ **Secure** - Logs internal errors, shows generic messages to clients  
✅ **Testable** - Easy to mock repositories  
✅ **Maintainable** - Clear separation of concerns  
✅ **Debuggable** - Comprehensive logging  
✅ **Scalable** - Clean architecture that grows with your app  

This is the pattern used by companies like Google, Uber, Stripe, and other production systems.
