package services_test

import (
	"errors"
	"strings"
	"testing"

	"referral.garipro.com/services"
)

type sentMsg struct{ to, subject, body string }

func swapNotice(t *testing.T, emailErr, smsErr error) (emails, smss *[]sentMsg) {
	t.Helper()
	emails, smss = &[]sentMsg{}, &[]sentMsg{}
	restore := services.SetNoticeSenderForTest(services.NoticeSender{
		Email: func(to, subject, body string) error {
			*emails = append(*emails, sentMsg{to, subject, body})
			return emailErr
		},
		SMS: func(phone, msg string) error { *smss = append(*smss, sentMsg{phone, "", msg}); return smsErr },
	})
	t.Cleanup(restore)
	return
}

func TestNoticesSendToEveryContact(t *testing.T) {
	emails, smss := swapNotice(t, nil, nil)
	contacts := []services.Contact{{Email: "a@example.invalid", Phone: "+254700000001"}, {Email: "b@example.invalid"}, {Phone: "+254700000002"}, {}}

	services.NoticeApplicationApproved(contacts)
	services.NoticeApplicationRejected(contacts, "Photo is unclear")
	services.NoticeApplicationEdited(contacts, "Typo in the name")
	services.NoticeSchoolEdited(contacts, "Acme Driving", "Wrong town")
	services.NoticeSchoolMerged(contacts, "Acme", "Acme Driving School")
	services.NoticeInstructorSuspended(contacts, "Complaint")
	services.NoticeInstructorReinstated(contacts)

	if len(*emails) != 14 || len(*smss) != 14 {
		t.Fatalf("emails %d, sms %d", len(*emails), len(*smss))
	}
	all := ""
	for _, m := range *emails {
		all += m.subject + " " + m.body + " "
	}
	for _, want := range []string{"Photo is unclear", "Typo in the name", "Wrong town", "Acme Driving School", "Complaint", services.SupportContact} {
		if !strings.Contains(all, want) {
			t.Errorf("notices never mention %q", want)
		}
	}
}

func TestNoticesFailuresNeverReturnedOrLeaked(t *testing.T) {
	swapNotice(t, errors.New("smtp down"), errors.New("sms down"))
	// No return value and no panic: a failure is only logged.
	services.NoticeInstructorSuspended([]services.Contact{{Email: "a@example.invalid", Phone: "+254700000001"}}, "x")
	services.NoticeApplicationApproved(nil)
}

func TestNoticesCarryNoIdentityData(t *testing.T) {
	emails, smss := swapNotice(t, nil, nil)
	c := []services.Contact{{Email: "a@example.invalid", Phone: "+254700000001"}}
	services.NoticeApplicationApproved(c)
	services.NoticeApplicationRejected(c, "reason")
	services.NoticeApplicationEdited(c, "reason")
	services.NoticeInstructorSuspended(c, "reason")
	services.NoticeInstructorReinstated(c)
	for _, m := range append(*emails, *smss...) {
		text := strings.ToLower(m.subject + m.body)
		for _, bad := range []string{"national id", "licence number", ".pdf", ".png", ".jpg"} {
			if strings.Contains(text, bad) {
				t.Errorf("notice mentions %q: %s", bad, m.body)
			}
		}
	}
}
