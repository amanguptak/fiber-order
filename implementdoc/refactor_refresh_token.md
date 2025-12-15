# Refactor: Switch Refresh Token to Random String (Opaque)

Currently, we use JWTs for Refresh Tokens. We are switching to **Cryptographically Secure Random Strings** (Opaque Tokens) for better security and efficiency.

---

## 🛠️ Step-by-Step Implementation

### Step 1: Create Secure Random Generator
We need a helper to generate random strings (like `a1b2-c3d4...`).

**File:** `services/auth/helpers/random_helper.go` (Create New File)

```go
package helpers

import (
    "crypto/rand"
    "encoding/hex"
)

// GenerateRandomString generates a secure random string of specified length (in bytes).
// Example: n=32 -> Returns 64-character hex string.
func GenerateRandomString(n int) (string, error) {
    bytes := make([]byte, n)
    if _, err := rand.Read(bytes); err != nil {
        return "", err
    }
    return hex.EncodeToString(bytes), nil
}
```

### Step 2: Update `jwt_helper.go`
**REMOVE** the `GenerateRefreshToken` function from here.  
We keep `GenerateAccessToken` (JWT) because Access Tokens *should* be JWTs.

### Step 3: Update `token_repository_impl.go` (Rotate Logic)
We need to update how we generate and validate tokens during rotation.

**Changes:**
1.  Use `GenerateRandomString(32)` instead of `GenerateRefreshToken(jwt)`.
2.  Stop parsing JWTs. Just hash the incoming string directly.

```go
// In RotateRefreshToken function:

// OLD Code:
// newRefreshToken, err := helpers.GenerateRefreshToken(dbToken.UserID.String())

// NEW Code:
// Generate 32 bytes of entropy (secure)
newRefreshToken, err := helpers.GenerateRandomString(32) 
if err != nil {
    tx.Rollback()
    return "", "", err
}

// ... rest of the logic (Hashing, Saving to DB) remains the same!
// Because we already hash the token before saving, it handles random strings perfectly.
```

### Step 4: Update `auth_handler.go` (Login & Register)
Update the places where we create the initial refresh token.

```go
// In Register and Login functions:

// OLD:
// refreshToken, err := helpers.GenerateRefreshToken(user.ID.String())

// NEW:
refreshToken, err := helpers.GenerateRandomString(32)
if err != nil {
    return c.Status(fiber.StatusInternalServerError).JSON(...)
}
```

---

## ✅ Why is this better?
1.  **Enforced Security:** You *cannot* validate this token without checking the database (because it contains no info). This guarantees revoked tokens are blocked instantly.
2.  **Smaller:** 64 chars vs ~200 chars for JWT.
3.  **Clean Separation:** Access = JWT (Stateless), Refresh = Opaque (Stateful).
