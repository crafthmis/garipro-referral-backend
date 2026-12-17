package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var smsHTTPClient = &http.Client{Timeout: 20 * time.Second}

func smsProvider() string {
	if p := os.Getenv("SMS_PROVIDER"); p != "" {
		return p
	}
	return "africastalking"
}

func smsConfigured() bool {
	if smsProvider() == "africastalking" {
		return os.Getenv("AT_API_KEY") != "" && os.Getenv("AT_USERNAME") != ""
	}
	return true
}

// SendSMS sends a text through the provider selected by SMS_PROVIDER ("africastalking" (default)
// | "nijulishe"). The phone must be in +E.164 form. It returns ErrChannelNotConfigured when the
// provider has no credentials; neither the number nor the text is printed.
func SendSMS(phone, message string) error {
	p := smsProvider()
	if p != "nijulishe" && p != "africastalking" {
		return fmt.Errorf("sms: unknown provider")
	}
	if !smsConfigured() {
		return fmt.Errorf("sms: %w", ErrChannelNotConfigured)
	}
	if p == "nijulishe" {
		return sendViaNijulishe(phone, message)
	}
	return sendViaAfricasTalking(phone, message)
}

// OTPSMSMessage builds the SMS body for a one-time code.
func OTPSMSMessage(code string) string {
	return fmt.Sprintf("Your GariPro verification code is: %s. Valid for %d minutes. Do not share.", code, int(OTPTTL().Minutes()))
}

// SendOTPSMS sends a one-time code by SMS.
func SendOTPSMS(phone, code string) error { return SendSMS(phone, OTPSMSMessage(code)) }

func sendViaAfricasTalking(phone, message string) error {
	data := url.Values{}
	data.Set("username", os.Getenv("AT_USERNAME"))
	data.Set("to", phone)
	data.Set("message", message)

	req, err := http.NewRequest("POST", "https://api.africastalking.com/version1/messaging", strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("sms: failed to build request")
	}
	req.Header.Set("apiKey", os.Getenv("AT_API_KEY"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := smsHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("sms: provider unreachable")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("sms: provider error %d", resp.StatusCode)
	}
	return nil
}

// sendViaNijulishe uses the nijulishe.co.ke gateway; it takes no credentials and wants the
// recipient without the leading "+".
func sendViaNijulishe(phone, message string) error {
	payload := map[string]any{"data": []map[string]string{{"recipient": strings.TrimPrefix(phone, "+"), "message": message}}}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("sms: failed to build request")
	}
	req, err := http.NewRequest("POST", "https://sms.nijulishe.co.ke/api/v1/sendsms", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("sms: failed to build request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := smsHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("sms: provider unreachable")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("sms: provider error %d", resp.StatusCode)
	}
	return nil
}
