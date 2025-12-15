package config

type AppConfig struct {
	FrontendURL string
}

func LoadAppConfig() AppConfig {
	return AppConfig{
		FrontendURL: getEnv("FRONTEND_URL", "http://localhost:3000"),
	}
}
