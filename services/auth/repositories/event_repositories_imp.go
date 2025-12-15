package repositories

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/amanguptak/fiber-api/dtos"
	"github.com/amanguptak/fiber-api/models"
	"github.com/segmentio/kafka-go"
)

type KafkaEventRepository struct {
	writer *kafka.Writer
}

func NewKafkaEventRepository(brokerUrl string, topic string) EventRepository {
	w := &kafka.Writer{
		Addr:     kafka.TCP(brokerUrl),
		Topic:    topic,
		Balancer: &kafka.LeastBytes{},
	}

	return &KafkaEventRepository{writer: w}
}


// Close gracefully shuts down the Kafka writer
func (r *KafkaEventRepository) Close() error {
	if r.writer != nil {
		log.Println("Closing Kafka writer...")
		return r.writer.Close()
	}
	return nil
}

func (r *KafkaEventRepository) PublishUserRegistered(user *models.User) error {
	event := dtos.UserRegisteredEvent{
		UserID: user.ID.String(),
		Email:  user.Email,
		Name:   user.FirstName + " " + user.LastName,
	}
	payload, err := json.Marshal(event)

	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err = r.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(user.ID.String()),
		Value: payload,
	})

	if err != nil {
		log.Printf("failed to publish event: %v", err)
		return err
	}

	log.Printf("Published Event : user.registered for %s", user.Email)
	return nil
}
