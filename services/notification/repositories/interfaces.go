package repositories

type EmailRepository interface{
	SendWelcomeEmail(toEmail string , name string)error

}