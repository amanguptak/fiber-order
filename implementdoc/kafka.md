# Phase 2: Setting Up The "Post Office" (Kafka)

This guide explains how to add **Kafka** to your project. We are NOT writing Go code yet. We are just building the infrastructure (the roads and buildings) so our services can talk later.

---

## 👶 Simple English Explanation (ELI5)

Imagine you are in a classroom.

*   **Direct Communication (HTTP/REST):**
    *   You walk up to your friend Bob and whisper, "Here is a secret."
    *   **Problem:** If Bob is absent, you can't tell him. You have to wait until he comes back.

*   **Kafka (Event-Driven):**
    *   Instead of talking to Bob, you write a note and stick it on the **Classroom Notice Board**.
    *   You don't care if Bob is there or not. You just stick the note and walk away.
    *   When Bob comes back, he checks the board and reads the note.
    *   **Bonus:** Alice and Charlie can *also* read the note if they are interested!

**In our App:**
*   **The Notice Board** = **Kafka**.
*   **The School Principal** (who makes sure the board doesn't fall down) = **Zookeeper**.

---

## 🛠️ The Implementation (What to do)

We need to add two services to our `docker-compose.yml` file.

### Step 1: Open `docker-compose.yml`
Locate your `docker-compose.yml` file in the root directory.

### Step 2: Add Zookeeper
**What is it?** Kafka is complicated. It needs a manager to keep track of things (like which server is the leader). Zookeeper is that manager. You usually can't run Kafka without it.

**Add this code:**
```yaml
  zookeeper:
    image: confluentinc/cp-zookeeper:latest
    container_name: zookeeper
    environment:
      ZOOKEEPER_CLIENT_PORT: 2181  # Port where Kafka talks to Zookeeper
      ZOOKEEPER_TICK_TIME: 2000    # Heartbeat interval (checks if alive every 2s)
    ports:
      - "22181:2181"               # Expose to host (optional, for debugging)
```

### Step 3: Add Kafka
**What is it?** The messaging server itself.

**Add this code (after Zookeeper):**
```yaml
  kafka:
    image: confluentinc/cp-kafka:latest
    container_name: kafka
    depends_on:
      - zookeeper              # Kafka waits for Zookeeper to start first
    ports:
      - "9092:9092"            # Port for our Go Apps to connect
    environment:
      KAFKA_BROKER_ID: 1       # Unique ID for this server
      KAFKA_ZOOKEEPER_CONNECT: zookeeper:2181 # Tells Kafka where the Manager is
      
      # Networking Magic (Detailed below):
      # This tells Kafka: "If someone asks for my address..."
      # 1. Inside Docker? Use 'kafka:29092'
      # 2. Outside Docker (Localhost)? Use 'localhost:9092'
      KAFKA_ADVERTISED_LISTENERS: PLAINTEXT://kafka:29092,PLAINTEXT_HOST://localhost:9092
      
      # Maps protocol names to security settings
      KAFKA_LISTENER_SECURITY_PROTOCOL_MAP: PLAINTEXT:PLAINTEXT,PLAINTEXT_HOST:PLAINTEXT
      
      # Which listener to use for internal communication
      KAFKA_INTER_BROKER_LISTENER_NAME: PLAINTEXT
      
      # Replication Factor 1 means "Keep only 1 copy of messages" (Fine for local dev)
      KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR: 1
```

### Step 4: Add Kafka GUI (UI for Apache Kafka)
**What is it?** A website to see your topics and messages. We use `provectus/kafka-ui` (Free & Open Source).

**Add this code (after Kafka):**
```yaml
  kafka-ui:
    image: provectuslabs/kafka-ui:latest
    container_name: kafka-ui
    ports:
      - "8080:8080"
    environment:
      KAFKA_CLUSTERS_0_NAME: local
      KAFKA_CLUSTERS_0_BOOTSTRAPSERVERS: kafka:29092
      KAFKA_CLUSTERS_0_ZOOKEEPER: zookeeper:2181
    depends_on:
      - kafka
      - zookeeper
```

---

## 🧪 Verification (How to test it works)

After you edit `docker-compose.yml`:

1.  **Start the services:**
    ```bash
    docker compose up -d
    ```

2.  **Check if running:**
    ```bash
    docker ps
    ```
    *   You should see `zookeeper`, `kafka`, and `kafka-ui` in the list.
    *   Status should be `Up`.

3.  **Open the GUI:**
    *   Go to: `http://localhost:8080`
    *   You should see a nice dashboard showing your "local" cluster.

4.  **Advanced Check (Creating a Test Topic):**
    Run this command in your terminal to create a topic named `test-topic`:
    ```bash
    docker exec kafka kafka-topics --create --topic test-topic --bootstrap-server localhost:9092 --partitions 1 --replication-factor 1
    ```
    *   If it says `Created topic test-topic`, CONGRATULATIONS! 🎉
    *   Your "Post Office" is open for business.

---

## ⏭️ What's Next? (Phase 3)

Once this is running, we will go to **Phase 3**: Creating the **Notification Service** (The person who reads the notes).
