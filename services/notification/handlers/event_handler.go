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
		Topic:   "user.events",
		GroupID: "notification-service",
	})
	return &EventHandler{emailRepo: repo, reader: r}
}

func (h *EventHandler) Start(ctx context.Context) {
	log.Println("...Listening for events on topic: user.events...")
	for {
		m, err := h.reader.ReadMessage(ctx)
		if err != nil {
			log.Printf("Read error: %v", err)
			break
		}
		// var event dtos.UserRegisteredEventDTO
		// if err := json.Unmarshal(m.Value, &event); err != nil {
		// 	log.Printf("Skipping invalid message %v", err)
		// 	continue
		// }

		// h.emailRepo.SendWelcomeEmail(event.Email, event.Name)

		func(){
			defer func(){
				if r:= recover();r!=nil{
					log.Printf("CRITICAL:Panic recovered handling message offset %d: %v",m.Offset,r)
				}
			}()

			var eventMap map[string]interface{}
			if err:= json.Unmarshal(m.Value,&eventMap);err!=nil{
				log.Printf("Skipping invalid JSON: %v",err)
				return
			}

			eventType ,ok := eventMap["event_type"].(string)
			if !ok {
				log.Printf("Warning : Message missing 'event_type' field skipping")
				return
			}
			switch eventType{
			case "USER_REGISTERED": var event dtos.UserRegisteredEventDTO
				json.Unmarshal(m.Value,&event)
				h.emailRepo.SendWelcomeEmail(event.Email,event.Name)
			case "FORGOT_PASSWORD": var event dtos.UserForgotPasswordEvent
					json.Unmarshal(m.Value,&event)
					h.emailRepo.SendResetLink(event.Email,event.Name,event.ResetLink)
			case "PASSWORD_RESET":
				var event dtos.UserPasswordResetEvent
				json.Unmarshal(m.Value,&event)
				h.emailRepo.SendPasswordChanged(event.Email,event.Name)
			default:
				log.Printf("Warning: Unknown event type: %s",eventType)	
			}
		}()
	}
}
