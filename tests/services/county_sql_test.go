package services_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// The counties list, the county CODE stored by schools and applications, county_name in the JSON, and
// the "limit 0 = no limit" rule of the list functions. All inside a rolled-back transaction.

type countyJSON struct {
	County     string  `json:"county"`
	CountyName *string `json:"county_name"`
}

func (f *insFx) schoolJSON(id int) countyJSON {
	f.T.Helper()
	raw := f.StrRow(`SELECT (public.fnc_get_school($1) -> 0)::text`, id)
	var c countyJSON
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		f.T.Fatalf("school answer %q: %v", raw, err)
	}
	return c
}

const proposeSQL = `CALL public.spo_school_propose($1::text, '', $2::text, NULL, $3::integer, NULL, NULL)`

const countiesTypeID = `(SELECT lov_type_id FROM public.tbl_core_lov_type WHERE name = 'counties')`

func TestCountiesList(t *testing.T) {
	f := newInsFx(t)
	rows := f.lovs("counties", true)
	if len(rows) != 47 {
		t.Fatalf("%d counties, want 47", len(rows))
	}
	for i, r := range rows {
		want := fmt.Sprintf("%03d", i+1)
		if r.Code != want {
			t.Fatalf("county %d has code %q, want %q", i+1, r.Code, want)
		}
		if !r.Enabled {
			t.Errorf("county %s is disabled", r.Code)
		}
	}
	name := func(code string) string {
		return f.StrRow(`SELECT name FROM public.tbl_core_lov WHERE lov_type_id = `+countiesTypeID+` AND code = $1`, code)
	}
	if name("047") != "Nairobi" || name("021") != "Murang'a" || name("001") != "Mombasa" {
		t.Error("county names do not match the codes")
	}
	if f.StrRow(`SELECT metadata::text FROM public.tbl_core_lov WHERE lov_type_id = `+countiesTypeID+` AND code = '032'`) != `{"sort_order": 32, "display_name": "Nakuru"}` {
		t.Error("county metadata is not {display_name, sort_order}")
	}
	// The public read shows the enabled values only; a switched off county leaves it.
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = FALSE WHERE code = '005' AND lov_type_id = ` + countiesTypeID)
	if len(f.lovs("counties", false)) != 46 || len(f.lovs("counties", true)) != 47 {
		t.Error("a disabled county must leave the public list only")
	}
}

func TestCountyProposeAndEdit(t *testing.T) {
	f := newInsFx(t)
	id := f.school("County Ok School", "047")
	if c := f.schoolJSON(id); c.County != "047" || c.CountyName == nil || *c.CountyName != "Nairobi" {
		t.Fatalf("school json: %+v", c)
	}

	// Anything but the code of an enabled county is invalid_county (SQLSTATE 22023); empty is still county_required.
	for _, bad := range []string{"999", "000", "48", "47", "Nairobi", "nairobi", "0470", "04 7", strings.Repeat("x", 150)} {
		f.ExpectCode("22023", "invalid_county", "propose "+bad, proposeSQL, "Bad County School", bad, f.creator)
	}
	f.ExpectCode("P0422", "county_required", "propose empty", proposeSQL, "Bad County School", "  ", f.creator)
	f.ExpectCode("P0422", "county_required", "propose null", proposeSQL, "Bad County School", nil, f.creator)

	// A county switched off is refused; once switched on it works again.
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = FALSE WHERE code = '022' AND lov_type_id = ` + countiesTypeID)
	f.ExpectCode("22023", "invalid_county", "disabled county", proposeSQL, "Disabled County School", "022", f.creator)
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = TRUE WHERE code = '022' AND lov_type_id = ` + countiesTypeID)
	f.school("Disabled County School", "022")

	// Edit.
	const edit = `CALL public.spo_school_edit($1::integer, $2::integer, $3::text, $4::text, $5::text, $6::text, $7::text)`
	f.ExpectCode("22023", "invalid_county", "edit to an unknown county", edit, id, f.creator, "r", nil, nil, "999", nil)
	f.ExpectCode("22023", "invalid_county", "edit to a county name", edit, id, f.creator, "r", nil, nil, "Kiambu", nil)
	f.ExpectCode("P0422", "county_required", "edit to empty", edit, id, f.creator, "r", nil, nil, " ", nil)
	f.Exec(edit, id, f.creator, "move", nil, nil, "022", nil)
	if c := f.schoolJSON(id); c.County != "022" || c.CountyName == nil || *c.CountyName != "Kiambu" {
		t.Errorf("after the edit: %+v", c)
	}
	// An edit that leaves the county alone is not blocked when that county was switched off later.
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = FALSE WHERE code = '022' AND lov_type_id = ` + countiesTypeID)
	f.Exec(edit, id, f.creator, "rename", "County Ok Renamed", nil, nil, nil)
	f.Exec(edit, id, f.creator, "same code again", nil, nil, "022", "L-1")
	other := f.school("County Other School", "047")
	f.ExpectCode("22023", "invalid_county", "edit to the disabled county", edit, other, f.creator, "r", nil, nil, "022", nil)
}

func TestCountyRenamedAndDisabledStillResolve(t *testing.T) {
	f := newInsFx(t)
	id := f.school("County Rename School", "047")
	// Renaming the county changes the label everywhere; the stored code and the proposal rules do not change.
	f.Exec(`UPDATE public.tbl_core_lov SET name = 'Nairobi City' WHERE code = '047' AND lov_type_id = ` + countiesTypeID)
	if c := f.schoolJSON(id); c.County != "047" || c.CountyName == nil || *c.CountyName != "Nairobi City" {
		t.Errorf("renamed county: %+v", c)
	}
	f.school("County Rename Second", "047")
	// Switching it off keeps the label of the schools that already use it (null-safe, never an error).
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = FALSE WHERE code = '047' AND lov_type_id = ` + countiesTypeID)
	if c := f.schoolJSON(id); c.County != "047" || c.CountyName == nil || *c.CountyName != "Nairobi City" {
		t.Errorf("disabled county: %+v", c)
	}
	if f.BoolRow(`SELECT public.fnc_county_enabled('047')`) || !f.BoolRow(`SELECT public.fnc_county_enabled('046')`) {
		t.Error("fnc_county_enabled")
	}
	// A stored value that is not in the list at all gives no name (null), not an error.
	f.Exec(`UPDATE public.tbl_school_registry SET county = 'legacy text' WHERE school_id = $1`, id)
	if c := f.schoolJSON(id); c.County != "legacy text" || c.CountyName != nil {
		t.Errorf("unknown stored county: %+v", c)
	}
	if !f.IsNull(`SELECT public.fnc_county_name('999')`) || !f.IsNull(`SELECT public.fnc_county_name(NULL)`) {
		t.Error("fnc_county_name of an unknown code must be NULL")
	}
}

func TestCountySchoolSearch(t *testing.T) {
	f := newInsFx(t)
	a := f.school("Countysearch Alpha Academy", "047")
	b := f.school("Countysearch Alpha Academy", "022")
	type hit struct {
		SchoolID   int     `json:"school_id"`
		County     string  `json:"county"`
		CountyName *string `json:"county_name"`
	}
	search := func(county any) []hit {
		raw := f.StrRow(`SELECT public.fnc_school_search('Countysearch Alpha', $1::text, 20)::text`, county)
		var hits []hit
		if err := json.Unmarshal([]byte(raw), &hits); err != nil {
			t.Fatalf("search answer %q: %v", raw, err)
		}
		return hits
	}
	if got := search(nil); len(got) != 2 {
		t.Errorf("no county filter: %+v", got)
	}
	got := search("022")
	if len(got) != 1 || got[0].SchoolID != b || got[0].County != "022" || got[0].CountyName == nil || *got[0].CountyName != "Kiambu" {
		t.Errorf("filter 022: %+v", got)
	}
	if got := search("047"); len(got) != 1 || got[0].SchoolID != a {
		t.Errorf("filter 047: %+v", got)
	}
	if got := search("Kiambu"); len(got) != 0 {
		t.Errorf("a county name is not a code: %+v", got)
	}
}

func TestCountyOnApplications(t *testing.T) {
	f := newInsFx(t)
	p := person{"cty-a"}
	// A proposal with a county that is not an enabled code is refused at submit.
	for _, bad := range []string{"999", "Nairobi", "47"} {
		args := f.submitArgs(p, 0, "County App School", filesJSON("image/jpeg"), nil)
		args[8] = bad
		f.ExpectCode("22023", "invalid_county", "submit "+bad, submitSQL, f.sub(args)...)
	}
	args := f.submitArgs(p, 0, "County App School", filesJSON("image/jpeg"), nil)
	args[8] = ""
	f.ExpectCode("P0422", "county_required", "submit empty county", submitSQL, f.sub(args)...)

	app, _, _ := f.submit(p, 0, "County App School", nil)
	var j struct {
		NewSchool struct {
			County     string  `json:"county"`
			CountyName *string `json:"county_name"`
		} `json:"new_school"`
	}
	raw := f.StrRow(`SELECT public.fnc_instructor_application_json($1)::text`, app)
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		t.Fatal(err)
	}
	if j.NewSchool.County != "047" || j.NewSchool.CountyName == nil || *j.NewSchool.CountyName != "Nairobi" {
		t.Errorf("application json: %+v", j.NewSchool)
	}
	// The staff edit of a proposal checks the county too.
	const edit = `CALL public.spo_instructor_application_edit($1::integer, $2::integer, 'fix', NULL, NULL, NULL, NULL, NULL, NULL, NULL,
		$3::text, $4::text, $5::text, NULL, NULL, FALSE)`
	f.ExpectCode("22023", "invalid_county", "edit to unknown county", edit, app, f.creator, "County App School", "Town", "999")
	f.Exec(edit, app, f.creator, "County App School", "Town", "042")
	if got := f.StrRow(`SELECT public.fnc_instructor_application_json($1) -> 'new_school' ->> 'county_name'`, app); got != "Kisumu" {
		t.Errorf("edited county name %q", got)
	}

	// Approval creates the school with the county code; the instructor JSON carries code and name.
	usr, _ := f.approve(app)
	raw = f.StrRow(`SELECT public.fnc_instructor_json($1)::text`, usr)
	var ij struct {
		SchoolCounty     string  `json:"school_county"`
		SchoolCountyName *string `json:"school_county_name"`
	}
	if err := json.Unmarshal([]byte(raw), &ij); err != nil {
		t.Fatal(err)
	}
	if ij.SchoolCounty != "042" || ij.SchoolCountyName == nil || *ij.SchoolCountyName != "Kisumu" {
		t.Errorf("instructor json: %+v", ij)
	}
}

func TestListLimitZeroIsNoLimit(t *testing.T) {
	f := newInsFx(t)
	for i := 0; i < 3; i++ {
		f.createReferral(f.creator, "national_id", fmt.Sprintf("LIM-%d", i), "E", nil)
		f.school(fmt.Sprintf("Limit Zero School %d", i), "047")
	}
	type list struct {
		Items []json.RawMessage `json:"items"`
		Total int               `json:"total"`
		Limit int               `json:"limit"`
	}
	read := func(query string, args ...any) list {
		var l list
		if err := json.Unmarshal([]byte(f.StrRow(query, args...)), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	check := func(label, query string) {
		zero, one, def := read(query, 0), read(query, 1), read(query, nil)
		if zero.Total < 3 || len(zero.Items) != zero.Total || zero.Limit != 0 {
			t.Errorf("%s limit 0: %d items of %d, limit %d", label, len(zero.Items), zero.Total, zero.Limit)
		}
		if len(one.Items) != 1 || one.Limit != 1 {
			t.Errorf("%s limit 1: %d items, limit %d", label, len(one.Items), one.Limit)
		}
		if def.Limit != 50 {
			t.Errorf("%s no limit given: limit %d, want the default 50", label, def.Limit)
		}
	}
	check("referrals", `SELECT public.fnc_list_referrals(NULL::integer, NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, $1::integer, 0)::text`)
	check("schools", `SELECT public.fnc_list_schools_for_review(NULL::text, $1::integer, 0)::text`)
	for i := 0; i < 3; i++ {
		f.submit(person{fmt.Sprintf("lim-a%d", i)}, 0, fmt.Sprintf("Limit App School %d", i), nil)
		f.submit(person{fmt.Sprintf("lim-i%d", i)}, 0, fmt.Sprintf("Limit Ins School %d", i), f.creator)
	}
	check("applications", `SELECT public.fnc_list_instructor_applications(NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, $1::integer, 0)::text`)
	check("instructors", `SELECT public.fnc_list_instructors(NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, NULL::text, $1::integer, 0)::text`)
}
