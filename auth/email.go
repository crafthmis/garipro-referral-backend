package auth

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	gomail "gopkg.in/mail.v2"
)

// ErrChannelNotConfigured is returned by the senders when the channel is disabled or its
// credentials are missing, so a send never reports a delivery that did not happen. Nothing is
// printed: a code or address never reaches the logs.
var ErrChannelNotConfigured = errors.New("channel is not configured")

// SendEmail sends a plain-text message. It returns nil only when the SMTP server accepted it.
func SendEmail(to, subject, body string) error {
	if os.Getenv("EMAIL_ENABLED") != "true" {
		return fmt.Errorf("email: %w", ErrChannelNotConfigured)
	}
	host := os.Getenv("SMTP_SERVER")
	user := os.Getenv("SMTP_EMAIL")
	if host == "" || user == "" {
		return fmt.Errorf("email: %w", ErrChannelNotConfigured)
	}
	port, err := strconv.Atoi(os.Getenv("SMTP_PORT"))
	if err != nil {
		port = 587
	}
	fromName := os.Getenv("EMAIL_FROM_NAME")

	m := gomail.NewMessage()
	m.SetAddressHeader("From", user, fromName)
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)

	d := gomail.NewDialer(host, port, user, os.Getenv("SMTP_PWD"))
	if err := d.DialAndSend(m); err != nil {
		return fmt.Errorf("email: provider error")
	}
	return nil
}

// OTPEmailBody builds the text of the verification email.
func OTPEmailBody(firstName, code string) string {
	return fmt.Sprintf(
		"Hi %s,\n\nYour verification code is: %s\n\nThis code expires in %d minutes.\n\nDo not share this code with anyone.\n\n%s",
		firstName, code, int(OTPTTL().Minutes()), os.Getenv("EMAIL_FROM_NAME"),
	)
}

// SendOTPEmail sends a one-time code by email.
func SendOTPEmail(toEmail, firstName, code string) error {
	subject := fmt.Sprintf("Your %s verification code", os.Getenv("EMAIL_FROM_NAME"))
	return SendEmail(toEmail, subject, OTPEmailBody(firstName, code))
}
