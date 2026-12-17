package services

import (
	"log"
	"os"
	"strings"

	"referral.garipro.com/auth"
)

// SupportContact is the placeholder support contact named in the notices.
const SupportContact = "GariPro support"

// Contact is where a person is told: an email address and a phone number (either may be empty).
type Contact struct {
	Email string
	Phone string
}

// NoticeSender sends one message by email and by SMS. Production uses auth.SendEmail and auth.SendSMS.
type NoticeSender struct {
	Email func(to, subject, body string) error
	SMS   func(phone, message string) error
}

var noticeSender = NoticeSender{Email: auth.SendEmail, SMS: auth.SendSMS}

// SetNoticeSenderForTest swaps the sender (tests must never send real email or SMS) and returns a
// function that restores the previous one. A nil field is replaced by a sender that does nothing.
func SetNoticeSenderForTest(s NoticeSender) (restore func()) {
	prev := noticeSender
	if s.Email == nil {
		s.Email = func(string, string, string) error { return nil }
	}
	if s.SMS == nil {
		s.SMS = func(string, string) error { return nil }
	}
	noticeSender = s
	return func() { noticeSender = prev }
}

// sendNotice sends subject/body by email and the text by SMS to every contact. Best effort: a failure
// is logged (never with the address, number or text) and never returned.
func sendNotice(contacts []Contact, subject, text string) {
	for _, c := range contacts {
		if e := strings.TrimSpace(c.Email); e != "" {
			if err := noticeSender.Email(e, subject, text); err != nil {
				log.Printf("[notice] email not sent: %v", err)
			}
		}
		if p := strings.TrimSpace(c.Phone); p != "" {
			if err := noticeSender.SMS(p, text); err != nil {
				log.Printf("[notice] sms not sent: %v", err)
			}
		}
	}
}

func withReason(text, reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return text
	}
	return text + " Reason: " + reason + "."
}

// NoticeApplicationApproved tells an applicant that the instructor application was approved.
func NoticeApplicationApproved(contacts []Contact) {
	sendNotice(contacts, "Your GariPro instructor application was approved",
		"GariPro: your instructor application was approved. You can now sign in with this email or phone number.")
}

// NoticeApplicationRejected tells an applicant that the application was rejected, with the reason.
func NoticeApplicationRejected(contacts []Contact, reason string) {
	sendNotice(contacts, "Your GariPro instructor application was not approved",
		withReason("GariPro: your instructor application was not approved.", reason)+" Contact "+SupportContact+" for help.")
}

// NoticeApplicationEdited tells an applicant that staff changed their pending application.
func NoticeApplicationEdited(contacts []Contact, reason string) {
	sendNotice(contacts, "Your GariPro instructor application was updated",
		withReason("GariPro: staff updated your instructor application.", reason)+" Contact "+SupportContact+" if something looks wrong.")
}

// NoticeSchoolEdited tells the instructor who entered a school that staff changed it.
func NoticeSchoolEdited(contacts []Contact, schoolName, reason string) {
	sendNotice(contacts, "A school you entered was updated",
		withReason("GariPro: the school \""+strings.TrimSpace(schoolName)+"\" you entered was updated.", reason))
}

// NoticeSchoolMerged tells an instructor that their school was merged into another one.
func NoticeSchoolMerged(contacts []Contact, fromName, intoName string) {
	sendNotice(contacts, "Your school was merged",
		"GariPro: the school \""+strings.TrimSpace(fromName)+"\" was merged into \""+strings.TrimSpace(intoName)+
			"\". Your profile now shows the new school. Contact "+SupportContact+" if this is wrong.")
}

// NoticeInstructorSuspended tells an instructor that the account was suspended, with the reason.
func NoticeInstructorSuspended(contacts []Contact, reason string) {
	sendNotice(contacts, "Your GariPro instructor account was suspended",
		withReason("GariPro: your instructor account was suspended.", reason)+" Contact "+SupportContact+" for help.")
}

// NoticeInstructorReinstated tells an instructor that the account is active again.
func NoticeInstructorReinstated(contacts []Contact) {
	sendNotice(contacts, "Your GariPro instructor account is active again",
		"GariPro: your instructor account was reinstated.")
}

// AppBaseURL is the base address of the web app used in links: APP_BASE_URL (without a trailing
// slash), else http://localhost:3611 when GO_ENV is development, else https://referral.garipro.com.
func AppBaseURL() string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/"); v != "" {
		return v
	}
	if os.Getenv("GO_ENV") == "development" {
		return "http://localhost:3611"
	}
	return "https://referral.garipro.com"
}

// ReferralLink is the one-time link of a referral token: {APP_BASE_URL}/apply?ref=<token>.
func ReferralLink(token string) string { return AppBaseURL() + "/apply?ref=" + token }

// SendReferralNotice sends the one-time link to the referred person by email and by SMS (the
// referrer never sees it) and reports which channels accepted it. A failure is logged without the
// address, number or link and never returned. The text names the referrer when known and carries no ID
// number.
func SendReferralNotice(c Contact, referrerName, link string) (emailSent, smsSent bool) {
	who := "GariPro"
	if n := strings.TrimSpace(referrerName); n != "" {
		who = n + " (GariPro)"
	}
	text := who + " invited you to apply as a driving instructor on GariPro. Open this link to start (it works once and lasts 7 days): " + link
	if e := strings.TrimSpace(c.Email); e != "" {
		if err := noticeSender.Email(e, "You are invited to join GariPro as an instructor", text); err != nil {
			log.Printf("[notice] referral email not sent: %v", err)
		} else {
			emailSent = true
		}
	}
	if p := strings.TrimSpace(c.Phone); p != "" {
		if err := noticeSender.SMS(p, text); err != nil {
			log.Printf("[notice] referral sms not sent: %v", err)
		} else {
			smsSent = true
		}
	}
	return emailSent, smsSent
}
