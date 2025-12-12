# Refresh Token Metadata Implementation Guide

## Overview

This guide will walk you through implementing **refresh token metadata tracking** - a production-level security feature that tracks device information, IP addresses, and session details for each refresh token.

### What We're Building

**Before:**
```
RefreshToken {
    ID, UserID, TokenHash, ExpiresAt, IsRevoked
}
```

**After:**
```
RefreshToken {
    ID, UserID, TokenHash, ExpiresAt, IsRevoked,
    UserAgent, IPAddress, DeviceID,           // NEW: Device tracking
    CreatedAt, LastUsedAt,                    // NEW: Time tracking
    AbsoluteExpiry                            // NEW: Hard session limit
}
```

### Why We're Doing This

1. **Security**: Detect suspicious logins from unusual devices/locations
2. **User Control**: Let users see and manage active sessions (like Google/Facebook)
3. **Compliance**: Track session activity for audit logs
4. **Session Limits**: Force re-authentication after 30 days maximum

---

## Files to Create/Update

### Files to Update:
1. ✏️ `models/refresh_token.go` - Add new fields
2. ✏️ `repositories/interfaces.go` - Update interface signatures
3. ✏️ `repositories/token_repository.go` - Update implementation
4. ✏️ `handlers/auth.go` - Extract and pass metadata

### Files to Create:
5. ✨ `dtos/session.go` - Session response DTOs (NEW)

---

## Step 1: Update Database Model

### File: `models/refresh_token.go`

**What to change:** Add new fields for metadata tracking

**Why:** The database needs to store additional context about each token

```go
package models

import (
	"time"

	"github.com/google/uuid"
)

// RefreshToken represents a refresh token stored in the database.
// This model tracks not just the token itself, but also metadata about
// the device and session for security monitoring and user session management.
type RefreshToken struct {
	// ========== EXISTING FIELDS ==========
	
	// ID is the unique identifier for this token record
	ID uuid.UUID `gorm:"type:uuid;default:uuid_generate_v4();primaryKey"`
	
	// UserID links this token to a specific user
	// Foreign key relationship with cascade delete (if user is deleted, tokens are too)
	UserID uuid.UUID `gorm:"type:uuid;not null"`
	
	// TokenHash stores the SHA-256 hash of the actual token
	// We NEVER store the raw token for security (same as passwords)
	// Indexed for fast lookups during refresh operations
	TokenHash string `gorm:"not null;index"`
	
	// ExpiresAt is the rolling expiry time (7 days from last refresh)
	// This gets updated each time the token is rotated
	ExpiresAt time.Time `gorm:"not null"`
	
	// IsRevoked marks if this token has been invalidated
	// Used for logout and token reuse detection
	IsRevoked bool `gorm:"default:false"`
	
	// ========== NEW METADATA FIELDS ==========
	
	// UserAgent stores the browser/device information
	// Example: "Mozilla/5.0 (Windows NT 10.0; Win64; x64)..."
	// Used to identify the device type and detect unusual logins
	// varchar(500) is enough for most user agents
	UserAgent string `gorm:"type:varchar(500)"`
	
	// IPAddress stores a HASHED version of the user's IP address
	// We hash it for privacy compliance (GDPR, etc.)
	// varchar(64) holds a SHA-256 hash (hex encoded = 64 chars)
	// Used to detect logins from unusual locations
	IPAddress string `gorm:"type:varchar(64)"`
	
	// DeviceID is an optional client-provided device identifier
	// Clients can send a persistent device ID (e.g., from localStorage)
	// Helps distinguish between multiple devices of the same type
	DeviceID string `gorm:"type:varchar(100)"`
	
	// CreatedAt is when this token was FIRST created (never changes)
	// GORM automatically sets this on INSERT
	// Used to calculate session age and enforce absolute limits
	CreatedAt time.Time `gorm:"autoCreateTime"`
	
	// LastUsedAt is updated every time the token is used for refresh
	// GORM automatically updates this on UPDATE
	// Used to detect inactive sessions and show "last active" to users
	LastUsedAt time.Time `gorm:"autoUpdateTime"`
	
	// AbsoluteExpiry is the HARD deadline for this session (30 days from creation)
	// Unlike ExpiresAt (which rolls forward), this NEVER changes
	// Forces users to re-authenticate periodically for security
	// Prevents infinite session extension through continuous refreshing
	AbsoluteExpiry time.Time `gorm:"not null"`
	
	// ========== RELATIONSHIPS ==========
	
	// User is the relationship to the User model
	// OnDelete:CASCADE means if user is deleted, all their tokens are deleted too
	User User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}
```

**Migration Note:**
After updating this model, you need to run the migration. GORM will automatically add the new columns to your existing table.

---

## Step 2: Create Session DTOs

### File: `dtos/session.go` (NEW FILE)

**What to create:** Data transfer objects for session responses

**Why:** We don't want to expose raw database models to clients. DTOs control what data is sent.

```go
package dtos

import (
	"time"

	"github.com/google/uuid"
)

// SessionResponse represents a single active session for a user
// This is what we send to the client when they request their active sessions
type SessionResponse struct {
	// ID is the unique identifier for this session
	ID uuid.UUID `json:"id"`
	
	// DeviceInfo is a human-readable description of the device
	// Example: "Chrome on Windows", "Safari on iPhone"
	// Derived from UserAgent parsing
	DeviceInfo string `json:"device_info"`
	
	// Location is a human-readable location (optional)
	// Example: "San Francisco, CA" (if you implement IP geolocation)
	// For now, we'll show "Unknown" or the hashed IP
	Location string `json:"location"`
	
	// CreatedAt shows when this session started
	CreatedAt time.Time `json:"created_at"`
	
	// LastUsedAt shows the last activity time
	LastUsedAt time.Time `json:"last_used_at"`
	
	// IsCurrent indicates if this is the session making the request
	// Helps users identify their current device
	IsCurrent bool `json:"is_current"`
	
	// ExpiresAt shows when this session will expire
	ExpiresAt time.Time `json:"expires_at"`
}

// TokenMetadata holds metadata to store with a refresh token
// This is passed from handlers to repositories when creating tokens
type TokenMetadata struct {
	// UserAgent from the HTTP request header
	UserAgent string
	
	// IPAddress from the HTTP request
	IPAddress string
	
	// DeviceID from the client (optional, from X-Device-ID header)
	DeviceID string
}
```

---

## Step 3: Update Repository Interface

### File: `repositories/interfaces.go`

**What to change:** Update `StoreRefreshToken` signature and add new methods

**Why:** The interface needs to accept metadata and provide session management methods

```go
package repositories

import (
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	"github.com/amanguptak/fiber-api/models"
	"github.com/google/uuid"
)

// UserRepository defines the contract for user data operations
type UserRepository interface {
	Create(user *models.User) error
	FindByEmail(email string) (*models.User, error)
	FindByID(id string) (*models.User, error)
	List() ([]models.User, error)
	Update(user *models.User) error
	Delete(user *models.User) error
}

// TokenRepository defines the contract for token operations
type TokenRepository interface {
	// StoreRefreshToken creates a new refresh token with metadata
	// UPDATED: Now accepts metadata parameter for device tracking
	// 
	// Parameters:
	//   - userID: The user this token belongs to
	//   - token: The raw token string (will be hashed before storage)
	//   - expiresAt: The rolling expiry time (7 days from now)
	//   - metadata: Device and session information (NEW)
	//
	// The function will automatically:
	//   - Hash the token before storage
	//   - Hash the IP address for privacy
	//   - Set AbsoluteExpiry to 30 days from now
	//   - Set CreatedAt to current time
	StoreRefreshToken(
		userID uuid.UUID,
		token string,
		expiresAt time.Time,
		metadata dtos.TokenMetadata, // NEW PARAMETER
	) error

	// RotateRefreshToken exchanges an old token for a new one
	// This method now also:
	//   - Checks AbsoluteExpiry (hard 30-day limit)
	//   - Updates LastUsedAt timestamp
	RotateRefreshToken(oldToken string) (string, string, error)

	// RevokeRefreshToken marks a token as revoked (for logout)
	RevokeRefreshToken(token string) error

	// GetUserSessions retrieves all active sessions for a user (NEW)
	// Returns a list of all non-revoked tokens with their metadata
	// Used for the "active sessions" feature
	//
	// Parameters:
	//   - userID: The user whose sessions to retrieve
	//
	// Returns:
	//   - []models.RefreshToken: List of active sessions
	//   - error: Any database error
	GetUserSessions(userID uuid.UUID) ([]models.RefreshToken, error)

	// RevokeSession revokes a specific session by its ID (NEW)
	// Used when a user wants to log out a specific device
	//
	// Parameters:
	//   - tokenID: The ID of the token/session to revoke
	//
	// Returns:
	//   - error: Any database error
	RevokeSession(tokenID uuid.UUID) error
}
```

---

## Step 4: Update Token Repository Implementation

### File: `repositories/token_repository.go`

**What to change:** Implement the updated interface methods

**Why:** The repository needs to handle metadata storage and new session management features

```go
package repositories

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	apperrors "github.com/amanguptak/fiber-api/errors"
	"github.com/amanguptak/fiber-api/dtos"
	"github.com/amanguptak/fiber-api/helpers"
	"github.com/amanguptak/fiber-api/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// HashToken creates a SHA-256 hash of a token
// This is a helper function used internally by the repository
func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// hashIP creates a SHA-256 hash of an IP address (NEW HELPER)
// We hash IPs for privacy compliance (GDPR, CCPA, etc.)
// This way we can still detect unusual locations without storing raw IPs
//
// Example:
//   Input:  "192.168.1.1"
//   Output: "a1b2c3d4..." (64-character hex string)
func hashIP(ip string) string {
	hash := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(hash[:])
}

type tokenRepo struct {
	db *gorm.DB
}

func NewTokenRepository(db *gorm.DB) TokenRepository {
	return &tokenRepo{db: db}
}

// StoreRefreshToken saves a refresh token with metadata to the database
// UPDATED: Now accepts and stores metadata
func (r *tokenRepo) StoreRefreshToken(
	userID uuid.UUID,
	token string,
	expiresAt time.Time,
	metadata dtos.TokenMetadata, // NEW PARAMETER
) error {
	// Create the refresh token model with all fields
	refreshToken := models.RefreshToken{
		// Basic token fields
		UserID:    userID,
		TokenHash: HashToken(token), // Hash the token for security
		ExpiresAt: expiresAt,        // Rolling expiry (7 days)

		// NEW: Metadata fields
		UserAgent: metadata.UserAgent,        // Store browser/device info
		IPAddress: hashIP(metadata.IPAddress), // Hash IP for privacy
		DeviceID:  metadata.DeviceID,         // Optional device identifier

		// NEW: Absolute expiry (hard 30-day limit)
		// This is set ONCE and never changes, unlike ExpiresAt
		// Forces re-authentication after 30 days even if user keeps refreshing
		AbsoluteExpiry: time.Now().Add(30 * 24 * time.Hour),

		// CreatedAt and LastUsedAt are set automatically by GORM
	}

	// Insert into database
	return r.db.Create(&refreshToken).Error
}

// RotateRefreshToken implements the secure token rotation flow
// UPDATED: Now checks AbsoluteExpiry and updates LastUsedAt
func (r *tokenRepo) RotateRefreshToken(oldTokenString string) (string, string, error) {
	// Start a database transaction for atomicity
	tx := r.db.Begin()

	var dbToken models.RefreshToken
	hash := HashToken(oldTokenString)

	// Step 1: Find the old token in the database
	if err := tx.Where("token_hash = ?", hash).First(&dbToken).Error; err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", "", apperrors.ErrNotFound
		}
		return "", "", err
	}

	// Step 2: Check if the token has expired (rolling expiry)
	if time.Now().After(dbToken.ExpiresAt) {
		tx.Rollback()
		return "", "", fmt.Errorf("token has expired")
	}

	// Step 3: NEW - Check absolute expiry (hard 30-day limit)
	// This prevents infinite session extension through continuous refreshing
	if time.Now().After(dbToken.AbsoluteExpiry) {
		tx.Rollback()
		// Force user to log in again
		return "", "", fmt.Errorf("session expired after 30 days, please log in again")
	}

	// Step 4: Reuse Detection (Security Critical)
	if dbToken.IsRevoked {
		// Someone is trying to reuse an old token - possible theft!
		// Revoke ALL tokens for this user immediately
		tx.Model(&models.RefreshToken{}).
			Where("user_id=?", dbToken.UserID).
			Update("is_revoked", true)

		tx.Commit()
		return "", "", fmt.Errorf("token reuse detected")
	}

	// Step 5: Mark the current token as used (revoked)
	dbToken.IsRevoked = true
	// LastUsedAt is automatically updated by GORM (autoUpdateTime)
	if err := tx.Save(&dbToken).Error; err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 6: Generate new access token
	newAccessToken, err := helpers.GenerateAccessToken(dbToken.UserID.String())
	if err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 7: Generate new refresh token
	newRefreshToken, err := helpers.GenerateRefreshToken(dbToken.UserID.String())
	if err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 8: Save the new refresh token
	// IMPORTANT: We preserve the original AbsoluteExpiry and metadata
	newDbToken := models.RefreshToken{
		UserID:    dbToken.UserID,
		TokenHash: HashToken(newRefreshToken),
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour), // New rolling expiry

		// Preserve metadata from original session
		UserAgent: dbToken.UserAgent,
		IPAddress: dbToken.IPAddress,
		DeviceID:  dbToken.DeviceID,

		// CRITICAL: Keep the SAME AbsoluteExpiry as the original token
		// This ensures the 30-day limit is enforced from the original login
		AbsoluteExpiry: dbToken.AbsoluteExpiry,
	}

	if err := tx.Create(&newDbToken).Error; err != nil {
		tx.Rollback()
		return "", "", err
	}

	// Step 9: Commit the transaction
	tx.Commit()

	return newAccessToken, newRefreshToken, nil
}

// RevokeRefreshToken marks a token as revoked (for logout)
func (r *tokenRepo) RevokeRefreshToken(token string) error {
	hash := HashToken(token)

	return r.db.Model(&models.RefreshToken{}).
		Where("token_hash = ?", hash).
		Update("is_revoked", true).Error
}

// GetUserSessions retrieves all active sessions for a user (NEW METHOD)
// This powers the "active sessions" feature where users can see all their devices
func (r *tokenRepo) GetUserSessions(userID uuid.UUID) ([]models.RefreshToken, error) {
	var sessions []models.RefreshToken

	// Find all non-revoked tokens for this user
	// Order by last used (most recent first)
	err := r.db.Where("user_id = ? AND is_revoked = false", userID).
		Order("last_used_at DESC").
		Find(&sessions).Error

	return sessions, err
}

// RevokeSession revokes a specific session by its ID (NEW METHOD)
// Used when a user wants to log out a specific device
func (r *tokenRepo) RevokeSession(tokenID uuid.UUID) error {
	return r.db.Model(&models.RefreshToken{}).
		Where("id = ?", tokenID).
		Update("is_revoked", true).Error
}
```

---

## Step 5: Update Auth Handler

### File: `handlers/auth.go`

**What to change:** Extract metadata, parse user-agent, and add session management endpoints

**Why:** Handlers need to collect device information from HTTP requests and provide friendly device names to users

### Step 5.1: Install User-Agent Parser

First, install the user-agent parsing library:

```bash
go get github.com/mssola/user_agent
```

### Step 5.2: Add Import

Add this import at the top of `handlers/auth.go`:

```go
import (
	"errors"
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
	ua "github.com/mssola/user_agent"  // NEW: User-agent parser
	"golang.org/x/crypto/bcrypt"
)
```

### Step 5.3: Add Helper Functions

**Add these helper functions at the top of the file (after imports):**

```go
// extractMetadata extracts device and session metadata from the HTTP request
// This is called during login and registration to capture device context
//
// Returns:
//   - TokenMetadata with UserAgent, IPAddress, and optional DeviceID
func extractMetadata(c *fiber.Ctx) dtos.TokenMetadata {
	return dtos.TokenMetadata{
		// User-Agent header contains browser and OS information
		// Example: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36..."
		UserAgent: c.Get("User-Agent"),

		// c.IP() gets the client's IP address
		// Fiber automatically handles X-Forwarded-For and X-Real-IP headers
		IPAddress: c.IP(),

		// X-Device-ID is an optional custom header clients can send
		// Useful for mobile apps to send a persistent device identifier
		// Web apps can generate and store this in localStorage
		DeviceID: c.Get("X-Device-ID"),
	}
}

// parseUserAgent converts raw user agent string to friendly device description
// This makes the device list user-friendly instead of showing technical strings
//
// Examples:
//   Input:  "Mozilla/5.0 (Windows NT 10.0; Win64; x64)..."
//   Output: "Chrome 120 on Windows (Desktop)"
//
//   Input:  "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)..."
//   Output: "Safari 17 on iOS (Mobile)"
func parseUserAgent(uaString string) string {
	// Handle empty user agent
	if uaString == "" {
		return "Unknown Device"
	}

	// Parse the user agent string
	parser := ua.New(uaString)

	// Get browser name and version
	// Example: "Chrome", "120"
	browserName, browserVersion := parser.Browser()

	// Get operating system
	// Example: "Windows", "iOS", "macOS", "Android"
	osInfo := parser.OS()

	// Determine device type based on user agent
	var deviceType string
	if parser.Mobile() {
		deviceType = "Mobile"
	} else if parser.Tablet() {
		deviceType = "Tablet"
	} else {
		deviceType = "Desktop"
	}

	// Build friendly string
	// Format: "Browser Version on OS (DeviceType)"
	return fmt.Sprintf("%s %s on %s (%s)",
		browserName,
		browserVersion,
		osInfo,
		deviceType,
	)
}
```

### Step 5.4: Update Register Method

Find this line in `Register`:
```go
if err := h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour)); err != nil {
```

Replace with:
```go
// Extract metadata from the request
metadata := extractMetadata(c)

// Store refresh token with metadata
if err := h.TokenRepo.StoreRefreshToken(
	user.ID,
	refreshToken,
	time.Now().Add(7*24*time.Hour),
	metadata, // NEW: Pass metadata
); err != nil {
```

### Step 5.5: Update Login Method

Find this line in `Login`:
```go
if err := h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour)); err != nil {
```

Replace with:
```go
// Extract metadata from the request
metadata := extractMetadata(c)

// Store refresh token with metadata
if err := h.TokenRepo.StoreRefreshToken(
	user.ID,
	refreshToken,
	time.Now().Add(7*24*time.Hour),
	metadata, // NEW: Pass metadata
); err != nil {
```

### Step 5.6: Add Session Management Endpoints

**Add these new endpoints at the end of the file:**

```go
// GetSessions retrieves all active sessions for the current user
// GET /api/sessions
// This allows users to see all devices they're logged in on
//
// Response example:
// [
//   {
//     "id": "123...",
//     "device_info": "Chrome 120 on Windows (Desktop)",
//     "location": "Unknown",
//     "created_at": "2024-12-01T10:00:00Z",
//     "last_used_at": "2024-12-08T14:00:00Z",
//     "is_current": true,
//     "expires_at": "2024-12-15T14:00:00Z"
//   }
// ]
func (h *AuthHandler) GetSessions(c *fiber.Ctx) error {
	// Get the user ID from the JWT (set by middleware)
	userID := c.Locals("user_id").(string)
	uid, err := uuid.Parse(userID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid user ID",
		})
	}

	// Fetch all active sessions from the repository
	sessions, err := h.TokenRepo.GetUserSessions(uid)
	if err != nil {
		log.Printf("Error fetching sessions: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch sessions",
		})
	}

	// Convert to response DTOs
	// We don't want to expose raw database models to clients
	var response []dtos.SessionResponse
	for _, session := range sessions {
		response = append(response, dtos.SessionResponse{
			ID: session.ID,
			// Parse user agent to get friendly device name
			// Example: "Chrome 120 on Windows (Desktop)"
			DeviceInfo: parseUserAgent(session.UserAgent),
			// Location is "Unknown" for now
			// Future enhancement: Implement IP geolocation
			Location:   "Unknown",
			CreatedAt:  session.CreatedAt,
			LastUsedAt: session.LastUsedAt,
			// TODO: Implement current session detection
			// Compare session ID with current refresh token
			IsCurrent: false,
			ExpiresAt: session.ExpiresAt,
		})
	}

	return c.JSON(response)
}

// RevokeSession revokes a specific session (logs out a specific device)
// DELETE /api/sessions/:id
// This allows users to remotely log out other devices
//
// Use case: User sees "Chrome on Windows" logged in but they're not using it
// They can click "Revoke" to log out that device immediately
func (h *AuthHandler) RevokeSession(c *fiber.Ctx) error {
	// Get the session ID from the URL parameter
	sessionID := c.Params("id")
	sid, err := uuid.Parse(sessionID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid session ID",
		})
	}

	// Revoke the session in the database
	// This marks is_revoked = true, preventing further use
	if err := h.TokenRepo.RevokeSession(sid); err != nil {
		log.Printf("Error revoking session: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to revoke session",
		})
	}

	return c.JSON(fiber.Map{
		"message": "Session revoked successfully",
	})
}
```

---

## Step 6: Update Routes

### File: `routes/routes.go`

**What to change:** Add routes for session management

**Why:** Users need endpoints to view and manage their sessions

Add these routes in the protected section:

```go
// Protected routes (authentication required)
api := app.Group("/api", middleware.IsAuthenticated)
api.Get("/users", userHandler.GetUsers)
api.Get("/users/:id", userHandler.GetUser)
api.Patch("/users/:id", userHandler.UpdateUser)
api.Delete("/users/:id", userHandler.DeleteUser)

// NEW: Session management routes
api.Get("/sessions", authHandler.GetSessions)       // View all active sessions
api.Delete("/sessions/:id", authHandler.RevokeSession) // Revoke a specific session
```

---

## Testing Checklist

After implementing all changes:

- [ ] Run the app - GORM will auto-migrate the new columns
- [ ] Register a new user - check database for metadata
- [ ] Login from different browsers - see different sessions
- [ ] Call GET /api/sessions - see all active sessions
- [ ] Call DELETE /api/sessions/:id - revoke a session
- [ ] Try to refresh after 30 days (manually update AbsoluteExpiry in DB to test)

---

## What You've Achieved

✅ **Security**: Track device and location for each session  
✅ **User Control**: Users can see and manage all active sessions  
✅ **Compliance**: Audit trail of all session activity  
✅ **Session Limits**: Hard 30-day limit prevents infinite sessions  
✅ **Privacy**: IP addresses are hashed before storage  

This is **enterprise-grade session management** used by Google, Facebook, and GitHub!
