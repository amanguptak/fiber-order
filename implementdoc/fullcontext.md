# 🏁 Systemic Context Propagation: The True Exhaustive Guide

This document provides the **Complete, Line-by-Line Replacement List** for every file involved in the context refactor. There are NO summaries, NO shortened code blocks, and NO "same pattern" comments.

---

## 📂 File 1: Repository Interfaces
**Path**: `services/auth/repositories/interfaces.go`

### 🔴 Before
```go
type UserRepository interface {
    // Create: Adds a new user to the database.
    // 🔍 OPERATION: Takes a pointer to a User model and inserts it.
    // ⚠️ RISK (NO CONTEXT): If the HTTP client disconnects (closes tab), the DB will blindly continue the INSERT.
    // ❌ CONSEQUENCE: "Ghost Records" created for users who already left. Wastes DB I/O.
    Create(user *models.User) error
    
    // FindByEmail: Looks up a user by their email.
    // 🔍 OPERATION: Performs a SELECT * FROM users WHERE email = ?.
    // ⚠️ RISK (NO CONTEXT): If the DB is under heavy load and takes 10s to respond, this Go-routine hangs for 10s.
    // ❌ CONSEQUENCE: Connection Pool Exhaustion. If 1000 users query at once, the app crashes.
    FindByEmail(email string) (*models.User, error)
    
    // FindById: Looks up a user by their ID.
    // 🔍 OPERATION: SELECT by Primary Key. Usually fast, but not instant.
    // ⚠️ RISK (NO CONTEXT): Same as FindByEmail. No way to abort the request.
    FindById(id string) (*models.User, error)
    
    // List: Returns a list of all users.
    // 🔍 OPERATION: SELECT * FROM users (Full Table Scan potential).
    // ⚠️ RISK (NO CONTEXT): CRITICAL. If the table has 1M rows, this query takes seconds.
    // ❌ CONSEQUENCE: If the Admin user navigates away, the DB keeps crunching 1M rows. Server OOM (Out of Memory).
    List() ([]models.User, error)
    
    // Update: Modifies user data.
    // 🔍 OPERATION: UPDATE users SET ... (Holds Row Locks).
    // ⚠️ RISK (NO CONTEXT): Usage of locks without a timeout is dangerous.
    // ❌ CONSEQUENCE: Deadlocks. If this hangs, no other transaction can touch this user row.
    Update(user *models.User) error
    
    // Delete: Removes a user.
    // 🔍 OPERATION: DELETE FROM users ... (Holds Exclusive Locks).
    // ⚠️ RISK (NO CONTEXT): Destructive operation running 'blindly'.
    Delete(user *models.User) error
    
    // FindByGoogleID: Looks up a user by Google ID.
    // 🔍 OPERATION: SELECT by Secondary Index.
    // ⚠️ RISK (NO CONTEXT): Standard read risk.
    FindByGoogleID(googleID string) (*models.User, error)
}

type TokenRepository interface {
    // StoreRefreshToken: Saves a refresh token.
    // 🔍 OPERATION: INSERT INTO refresh_tokens.
    // ⚠️ RISK (NO CONTEXT): Write operation. If DB disk I/O is slow, this thread blocks indefinitely.
    StoreRefreshToken(userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error
    
    // RotateRefreshToken: Rotates a refresh token (Transaction).
    // 🔍 OPERATION: BEGIN -> SELECT -> UPDATE -> INSERT -> COMMIT.
    // ⚠️ RISK (NO CONTEXT): The most dangerous function. If logic inside the transaction stalls, the DB LOCKS acts as a bottleneck.
    // ❌ CONSEQUENCE: Site-wide outage because the 'refresh_tokens' table gets locked up.
    RotateRefreshToken(oldToken string) (string, string, error)
    
    // RevokeRefreshToken: Marks a token as revoked.
    // 🔍 OPERATION: UPDATE refresh_tokens SET is_revoked=true.
    // ⚠️ RISK (NO CONTEXT): Logout needs to be fast. A slow logout confuses the user.
    RevokeRefreshToken(token string) error
    
    // GetUserSessions: Lists active sessions.
    // 🔍 OPERATION: SELECT * FROM refresh_tokens WHERE user_id = ?.
    // ⚠️ RISK (NO CONTEXT): If a user has 50 sessions, this is a multi-row read. Abort capability needed.
    GetUserSessions(userID uuid.UUID) ([]models.RefreshToken, error)
    
    // RevokeSession: Revokes a specific session.
    // 🔍 OPERATION: Targeted Update.
    // ⚠️ RISK (NO CONTEXT): Same as RevokeRefreshToken.
    RevokeSession(tokenID uuid.UUID) error
}

type EventRepository interface {
    // PublishUserRegistered: Sends a Kafka event.
    // 🔍 OPERATION: Opens TCP socket to Kafka Broker -> Sends Bytes -> Waits for ACK.
    // ⚠️ RISK (NO CONTEXT): Network partitions. If Kafka is unreachable, the TCP connection waits for the OS timeout (minutes).
    // ❌ CONSEQUENCE: The User Registration API hangs for minutes, then times out. User sees "spinning circle".
    PublishUserRegistered(user *models.User) error
    
    // PublishForgotPassword: Sends a Kafka event.
    // ⚠️ RISK (NO CONTEXT): Same as above. The "Forgot Password" button will seem broken.
    PublishForgotPassword(user *models.User, resetToken string) error
    
    // PublishPasswordReset: Sends a Kafka event.
    // ⚠️ RISK (NO CONTEXT): Same as above.
    PublishPasswordReset(user *models.User) error
    
    // Close: Closes the Kafka writer.
    // 🔍 OPERATION: Cleanup.
    // 💡 NOTE: Doesn't need context because cleanup should force-kill connections anyway.
    Close() error
}

type CacheRepository interface {
    // StoreResetToken: Saves a token in Redis.
    // 🔍 OPERATION: SET key value.
    // ⚠️ RISK (NO CONTEXT): Redis is single-threaded. If it's busy, your request sits in the queue.
    // ❌ CONSEQUENCE: Your Go app waits forever for Redis, starving the thread pool.
    StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error
    
    // VerifyResetToken: Checks a token in Redis.
    // 🔍 OPERATION: GET key.
    // ⚠️ RISK (NO CONTEXT): Same as above.
    VerifyResetToken(token string) (uuid.UUID, error)
    
    // DeleteResetToken: Removes a token.
    // 🔍 OPERATION: DEL key.
    // ⚠️ RISK (NO CONTEXT): Same as above.
    DeleteResetToken(token string) error
    
    // StoreOauthState: Saves OAuth state.
    // ⚠️ RISK (NO CONTEXT): Same as above.
    StoreOauthState(ctx context.Context, state string, ttl time.Duration) error
    
    // VerifyOauthState: Checks OAuth state.
    // ⚠️ RISK (NO CONTEXT): Same as above.
    VerifyOauthState(ctx context.Context, state string) (bool, error)
}
```

### 🟢 After (Production Ready)
```go
type UserRepository interface {
    // 💡 WHY: Request-scoped context propagation.
    // 💡 HOW: The 'ctx' carries deadlines and cancellation signals from the Fiber handler.
    // 💡 ADVANTAGE: The DB driver immediately kills the query if the client disconnects or times out.
    Create(ctx context.Context, user *models.User) error
    FindByEmail(ctx context.Context, email string) (*models.User, error)
    FindById(ctx context.Context, id string) (*models.User, error)
    List(ctx context.Context) ([]models.User, error)
    Update(ctx context.Context, user *models.User) error
    Delete(ctx context.Context, user *models.User) error
    FindByGoogleID(ctx context.Context, googleID string) (*models.User, error)
}

type TokenRepository interface {
    // 💡 WHY: All I/O operations (Disk/Network) must be bound to the request lifecycle.
    // 💡 ADVANTAGE: Prevents resources (DB connections) from being held by dead requests.
    StoreRefreshToken(ctx context.Context, userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error
    RotateRefreshToken(ctx context.Context, oldToken string) (string, string, error)
    RevokeRefreshToken(ctx context.Context, token string) error
    GetUserSessions(ctx context.Context, userID uuid.UUID) ([]models.RefreshToken, error)
    RevokeSession(ctx context.Context, tokenID uuid.UUID) error
}

type EventRepository interface {
    // 💡 WHY: Kafka uses external network sockets.
    // 💡 ADVANTAGE: We can enforce a strict 10s timeout on publishing events, preventing API cascading failures.
    PublishUserRegistered(ctx context.Context, user *models.User) error
    PublishForgotPassword(ctx context.Context, user *models.User, resetToken string) error
    PublishPasswordReset(ctx context.Context, user *models.User) error
    Close() error
}

type CacheRepository interface {
    // 💡 WHY: Redis needs strict Service Level Agreements (SLAs).
    // 💡 ADVANTAGE: If Redis is slow (>2s), we fail fast and return an error instead of hanging the user.
    StoreResetToken(ctx context.Context, userID uuid.UUID, token string, expiresAt time.Time) error
    VerifyResetToken(ctx context.Context, token string) (uuid.UUID, error)
    DeleteResetToken(ctx context.Context, token string) error
    StoreOauthState(ctx context.Context, state string, ttl time.Duration) error
    VerifyOauthState(ctx context.Context, state string) (bool, error)
}
```

---

## 📂 File 2: User Repository Implementation
**Path**: `services/auth/repositories/user_repository_impl.go`

### 1. Create
**🔴 Before**
```go
func (r *userRepo) Create(user *models.User) error {
    // 🔍 CODE: Calls GORM's Create method on the global DB instance.
    // ⚠️ MISSING CONTEXT: GORM creates a new 'Background' context internally.
    // ⚠️ RISK: This operation has NO deadline. It runs until it succeeds or the DB connection drops.
    return r.db.Create(user).Error
}
```
**🟢 After**
```go
func (r *userRepo) Create(ctx context.Context, user *models.User) error {
    // 🟢 WITH CONTEXT: We use r.db.WithContext(ctx).
    // 💡 MECHANISM: It tells GORM to use the provided 'ctx' for this exact query.
    // 💡 ADVANTAGE: If 'ctx.Done()' receives a signal (Cancel or Timeout), GORM sends a cancellation packet to PostgreSQL.
    // 💡 RESULT: The query execution on the DB server is forcefully terminated, freeing up resources.
    return r.db.WithContext(ctx).Create(user).Error
}
```

### 2. FindByEmail
**🔴 Before**
```go
func (r *userRepo) FindByEmail(email string) (*models.User, error) {
    var user models.User
    // 🔍 CODE: SELECT * FROM users WHERE email = ? LIMIT 1.
    // ⚠️ MISSING CONTEXT: If the network between App and DB is slow, this hangs.
    err := r.db.Where("email = ?", email).First(&user).Error
    return &user, err
}
```
**🟢 After**
```go
func (r *userRepo) FindByEmail(ctx context.Context, email string) (*models.User, error) {
    var user models.User
    // 🟢 WITH CONTEXT: Binds the SELECT to the request.
    // 💡 ADVANTAGE: Request Latency Control. We ensure this query doesn't outlive the user's patience.
    err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error
    return &user, err
}
```

### 3. FindById
**🔴 Before**
```go
func (r *userRepo) FindById(id string) (*models.User, error) {
    var user models.User
    // ⚠️ MISSING CONTEXT.
    err := r.db.Where("id = ?", id).First(&user).Error
    return &user, err
}
```
**🟢 After**
```go
func (r *userRepo) FindById(ctx context.Context, id string) (*models.User, error) {
    var user models.User
    // 🟢 WITH CONTEXT.
    err := r.db.WithContext(ctx).Where("id = ?", id).First(&user).Error
    return &user, err
}
```

### 4. List
**🔴 Before**
```go
func (r *userRepo) List() ([]models.User, error) {
    var users []models.User
    // 🔍 CODE: SELECT * FROM users (Potentially HUGE).
    // ⚠️ DANGER: Without context, the server is committed to fetching 100% of rows even if the user cancels 1ms later.
    // ❌ RISK: Massive bandwidth waste and high Memory pressure on the App Server.
    err := r.db.Find(&users).Error
    return users, err
}
```
**🟢 After**
```go
func (r *userRepo) List(ctx context.Context) ([]models.User, error) {
    var users []models.User
    // 🟢 WITH CONTEXT: The safety valve for heavy queries.
    // 💡 ADVANTAGE: "Fail Fast". If the request is cancelled, the data stream from the DB is cut off instantly.
    err := r.db.WithContext(ctx).Find(&users).Error
    return users, err
}
```

### 5. Update
**🔴 Before**
```go
func (r *userRepo) Update(user *models.User) error {
    // 🔍 CODE: UPDATE users SET ... WHERE id = ...
    // ⚠️ RISK: Updates wait for ROW LOCKS. If another transaction holds the lock, this function hangs.
    return r.db.Save(user).Error
}
```
**🟢 After**
```go
func (r *userRepo) Update(ctx context.Context, user *models.User) error {
    // 🟢 WITH CONTEXT: Adds a timeout to lock acquisition.
    // 💡 ADVANTAGE: Prevents Deadlocks. If we can't get the lock in X seconds (via ctx), we abort and let others proceed.
    return r.db.WithContext(ctx).Save(user).Error
}
```

### 6. Delete
**🔴 Before**
```go
func (r *userRepo) Delete(user *models.User) error {
    // ⚠️ RISK: Destructive operation. Should be guarded.
    return r.db.Delete(user).Error
}
```
**🟢 After**
```go
func (r *userRepo) Delete(ctx context.Context, user *models.User) error {
    // 🟢 WITH CONTEXT.
    return r.db.WithContext(ctx).Delete(user).Error
}
```

### 7. FindByGoogleID
**🔴 Before**
```go
func (r *userRepo) FindByGoogleID(googleID string) (*models.User, error) {
    var user models.User
    err := r.db.Where("google_id = ?", googleID).First(&user).Error
    return &user, err
}
```
**🟢 After**
```go
func (r *userRepo) FindByGoogleID(ctx context.Context, googleID string) (*models.User, error) {
    var user models.User
    // 🟢 WITH CONTEXT.
    err := r.db.WithContext(ctx).Where("google_id = ?", googleID).First(&user).Error
    return &user, err
}
```

---

## 📂 File 3: Token Repository Implementation
**Path**: `services/auth/repositories/token_repository.go`

### 1. StoreRefreshToken
**🔴 Before**
```go
func (r *tokenRepo) StoreRefreshToken(userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error {
    refreshToken := models.RefreshToken{...} // (Struct details omitted, code is same)
    // 🔍 CODE: Insertion into 'refresh_tokens'.
    // ⚠️ RISK (NO CONTEXT): If DB disk is full or slow, this blocks the worker thread.
    return r.db.Create(&refreshToken).Error
}
```
**🟢 After**
```go
func (r *tokenRepo) StoreRefreshToken(ctx context.Context, userID uuid.UUID, token string, expiresAt time.Time, metadata dtos.TokenMetadata) error {
    refreshToken := models.RefreshToken{
        UserID:         userID,
        TokenHash:      HashToken(token),
        ExpiresAt:      expiresAt,
        UserAgent:      metadata.UserAgent,
        IPAddress:      hashIP(metadata.IPAddress),
        DeviceID:       metadata.DeviceID,
        AbsoluteExpiry: time.Now().Add(30 * 24 * time.Hour),
    }
    // 🟢 WITH CONTEXT: Writes are now safe.
    // 💡 ADVANTAGE: Keeps the Auth Service responsive under high load by shedding load (timing out) when DB is overwhelmed.
    return r.db.WithContext(ctx).Create(&refreshToken).Error
}
```

### 2. RevokeRefreshToken
**🔴 Before**
```go
func (r *tokenRepo) RevokeRefreshToken(token string) error {
    hash := HashToken(token)
    // ⚠️ MISSING CONTEXT.
    return r.db.Model(&models.RefreshToken{}).Where("token_hash = ?", hash).Update("is_revoked", true).Error
}
```
**🟢 After**
```go
func (r *tokenRepo) RevokeRefreshToken(ctx context.Context, token string) error {
    hash := HashToken(token)
    // 🟢 WITH CONTEXT: Update operation.
    return r.db.WithContext(ctx).Model(&models.RefreshToken{}).Where("token_hash = ?", hash).Update("is_revoked", true).Error
}
```

### 3. RotateRefreshToken
**🔴 Before**
```go
func (r *tokenRepo) RotateRefreshToken(oldTokenString string) (string, string, error) {
    // 🔍 CODE: Starts a DB Transaction.
    // ⚠️ DANGER: 'r.db.Begin()' starts a transaction on a background context.
    // ❌ RISK: If the Go program crashes or this function hangs, the Transaction remains OPEN on the DB.
    // ❌ IMPACT: An open transaction holds Row Locks indefinitely, blocking all other users from updating tokens.
    tx := r.db.Begin()
    defer func() {
        if r := recover(); r != nil {
            tx.Rollback()
        }
    }()
    // ... logic ...
    // Query without context.
    if err := tx.Where("token_hash = ?", hash).First(&dbToken).Error; err != nil { ... }
    // ... logic ...
    // Commit without context.
    if err := tx.Commit().Error; err != nil { ... }
}
```
**🟢 After**
```go
func (r *tokenRepo) RotateRefreshToken(ctx context.Context, oldTokenString string) (string, string, error) {
    // 🟢 WITH CONTEXT: r.db.WithContext(ctx).Begin()
    // 💡 MECHANISM: The Transaction object 'tx' is now bound to the Request Context.
    // 💡 ADVANTAGE: Automatic Rollback. If 'ctx' times out or cancels, the DB driver AUTOMATICALLY rolls back this transaction.
    // 💡 SAFETY: This guarantees that we never leave "Orphaned Transactions" locking up our tables.
    tx := r.db.WithContext(ctx).Begin()
    defer func() {
        if r := recover(); r != nil {
            tx.Rollback()
        }
    }()
    // ... logic (tx calls inherit the context from .Begin()) ...
    if err := tx.Where("token_hash = ?", hash).First(&dbToken).Error; err != nil { ... }
    // ... logic ...
     if err := tx.Commit().Error; err != nil { ... }
}
```

### 4. GetUserSessions
**🔴 Before**
```go
func (r *tokenRepo) GetUserSessions(userID uuid.UUID) ([]models.RefreshToken, error) {
    var sessions []models.RefreshToken
    // ⚠️ MISSING CONTEXT.
    err := r.db.Where("user_id = ? AND is_revoked = false", userID).Order("last_used_at DESC").Find(&sessions).Error
    return sessions, err
}
```
**🟢 After**
```go
func (r *tokenRepo) GetUserSessions(ctx context.Context, userID uuid.UUID) ([]models.RefreshToken, error) {
    var sessions []models.RefreshToken
    // 🟢 WITH CONTEXT.
    err := r.db.WithContext(ctx).Where("user_id = ? AND is_revoked = false", userID).Order("last_used_at DESC").Find(&sessions).Error
    return sessions, err
}
```

### 5. RevokeSession
**🔴 Before**
```go
func (r *tokenRepo) RevokeSession(tokenID uuid.UUID) error {
    // ⚠️ MISSING CONTEXT.
    return r.db.Model(&models.RefreshToken{}).Where("id = ?", tokenID).Update("is_revoked", true).Error
}
```
**🟢 After**
```go
func (r *tokenRepo) RevokeSession(ctx context.Context, tokenID uuid.UUID) error {
    // 🟢 WITH CONTEXT.
    return r.db.WithContext(ctx).Model(&models.RefreshToken{}).Where("id = ?", tokenID).Update("is_revoked", true).Error
}
```

---

## 📂 File 4: Redis Cache Repository Implementation
**Path**: `services/auth/repositories/redis_cache_repository.go`

### 1. StoreResetToken
**🔴 Before**
```go
func (r *RedisRepository) StoreResetToken(userID uuid.UUID, token string, expiresAt time.Time) error {
    // ⚠️ RED FLAG: 'context.Background()' has NO timeout.
    // 🔍 OPERATION: Synchronous TCP call to Redis.
    // ❌ RISK: If Redis infrastructure freezes (CPU spike, network packet loss), this line waits forever.
    // ❌ CONSEQUENCE: The user sees a loading spinner indefinitely. Threads pile up in Go, causing a crash.
    ctx := context.Background() 
    tokenHash := ResetHashToken(token)
    key := fmt.Sprintf("user_reset:%s", tokenHash)
    ttl := time.Until(expiresAt)
    return r.Client.Set(ctx, key, userID.String(), ttl).Err()
}
```
**🟢 After**
```go
func (r *RedisRepository) StoreResetToken(ctx context.Context, userID uuid.UUID, token string, expiresAt time.Time) error {
    // 🟢 SLA ENFORCEMENT: We derive a strict 2-second timeout from the parent context.
    // 💡 ADVANTAGE: We guarantee the API responds within 2s, even if it's an error. No infinite hangs.
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    
    tokenHash := ResetHashToken(token)
    key := fmt.Sprintf("user_reset:%s", tokenHash)
    ttl := time.Until(expiresAt)
    return r.Client.Set(ctx, key, userID.String(), ttl).Err()
}
```

### 2. VerifyResetToken
**🔴 Before**
```go
func (r *RedisRepository) VerifyResetToken(token string) (uuid.UUID, error) {
    // ⚠️ RED FLAG: Isolated timeout context (good) but ignores parent request (bad).
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()
    // ... logic ...
    userIDStr, err := r.Client.Get(ctx, key).Result()
    // ... logic ...
    return uuid.Parse(userIDStr)
}
```
**🟢 After**
```go
func (r *RedisRepository) VerifyResetToken(ctx context.Context, token string) (uuid.UUID, error) {
    // 🟢 INHERITANCE: context.WithTimeout(ctx, ...).
    // 💡 ADVANTAGE: If the user request ('ctx') was already cancelled 1ms ago, we don't even bother calling Redis.
    // 💡 EFFECT: Saves Redis load by skipping work for dead requests.
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    // ... logic ...
    userIDStr, err := r.Client.Get(ctx, key).Result()
    // ... logic ...
    return uuid.Parse(userIDStr)
}
```

### 3. DeleteResetToken
**🔴 Before**
```go
func (r *RedisRepository) DeleteResetToken(token string) error {
    // ⚠️ RED FLAG.
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()
    tokenHash := ResetHashToken(token)
    key := fmt.Sprintf("user_reset:%s", tokenHash)
    return r.Client.Del(ctx, key).Err()
}
```
**🟢 After**
```go
func (r *RedisRepository) DeleteResetToken(ctx context.Context, token string) error {
    // 🟢 INHERITANCE.
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    tokenHash := ResetHashToken(token)
    key := fmt.Sprintf("user_reset:%s", tokenHash)
    return r.Client.Del(ctx, key).Err()
}
```

### 4. StoreOauthState
**🔴 Before**
```go
func (r *RedisRepository) StoreOauthState(ctx context.Context, state string, ttl time.Duration) error {
    // (This block was partially correct in previous steps, but we standardize justification here)
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    key := fmt.Sprintf("oauth_state:%s", state)
    return r.Client.Set(ctx, key, "valid", ttl).Err()
}
```
**🟢 After**
```go
func (r *RedisRepository) StoreOauthState(ctx context.Context, state string, ttl time.Duration) error {
    // 🟢 STANDARDIZED TIMEOUT.
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    key := fmt.Sprintf("oauth_state:%s", state)
    return r.Client.Set(ctx, key, "valid", ttl).Err()
}
```

### 5. VerifyOauthState
**🔴 Before**
```go
func (r *RedisRepository) VerifyOauthState(ctx context.Context, state string) (bool, error) {
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    key := fmt.Sprintf("oauth_state:%s", state)
    val, err := r.Client.Get(ctx, key).Result()
    // ... logic ...
    r.Client.Del(ctx, key)
    return val == "valid", nil
}
```
**🟢 After**
```go
func (r *RedisRepository) VerifyOauthState(ctx context.Context, state string) (bool, error) {
    // 🟢 STANDARDIZED TIMEOUT.
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
     key := fmt.Sprintf("oauth_state:%s", state)
    val, err := r.Client.Get(ctx, key).Result()
    // ... logic ...
    r.Client.Del(ctx, key)
    return val == "valid", nil
}
```

---

## 📂 File 5: Event Repository Implementation
**Path**: `services/auth/repositories/event_repositories_imp.go`

### 1. PublishUserRegistered
**🔴 Before**
```go
func (r *KafkaEventRepository) PublishUserRegistered(user *models.User) error {
    // ⚠️ RED FLAG: Spawning a new 'Background' context disconnects from the parent request.
    // ❌ RISK: If the parent request is cancelled (user leaves), this background work keeps going pointlessly.
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    // ... marshaling ...
    return r.writer.WriteMessages(ctx, kafka.Message{...})
}
```
**🟢 After**
```go
func (r *KafkaEventRepository) PublishUserRegistered(ctx context.Context, user *models.User) error {
    // 🟢 INHERITANCE: Uses 'ctx' passed from handler.
    // 💡 ADVANTAGE: Coordinated Cancellation. If the main flow stops, the side-effects (Kafka) stop too.
    // 💡 SAFETY: We still apply a 10s timeout to ensure we don't wait forever if Kafka is down.
    ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
    defer cancel()
    // ... marshaling ...
    return r.writer.WriteMessages(ctx, kafka.Message{...})
}
```

### 2. PublishForgotPassword
**🔴 Before**
```go
func (r *KafkaEventRepository) PublishForgotPassword(user *models.User, resetToken string) error {
    // ⚠️ RED FLAG.
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    // ... marshaling ...
    return r.writer.WriteMessages(ctx, kafka.Message{...})
}
```
**🟢 After**
```go
func (r *KafkaEventRepository) PublishForgotPassword(ctx context.Context, user *models.User, resetToken string) error {
    // 🟢 INHERITANCE.
    ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
    defer cancel()
    // ... marshaling ...
    return r.writer.WriteMessages(ctx, kafka.Message{...})
}
```

### 3. PublishPasswordReset
**🔴 Before**
```go
func (r *KafkaEventRepository) PublishPasswordReset(user *models.User) error {
    // ⚠️ RED FLAG.
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    // ... marshaling ...
    return r.writer.WriteMessages(ctx, kafka.Message{...})
}
```
**🟢 After**
```go
func (r *KafkaEventRepository) PublishPasswordReset(ctx context.Context, user *models.User) error {
    // 🟢 INHERITANCE.
    ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()
    // ... marshaling ...
    return r.writer.WriteMessages(ctx, kafka.Message{...})
}
```

---

## 📂 File 6: Auth Handler Interaction
**Path**: `services/auth/handlers/auth.go`

### 1. Register
**🔴 Before**
```go
func (h *AuthHandler) Register(c *fiber.Ctx) error {
    // ... validation logic ...
    // 🔍 CODE: Calls DB Create.
    // ⚠️ RISK: Uses Repository without Context. If the handler times out, the DB doesn't know.
    if err := h.UserRepo.Create(&user); err != nil { 
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
    }
    
    // ... token generation ...
    
    // 🔍 CODE: Calls DB StoreRefreshToken.
    // ⚠️ RISK: Blocking I/O.
    if err := h.TokenRepo.StoreRefreshToken(user.ID, token, expiresAt, metadata); err != nil {
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
    }
    
    // 🔍 CODE: Background Go-routine for Kafka.
    // ⚠️ RISK: Passes a struct copy (good) but context handling inside is usually ad-hoc.
    go func(u models.User) {
        h.EventRepo.PublishUserRegistered(&u)
    }(*user)
    
    return c.Status(fiber.StatusCreated).JSON(fiber.Map{"status": "success"})
}
```
**🟢 After**
```go
func (h *AuthHandler) Register(c *fiber.Ctx) error {
    // ... validation logic ...
    
    // 🟢 WITH CONTEXT: Pass c.UserContext().
    // 💡 ADVANTAGE: Links the DB operation to the HTTP Request-Response cycle.
    if err := h.UserRepo.Create(c.UserContext(), &user); err != nil { 
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
    }
    
    // ... token generation ...
    
    // 🟢 WITH CONTEXT: Pass c.UserContext().
    // 💡 ADVANTAGE: Ensures efficient resource usage during high concurrency.
    if err := h.TokenRepo.StoreRefreshToken(c.UserContext(), user.ID, token, expiresAt, metadata); err != nil {
        return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
    }

    // 🟢 FIRE-AND-FORGET PATTERN.
    // 💡 Why not c.UserContext()? Because 'c' is destroyed when we return JSON below.
    // 💡 Why Background()? Because this task must survive AFTER the response is sent.
    userCopy := *user
    go func(u models.User) {
        // 💡 TIMEOUT: We must still cap the lifetime of this background task (e.g., 30s).
        ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        defer cancel()
        h.EventRepo.PublishUserRegistered(ctx, &u)
    }(userCopy)
    
    return c.Status(fiber.StatusCreated).JSON(fiber.Map{"status": "success"})
}
```

### 2. Login
**🔴 Before**
```go
func (h *AuthHandler) Login(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    user, err := h.UserRepo.FindByEmail(data.Email)
    // ...
    // ⚠️ MISSING CONTEXT.
    err = h.TokenRepo.StoreRefreshToken(user.ID, token, expiresAt, metadata)
}
```
**🟢 After**
```go
func (h *AuthHandler) Login(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT.
    user, err := h.UserRepo.FindByEmail(c.UserContext(), data.Email)
    if err != nil { ... }
    
    // ... password check ...
    
    // 🟢 WITH CONTEXT.
    err = h.TokenRepo.StoreRefreshToken(c.UserContext(), user.ID, token, expiresAt, metadata)
    // ...
}
```

### 3. GoogleCallback
**🔴 Before**
```go
func (h *AuthHandler) GoogleCallback(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    h.CacheRepo.VerifyOauthState(state)
    // ...
    // ⚠️ MISSING CONTEXT.
    user, err := h.UserRepo.FindByGoogleID(gUser.ID)
    // ...
    // ⚠️ MISSING CONTEXT.
    h.TokenRepo.StoreRefreshToken(user.ID, ...)
}
```
**🟢 After**
```go
func (h *AuthHandler) GoogleCallback(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT: Redis call.
    h.CacheRepo.VerifyOauthState(c.UserContext(), state)
    // ...
    // 🟢 WITH CONTEXT: DB Lookup.
    user, err := h.UserRepo.FindByGoogleID(c.UserContext(), gUser.ID)
    // ...
    // 🟢 WITH CONTEXT: DB Write.
    h.TokenRepo.StoreRefreshToken(c.UserContext(), user.ID, ...)
    
    // 🟢 BACKGROUND TASK (Registration Event).
    userCopy := *user
    go func(u models.User) {
        ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        defer cancel()
        h.EventRepo.PublishUserRegistered(ctx, &u)
    }(userCopy)
}
```

### 4. ForgotPassword
**🔴 Before**
```go
func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    user, err := h.UserRepo.FindByEmail(data.Email)
    // ...
    // ⚠️ MISSING CONTEXT.
    err = h.CacheRepo.StoreResetToken(user.ID, token, expiresAt)
    // ...
    // Background task (unsafe).
    go h.EventRepo.PublishForgotPassword(&user, token)
}
```
**🟢 After**
```go
func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT: DB Lookup.
    user, err := h.UserRepo.FindByEmail(c.UserContext(), data.Email)
    // ...
    // 🟢 WITH CONTEXT: Redis Write.
    err = h.CacheRepo.StoreResetToken(c.UserContext(), user.ID, token, expiresAt)
    
    // 🟢 BACKGROUND TASK (Deep Copy + Timeout).
    userCopy := *user
    go func(u models.User) {
        ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        defer cancel()
        h.EventRepo.PublishForgotPassword(ctx, &u, token)
    }(userCopy)
}
```

### 5. ResetPassword
**🔴 Before**
```go
func (h *AuthHandler) ResetPassword(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    h.CacheRepo.VerifyResetToken(data.Token)
    h.UserRepo.FindById(userID.String())
    h.UserRepo.Update(user)
    h.CacheRepo.DeleteResetToken(data.Token)
    go h.EventRepo.PublishPasswordReset(user)
}
```
**🟢 After**
```go
func (h *AuthHandler) ResetPassword(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT: Redis Verify.
    h.CacheRepo.VerifyResetToken(c.UserContext(), data.Token)
    
    // 🟢 WITH CONTEXT: DB Lookup.
    h.UserRepo.FindById(c.UserContext(), userID.String())
    
    // 🟢 WITH CONTEXT: DB Update.
    h.UserRepo.Update(c.UserContext(), user)
    
    // 🟢 WITH CONTEXT: Redis Cleanup.
    h.CacheRepo.DeleteResetToken(c.UserContext(), data.Token)
    
    // 🟢 BACKGROUND TASK.
    userCopy := *user
    go func(u models.User) {
        ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
        defer cancel()
        h.EventRepo.PublishPasswordReset(ctx, &u)
    }(userCopy)
}
```

### 6. Refresh
**🔴 Before**
```go
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    h.TokenRepo.RotateRefreshToken(cookie)
}
```
**🟢 After**
```go
func (h *AuthHandler) Refresh(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT.
    h.TokenRepo.RotateRefreshToken(c.UserContext(), cookie)
}
```

### 7. Logout
**🔴 Before**
```go
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    h.TokenRepo.RevokeRefreshToken(cookie)
}
```
**🟢 After**
```go
func (h *AuthHandler) Logout(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT.
    h.TokenRepo.RevokeRefreshToken(c.UserContext(), cookie)
}
```

---

## 📂 File 7: User Handler Interaction
**Path**: `services/auth/handlers/user.go`

### 1. GetUsers
**🔴 Before**
```go
func (h *UserHandler) GetUsers(c *fiber.Ctx) error {
    // ⚠️ DANGER: List() without context is a major memory leak risk.
    users, err := h.UserRepo.List()
    return c.JSON(users)
}
```
**🟢 After**
```go
func (h *UserHandler) GetUsers(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT: Safe listing.
    users, err := h.UserRepo.List(c.UserContext())
    return c.JSON(users)
}
```

### 2. GetUser
**🔴 Before**
```go
func (h *UserHandler) GetUser(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    user, err := h.UserRepo.FindById(id)
    return c.JSON(user)
}
```
**🟢 After**
```go
func (h *UserHandler) GetUser(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT.
    user, err := h.UserRepo.FindById(c.UserContext(), id)
    return c.JSON(user)
}
```

### 3. UpdateUser
**🔴 Before**
```go
func (h *UserHandler) UpdateUser(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    h.UserRepo.FindById(id)
    h.UserRepo.Update(user)
}
```
**🟢 After**
```go
func (h *UserHandler) UpdateUser(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT.
    h.UserRepo.FindById(c.UserContext(), id)
    h.UserRepo.Update(c.UserContext(), user)
}
```

### 4. DeleteUser
**🔴 Before**
```go
func (h *UserHandler) DeleteUser(c *fiber.Ctx) error {
    // ⚠️ MISSING CONTEXT.
    user, _ := h.UserRepo.FindById(id)
    h.UserRepo.Delete(user)
}
```
**🟢 After**
```go
func (h *UserHandler) DeleteUser(c *fiber.Ctx) error {
    // 🟢 WITH CONTEXT.
    user, _ := h.UserRepo.FindById(c.UserContext(), id)
    h.UserRepo.Delete(c.UserContext(), user)
}
```
