package config

import "os"

type Config struct {
	KafkaBroker string
	AwsRegion  string
	AwsKey  string
	AwsSecret string
	SenderEmail string
}

func LoadConfig() Config{
	return Config{
		KafkaBroker: getEnv("KAFKA_BROKER","localhost:9092"),
		AwsRegion: getEnv("AWS_REGION","us-east-1"),
		AwsKey: os.Getenv("AWS_ACCESS_KEY_ID"),
		AwsSecret: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		SenderEmail: getEnv("SENDER_EMAIL", "no-reply@myapp.com"),

	}
}


func getEnv(key ,fallback string)string{
	if value,exists := os.LookupEnv(key);exists{
		return value
	}
	return fallback
}