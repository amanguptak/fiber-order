# Microservices Migration Guide: From Monolith to Event-Driven Architecture

This guide explains **exactly** how to transform your current "Auth App" into a production-grade Microservices system. We will do this "Baby Step" style—one small, safe change at a time.

---

## 🏗️ The Big Picture (Target Architecture)

We are moving from **One Big Folder** to a **Monorepo** (One Git Repo, Many Services).


### Step 1.2: Create the Auth Service Home
*   **Action:** Create a folder `services/auth`.
*   **Why?** Your current app is actually just an "Auth Service". We are giving it a specific name.

### Step 1.3: Move Your Code
*   **Action:** Move **ALL** your Go code (`handlers`, `routes`, `models`, `middleware`, `main.go`, `go.mod`, etc.) into `services/auth`.
*   **Do NOT Move:** Keep `docker-compose.yml`, `.git`, and documentation in the root.
*   **Why?** This isolates the Auth logic. If we mess up the Theme service later, we can't accidentally break the Auth files because they are safely inside their own folder.

### Step 1.4: Initialize Go Workspace
*   **Action:** In the root folder, run:
    ```bash
    go work init
    go work use ./services/auth
    ```
    This creates a `go.work` file.
*   **What is it?** A `go.work` file tells Go: "Hey, I have multiple projects in subfolders (modules), but please treat them like one big workspace so my editor (VS Code) understands imports."

---

## 🛠️ Phase 2: Adding the "Post Office" (Kafka)

**Goal:** Setup the communication system so services can send messages without knowing who receives them.

### Step 2.1: Update `docker-compose.yml`
*   **Action:** Add **Zookeeper** and **Kafka** services to your `docker-compose.yml`.
*   **Why Zookeeper?** Kafka is complex distributed software. It needs Zookeeper to manage its cluster state (who is the leader, which nodes are alive).
*   **Why Kafka?** This is our "Post Office".
    *   Auth service says: "User Registered" (drops letter in box).
    *   Notification service says: "Oh, a letter! I'll send an email."
    *   Auth service *doesn't verify* if email was sent. It just drops the letter and moves on. This makes it fast.

---

## 📧 Phase 3: The First New Service (Notifications)

**Goal:** Build a separate app just for sending emails.

### Step 3.1: Create Notification Service Folder
*   **Action:** Create folder `services/notification`.
*   **Why?** A clean slate. This service has 0 dependency on your Auth DB or Auth code.

### Step 3.2: Initialize the Module
*   **Action:** Run `cd services/notification` and `go mod init github.com/yourname/notification-service`.
*   **Why?** Every microservice is its own "Go Module". It manages its own libraries. If Notification needs a PDF generator library, Auth service doesn't need to install it.

### Step 3.3: Create `main.go`
*   **Action:** Create `services/notification/main.go`.
*   **What it does:** This file will connect to Kafka and start listening. It's the "brain" of the email service.

### Step 3.4: Implement Kafka Consumer
*   **Action:** Write code in `main.go` to listen to the `user.registered` topic.
*   **Why?** This makes it a "Consumer". It sits there waiting for specific events to happen in the system.

---

## 🎨 Phase 4: The Theme Service (Product Catalog)

**Goal:** A place to manage the things you sell.

### Step 4.1: Create Theme Service Folder
*   **Action:** Create `services/theme`.
*   **Why?** This service handles "Products". It's different from "Users" (Auth).

### Step 4.2: Create a New Database
*   **Action:** In `docker-compose.yml`, add a new Postgres database container called `theme_db`.
*   **Why?** **CRITICAL RULE:** Microservices must **NOT** share databases.
    *   If Auth DB goes down, users can't login, but people should still be able to browse themes (Theme DB).
    *   Isolating data prevents "Spaghetti Data" where everyone touches everyone's tables.

---

## 💸 Phase 5: The "Purchase" Flow (The Saga Pattern)

**Goal:** Handle money safely across multiple services.

### Step 5.1: Create Payment Service Folder
*   **Action:** Create `services/payment`.
*   **Why?** Payment integration (Stripe) is complex and sensitive. It should be isolated. If this crashes, your whole app shouldn't crash.

### Step 5.2: Create the Saga Logic
*   **Action:** We will write code to handle a "Chain of Events".
*   **What is a Saga?** It's like a relay race:
    1.  **Auth Service:** "User clicked buy!" -> Passes baton to Order Topic.
    2.  **Payment Service:** Grabs baton. "I charged the card!" -> Passes baton to Success Topic.
    3.  **Theme Service:** Grabs baton. "I unlocked the theme!" -> Race finished.
*   **Why?** In a monolith, you use a database transaction (Tx). In microservices, you can't use a Tx across two different databases. We use Events (Saga) instead.

---

## 📦 Phase 6: Production Deployment (Kubernetes)

**Goal:** Put each service in its own container.

### Step 6.1: Create Dockerfiles
*   **Action:** Create `services/auth/Dockerfile`, `services/theme/Dockerfile`, etc.
*   **Why?** We need to package each app separately.

### Step 6.2: Create K8s Manifests
*   **Action:** Create `k8s/auth-deployment.yaml`.
*   **What it does:** Tells Kubernetes: "Run 3 copies of the Auth Service container."
*   **Why?** If one crashes, 2 are still running. High Availability.
