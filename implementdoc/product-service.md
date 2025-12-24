# Phase 2: Product/Catalog Service - Production Implementation Guide

This guide provides **complete, production-grade code** for creating the Product Service. This service will manage theme metadata (name, price, category, images) and expose gRPC endpoints for other services.

---

## 🎯 Service Responsibilities

The **Product Service** is the **Single Source of Truth** for:
- Theme catalog (Matte Black, Naruto, Doraemon, etc.)
- Pricing information
- Premium/Free status
- Theme preview assets (URLs)

---

## 📁 Directory Structure

```
services/product/
├── config/
│   └── config.go          # [NEW] Environment configuration
├── database/
│   └── database.go        # [NEW] Postgres connection
├── models/
│   └── theme.go           # [NEW] GORM model (migrated from auth)
├── repositories/
│   ├── theme_repository.go           # [NEW] Interface
│   └── postgres_theme_repository.go  # [NEW] Implementation
├── grpc/
│   └── theme_service_server.go       # [NEW] gRPC server implementation
├── .env                   # [NEW] Environment variables
├── .air.toml             # [NEW] Hot reload config
├── go.mod                # [NEW] Module definition
├── go.sum                # [NEW] Auto-generated
└── main.go               # [NEW] Entry point
```

---

## Step 1: Initialize Go Module

**Command:**
```bash
cd services
mkdir product
cd product
go mod init github.com/amanguptak/services/product
```

---

## Step 2: Install Dependencies

**File:** `services/product/go.mod` (partial, will be auto-updated)

Run these commands:
```bash
go get gorm.io/gorm
go get gorm.io/driver/postgres
go get github.com/google/uuid
go get github.com/joho/godotenv
go get google.golang.org/grpc
go get google.golang.org/protobuf
```

---

## Step 3: Configuration Layer

**File:** `services/product/config/config.go` **[NEW]**

```go
package config

import (
	"log"
	"os"
)

// Config holds all configuration for the Product Service.
// In production, this is loaded from environment variables.
type Config struct {
	// Database Configuration
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string

	// gRPC Server Configuration
	GRPCPort string
}

// LoadConfig reads from environment variables.
// It panics if critical values are missing (Fail Fast principle).
func LoadConfig() *Config {
	return &Config{
		// Postgres Connection
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", ""),
		DBName:     getEnv("DB_NAME", "kanji_products"),

		// gRPC Server (default is 50052, since Auth might use 50051)
		GRPCPort: getEnv("GRPC_PORT", "50052"),
	}
}

// getEnv retrieves an environment variable or returns a fallback.
// Production Tip: For critical vars like DB_PASSWORD, consider removing the fallback.
func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	if fallback == "" && (key == "DB_PASSWORD") {
		log.Fatalf("CRITICAL: %s must be set in environment.", key)
	}
	return fallback
}
```

---

## Step 4: Database Connection

**File:** `services/product/database/database.go` **[NEW]**

```go
package database

import (
	"fmt"
	"log"

	"github.com/amanguptak/services/product/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ConnectDB establishes a connection to Postgres and returns a GORM instance.
// Production Best Practices Applied:
// 1. Connection Pooling (GORM handles this by default).
// 2. Logging (set to Silent in production to avoid log spam).
// 3. Panic on failure (Service should not start if DB is unreachable).
func ConnectDB(cfg *config.Config) *gorm.DB {
	// Build DSN (Data Source Name)
	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",
		cfg.DBHost,
		cfg.DBUser,
		cfg.DBPassword,
		cfg.DBName,
		cfg.DBPort,
	)

	// Connect to Postgres
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		// Production: Use logger.Silent to avoid verbose logs.
		// Development: Use logger.Info for debugging.
		Logger: logger.Default.LogMode(logger.Silent),
	})

	if err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}

	log.Println("✅ Database connection established.")
	return db
}
```

---

## Step 5: Domain Model (Theme)

**File:** `services/product/models/theme.go` **[NEW]**

```go
package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Theme represents a visual theme in the Kanji San app.
// This is the GORM model (Postgres table definition).
// Production Note: We separate "Database Model" from "gRPC Proto".
// The gRPC layer will convert this struct to the Proto message.
type Theme struct {
	// Primary Key (UUID for distributed systems)
	ID uuid.UUID `json:"id" gorm:"type:uuid;primaryKey"`

	// Metadata
	Name        string  `json:"name" gorm:"type:varchar(100);not null;index"`
	Description string  `json:"description" gorm:"type:text"`
	Price       float64 `json:"price" gorm:"type:decimal(10,2);not null"`
	Currency    string  `json:"currency" gorm:"type:varchar(3);default:'USD'"`
	IsPremium   bool    `json:"is_premium" gorm:"default:false;index"`

	// Asset URL (e.g., CDN link to preview image)
	PreviewURL string `json:"preview_url" gorm:"type:varchar(512)"`

	// Category for filtering (e.g., "anime", "dark", "minimal")
	Category string `json:"category" gorm:"type:varchar(50);index"`

	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BeforeCreate is a GORM hook. It auto-generates a UUID before INSERT.
func (t *Theme) BeforeCreate(tx *gorm.DB) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	return nil
}

// TableName overrides the default GORM table name.
// Default would be "themes", this ensures it's explicit.
func (Theme) TableName() string {
	return "themes"
}
```

---

## Step 6: Repository Interface (Clean Architecture)

**File:** `services/product/repositories/theme_repository.go` **[NEW]**

```go
package repositories

import (
	"context"

	"github.com/amanguptak/services/product/models"
	"github.com/google/uuid"
)

// ThemeRepository defines the contract for theme data access.
// Production Benefit: This allows us to swap Postgres for DynamoDB
// or mock it in tests WITHOUT changing business logic.
type ThemeRepository interface {
	// Create inserts a new theme into the database.
	Create(ctx context.Context, theme *models.Theme) error

	// GetByID retrieves a theme by its UUID.
	GetByID(ctx context.Context, id uuid.UUID) (*models.Theme, error)

	// List retrieves themes with optional filtering and pagination.
	// category: Filter by category (empty string = all themes)
	// isPremium: nil = all, true = premium only, false = free only
	List(ctx context.Context, category string, isPremium *bool, limit, offset int) ([]*models.Theme, int64, error)

	// Update modifies an existing theme.
	Update(ctx context.Context, theme *models.Theme) error

	// Delete removes a theme by ID (soft delete if you add DeletedAt field).
	Delete(ctx context.Context, id uuid.UUID) error
}
```

---

## Step 7: Repository Implementation (Postgres)

**File:** `services/product/repositories/postgres_theme_repository.go` **[NEW]**

```go
package repositories

import (
	"context"
	"errors"

	"github.com/amanguptak/services/product/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PostgresThemeRepository is the Postgres implementation of ThemeRepository.
type PostgresThemeRepository struct {
	db *gorm.DB
}

// NewPostgresThemeRepository creates a new instance.
func NewPostgresThemeRepository(db *gorm.DB) ThemeRepository {
	return &PostgresThemeRepository{db: db}
}

// Create inserts a new theme.
func (r *PostgresThemeRepository) Create(ctx context.Context, theme *models.Theme) error {
	return r.db.WithContext(ctx).Create(theme).Error
}

// GetByID retrieves a theme by UUID.
func (r *PostgresThemeRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Theme, error) {
	var theme models.Theme
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&theme).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // Return nil, nil for "not found" (not an error).
		}
		return nil, err
	}
	return &theme, nil
}

// List retrieves themes with filtering and pagination.
func (r *PostgresThemeRepository) List(ctx context.Context, category string, isPremium *bool, limit, offset int) ([]*models.Theme, int64, error) {
	var themes []*models.Theme
	var totalCount int64

	// Build query with filters
	query := r.db.WithContext(ctx).Model(&models.Theme{})

	if category != "" {
		query = query.Where("category = ?", category)
	}

	if isPremium != nil {
		query = query.Where("is_premium = ?", *isPremium)
	}

	// Count total (before pagination)
	if err := query.Count(&totalCount).Error; err != nil {
		return nil, 0, err
	}

	// Apply pagination and fetch
	if err := query.Limit(limit).Offset(offset).Find(&themes).Error; err != nil {
		return nil, 0, err
	}

	return themes, totalCount, nil
}

// Update modifies an existing theme.
func (r *PostgresThemeRepository) Update(ctx context.Context, theme *models.Theme) error {
	return r.db.WithContext(ctx).Save(theme).Error
}

// Delete removes a theme by ID.
func (r *PostgresThemeRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&models.Theme{}, "id = ?", id).Error
}
```

---

## Step 8: gRPC Server Implementation

**File:** `services/product/grpc/theme_service_server.go` **[NEW]**

```go
package grpc

import (
	"context"
	"errors"

	"github.com/amanguptak/services/product/repositories"
	pb "github.com/amanguptak/internal/pb/themes/v1" // Import generated proto
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ThemeServiceServer implements the gRPC ThemeService interface.
type ThemeServiceServer struct {
	pb.UnimplementedThemeServiceServer
	repo repositories.ThemeRepository
}

// NewThemeServiceServer creates a new gRPC server instance.
func NewThemeServiceServer(repo repositories.ThemeRepository) *ThemeServiceServer {
	return &ThemeServiceServer{repo: repo}
}

// GetThemeById handles the GetThemeById RPC call.
func (s *ThemeServiceServer) GetThemeById(ctx context.Context, req *pb.GetThemeRequest) (*pb.ThemeResponse, error) {
	// Validate Input
	themeID, err := uuid.Parse(req.ThemeId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid theme ID format")
	}

	// Fetch from Repository
	theme, err := s.repo.GetByID(ctx, themeID)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to retrieve theme")
	}

	if theme == nil {
		return nil, status.Error(codes.NotFound, "theme not found")
	}

	// Convert Domain Model to Proto Message
	return &pb.ThemeResponse{
		Theme: &pb.Theme{
			Id:          theme.ID.String(),
			Name:        theme.Name,
			Description: theme.Description,
			Price:       theme.Price,
			Currency:    theme.Currency,
			IsPremium:   theme.IsPremium,
			PreviewUrl:  theme.PreviewURL,
			CreatedAt:   timestamppb.New(theme.CreatedAt),
		},
	}, nil
}

// ListThemes handles the ListThemes RPC call.
func (s *ThemeServiceServer) ListThemes(ctx context.Context, req *pb.ListThemesRequest) (*pb.ListThemesResponse, error) {
	// Default pagination values
	limit := int(req.Limit)
	offset := int(req.Offset)

	if limit == 0 {
		limit = 10 // Default page size
	}

	// Fetch from Repository
	themes, totalCount, err := s.repo.List(ctx, req.Category, nil, limit, offset)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to list themes")
	}

	// Convert to Proto
	protoThemes := make([]*pb.Theme, len(themes))
	for i, t := range themes {
		protoThemes[i] = &pb.Theme{
			Id:          t.ID.String(),
			Name:        t.Name,
			Description: t.Description,
			Price:       t.Price,
			Currency:    t.Currency,
			IsPremium:   t.IsPremium,
			PreviewUrl:  t.PreviewURL,
			CreatedAt:   timestamppb.New(t.CreatedAt),
		}
	}

	return &pb.ListThemesResponse{
		Themes:     protoThemes,
		TotalCount: int32(totalCount),
	}, nil
}

// VerifyOwnership is a placeholder. This will be implemented in Auth Service.
func (s *ThemeServiceServer) VerifyOwnership(ctx context.Context, req *pb.VerifyOwnershipRequest) (*pb.VerifyOwnershipResponse, error) {
	// This RPC should be handled by the Auth Service (User Inventory).
	// Product Service doesn't track who owns what.
	return nil, status.Error(codes.Unimplemented, "VerifyOwnership should be called on Auth Service")
}
```

---

## Step 9: Main Entry Point

**File:** `services/product/main.go` **[NEW]**

```go
package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/amanguptak/services/product/config"
	"github.com/amanguptak/services/product/database"
	grpcserver "github.com/amanguptak/services/product/grpc"
	"github.com/amanguptak/services/product/models"
	"github.com/amanguptak/services/product/repositories"
	pb "github.com/amanguptak/internal/pb/themes/v1"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"
)

func main() {
	// Load .env file (development only, production uses env vars directly)
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables...")
	}

	// Load Configuration
	cfg := config.LoadConfig()

	// Connect to Database
	db := database.ConnectDB(cfg)

	// Auto-Migrate Tables
	if err := db.AutoMigrate(&models.Theme{}); err != nil {
		log.Fatalf("❌ Migration failed: %v", err)
	}
	log.Println("✅ Database migration complete.")

	// Initialize Repository
	themeRepo := repositories.NewPostgresThemeRepository(db)

	// Initialize gRPC Server
	grpcServer := grpc.NewServer()
	themeService := grpcserver.NewThemeServiceServer(themeRepo)
	pb.RegisterThemeServiceServer(grpcServer, themeService)

	// Start gRPC Server in a Goroutine
	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Fatalf("❌ Failed to listen on port %s: %v", cfg.GRPCPort, err)
	}

	go func() {
		log.Printf("🚀 Product Service gRPC server running on port %s", cfg.GRPCPort)
		if err := grpcServer.Serve(listener); err != nil {
			log.Fatalf("❌ gRPC server error: %v", err)
		}
	}()

	// Graceful Shutdown
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	<-ctx.Done() // Block until signal
	log.Println("🛑 Shutting down gracefully...")
	grpcServer.GracefulStop()
	log.Println("✅ Product Service stopped.")
}
```

---

## Step 10: Environment Variables

**File:** `services/product/.env` **[NEW]**

```bash
# Database Configuration
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=yourpassword
DB_NAME=kanji_products

# gRPC Server
GRPC_PORT=50052
```

---

## Step 11: Hot Reload Configuration

**File:** `services/product/.air.toml` **[NEW]**

```toml
root = "."
tmp_dir = "tmp"

[build]
  cmd = "go build -o ./tmp/main ."
  bin = "tmp/main"
  include_ext = ["go", "tpl", "tmpl", "html"]
  exclude_dir = ["tmp", "vendor"]
  delay = 1000

[log]
  time = true
```

---

## Files to Modify/Delete in Auth Service

### 🗑️ DELETE (After Product Service is Running)
- `services/auth/models/product.go` — Move to Product Service

### ✏️ NO CHANGES YET
- Keep `Order` model in Auth for now (Phase 3 will extract it)

---

## Testing the Service

### 1. Start the Service
```bash
cd services/product
air  # Hot reload mode
# OR
go run main.go
```

### 2. Test with gRPC Client (Next Phase)
You'll call this from the Order Service using:
```go
conn, _ := grpc.Dial("localhost:50052", grpc.WithInsecure())
client := pb.NewThemeServiceClient(conn)
```

---

## Production Checklist

| ✅ | Feature |
|---|---------|
| ✅ | Clean Architecture (Layers separated) |
| ✅ | Repository Pattern (Testable) |
| ✅ | Context propagation (Timeout support) |
| ✅ | Graceful Shutdown |
| ✅ | UUID Primary Keys (Distributed-ready) |
| ✅ | Indexed Fields (Performance) |
| ✅ | Error handling (gRPC status codes) |
| ✅ | Pagination support |
