package handlers

import (
	"context"
	"encoding/json"
	"log"

	"github.com/amanguptak/services/notification/dtos"
	"github.com/amanguptak/services/notification/repositories"
	"github.com/segmentio/kafka-go"
)

type EventHandler struct {
	emailRepo repositories.EmailRepository
	reader    *kafka.Reader
}

func NewEventHandler(repo repositories.EmailRepository, brokerUrl string) *EventHandler {
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers: []string{brokerUrl},
		Topic:   "user.registered",
		GroupID: "notification-service",
	})
	return &EventHandler{emailRepo: repo, reader: r}
}

func (h *EventHandler) Start(ctx context.Context) {
	log.Println("...Listening for events...")
	for {
		m, err := h.reader.ReadMessage(ctx)
		if err != nil {
			log.Printf("Read error: %v", err)
			break
		}
		var event dtos.UserRegisteredEventDTO
		if err := json.Unmarshal(m.Value, &event); err != nil {
			log.Printf("Skipping invalid message %v", err)
			continue
		}

		h.emailRepo.SendWelcomeEmail(event.Email, event.Name)
	}
}
