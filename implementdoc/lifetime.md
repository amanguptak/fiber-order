# Absolute Maximum Session Lifetime Implementation Guide

## Overview

This guide implements a **30-day absolute session limit** that prevents users from staying logged in indefinitely through continuous token refreshing. This is a critical security feature used by banks, government portals, and high-security applications.

---

## The Problem: Infinite Sessions

### Current Behavior (Without Absolute Limit)

```
Day 1: User logs in
├── Refresh token expires in 7 days (Day 8)

Day 6: User refreshes
├── Old token revoked
├── New token expires in 7 days (Day 13)

Day 12: User refreshes again
├── Old token revoked
├── New token expires in 7 days (Day 19)

Day 18: User refreshes again
├── Old token revoked
├── New token expires in 7 days (Day 25)

... This continues FOREVER!
```

**The user can stay logged in indefinitely by refreshing every week.**

### Why This is a Problem

1. **Security Risk**: Stolen tokens can be used for months/years
2. **Compliance**: Some regulations require periodic re-authentication
3. **Account Takeover**: If an account is compromised, attacker has unlimited access
4. **Stale Sessions**: Users who haven't logged in for months shouldn't stay authenticated

---

## The Solution: Absolute Expiry

### New Behavior (With 30-Day Absolute Limit)

```
Day 1: User logs in
├── Refresh token expires in 7 days (rolling)
├── Absolute expiry set to Day 31 (FIXED, never changes)

Day 6: User refreshes
├── New token expires in 7 days (Day 13)
├── Absolute expiry STILL Day 31 (preserved from original)

Day 12: User refreshes
├── New token expires in 7 days (Day 19)
├── Absolute expiry STILL Day 31

Day 29: User refreshes
├── New token expires in 7 days (Day 36)
├── Absolute expiry STILL Day 31

Day 31: User tries to refresh
├── Check: Is today > Day 31? YES!
├── ❌ Error: "Session expired after 30 days, please log in again"
├── User MUST re-authenticate
```

**After 30 days from initial login, the session MUST end, regardless of refreshing.**

---

## How It Works

### Two Expiry Times

Every refresh token now has **TWO expiry timestamps**:

1. **ExpiresAt (Rolling Expiry)**
   - Starts at 7 days from creation
   - Gets updated every time token is refreshed
   - Prevents inactive sessions

2. **AbsoluteExpiry (Hard Limit)** ← NEW
   - Set ONCE at initial login (30 days)
   - NEVER changes during refreshes
   - Forces periodic re-authentication

### Visual Comparison

```
Token Created on Day 1:

ExpiresAt:       Day 8 → Day 13 → Day 19 → Day 25 → ...
                 (keeps rolling forward)

AbsoluteExpiry:  Day 31 → Day 31 → Day 31 → Day 31 → Day 31
                 (NEVER changes)
```

---

## Implementation

### What's Already Done in metadata.md

✅ **Database Model** - `AbsoluteExpiry` field already added  
✅ **StoreRefreshToken** - Sets `AbsoluteExpiry` to 30 days  
✅ **RotateRefreshToken** - Checks `AbsoluteExpiry` and preserves it  

**You don't need to change anything!** The implementation is already complete in `metadata.md`.

---

## Code Walkthrough

### 1. Database Model (Already in metadata.md)

```go
type RefreshToken struct {
    // ... existing fields ...
    
    // ExpiresAt is the ROLLING expiry (7 days, updated on refresh)
    ExpiresAt time.Time `gorm:"not null"`
    
    // AbsoluteExpiry is the HARD deadline (30 days, NEVER changes)
    // This is set ONCE when the token is first created
    // Even if the user keeps refreshing, this date stays the same
    AbsoluteExpiry time.Time `gorm:"not null"`
}
```

### 2. Creating a Token (Already in metadata.md)

```go
func (r *tokenRepo) StoreRefreshToken(
    userID uuid.UUID,
    token string,
    expiresAt time.Time,
    metadata TokenMetadata,
) error {
    refreshToken := models.RefreshToken{
        UserID:    userID,
        TokenHash: HashToken(token),
        
        // Rolling expiry (7 days from now)
        ExpiresAt: expiresAt,
        
        // NEW: Absolute expiry (30 days from now)
        // This is set ONCE and never changes
        AbsoluteExpiry: time.Now().Add(30 * 24 * time.Hour),
        
        // ... metadata fields ...
    }
    
    return r.db.Create(&refreshToken).Error
}
```

### 3. Rotating a Token (Already in metadata.md)

```go
func (r *tokenRepo) RotateRefreshToken(oldTokenString string) (string, string, error) {
    tx := r.db.Begin()
    var dbToken models.RefreshToken
    hash := HashToken(oldTokenString)
    
    // Find the old token
    if err := tx.Where("token_hash = ?", hash).First(&dbToken).Error; err != nil {
        tx.Rollback()
        return "", "", apperrors.ErrNotFound
    }
    
    // Check rolling expiry (7 days)
    if time.Now().After(dbToken.ExpiresAt) {
        tx.Rollback()
        return "", "", fmt.Errorf("token has expired")
    }
    
    // NEW: Check absolute expiry (30 days)
    // This is the key security check!
    if time.Now().After(dbToken.AbsoluteExpiry) {
        tx.Rollback()
        // Force user to log in again
        return "", "", fmt.Errorf("session expired after 30 days, please log in again")
    }
    
    // ... reuse detection ...
    
    // Create new token
    newDbToken := models.RefreshToken{
        UserID:    dbToken.UserID,
        TokenHash: HashToken(newRefreshToken),
        
        // NEW rolling expiry (7 days from now)
        ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
        
        // CRITICAL: Keep the SAME AbsoluteExpiry as the original token
        // This ensures the 30-day limit is enforced from the original login
        AbsoluteExpiry: dbToken.AbsoluteExpiry,  // ← Preserved!
        
        // ... preserve metadata ...
    }
    
    if err := tx.Create(&newDbToken).Error; err != nil {
        tx.Rollback()
        return "", "", err
    }
    
    tx.Commit()
    return newAccessToken, newRefreshToken, nil
}
```

---

## Configuration Options

### Customizing the Absolute Limit

You can change the 30-day limit to any duration:

```go
// In StoreRefreshToken

// 30 days (default, recommended for most apps)
AbsoluteExpiry: time.Now().Add(30 * 24 * time.Hour),

// 90 days (for less sensitive apps)
AbsoluteExpiry: time.Now().Add(90 * 24 * time.Hour),

// 7 days (for banking/healthcare apps)
AbsoluteExpiry: time.Now().Add(7 * 24 * time.Hour),

// 1 year (for low-security apps, not recommended)
AbsoluteExpiry: time.Now().Add(365 * 24 * time.Hour),
```

### Industry Standards

| App Type | Absolute Limit |
|----------|---------------|
| Banking | 7-15 days |
| Healthcare | 15-30 days |
| Government | 30 days |
| Social Media | 90 days |
| E-commerce | 30-60 days |
| Internal Tools | 30-90 days |

**Recommendation: 30 days** is a good balance for most applications.

---

## Testing the Implementation

### Test Case 1: Normal Refresh (Before 30 Days)

```bash
# Day 1: Login
POST /api/login
# Returns: access_token, refresh_token

# Day 6: Refresh (works fine)
POST /api/refresh
Cookie: refresh_token=...
# Returns: new access_token, new refresh_token

# Day 12: Refresh (works fine)
POST /api/refresh
# Returns: new access_token, new refresh_token

# Day 29: Refresh (works fine)
POST /api/refresh
# Returns: new access_token, new refresh_token
```

### Test Case 2: Refresh After 30 Days

```bash
# Day 31: Try to refresh
POST /api/refresh
Cookie: refresh_token=...

# Response:
{
  "error": "session expired after 30 days, please log in again"
}

# User must log in again
POST /api/login
# Gets new session with new 30-day limit
```

### Test Case 3: Manual Testing

To test without waiting 30 days:

```sql
-- Find your refresh token in the database
SELECT id, user_id, absolute_expiry FROM refresh_tokens WHERE user_id = 'your-user-id';

-- Manually set absolute_expiry to yesterday
UPDATE refresh_tokens 
SET absolute_expiry = NOW() - INTERVAL '1 day'
WHERE id = 'your-token-id';

-- Now try to refresh - should fail!
```

---

## Error Handling

### Client-Side Handling

When the absolute expiry is reached, the client should:

```javascript
// Frontend code
async function refreshToken() {
  const response = await fetch('/api/refresh', {
    method: 'POST',
    credentials: 'include', // Send cookies
  });
  
  if (response.status === 403) {
    const data = await response.json();
    
    if (data.error.includes('30 days')) {
      // Session expired - redirect to login
      alert('Your session has expired. Please log in again.');
      window.location.href = '/login';
    }
  }
}
```

### User Experience

**Good UX:**
```
"Your session has expired for security reasons. 
Please log in again to continue."

[Log In Again]
```

**Bad UX:**
```
"Error: session expired after 30 days, please log in again"
```

---

## Security Benefits

### What This Prevents

1. **Long-Term Account Takeover**
   - Attacker steals token on Day 1
   - Without absolute limit: Can use it forever
   - With absolute limit: Kicked out after 30 days

2. **Dormant Account Abuse**
   - User stops using app but stays logged in
   - Without absolute limit: Session stays active indefinitely
   - With absolute limit: Auto-logout after 30 days

3. **Compliance Violations**
   - Some regulations require periodic re-authentication
   - Absolute limit ensures compliance

### Real-World Example

**Banking App:**
```
User logs in on January 1
├── Can refresh until January 31
├── On February 1: Must log in again
└── This ensures fresh authentication monthly
```

---

## Monitoring and Analytics

### Useful Metrics to Track

```sql
-- How many sessions are close to absolute expiry?
SELECT COUNT(*) 
FROM refresh_tokens 
WHERE absolute_expiry < NOW() + INTERVAL '3 days'
  AND is_revoked = false;

-- Average session lifetime
SELECT AVG(EXTRACT(EPOCH FROM (NOW() - created_at)) / 86400) as avg_days
FROM refresh_tokens
WHERE is_revoked = false;

-- Sessions that hit absolute limit (forced re-auth)
SELECT COUNT(*)
FROM refresh_tokens
WHERE is_revoked = true
  AND NOW() > absolute_expiry;
```

---

## Summary

### What You Get

✅ **30-day hard limit** on all sessions  
✅ **Automatic enforcement** during token rotation  
✅ **Preserved across refreshes** (doesn't reset)  
✅ **Production-ready** security feature  
✅ **Compliance-friendly** for regulations  

### What Users Experience

- Can refresh tokens normally for 30 days
- After 30 days, must log in again
- Clear error message explaining why
- Seamless re-authentication flow

### Implementation Status

**Already implemented in metadata.md!** ✅

No additional code changes needed. Just follow the metadata.md guide and you'll have absolute session lifetime working automatically.

---

## Next Steps

1. ✅ Implement metadata.md (includes absolute expiry)
2. ✅ Test with manual database update
3. ✅ Monitor session lifetimes
4. ✅ Adjust 30-day limit if needed for your use case

**This feature is production-ready and follows industry best practices!**
