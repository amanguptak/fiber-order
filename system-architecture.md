# System Architecture: KanjiSan Microservices

This document provides a visual and technical breakdown of how every feature in your system moves through the code, database, and message brokers.

---

## 1. Visual Architecture Diagrams

### A. Professional Overview
![KanjiSan Architecture Diagram](file:///C:/Users/Aman/.gemini/antigravity/brain/8b85b9ec-73c5-4642-b5f4-ad48aeecc044/kanjisan_architecture_diagram_1766063116173.png)

### B. ASCII Schematic (Universal View)
```text
       [ User / Bruno ]
               |
               v (HTTP)
        +---------------+
        |  Auth Service |
        +---------------+
          |      |      |
    (DB)  v      v      v (Publish)
    [Postgres] [Redis] [  Kafka  ]
                           |
                           v (Consume)
                  +----------------------+
                  | Notification Service |
                  +----------------------+
                           |
                           v (Send)
                       [AWS SES]
```

### C. Technical Flow (Mermaid)
```mermaid
graph TD
    User([User / Bruno]) -->|HTTP| Auth[Auth Service]
    
    subgraph Infrastructure
        Kafka["Kafka Broker (user.events)"]
        Redis[(Redis)]
        Postgres[(Postgres DB)]
    end

    Auth -->|1. Store User| Postgres
    Auth -->|2. Store Tokens| Redis
    Auth -->|3. Publish| Kafka

    Kafka -->|4. Push Event| Notif[Notification Service]
    Notif -->|5. Send Email| AWS[AWS SES]

    style Auth fill:#f9f,stroke:#333,stroke-width:2px
    style Notif fill:#bbf,stroke:#333,stroke-width:2px
    style Kafka fill:#dfd,stroke:#333,stroke-width:2px
```

---

## 2. User Registration Flow (Welcome Email)
**Goal:** Create a new user account and send a welcome email in the background.

1.  **Event Trigger:** A new user submits the registration form (calls `POST /api/register`).
2.  **Go to Auth:** The request enters **`AuthHandler.Register`** in `services/auth/handlers/auth.go`.
3.  **Auth Call Function (DB):** It calls `h.UserRepo.Create(&user)` to save the user details in **Postgres**.
4.  **Auth Call Function (Kafka):** It triggers a background task (goroutine) calling `h.EventRepo.PublishUserRegistered(&user)`.
5.  **This Happen (Inside Auth Repo):** In `repositories/event_repositories_imp.go`, it creates a JSON payload with `EventType: "USER_REGISTERED"` and writes it to the Kafka topic `user.events`.
6.  **Go to Notification (Consumer):** The **`EventHandler.Start`** in `services/notification/handlers/event_handler.go` is "listening" to `user.events` and picks up the data.
7.  **Notification Call Function:** The logic in the `switch` statement sees the type `USER_REGISTERED` and calls `h.emailRepo.SendWelcomeEmail`.
8.  **Final Action:** The **Notification Service** sends a "Welcome to KanjiSan" email via **AWS SES**.

---

## 3. Login Flow (Authentication & Sessions)
**Goal:** Verify credentials and establish a secure session with access and refresh tokens.

1.  **Event Trigger:** User submits Email and Password (calls `POST /api/login`).
2.  **Go to Auth:** The request enters **`AuthHandler.Login`**.
3.  **Auth Call Function (DB/Verify):** 
    *   Calls `h.UserRepo.FindByEmail` to find the user.
    *   Uses `bcrypt.CompareHashAndPassword` to check if the password matches the hash in Postgres.
4.  **Token Generation:** If valid, it generates:
    *   An **Access Token** (Short-lived, stored in memory on frontend).
    *   A **Refresh Token** (Long-lived string for session persistence).
5.  **Auth Call Function (Redis):** It calls `h.TokenRepo.StoreRefreshToken` to save the session metadata in **Redis**.
6.  **Final Action:** It sends the Refresh Token as a secure **HttpOnly Cookie** and the Access Token in the JSON response.

---

## 4. Forgot Password Flow (Requesting Reset)
**Goal:** Verify the email exists and safe-list a reset token for 15 minutes.

1.  **Event Trigger:** User enters email to request a reset (calls `POST /api/forgot-password`).
2.  **Go to Auth:** The request enters **`AuthHandler.ForgotPassword`**.
3.  **Auth Call Function (DB):** Calls `h.UserRepo.FindByEmail` to ensure the user exists.
4.  **Token Creation:** Generates a secure random UUID (the Reset Token).
5.  **Auth Call Function (Redis):** It calls `h.ResetRepo.StoreResetToken` to save it in **Redis** with a `TTL` of 15 minutes.
6.  **Auth Call Function (Kafka):** Triggers `h.EventRepo.PublishForgotPassword`.
7.  **This Happen (Inside Auth Repo):** Constructs a full URL (e.g., `frontend.com/reset?token=XYZ`) and publishes the `FORGOT_PASSWORD` event to Kafka.
8.  **Go to Notification:** `EventHandler` picks it up, sees the `FORGOT_PASSWORD` type, and calls `h.emailRepo.SendResetLink`.
9.  **Final Action:** User receives an email with the clickable **Magic Link**.

---

## 5. Reset Password Flow (Changing Password)
**Goal:** Validate the token from the email, update Postgres, and clean up Redis.

1.  **Event Trigger:** User submits the Reset Form with the Token and New Password (calls `POST /api/reset-password`).
2.  **Go to Auth:** The request enters **`AuthHandler.ResetPassword`**.
3.  **Auth Call Function (Redis/Verify):** It calls `h.ResetRepo.VerifyResetToken`. If the token is not in Redis, the request is rejected immediately.
4.  **Auth Call Function (DB):**
    *   Hashes the new password using `bcrypt`.
    *   Calls `h.UserRepo.Update` to save the new hash in **Postgres**.
5.  **Auth Call Function (Redis/Cleanup):** It calls `h.ResetRepo.DeleteResetToken` to delete the token from Redis. **One-time use protection.**
6.  **Auth Call Function (Kafka):** Triggers `h.EventRepo.PublishPasswordReset`.
7.  **Go to Notification:** `EventHandler` picks up the `PASSWORD_RESET` event and calls `h.emailRepo.SendPasswordChanged`.
8.  **Final Action:** User gets a security alert email saying **"Your password was changed"**.

---

## 6. Infrastructure Roles Summary

| Tool | Purpose | Persistence |
| :--- | :--- | :--- |
| **Postgres** | Permanent storage of Users and Passwords | Persistent (Hard Drive) |
| **Redis** | Speed & Temporary Data (Tokens, Sessions) | Volatile (Fast but temporary) |
| **Kafka** | "Message Glue" between microservices | Durable (Hard Drive storage) |
| **AWS SES** | External Mail Delivery | N/A |
| **Bcrypt** | One-way hashing for Password safety | N/A |
