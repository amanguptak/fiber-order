

package database

import (
	"fmt"
	"log"
	"os"

	"github.com/amanguptak/fiber-api/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type DbInstance struct {
	Db *gorm.DB
}

var Database DbInstance

func ConnectDb() *gorm.DB {
	// Build PostgreSQL connection string from environment variables.

	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Asia/Kolkata",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_PORT"),
	)

	// log.Printf("Connecting to Postgres with host=%s user=%s dbname=%s port=%s\n",
	// 	getEnvOrDefault("DB_HOST", "127.0.0.1"),
	// 	getEnvOrDefault("DB_USER", "kanjisan"),
	// 	getEnvOrDefault("DB_NAME", "kanjigo_db"),
	// 	getEnvOrDefault("DB_PORT", "5555"),
	// )

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})

	if err != nil {
		log.Fatal("Failed to connect to database! \n", err.Error())
		os.Exit(2)
	}

	log.Println("Connected to PostgreSQL database")
	db.Logger = logger.Default.LogMode(logger.Info)
	log.Println("Running Migration")

	// Run migrations
	err = db.AutoMigrate(
		&models.User{},
		&models.Product{},
		&models.Order{},
		&models.RefreshToken{},
	)
	if err != nil {
		log.Fatal("Migration Failed: " + err.Error())
		os.Exit(2)
	}

	// Database = DbInstance{Db: db}

	 return db
}
