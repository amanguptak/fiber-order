package config


// KafkaConfig holds Kafka-related configuration
type KafkaConfig struct {
	BrokerURL string
	Topic     string
}

// LoadKafkaConfig reads Kafka settings from environment variables
func LoadKafkaConfig() KafkaConfig {
	return KafkaConfig{
		BrokerURL: getEnv("KAFKA_BROKER_URL", "localhost:9092"),
		Topic:     getEnv("KAFKA_USER_TOPIC", "user.registered"),
	}
}

