package repositories

type EmailRepository interface {
	SendWelcomeEmail(toEmail string, name string) error
	SendResetLink(to string, name string, link string) error
	SendPasswordChanged(to string, name string) error
}
