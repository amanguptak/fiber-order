package database

import (
	"fmt"
	"log"

	"github.com/amanguptak/services/product/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func ConnectDB(cfg *config.Config) *gorm.DB{
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable",cfg.DBHost,cfg.DBUser,cfg.DBPassword,cfg.DBName,cfg.DBPort,)
	db , err := gorm.Open(postgres.Open(dsn),&gorm.Config{
Logger: logger.Default.LogMode(logger.Silent),
	},)

	if err!= nil{
		log.Fatalf("Failed to connect to database:%v",err)
	}

	
	log.Println("Database connection established.")

	return  db
	
}