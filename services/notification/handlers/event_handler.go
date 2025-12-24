package handlers

import (
	"context"
	"encoding/json"
	"log"
	"sync"

	"github.com/amanguptak/services/notification/dtos"
	"github.com/amanguptak/services/notification/repositories"
	"github.com/segmentio/kafka-go"
)

type EmailJob struct {
	EventType string
	RawJSON   []byte
}

// What Kafka actually sends:
// m.Value = []byte(`{"event_type":"PASSWORD_RESET","email":"user@example.com","name":"John Doe"}`)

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

// without worker pool and multiple go routine

// func (h *EventHandler) Start(ctx context.Context) {
// 	log.Println("...Listening for events on topic: user.events...")
// 	for {
// 		m, err := h.reader.ReadMessage(ctx)
// 		if err != nil {
// 			log.Printf("Read error: %v", err)
// 			break
// 		}
// 		// var event dtos.UserRegisteredEventDTO
// 		// if err := json.Unmarshal(m.Value, &event); err != nil {
// 		// 	log.Printf("Skipping invalid message %v", err)
// 		// 	continue
// 		// }

// 		// h.emailRepo.SendWelcomeEmail(event.Email, event.Name)

// 		func(){
// 			defer func(){
// 				if r:= recover();r!=nil{
// 					log.Printf("CRITICAL:Panic recovered handling message offset %d: %v",m.Offset,r)
// 				}
// 			}()

// 			var eventMap map[string]interface{}
// 			if err:= json.Unmarshal(m.Value,&eventMap);err!=nil{
// 				log.Printf("Skipping invalid JSON: %v",err)
// 				return
// 			}

// 			eventType ,ok := eventMap["event_type"].(string)
// 			if !ok {
// 				log.Printf("Warning : Message missing 'event_type' field skipping")
// 				return
// 			}
// 			switch eventType{
// 			case "USER_REGISTERED": var event dtos.UserRegisteredEventDTO
// 				json.Unmarshal(m.Value,&event)
// 				h.emailRepo.SendWelcomeEmail(ctx,event.Email,event.Name)
// 			case "FORGOT_PASSWORD": var event dtos.UserForgotPasswordEvent
// 					json.Unmarshal(m.Value,&event)
// 					h.emailRepo.SendResetLink(ctx,event.Email,event.Name,event.ResetLink)
// 			case "PASSWORD_RESET":
// 				var event dtos.UserPasswordResetEvent
// 				json.Unmarshal(m.Value,&event)
// 				h.emailRepo.SendPasswordChanged(ctx,event.Email,event.Name)
// 			default:
// 				log.Printf("Warning: Unknown event type: %s",eventType)
// 			}
// 		}()
// 	}
// }

func (h *EventHandler) Start(ctx context.Context) {
	var wg sync.WaitGroup

	emailChan := make(chan EmailJob, 100)

	const numWorkers = 10

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go h.emailWorker(ctx, i, emailChan, &wg)
	}

	go func() {

		for {
			select {

			// select checks which channel is ready first:

			// Which channel has data? (ready to receive)
			// Which channel can accept data? (ready to send)
			// Is shutdown signal received? (ctx.Done())

			// We actually have TWO channels:

			// emailChan - Job queue channel
			// ctx.Done() - Shutdown signal channel
			// Two channels - one for jobs, one for shutdown signal.
			case <-ctx.Done():
				log.Println("Stopping kafka consumer")
				close(emailChan)
				return
			default:
				m, err := h.reader.ReadMessage(ctx)
				if err != nil {
					log.Printf("Read error: %v", err)
					continue
				}
				var eventMap map[string]interface{}
				if err := json.Unmarshal(m.Value, &eventMap); err != nil {
					log.Printf("skipping invalid json:%v", err)
					continue
				}
				eventType, ok := eventMap["event_type"].(string) // here we are just peeking that it has event type before sending in to the channel
				if !ok {
					log.Printf("Warning: Missing 'event_type' field, skipping")
					continue
				}
				select {
				case emailChan <- EmailJob{EventType: eventType, RawJSON: m.Value}:

				case <-ctx.Done():
					close(emailChan)
					return
				}
			}
		}

	}()

	// Step 4: Wait for graceful shutdown signal
	<-ctx.Done()
	log.Println("Shutdown signal received, waiting for workers to finish...")

	// Close reader (stops new messages from coming in)
	h.reader.Close()

	// Wait for all workers to finish processing their current jobs
	wg.Wait()
	log.Println("All workers stopped. Graceful shutdown complete.")

}

func (h *EventHandler) emailWorker(ctx context.Context, workerID int, jobs <-chan EmailJob, wg *sync.WaitGroup) {
	defer wg.Done()

	log.Printf("Worker %d started", workerID)

	for job := range jobs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Worker %d: Panic recovered processing %s: %v",
						workerID, job.EventType, r)
				}
			}()

			switch job.EventType {
			case "USER_REGISTERED":
				var event dtos.UserRegisteredEventDTO
				json.Unmarshal(job.RawJSON, &event)
				log.Printf("Worker %d: Sending welcome email to %s", workerID, event.Email)
				h.emailRepo.SendWelcomeEmail(ctx, event.Email, event.Name)
			case "FORGOT_PASSWORD":
				var event dtos.UserForgotPasswordEvent
				json.Unmarshal(job.RawJSON, &event)
				log.Printf("Worker %d: Sending reset link to %s", workerID, event.Email)
				h.emailRepo.SendResetLink(ctx, event.Email, event.Name, event.ResetLink)
			case "PASSWORD_RESET":
				var event dtos.UserPasswordResetEvent
				json.Unmarshal(job.RawJSON, &event)

				log.Printf("Worker %d: Sending password changed email to %s", workerID, event.Email)
				h.emailRepo.SendPasswordChanged(ctx, event.Email, event.Name)
			default:
				log.Printf("Worker %d: Unknown event type: %s", workerID, job.EventType)
			}

		}()
	}
	log.Printf("Worker %d stopped", workerID)
}
