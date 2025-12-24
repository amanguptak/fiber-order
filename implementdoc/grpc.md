# Production-Grade gRPC Setup Guide

This document outlines the Phase 1 implementation for the Kanji San app's microservices architecture. We are establishing a "Schema-First" approach using Protocol Buffers to ensure type safety and backward compatibility across services.

---

## 1. Folder Structure Setup

In a production environment, we separate the source definitions (`.proto`) from the generated code.

```text
/c:/Projects/golang/go-fiber/
├── proto/               <-- Source Proto Files
│   ├── themes/
│   │   └── v1/
│   │       └── themes.proto
│   └── orders/
│       └── v1/
│           └── orders.proto
├── internal/
│   └── pb/              <-- Generated Go Code (Imported by services)
│       ├── themes/
│       └── orders/
├── implementdoc/
│   └── grpc.md          <-- This Guide
└── scripts/
    └── gen-proto.ps1  <-- Automation for generation
```

---

## 2. Themes Contract (themes.proto)

This contract defines how the **Product Service** serves theme data and how the **Auth Service** verifies ownership.

**File Path**: `proto/themes/v1/themes.proto`

```proto
syntax = "proto3";

package themes.v1;

import "google/protobuf/timestamp.proto";

option go_package = "github.com/amanguptak/proto/themes/v1";

// ThemeService handles catalog and ownership queries.
service ThemeService {
  // GetThemeById fetches metadata for a specific theme.
  rpc GetThemeById (GetThemeRequest) returns (ThemeResponse);
  
  // ListThemes fetches the catalog (optionally filtered by category).
  rpc ListThemes (ListThemesRequest) returns (ListThemesResponse);
  
  // VerifyOwnership checks if a user has already unlocked a theme.
  rpc VerifyOwnership (VerifyOwnershipRequest) returns (VerifyOwnershipResponse);
}

message Theme {
  string id = 1;
  string name = 2;
  string description = 3;
  double price = 4;
  string currency = 5;
  bool is_premium = 6;
  string preview_url = 7;
  google.protobuf.Timestamp created_at = 8;
}

message GetThemeRequest {
  string theme_id = 1;
}

message ThemeResponse {
  Theme theme = 1;
}

message ListThemesRequest {
  string category = 1; // e.g., "anime", "matte"
  int32 limit = 2;
  int32 offset = 3;
}

message ListThemesResponse {
  repeated Theme themes = 1;
  int32 total_count = 2;
}

message VerifyOwnershipRequest {
  string user_id = 1;
  string theme_id = 2;
}

message VerifyOwnershipResponse {
  bool is_owned = 1;
  google.protobuf.Timestamp unlocked_at = 2;
}
```

---

## 3. Orders Contract (orders.proto)

This contract handles the lifecycle of a theme purchase.

**File Path**: `proto/orders/v1/orders.proto`

```proto
syntax = "proto3";

package orders.v1;

import "google/protobuf/timestamp.proto";

option go_package = "github.com/amanguptak/proto/orders/v1";

// OrderService manages the purchase lifecycle.
service OrderService {
  // CreateOrder initiates a new purchase intent.
  rpc CreateOrder (CreateOrderRequest) returns (OrderResponse);
  
  // GetOrderStatus checks if an order is PENDING, COMPLETED, or FAILED.
  rpc GetOrderStatus (GetOrderRequest) returns (OrderResponse);
}

enum OrderStatus {
  ORDER_STATUS_UNSPECIFIED = 0;
  ORDER_STATUS_PENDING = 1;
  ORDER_STATUS_PROCESSING = 2;
  ORDER_STATUS_COMPLETED = 3;
  ORDER_STATUS_FAILED = 4;
}

message Order {
  string id = 1;
  string user_id = 2;
  string theme_id = 3;
  double total_amount = 4;
  string currency = 5;
  OrderStatus status = 6;
  string payment_intent_id = 7;
  google.protobuf.Timestamp created_at = 8;
  google.protobuf.Timestamp updated_at = 9;
}

message CreateOrderRequest {
  string user_id = 1;
  string theme_id = 2;
  string payment_gateway = 3; // e.g., "stripe"
}

message GetOrderRequest {
  string order_id = 1;
}

message OrderResponse {
  Order order = 1;
}
```

---

## 4. Automation: Production Code Generation

Instead of running long commands manually, we use a script to ensure consistency across the team.

**File Path**: `scripts/gen-proto.ps1`

```powershell
# Create directories if they don't exist
New-Item -ItemType Directory -Force -Path "internal/pb/themes"
New-Item -ItemType Directory -Force -Path "internal/pb/orders"

# Generate Themes
protoc --proto_path=proto \
       --go_out=internal/pb --go_opt=paths=source_relative \
       --go-grpc_out=internal/pb --go-grpc_opt=paths=source_relative \
       proto/themes/v1/themes.proto

# Generate Orders
protoc --proto_path=proto \
       --go_out=internal/pb --go_opt=paths=source_relative \
       --go-grpc_out=internal/pb --go-grpc_opt=paths=source_relative \
       proto/orders/v1/orders.proto

Write-Host "✅ Proto generation successful!" -ForegroundColor Green
```

---

## 5. Implementation Steps for Developers

### Step A: Prerequisites
Ensure you have the following installed:
1. **Protoc Compiler**: `choco install protoc`
2. **Go Plugins**:
   ```bash
   go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
   go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
   ```

### Step B: Execution
1. Create the files as defined above.
2. Run the generation script: `./scripts/gen-proto.ps1`.
3. Verify that `internal/pb/` contains the `.pb.go` files.

### Step C: Usage in Services
In your Fiber handlers within the **Order Service**, you will now import the client:
```go
import pb "github.com/amanguptak/internal/pb/themes/v1"

// Example: Calling Theme Service from Order Service
func (h *OrderHandler) CreateOrder(c *fiber.Ctx) error {
    client := pb.NewThemeServiceClient(h.grpcConn)
    resp, err := client.GetThemeById(ctx, &pb.GetThemeRequest{ThemeId: "..."})
    // ... logic
}
```

## 6. Production Best Practices Applied
1. **API Versioning**: We used `/v1/` in paths and packages to allow future `/v2/` without breaking existing services.
2. **Timestamps**: Used standard `google.protobuf.Timestamp` instead of strings for consistent time handling.
3. **Enum Defaulting**: Every enum starts with `_UNSPECIFIED = 0` to handle proto's default-zero behavior correctly.
4. **Shared Internal Path**: Generated assets are stored in `internal/pb/` so they are not exposed to external packages, ensuring clear encapsulation.
