package config

import (
	"log"
	"os"
)

func getEnv(key, fallback string) string {
	if value :=
		os.Getenv(key); value != "" {
		return value
	}
	if fallback == "" {
		log.Fatal("CRITICAL:%s must be set in environment. ", key)
	}
	return fallback
}
