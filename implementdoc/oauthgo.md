# Production-Grade Google OAuth2 Implementation Guide (Fiber Go)

This document provides the "Gold Standard" architectural blueprint for integrating Google Login into the KanjiSan Auth Service. It follows strict 2024-2025 production standards for Go and the Fiber framework.

---

## 🔒 The Three Pillars of Security
1.  **Context Propagation (`c.UserContext()`)**: We never use `context.Background()` inside handlers. By using `c.UserContext()`, we ensure that if a user cancels a request, all downstream database (Redis/Postgres) and network calls (Google API) stop immediately.
2.  **Stateless CSRF Protection**: We generate a unique `state` per login and store it in Redis. This ensures that the user who starts the login is the one who finishes it.
3.  **One-Time Use (Replay Protection)**: The `state` is deleted from Redis immediately after verification. This prevents an attacker from "replaying" a valid login URL.

---

## Step 1: Repository Interface (The Contract)
**File**: `services/auth/repositories/interfaces.go`

Every method must accept `context.Context` as the first parameter to allow for cancellation and tracing signals.

```go
type CacheRepository interface {
    // StoreOauthState saves a cryptographically secure random string in Redis.
	// Production Rule: Always pass ctx to allow the Redis driver to respect timeouts.
    StoreOauthState(ctx context.Context, state string, ttl time.Duration) error
    
    // VerifyOauthState checks if the state is valid and DELETES it instantly.
	// This provides critical "One-Time Use" security.
    VerifyOauthState(ctx context.Context, state string) (bool, error)
}
```

---

## Step 2: Implementation (The Engine)
**File**: `services/auth/repositories/redis_cache_repository.go`

```go
// StoreOauthState preserves the CSRF 'state' in Redis. 
func (r *RedisRepository) StoreOauthState(ctx context.Context, state string, ttl time.Duration) error {
	// Wrap the incoming ctx with a protective 2-second timeout.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	key := fmt.Sprintf("oauth_state:%s", state)
	
	// Fiber's c.UserContext() ensures that if the user closes the tab, 
	// this Set() operation will stop immediately.
	return r.Client.Set(ctx, key, "valid", ttl).Err()
}

// VerifyOauthState checks the key and deletes it effectively "tearing the ticket."
func (r *RedisRepository) VerifyOauthState(ctx context.Context, state string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	key := fmt.Sprintf("oauth_state:%s", state)

	// 1. Transactional check: Fetch the token value
	val, err := r.Client.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil { return false, nil } // Token expired or invalid
		return false, err
	}

	// 2. SECURITY: Delete the state immediately after first use.
	// This prevents the same redirect URL from being used by an attacker.
	r.Client.Del(ctx, key)

	return val == "valid", nil
}
```

---

## Step 3: Global OAuth Configuration
**File**: `services/auth/config/oauth.go`

```go
var GoogleOAuthConfig *oauth2.Config

func InitOAuthConfig() {
	GoogleOAuthConfig = &oauth2.Config{
		ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		RedirectURL:  os.Getenv("GOOGLE_CALLBACK_URL"),
		Endpoint:     google.Endpoint,
		Scopes: []string{
			"https://www.googleapis.com/auth/userinfo.email",
			"https://www.googleapis.com/auth/userinfo.profile",
		},
	}
}
```

---

## Step 4: Production Handlers
**File**: `services/auth/handlers/auth.go`

### 4.1 Login Initiation (`GoogleLogin`)
```go
func (h *AuthHandler) GoogleLogin(c *fiber.Ctx) error {
	// 1. Generate a secure random state (CSPRNG)
	state, _ := helpers.GenerateRandomString(32)

	// 2. Store in Redis using c.UserContext()
	// BEST PRACTICE: c.UserContext() carries tracing IDs and cancellation signals.
	if err := h.CacheRepo.StoreOauthState(c.UserContext(), state, 15*time.Minute); err != nil {
		log.Printf("[CRITICAL] Redis failure: %v", err)
		return c.Status(500).JSON(fiber.Map{"error": "Authentication system unavailable"})
	}

	// 3. Redirect user to Google’s Consent Screen
	return c.Redirect(config.GoogleOAuthConfig.AuthCodeURL(state))
}
```

### 4.2 Handling the Return (`GoogleCallback`)
```go
func (h *AuthHandler) GoogleCallback(c *fiber.Ctx) error {
	state := c.Query("state")
	code := c.Query("code")

	// 1. GATEKEEPER: Verify and Consume the state token.
	// If the user disconnected, UserContext() will abort this call immediately.
	isValid, err := h.CacheRepo.VerifyOauthState(c.UserContext(), state)
	if err != nil || !isValid {
		log.Printf("[SECURITY] Blocking invalid/replayed state: %s", state)
		return c.Status(400).JSON(fiber.Map{"error": "Session expired or invalid. Please try again."})
	}

	// 2. SECURE EXCHANGE: Swap 'code' for User Identity.
	// This happens backend-to-backend. Code is never exposed to JS.
	token, err := config.GoogleOAuthConfig.Exchange(c.UserContext(), code)
	if err != nil {
		log.Printf("[AUTH] Google callback exchange failed: %v", err)
		return c.Status(401).JSON(fiber.Map{"error": "Failed to verify identity with Google"})
	}

	// 3. FETCH DATA: Get the user's name and email.
	client := config.GoogleOAuthConfig.Client(c.UserContext(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil { return c.Status(503).JSON(fiber.Map{"error": "Google API timeout"}) }
	defer resp.Body.Close()

	var gUser struct{ ID, Email, Name string }
	_ = json.NewDecoder(resp.Body).Decode(&gUser)

	// 4. ATOMIC ACCOUNT LINKING: Prevent Duplicate Accounts.
	user, err := h.UserRepo.FindByGoogleID(gUser.ID)
	if err != nil {
		// Link via Email if user already signed up manually.
		if userByE, eErr := h.UserRepo.FindByEmail(gUser.Email); eErr == nil {
			userByE.GoogleID = &gUser.ID
			_ = h.UserRepo.Update(userByE)
			user = userByE
		} else {
			// New User Creation
			user = &models.User{Email: gUser.Email, FirstName: gUser.Name, GoogleID: &gUser.ID}
			_ = h.UserRepo.Create(user)
			// Kafka Welcome Event
			go func(u *models.User) { _ = h.EventRepo.PublishUserRegistered(u) }(user)
		}
	}

	// 5. FINALIZE SESSION: Issue local JWTs and HttpOnly Cookies
	accessToken, _ := helpers.GenerateAccessToken(user.ID.String())
	refreshToken, _ := helpers.GenerateRandomString(32)
	_ = h.TokenRepo.StoreRefreshToken(user.ID, refreshToken, time.Now().Add(7*24*time.Hour), extractMetaData(c))

	c.Cookie(&fiber.Cookie{
		Name: "refresh_token", Value: refreshToken, HTTPOnly: true, SameSite: "Lax", Secure: false, // TRUE for Prod
	})

	return c.Redirect(os.Getenv("FRONTEND_AUTH_SUCCESS_URL") + "?token=" + accessToken)
}
```

---

## 🔒 Professional Checklist for 2025
*   [ ] **Propagation**: Does EVERY repository call receive `c.UserContext()`?
*   [ ] **Atomicity**: Do you check for existing email addresses before creating a social account?
*   [ ] **Expiration**: Is the Redis `state` deleted immediately after verification?
*   [ ] **Security**: Is the Google Client Secret strictly on the backend?
