package repositories

import "context"

type EmailRepository interface {
	SendWelcomeEmail(ctx context.Context, toEmail string, name string) error
	SendResetLink(ctx context.Context, to string, name string, link string) error
	SendPasswordChanged(ctx context.Context, to string, name string) error
}
