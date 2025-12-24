package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/amanguptak/fiber-api/config"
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

func (r *KafkaEventRepository) PublishUserRegistered(ctx context.Context,user *models.User) error {
	event := dtos.UserRegisteredEvent{
		UserID: user.ID.String(),
		Email:  user.Email,
		Name:   user.FirstName + " " + user.LastName,
		EventType: "USER_REGISTERED",
	}
	payload, err := json.Marshal(event)

	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	err = r.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(user.ID.String()),
		Value: payload,
	})

	if err != nil {
		log.Printf("failed to publish event: %v", err)
		return err
	}

	log.Printf("Published Event : user.event for %s", user.Email)
	return nil
}

func (r *KafkaEventRepository) PublishForgotPassword(ctx context.Context,user *models.User, resetToken string) error {

	cfg := config.LoadAppConfig()
	frontendURL := cfg.FrontendURL

	resetLink := fmt.Sprintf("%s/reset-password?token=%s", frontendURL, resetToken)
	event := dtos.UserForgotPasswordEvent{
		Email:      user.Email,
		Name:       user.FirstName,
		ResetToken: resetToken,
		ResetLink:  resetLink,
		EventType:  "FORGOT_PASSWORD",
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	err = r.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(user.ID.String()),
		Value: payload,
	})

	if err != nil {
		log.Printf("failed to publish forgot password event: %v", err)
		return err

	}
	log.Printf("Published ForgotPassword Event for %s", user.Email)

	return nil
}

func (r *KafkaEventRepository) PublishPasswordReset(ctx context.Context,user *models.User) error{
	
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	event := dtos.UserPasswordResetEvent{
		UserID: user.ID.String(),
		Email : user.Email,
		Name : user.FirstName + " " + user.LastName,
		EventType: "PASSWORD_RESET",
		Timestamp: time.Now(),
	}

	messageBytes , err := json.Marshal(event)
	if err != nil{
		return fmt.Errorf("failed to marshal password_reset event : %w",err)

	}
	message := kafka.Message{
		Key : []byte(user.ID.String()),
		Value : messageBytes,
	}

	err = r.writer.WriteMessages(ctx,message)
	if err != nil{
		if errors.Is(err , context.DeadlineExceeded){
			return fmt.Errorf("kafka publish time out after 5s : %w",err)
		}

		return fmt.Errorf("failed to publish password_reset event : %w",err)
	}

	log.Printf("Published Event : PASSWORD_RESET for %s",user.Email)
	
	return nil
}