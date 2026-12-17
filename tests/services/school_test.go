package services_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"referral.garipro.com/services"
)

func schoolFields(t *testing.T, err error) map[string]bool {
	t.Helper()
	se, ok := services.AsSchoolError(err)
	if !ok || se.Status != 422 || se.Code != "validation_failed" {
		t.Fatalf("want 422 validation_failed, got %v", err)
	}
	out := map[string]bool{}
	for _, f := range se.Data["fields"].([]services.SchoolFieldError) {
		out[f.Field] = true
	}
	return out
}

func TestValidateSchoolInput(t *testing.T) {
	if err := services.ValidateSchoolInput("ABC Driving School", "Nairobi", "047", ""); err != nil {
		t.Fatalf("good input refused: %v", err)
	}
	f := schoolFields(t, services.ValidateSchoolInput("  ", "", " ", strings.Repeat("x", 51)))
	for _, want := range []string{"name", "county", "licence_number"} {
		if !f[want] {
			t.Errorf("missing field error %s", want)
		}
	}
	if !schoolFields(t, services.ValidateSchoolInput(strings.Repeat("a", 151), "", "047", ""))["name"] {
		t.Error("151 characters should be refused")
	}
	if err := services.ValidateSchoolInput(strings.Repeat("a", 150), "", "047", ""); err != nil {
		t.Errorf("150 characters should pass: %v", err)
	}
	if !schoolFields(t, services.ValidateSchoolInput("!!!", "", "047", ""))["name"] {
		t.Error("punctuation-only name should be refused")
	}
}

func TestMapSchoolDBError(t *testing.T) {
	cases := []struct {
		code, msg string
		status    int
		want      string
	}{
		{"P0404", "school_not_found", 404, "school_not_found"},
		{"P0409", "school_merged", 409, "school_merged"},
		{"P0409", "target_merged", 409, "target_merged"},
		{"P0422", "same_school", 422, "same_school"},
		{"P0422", "name_required", 422, "name_required"},
		{"P0409", "something_new", 409, "conflict"},
		{"P0404", "something_new", 404, "not_found"},
		{"P0422", "something_new", 422, "invalid_input"},
	}
	for _, c := range cases {
		err := services.MapSchoolDBError(&pgconn.PgError{Code: c.code, Message: c.msg})
		se, ok := services.AsSchoolError(err)
		if !ok || se.Status != c.status || se.Code != c.want || se.Data["code"] != c.want {
			t.Errorf("%s/%s: got %+v", c.code, c.msg, err)
		}
	}
	plain := errors.New("boom")
	if services.MapSchoolDBError(plain) != plain {
		t.Error("a non-database error must pass through")
	}
	if services.MapSchoolDBError(nil) != nil {
		t.Error("nil stays nil")
	}
}

func TestMapSchoolDBErrorInvalidCounty(t *testing.T) {
	err := services.MapSchoolDBError(&pgconn.PgError{Code: "22023", Message: "invalid_county"})
	se, ok := services.AsSchoolError(err)
	if !ok || se.Status != 422 || se.Code != "invalid_county" || se.Message != "Choose a county from the list" {
		t.Fatalf("got %+v", se)
	}
	// There is no county length rule any more: a long county reaches the database, which refuses it as invalid_county.
	if err := services.ValidateSchoolInput("ABC Driving School", "", strings.Repeat("x", 150), ""); err != nil {
		t.Errorf("the county length is no longer checked in Go: %v", err)
	}
}
