package config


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

func LoadConfig() *Config{
	return &Config{
		DBHost : getEnv("DB_HOST","localhost"),
		DBPort: getEnv("DB_PORT","5432"),
		DBUser: getEnv("DB_USER","postgres"),
		DBPassword: getEnv("DB_PASSWORD",""),
		DBName : getEnv("DB_NAME","kanji_products"),
		GRPCPort: getEnv("GRPC_PORT","50052"),
	}
}