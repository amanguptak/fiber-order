package repositories

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/amanguptak/services/notification/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	cf "github.com/aws/aws-sdk-go-v2/config" // <--- LOOK HERE
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

type AwsEmailRepository struct {
	client      *sesv2.Client
	senderEmail string
}

func NewAwsEmailRepository(cfg config.Config) EmailRepository {
	awsCfg, err := cf.LoadDefaultConfig(context.TODO(), cf.WithRegion(cfg.AwsRegion))
	if err != nil {
		log.Fatalf("unable to load SDK config,%v", err)
	}

	return &AwsEmailRepository{
		client:      sesv2.NewFromConfig(awsCfg),
		senderEmail: cfg.SenderEmail,
	}
}

func (r *AwsEmailRepository) SendWelcomeEmail(ctx context.Context, toEmail string, name string) error {
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(r.senderEmail),
		Destination: &types.Destination{
			ToAddresses: []string{toEmail},
		},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{
					Data: aws.String("welcome to the kanjiSan!"),
				},
				Body: &types.Body{
					Text: &types.Content{
						Data: aws.String(fmt.Sprintf(
							"Hello %s,\n\nWelcome on board!", name,
						)),
					},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := r.client.SendEmail(ctx, input)
	if err != nil {
		log.Printf(
			"Aws Error:%v", err)
		return err
	}
	log.Printf("Email sent to %s", toEmail)
	return nil
}

func (r *AwsEmailRepository) SendResetLink(ctx context.Context, toEmail string, name string, link string) error {
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(r.senderEmail),
		Destination: &types.Destination{
			ToAddresses: []string{toEmail},
		},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{
					Data: aws.String("Reset Your Password")},
				Body: &types.Body{
					Text: &types.Content{
						Data: aws.String(fmt.Sprintf(
							"Hello %s, \n\nClick here to reset your password : %s\n\nLink expires in 15 minutes.",
							name, link)),
					},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := r.client.SendEmail(ctx, input)
	if err != nil {
		log.Printf("Aws Error sending Reset Link: %v", err)
		return err
	}
	// Add this before the 'return nil'
	log.Printf("Reset Link email sent to %s", toEmail)
	return nil
}

func (r *AwsEmailRepository) SendPasswordChanged(ctx context.Context, toEmail string, name string) error {
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(r.senderEmail),
		Destination: &types.Destination{
			ToAddresses: []string{toEmail},
		},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{
					Data: aws.String("Password changed Successfully"),
				},
				Body: &types.Body{
					Text: &types.Content{
						Data: aws.String(fmt.Sprintf(
							"Hello %s,\n\nYour password was successfully changed.\nIf this wasn't you, contact support immediately.", name,
						)),
					},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := r.client.SendEmail(ctx, input)
	if err != nil {
		log.Printf("Aws Error sending password changed alert: %v", err)
		return err
	}
	// Add this before the 'return nil'
	log.Printf("Password change confirmation sent to %s", toEmail)
	return nil
}
