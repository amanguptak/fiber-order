# Repository Pattern Refactoring Guide

This document shows you exactly how to refactor your Go Fiber project to use the Repository Pattern with Interfaces. Every line of code is explained in detail.

---

## 1. [NEW FILE] `repositories/interfaces.go`

**What this file does:** Defines the "contract" or "rules" that any repository must follow. Think of it as a blueprint.

```go
package repositories

import (
	"time"

	"github.com/amanguptak/fiber-api/models"
	"github.com/google/uuid"
)

// UserRepository is an interface (a contract).
// Any struct that implements ALL these methods can be called a "UserRepository".
// This allows us to swap implementations (real DB, mock DB, etc.) without changing handler code.
type UserRepository interface {
	// Create saves a new user to the database
	// Input: pointer to a User model
	// Output: error (nil if successful, error message if failed)
	Create(user *models.User) error

	// FindByEmail searches for a user by their email address
	// Input: email string
	// Output: pointer to User model and error
	FindByEmail(email string) (*models.User, error)

	// FindByID searches for a user by their UUID
	// Input: id string (UUID format)
	// Output: pointer to User model and error
	FindByID(id string) (*models.User, error)

	// List retrieves all users from the database
	// Input: none
	// Output: slice (array) of User models and error
	List() ([]models.User, error)

	// Update saves changes to an existing user
	// Input: pointer to User model with updated fields
	// Output: error
	Update(user *models.User) error

	// Delete removes a user from the database
	// Input: pointer to User model to delete
	// Output: error
	Delete(user *models.User) error
}

// TokenRepository is an interface for managing refresh tokens
type TokenRepository interface {
	// StoreRefreshToken saves a new refresh token to the database
	StoreRefreshToken(userID uuid.UUID, token string, expiresAt time.Time) error

	// RotateRefreshToken invalidates an old token and creates a new pair
	// Returns: new access token, new refresh token, and error
	RotateRefreshToken(oldToken string) (string, string, error)

	// RevokeRefreshToken marks a token as invalid (for logout)
	RevokeRefreshToken(token string) error
}
```

**Technical explanation:**
- `type UserRepository interface`: Declares an interface type
- Interface methods have no implementation, just signatures
- Any type that implements all these methods satisfies the interface
- This enables dependency injection and makes testing easier

---

## 2. [NEW FILE] `repositories/user_repository_impl.go`

**What this file does:** Provides the actual implementation of UserRepository using GORM.

```go
package repositories

import (
	"github.com/amanguptak/fiber-api/models"
	"gorm.io/gorm"
)

// userRepo is a struct that will implement the UserRepository interface.
// It's lowercase (private) so only this package can create it directly.
// It holds a database connection that all methods will use.
type userRepo struct {
	db *gorm.DB  // Pointer to GORM database connection
}

// NewUserRepository is a constructor function (factory pattern).
// It creates and returns a new userRepo instance.
// Input: db - the GORM database connection
// Output: UserRepository interface (not *userRepo directly)
func NewUserRepository(db *gorm.DB) UserRepository {
	// Create a new userRepo struct
	// Assign the db parameter to the db field
	// Return the address (&) of the struct
	// The return type is UserRepository (interface), but we're returning *userRepo (concrete type)
	// This works because *userRepo implements all UserRepository methods
	return &userRepo{db: db}
}

// Create implements the Create method from UserRepository interface.
// (r *userRepo) is the receiver - it means this function belongs to userRepo.
// 'r' is like 'this' or 'self' in other languages - it's the instance of userRepo.
func (r *userRepo) Create(user *models.User) error {
	// r.db accesses the database connection stored in this instance
	// .Create(user) is GORM's method to INSERT a new record
	// .Error returns any error that occurred (or nil if successful)
	return r.db.Create(user).Error
}

// FindByEmail implements the FindByEmail method.
func (r *userRepo) FindByEmail(email string) (*models.User, error) {
	// Declare an empty User struct to store the result
	var user models.User
	
	// r.db.Where("email = ?", email) builds a SQL WHERE clause
	// The ? is a placeholder that GORM replaces with the email parameter (prevents SQL injection)
	// .First(&user) executes the query and fills the user variable with the first result
	// &user passes the address so GORM can modify the variable
	// .Error captures any error (e.g., "record not found")
	err := r.db.Where("email = ?", email).First(&user).Error
	
	// Return the address of user (&user) and the error
	// We return a pointer so the caller can check if it's nil
	return &user, err
}

// FindByID implements the FindByID method.
func (r *userRepo) FindByID(id string) (*models.User, error) {
	var user models.User
	// Same as FindByEmail but searches by id column instead
	err := r.db.Where("id = ?", id).First(&user).Error
	return &user, err
}

// List implements the List method.
func (r *userRepo) List() ([]models.User, error) {
	// Declare a slice (dynamic array) to hold multiple User structs
	var users []models.User
	
	// .Find(&users) retrieves ALL records from the users table
	// GORM automatically fills the users slice with all results
	err := r.db.Find(&users).Error
	
	// Return the slice and error
	return users, err
}

// Update implements the Update method.
func (r *userRepo) Update(user *models.User) error {
	// .Save(user) updates the existing record that matches user.ID
	// GORM knows which record to update based on the primary key (ID field)
	// All fields in the user struct will be saved to the database
	return r.db.Save(user).Error
}

// Delete implements the Delete method.
func (r *userRepo) Delete(user *models.User) error {
	// .Delete(user) removes the record that matches user.ID from the database
	return r.db.Delete(user).Error
}
```

**Technical explanation:**
- `type userRepo struct`: Defines a concrete type that will implement the interface
- `func (r *userRepo) MethodName`: Receiver syntax attaches methods to the struct
- `*userRepo` implements `UserRepository` because it has all required methods
- Constructor returns interface type for flexibility (dependency inversion principle)

---

## 3. [NEW FILE] `repositories/token_repository_impl.go`

**What this file does:** Implements TokenRepository for managing refresh tokens.

```go
package repositories

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// HashToken is a helper function used internally.
// It is NOT part of the interface because it's just a tool for this specific implementation.
func HashToken(token string) string {
	// sha256.Sum256 creates a SHA-256 checksum of the token bytes.
	hash := sha256.Sum256([]byte(token))
	// hex.EncodeToString converts the hash bytes into a readable string string.
	return hex.EncodeToString(hash[:])
}

// tokenRepo is the struct that implements the TokenRepository interface.
// It holds the database connection needed to perform operations.
type tokenRepo struct {
	db *gorm.DB
}

// NewTokenRepository is the constructor function.
// It creates a new instance of tokenRepo and returns it as a TokenRepository interface.
// This allows the caller to use the repository without knowing the internal implementation details.
func NewTokenRepository(db *gorm.DB) TokenRepository {
	return &tokenRepo{db: db}
}

// StoreRefreshToken saves a hashed refresh token to the database.
// (r *tokenRepo) means this method belongs to the tokenRepo struct.
func (r *tokenRepo) StoreRefreshToken(userID uuid.UUID, token string, expiresAt time.Time) error {
	// Create a new RefreshToken model instance.
	// We map the input parameters to the struct fields.
	refreshToken := models.RefreshToken{
		UserID:    userID,
		// HashToken(token): We ONLY store the hash of the token for security.
		// If the DB is compromised, the actual tokens are safe.
		TokenHash: HashToken(token),
		ExpiresAt: expiresAt,
	}
	
	// r.db.Create(&refreshToken): Use GORM to insert the record into the database.
	// .Error returns any error that occurred during insertion.
	return r.db.Create(&refreshToken).Error
}

// RevokeRefreshToken marks a token as revoked (used for logout).
func (r *tokenRepo) RevokeRefreshToken(token string) error {
	// Calculate the hash of the token to find it in the database.
	hash := HashToken(token)
	
	// r.db.Model(...): Tell GORM which table/model we are updating.
	// .Where("token_hash = ?", hash): Find the specific record matching our token hash.
	// .Update("is_revoked", true): Set the 'is_revoked' column to true.
	return r.db.Model(&models.RefreshToken{}).
		Where("token_hash = ?", hash).
		Update("is_revoked", true).Error
}

// RotateRefreshToken implements the secure token rotation flow.
// It takes an old token, checks it, invalidates it, and issues a new pair.
func (r *tokenRepo) RotateRefreshToken(oldTokenString string) (string, string, error) {
	// r.db.Begin(): Start a database TRANSACTION.
	// A transaction ensures that all steps happen together.
	// If any step fails, we can "Rollback" (undo) everything.
	tx := r.db.Begin()
	
	// Create a variable to hold the token data found in the DB.
	var dbToken models.RefreshToken
	hash := HashToken(oldTokenString)

	// Step 1: Find the old token in the database using the transaction (tx).
	// We lock this row for update logic implicitly by being in a transaction.
	if err := tx.Where("token_hash = ?", hash).First(&dbToken).Error; err != nil {
		tx.Rollback() // Undo transaction if token not found.
		return "", "", err
	}

	// Step 2: Check if the token has already expired.
	if time.Now().After(dbToken.ExpiresAt) {
		tx.Rollback() // Undo if expired.
		return "", "", fmt.Errorf("token has expired")
	}

	// Step 3: Reuse Detection (Security Critical).
	// If the token is ALREADY revoked, it means someone is trying to reuse an old token.
	// This usually implies token theft.
	if dbToken.IsRevoked {
		// Security measure: Revoke ALL tokens for this user immediately.
		// This forces the legitimate user to log in again.
		tx.Model(&models.RefreshToken{}).
			Where("user_id=?", dbToken.UserID).
			Update("is_revoked", true)
			
		tx.Commit() // Commit the revocation of all tokens.
		return "", "", fmt.Errorf("token reuse detected")
	}

	// Step 4: Revoke the CURRENT token (the one being rotated).
	// It can never be used again.
	dbToken.IsRevoked = true
	if err := tx.Save(&dbToken).Error; err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 5: Generate a NEW Access Token.
	newAccessToken, err := helpers.GenerateAccessToken(dbToken.UserID.String())
	if err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 6: Generate a NEW Refresh Token.
	newRefreshToken, err := helpers.GenerateRefreshToken(dbToken.UserID.String())
	if err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 7: Save the NEW Refresh Token to the database.
	newDbToken := models.RefreshToken{
		UserID:    dbToken.UserID,
		TokenHash: HashToken(newRefreshToken),
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour), // Valid for 7 days.
	}
	if err := tx.Create(&newDbToken).Error; err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 8: Commit the transaction.
	// Usually, only here are the changes permanently saved to the DB.
	tx.Commit()
	
	// Return the new token pair.
	return newAccessToken, newRefreshToken, nil
}
```

**Technical explanation:**
- Transactions (`tx := r.db.Begin()`) ensure atomicity - all operations succeed or all fail
- `tx.Rollback()` undoes all changes if any step fails
- `tx.Commit()` saves all changes permanently
- Token rotation prevents replay attacks by invalidating old tokens

---

## 4. [MODIFIED FILE] `handlers/auth.go`

**What this file does:** Handles authentication routes (Register, Login, Logout, Refresh) using the repositories.

```go
package handlers

import (
	"errors"
	"log"
	"strings"
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/models"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AuthHandler is a struct that holds dependencies needed for authentication.
// Instead of calling helpers.DB() directly, it uses repository interfaces.
// This makes the code testable and follows dependency injection pattern.
type AuthHandler struct {
	UserRepo  repositories.UserRepository   // Interface for user database operations
	TokenRepo repositories.TokenRepository  // Interface for token database operations
}

// NewAuthHandler is a constructor function that creates an AuthHandler.
// It takes the dependencies as parameters (dependency injection).
// Input: u - UserRepository implementation, t - TokenRepository implementation
// Output: pointer to AuthHandler with dependencies injected
func NewAuthHandler(u repositories.UserRepository, t repositories.TokenRepository) *AuthHandler {
	// Create and return a new AuthHandler with the provided dependencies
	return &AuthHandler{
		UserRepo:  u,
		TokenRepo: t,
	}
}

// Register handles user registration
// (h *AuthHandler) means this is a method on AuthHandler
// 'h' gives us access to h.UserRepo and h.TokenRepo
func (h *AuthHandler) Register(c *fiber.Ctx) error {
	// Declare a variable to hold the parsed request body
	var data dtos.RegisterRequest

	// Parse the JSON request body into the data variable
	// c.BodyParser reads the HTTP request body and converts JSON to Go struct
	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid JSON"})
	}

	// Create a validator instance
	validate := validator.New()

	// Validate the data against the validation tags in the DTO
	// This checks required fields, email format, password length, etc.
	if err := validate.Struct(data); err != nil {
		// If validation fails, format the errors and return them
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// Hash the password using bcrypt (cost factor 12)
	// Never store plain text passwords in the database
	password, err := bcrypt.GenerateFromPassword([]byte(data.Password), 12)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "User registration failed",
		})
	}

	// Create a User model with the registration data
	user := models.User{
		FirstName: data.FirstName,
		LastName:  data.LastName,
		Email:     data.Email,
		Password:  password,  // Store the hashed password
	}

	// Use the UserRepo interface to create the user
	// We don't know if it's using GORM, raw SQL, or a mock - we just call Create
	// This is the power of interfaces - abstraction from implementation details
	if err := h.UserRepo.Create(&user); err != nil {
		// Check if the error is due to duplicate email (unique constraint violation)
		if strings.Contains(err.Error(), "UNIQUE constraint") ||
			strings.Contains(err.Error(), "duplicate key") {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "Email already exists",
			})
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Could not create user",
		})
	}

	// Generate an access token (JWT) for the new user
	// Access tokens are short-lived (15 minutes)
	accessToken, err := helpers.GenerateAccessToken(user.ID.String())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	// Generate a refresh token (JWT) for the new user
	// Refresh tokens are long-lived (7 days)
	refreshToken, err := helpers.GenerateRefreshToken(user.ID.String())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Token generation failed",
		})
	}

	// Store the refresh token in the database using TokenRepo interface
	// We hash it before storing for security
	if err := h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour)); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save token",
		})
	}

	// Set the refresh token as an HTTP-only cookie
	// HTTP-only means JavaScript cannot access it (prevents XSS attacks)
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,    // Cannot be accessed by JavaScript
		SameSite: "Lax",   // CSRF protection
		Secure:   false,   // Set to true in production (requires HTTPS)
	})

	// Convert the user model to a response DTO (hides sensitive fields like password)
	responseUser := dtos.CreateResponseUser(user)

	// Return success response with access token and user data
	return c.JSON(fiber.Map{
		"message": "Registered successfully",
		"token":   accessToken,  // Client stores this in memory or localStorage
		"user":    responseUser,
	})
}

// Login handles user authentication
func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var data dtos.LoginRequest

	// Parse the login request (email and password)
	if err := c.BodyParser(&data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid data",
		})
	}

	// Validate the request data
	validate := validator.New()
	if err := validate.Struct(data); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// Use UserRepo to find the user by email
	// This is where the interface shines - we don't care how it finds the user
	user, err := h.UserRepo.FindByEmail(data.Email)
	if err != nil {
		// Check if it's a "record not found" error (expected)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		// Unexpected database error - log it for debugging
		log.Printf("Database error in Login (FindByEmail): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	// Compare the provided password with the hashed password in the database
	// bcrypt.CompareHashAndPassword handles the hashing and comparison
	if err := bcrypt.CompareHashAndPassword(user.Password, []byte(data.Password)); err != nil {
		// Password doesn't match
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "invalid credentials",
		})
	}

	// Generate new tokens for the authenticated user
	accessToken, _ := helpers.GenerateAccessToken(user.ID.String())
	refreshToken, _ := helpers.GenerateRefreshToken(user.ID.String())

	// Store the refresh token
	h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour))

	// Set the refresh token cookie
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,
		SameSite: "Lax",
	})

	return c.JSON(fiber.Map{
		"message": "Login successfully",
		"token":   accessToken,
	})
}

// Refresh handles token refresh requests
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
	// Get the refresh token from the cookie
	cookie := c.Cookies("refresh_token")
	if cookie == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "unauthenticated",
		})
	}

	// Use TokenRepo to rotate the token (invalidate old, create new)
	// All the complex logic is hidden in the repository
	newAccessToken, newRefreshToken, err := h.TokenRepo.RotateRefreshToken(cookie)
	if err != nil {
		// Token is invalid, expired, or reused
		c.ClearCookie("refresh_token")
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Invalid token"})
	}

	// Set the new refresh token cookie
	c.Cookie(&fiber.Cookie{
		Name:     "refresh_token",
		Value:    newRefreshToken,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HTTPOnly: true,
		SameSite: "Lax",
	})

	// Return the new access token
	return c.JSON(fiber.Map{"token": newAccessToken})
}

// Logout handles user logout
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	// Get the refresh token from the cookie
	cookie := c.Cookies("refresh_token")
	if cookie == "" {
		// No token to revoke, just clear the cookie
		c.ClearCookie("refresh_token")
		return c.JSON(fiber.Map{"message": "Logged out successfully"})
	}

	// Use TokenRepo to revoke the token in the database
	h.TokenRepo.RevokeRefreshToken(cookie)

	// Clear the cookie from the client
	c.ClearCookie("refresh_token")
	
	return c.JSON(fiber.Map{"message": "Logged out successfully"})
}
```

**Technical explanation:**
- Dependency injection via constructor makes code testable
- Methods use `h.UserRepo` and `h.TokenRepo` instead of `helpers.DB()`
- Interfaces allow swapping implementations without changing handler code
- HTTP-only cookies prevent XSS attacks
- Password hashing with bcrypt prevents plain text storage

---

## 5. [MODIFIED FILE] `handlers/user.go`

**What this file does:** Handles user CRUD operations using UserRepository.

```go
package handlers

import (
	"errors"
	"log"

	"github.com/amanguptak/fiber-api/dtos"
	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// UserHandler handles user-related HTTP requests
// It only needs UserRepo (doesn't need TokenRepo)
type UserHandler struct {
	UserRepo repositories.UserRepository
}

// NewUserHandler is the constructor for UserHandler
func NewUserHandler(u repositories.UserRepository) *UserHandler {
	return &UserHandler{UserRepo: u}
}

// GetUsers retrieves all users
func (h *UserHandler) GetUsers(c *fiber.Ctx) error {
	// Use UserRepo to get all users from the database
	users, err := h.UserRepo.List()
	if err != nil {
		// Log the actual error for debugging
		log.Printf("Database error in GetUsers: %v", err)
		// Return generic error to client
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred while fetching users",
		})
	}

	// Pre-allocate a slice with the exact capacity needed
	// This is more efficient than letting the slice grow dynamically
	responseUsers := make([]dtos.User, 0, len(users))
	
	// Convert each user model to a response DTO
	// DTOs hide sensitive fields and control what data is sent to the client
	for _, user := range users {
		responseUsers = append(responseUsers, dtos.CreateResponseUser(user))
	}
	
	return c.Status(fiber.StatusOK).JSON(responseUsers)
}

// GetUser retrieves a single user by ID
func (h *UserHandler) GetUser(c *fiber.Ctx) error {
	// Get the ID from the URL parameter (e.g., /users/:id)
	id := c.Params("id")
	
	// Use UserRepo to find the user
	user, err := h.UserRepo.FindByID(id)
	if err != nil {
		// Check if it's a "record not found" error
		if errors.Is(err, gorm.ErrRecordNotFound) {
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
	
	// Convert to DTO and return
	return c.Status(fiber.StatusOK).JSON(dtos.CreateResponseUser(*user))
}

// UpdateUser updates an existing user
func (h *UserHandler) UpdateUser(c *fiber.Ctx) error {
	// Get the user ID from URL
	id := c.Params("id")
	
	// Declare a variable for the update data
	updatedUser := dtos.UpdateUser{}
	
	// Parse the request body
	if err := c.BodyParser(&updatedUser); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request data",
		})
	}

	// Validate the update data
	validate := validator.New()
	if err := validate.Struct(updatedUser); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(helpers.FormatValidationErrors(err))
	}

	// Find the existing user
	user, err := h.UserRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		log.Printf("Database error in UpdateUser (FindByID): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	// Update only the fields that were provided
	// UpdateUser DTO uses pointers so we can tell if a field was sent or not
	if updatedUser.FirstName != nil {
		user.FirstName = *updatedUser.FirstName
	}
	if updatedUser.LastName != nil {
		user.LastName = *updatedUser.LastName
	}

	// Save the changes using UserRepo
	if err := h.UserRepo.Update(user); err != nil {
		log.Printf("Database error in UpdateUser (Update): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update user",
		})
	}
	
	return c.Status(fiber.StatusOK).JSON(dtos.CreateResponseUser(*user))
}

// DeleteUser removes a user
func (h *UserHandler) DeleteUser(c *fiber.Ctx) error {
	id := c.Params("id")
	
	// Find the user first
	user, err := h.UserRepo.FindByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "User not found",
			})
		}
		log.Printf("Database error in DeleteUser (FindByID): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "An error occurred. Please try again later.",
		})
	}

	// Delete using UserRepo
	if err := h.UserRepo.Delete(user); err != nil {
		log.Printf("Database error in DeleteUser (Delete): %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete user",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "User deleted successfully"})
}
```

**Technical explanation:**
- UserHandler only depends on UserRepository (single responsibility)
- DTOs control data exposure and validation
- Pointer fields in UpdateUser DTO allow partial updates

---

## 6. [MODIFIED FILE] `main.go`

**What this file does:** Wires everything together - creates repositories, creates handlers, sets up routes.

```go
package main

import (
	"log"

	"github.com/amanguptak/fiber-api/database"
	"github.com/amanguptak/fiber-api/handlers"
	"github.com/amanguptak/fiber-api/repositories"
	"github.com/gofiber/fiber/v2"
	"github.com/joho/godotenv"
)

func main() {
	// Load environment variables from .env file
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables...")
	}

	// Connect to the database
	// This returns a *gorm.DB connection
	db := database.ConnectDb()

	// STEP 1: Create repository instances (the "database helpers")
	// Repositories are the data access layer - they handle all database operations
	// We pass the database connection to each repository constructor
	userRepo := repositories.NewUserRepository(db)
	tokenRepo := repositories.NewTokenRepository(db)

	// STEP 2: Create handler instances (the "request processors")
	// Handlers are HTTP request handlers - they process incoming API requests
	// We pass the repositories to the handler constructors
	// This is dependency injection - handlers receive their dependencies instead of creating them
	authHandler := handlers.NewAuthHandler(userRepo, tokenRepo)
	userHandler := handlers.NewUserHandler(userRepo)

	// Create a new Fiber app
	app := fiber.New()

	// STEP 3: Register routes
	// Each route is connected to a handler method
	// When a request comes in, Fiber calls the appropriate handler method
	
	// Authentication routes
	app.Post("/api/register", authHandler.Register)
	app.Post("/api/login", authHandler.Login)
	app.Post("/api/logout", authHandler.Logout)
	app.Post("/api/refresh", authHandler.Refresh)
	
	// User CRUD routes
	app.Get("/api/users", userHandler.GetUsers)
	app.Get("/api/users/:id", userHandler.GetUser)
	app.Patch("/api/users/:id", userHandler.UpdateUser)
	app.Delete("/api/users/:id", userHandler.DeleteUser)

	// Start the server on port 8000
	log.Fatal(app.Listen(":8000"))
}
```

**Technical explanation:**
- Dependency injection happens in main.go (composition root)
- Repositories are created first (they depend on database)
- Handlers are created second (they depend on repositories)
- Routes are registered last (they depend on handlers)
- This creates a clear dependency hierarchy: DB → Repositories → Handlers → Routes

---

## Summary

**What we changed:**
1. Created interface definitions (`repositories/interfaces.go`)
2. Created repository implementations (`repositories/user_repository_impl.go`, `repositories/token_repository_impl.go`)
3. Refactored handlers to use repositories instead of direct DB calls
4. Wired everything together in `main.go`

**Benefits:**
- **Testability**: Can mock repositories for unit testing handlers
- **Flexibility**: Can swap database implementations without changing handlers
- **Separation of concerns**: Database logic separated from HTTP logic
- **Dependency injection**: Dependencies are explicit and injected, not hidden
