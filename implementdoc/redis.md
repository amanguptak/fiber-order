# Redis Rate Limiting Implementation Guide

## Table of Contents
1. [Architecture Overview](#architecture-overview)
2. [Step-by-Step Implementation](#step-by-step-implementation)
3. [Code Explanations](#code-explanations)
4. [Testing Guide](#testing-guide)

---

## Architecture Overview

### What We're Building

```
┌─────────────────────────────────────────────────────────┐
│ Client Request                                          │
└────────────────┬────────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────────────────────────┐
│ Fiber Application (Golang)                              │
│                                                          │
│  1. Extract IP Address: c.IP()                          │
│     → "192.168.1.100"                                   │
│                                                          │
│  2. Rate Limiter Middleware                             │
│     → Check Redis for IP's request count               │
│                                                          │
│  3. Decision:                                           │
│     If count < 100 → Allow & Increment                  │
│     If count >= 100 → Reject (429)                      │
└────────────────┬────────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────────────────────────┐
│ Redis Server                                            │
│                                                          │
│ Key: "rate_limit:192.168.1.100"                         │
│ Value: 75                                               │
│ TTL: 60 seconds                                         │
└─────────────────────────────────────────────────────────┘
```

### Why Each Component?

**Golang (Fiber):**
- Handles HTTP requests
- Extracts client IP address
- Enforces rate limit logic

**Redis:**
- Fast in-memory storage
- Atomic increment operations
- Automatic key expiration (TTL)
- Shared across multiple app instances

**IP-based Limiting:**
- Works for all users (authenticated or not)
- Fair per-client limits
- Industry standard

---

## Step-by-Step Implementation

### Step 1: Install Dependencies

**File:** `go.mod`

**What:** Add Redis client libraries

**Why:** We need Go packages to connect to Redis and integrate with Fiber's limiter

**Command:**
```bash
go get github.com/redis/go-redis/v9
go get github.com/gofiber/storage/redis/v3
```

**What these do:**
- `go-redis/v9` - Official Redis client for Go (connects to Redis, executes commands)
- `gofiber/storage/redis/v3` - Fiber's adapter that makes Redis work with Fiber's limiter middleware

---

### Step 2: Create Redis Configuration

**File:** `config/redis.go` (NEW FILE)

**What:** Initialize Redis connection

**Why:** 
- Centralize Redis configuration
- Reusable across the application
- Proper error handling and connection testing

**Code:**
```go
package config

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/redis/go-redis/v9"
)

// RedisClient is the global Redis client instance
// Why global? So we can reuse the same connection across the app
// Redis connections are expensive to create, so we create once and share
var RedisClient *redis.Client

// InitRedis initializes the Redis client and tests the connection
// This function should be called once when the application starts
func InitRedis() error {
    // Create a new Redis client
    // Why these settings?
    RedisClient = redis.NewClient(&redis.Options{
        Addr:     "localhost:6379",  // Redis server address (from docker-compose)
        Password: "",                 // No password (development setup)
        DB:       0,                  // Use default DB (Redis has 16 databases, 0-15)
        
        // Connection pool settings (important for production)
        PoolSize:     10,             // Max 10 concurrent connections
        MinIdleConns: 2,              // Keep 2 connections open even when idle
        
        // Timeouts (prevent hanging)
        DialTimeout:  5 * time.Second,  // Max time to establish connection
        ReadTimeout:  3 * time.Second,  // Max time to read response
        WriteTimeout: 3 * time.Second,  // Max time to write command
    })

    // Test the connection with PING command
    // Why? To fail fast if Redis is not available
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    // PING command - Redis responds with "PONG" if healthy
    pong, err := RedisClient.Ping(ctx).Result()
    if err != nil {
        return fmt.Errorf("failed to connect to Redis: %w", err)
    }

    log.Printf("✅ Redis connected successfully: %s", pong)
    return nil
}

// CloseRedis gracefully closes the Redis connection
// Call this when shutting down the application
func CloseRedis() error {
    if RedisClient != nil {
        return RedisClient.Close()
    }
    return nil
}
```

**Line-by-Line Explanation:**

1. **`var RedisClient *redis.Client`**
   - Global variable to store Redis connection
   - Pointer type because Redis client is a large struct
   - Shared across entire application

2. **`Addr: "localhost:6379"`**
   - Redis server address from docker-compose
   - Port 6379 is Redis default port

3. **`DB: 0`**
   - Redis has 16 databases (0-15)
   - We use DB 0 (default)
   - Could use different DBs for different environments

4. **`PoolSize: 10`**
   - Connection pool with max 10 connections
   - Why? Reusing connections is faster than creating new ones
   - 10 is good for moderate traffic

5. **`Ping(ctx).Result()`**
   - Sends PING command to Redis
   - Returns "PONG" if Redis is healthy
   - Fails if Redis is down or unreachable

---

### Step 3: Create Rate Limiter Middleware

**File:** `middleware/rate_limiter.go` (NEW FILE)

**What:** Middleware that checks rate limits before allowing requests

**Why:**
- Protect API from abuse
- Enforce fair usage
- Return proper HTTP status codes

**Code:**
```go
package middleware

import (
    "time"

    "github.com/amanguptak/fiber-api/config"
    "github.com/gofiber/fiber/v2"
    "github.com/gofiber/fiber/v2/middleware/limiter"
    fiberstorage "github.com/gofiber/storage/redis/v3"
)

// RateLimiter creates and returns a rate limiting middleware
// This middleware runs BEFORE your route handlers
func RateLimiter() fiber.Handler {
    
    // Create Redis storage adapter for Fiber's limiter
    // Why? Limiter needs to store request counts somewhere
    storage := fiberstorage.New(fiberstorage.Config{
        Host:      "localhost",  // Redis host (from docker-compose)
        Port:      6379,         // Redis port
        Database:  0,            // Redis database number
        Reset:     false,        // Don't reset on restart
        
        // TLS settings (disabled for local development)
        TLSConfig: nil,
    })

    // Configure the rate limiter
    return limiter.New(limiter.Config{
        
        // Maximum number of requests allowed
        Max: 100,  // 100 requests per window
        
        // Time window for rate limiting
        Expiration: 1 * time.Minute,  // Reset every 1 minute
        
        // Why these numbers?
        // 100 requests/minute = ~1.67 requests/second
        // Good balance between usability and protection
        
        // Key generator - determines what to track
        // Default uses IP address: c.IP()
        KeyGenerator: func(c *fiber.Ctx) string {
            // Extract client IP address
            // This is what we use to identify unique users
            return c.IP()
        },
        
        // What happens when limit is exceeded?
        LimitReached: func(c *fiber.Ctx) error {
            // Return 429 Too Many Requests
            // This is the standard HTTP status for rate limiting
            return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
                "error": "Rate limit exceeded. Please try again later.",
            })
        },
        
        // Use Redis for storage
        // Why Redis? It's shared across all app instances
        Storage: storage,
        
        // Skip rate limiting for certain requests?
        // Example: Skip for health checks
        // Next: func(c *fiber.Ctx) bool {
        //     return c.Path() == "/health"
        // },
    })
}
```

**Line-by-Line Explanation:**

1. **`fiberstorage.New()`**
   - Creates Redis storage adapter
   - Connects Fiber's limiter to Redis
   - Handles all Redis operations internally

2. **`Max: 100`**
   - Maximum requests allowed
   - Per IP address
   - Within the time window

3. **`Expiration: 1 * time.Minute`**
   - Time window for counting requests
   - After 1 minute, counter resets
   - Uses sliding window algorithm

4. **`KeyGenerator: func(c *fiber.Ctx) string`**
   - Determines what to track
   - `c.IP()` returns client IP address
   - Could also use User ID, API key, etc.

5. **`LimitReached: func(c *fiber.Ctx) error`**
   - Called when limit is exceeded
   - Returns 429 status code
   - Sends error message to client

6. **`Storage: storage`**
   - Tells limiter to use Redis
   - Without this, it would use in-memory storage (not distributed)

---

### Step 4: Update Main Application

**File:** `main.go`

**What:** Initialize Redis and apply rate limiter

**Why:**
- Start Redis connection on app startup
- Apply rate limiter to all routes
- Graceful shutdown

**Changes:**

**Add imports:**
```go
import (
    // ... existing imports
    "github.com/amanguptak/fiber-api/config"
    "github.com/amanguptak/fiber-api/middleware"
)
```

**In main() function, add BEFORE routes setup:**

```go
func main() {
    // ... existing database setup code

    // Initialize Redis connection
    // Why here? We want to fail fast if Redis is unavailable
    if err := config.InitRedis(); err != nil {
        log.Fatal("Failed to initialize Redis:", err)
        // log.Fatal stops the application
        // Better to not start than run without rate limiting
    }
    defer config.CloseRedis()  // Close Redis when app shuts down
    // defer ensures this runs even if app crashes

    app := fiber.New()

    // Apply rate limiter GLOBALLY (to all routes)
    // Why before routes? Middleware runs in order
    // We want to check rate limit BEFORE processing requests
    app.Use(middleware.RateLimiter())

    // ... rest of your code (routes, etc.)
}
```

**Why this order?**
1. Initialize Redis first (needed by rate limiter)
2. Create Fiber app
3. Apply rate limiter (before routes)
4. Setup routes
5. Start server

---

## Code Explanations

### How Rate Limiting Works (Step by Step)

**Request 1 from IP 192.168.1.100:**
```
1. Request arrives → Fiber app
2. Rate limiter middleware runs
3. Checks Redis: GET "rate_limit:192.168.1.100"
   → Returns: nil (key doesn't exist)
4. Creates key: SET "rate_limit:192.168.1.100" 1 EX 60
   → Value: 1, Expires in 60 seconds
5. Allows request ✅
6. Response includes headers:
   X-RateLimit-Limit: 100
   X-RateLimit-Remaining: 99
```

**Request 50 from same IP:**
```
1. Request arrives
2. Checks Redis: GET "rate_limit:192.168.1.100"
   → Returns: 49
3. Increments: INCR "rate_limit:192.168.1.100"
   → New value: 50
4. Checks: 50 < 100? Yes
5. Allows request ✅
6. Headers: X-RateLimit-Remaining: 50
```

**Request 101 from same IP:**
```
1. Request arrives
2. Checks Redis: GET "rate_limit:192.168.1.100"
   → Returns: 100
3. Checks: 100 < 100? No
4. Rejects request ❌
5. Returns: 429 Too Many Requests
6. Headers: X-RateLimit-Remaining: 0
```

**After 60 seconds:**
```
1. Redis key expires (TTL reached)
2. Key deleted automatically
3. Next request creates new key
4. Counter resets to 1
```

---

## Testing Guide

### Test 1: Basic Functionality

```bash
# Start your app
go run main.go

# Make a request
curl -i http://localhost:8000/api/login

# Check response headers
# Should see:
# X-RateLimit-Limit-Minute: 100
# X-RateLimit-Remaining-Minute: 99
```

### Test 2: Exceed Rate Limit

```bash
# Make 101 requests quickly
for i in {1..101}; do 
    curl http://localhost:8000/api/login
done

# Last request should return:
# Status: 429 Too Many Requests
# Body: {"error":"Rate limit exceeded. Please try again later."}
```

### Test 3: Check Redis

```bash
# Connect to Redis
docker exec -it fiber-redis redis-cli

# List all keys
KEYS *
# Should see: "rate_limit:127.0.0.1" (or your IP)

# Check value
GET "rate_limit:127.0.0.1"
# Should see: "75" (or current count)

# Check TTL (time to live)
TTL "rate_limit:127.0.0.1"
# Should see: 45 (seconds remaining)
```

### Test 4: Distributed (Multiple Instances)

```bash
# Terminal 1: Start first instance
go run main.go

# Terminal 2: Start second instance on different port
PORT=8001 go run main.go

# Terminal 3: Make requests
# 50 requests to instance 1
for i in {1..50}; do curl http://localhost:8000/api/login; done

# 51 requests to instance 2
for i in {1..51}; do curl http://localhost:8001/api/login; done

# Last request should fail (101 total across both instances)
```

---

## Summary

**Files Created:**
1. `config/redis.go` - Redis connection setup
2. `middleware/rate_limiter.go` - Rate limiting logic

**Files Modified:**
1. `main.go` - Initialize Redis and apply middleware
2. `go.mod` - Add dependencies

**What You Learned:**
- Distributed rate limiting with Redis
- Fiber middleware pattern
- Redis connection pooling
- IP-based request tracking
- Production-grade error handling

**Interview Talking Points:**
- "I implemented distributed rate limiting using Redis and Golang"
- "Used sliding window algorithm for accurate rate limiting"
- "Configured connection pooling for optimal performance"
- "Handled edge cases like Redis failures gracefully"
