package services_test

import (
	"encoding/json"
	"strings"
	"testing"
)

type lovRow struct {
	LovID    int            `json:"lov_id"`
	Type     string         `json:"type"`
	Code     string         `json:"code"`
	Name     string         `json:"name"`
	Enabled  bool           `json:"enabled"`
	Metadata map[string]any `json:"metadata"`
}

func (f *insFx) lovs(typeName string, includeDisabled bool) []lovRow {
	f.T.Helper()
	raw := f.StrRow(`SELECT public.fnc_get_lovs_by_type_name($1::text, $2::boolean)::text`, typeName, includeDisabled)
	var rows []lovRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		f.T.Fatalf("lov answer %q: %v", raw, err)
	}
	return rows
}

func codes(rows []lovRow) string {
	var c []string
	for _, r := range rows {
		c = append(c, r.Code)
	}
	return strings.Join(c, ",")
}

const createLOVSQL = `CALL public.spo_lov_create($1::text, $2::text, $3::text, $4::text, $5::boolean, $6::jsonb, $7::integer, NULL)`
const updateLOVSQL = `CALL public.spo_lov_update($1::text, $2::integer, $3::text, $4::text, $5::boolean, $6::boolean, $7::jsonb, $8::integer)`

// submitErr runs the submit procedure and returns its error.
func (f *insFx) submitErr(args []any) error {
	var app, usr any
	var linked any
	return f.Tx.Tx.QueryRowContext(f.Ctx, submitSQL, args...).Scan(&app, &linked, &usr)
}

const docMeta = `{"mandatory": false, "image_only": false, "max_bytes": 1000, "formats": ["pdf"]}`

func TestLOVSeedAndReads(t *testing.T) {
	f := newInsFx(t)
	ids := f.lovs("identification_documents", false)
	if codes(ids) != "national_id,passport,alien_id" {
		t.Errorf("ID types: %s", codes(ids))
	}
	if ids[0].Metadata["pattern"] != "^[A-Z0-9]{5,20}$" || ids[1].Metadata["pattern"] != "^[A-Z0-9]{6,15}$" || ids[0].Type != "identification_documents" {
		t.Errorf("ID type metadata: %+v", ids)
	}
	docs := f.lovs("application_documents", false)
	if codes(docs) != "id_front,id_back,licence,photo" {
		t.Errorf("documents: %s", codes(docs))
	}
	for _, d := range docs {
		if d.Metadata["mandatory"] != true || d.Metadata["max_bytes"].(float64) != 5242880 {
			t.Errorf("document %s: %+v", d.Code, d.Metadata)
		}
	}
	if docs[3].Metadata["image_only"] != true || len(docs[3].Metadata["formats"].([]any)) != 2 || docs[0].Metadata["image_only"] != false {
		t.Errorf("photo/ID rules: %+v %+v", docs[3].Metadata, docs[0].Metadata)
	}
	f.Exec(`UPDATE public.tbl_core_lov SET enabled = FALSE WHERE code = 'passport'`)
	if codes(f.lovs("identification_documents", false)) != "national_id,alien_id" || codes(f.lovs("identification_documents", true)) != "national_id,passport,alien_id" {
		t.Error("disabled values are not hidden from the public read only")
	}
	f.ExpectCode("P0404", "lov_type_not_found", "unknown list", `SELECT public.fnc_get_lovs_by_type_name('nope'::text, FALSE)`)
}

func TestLOVCreateAndUpdateRules(t *testing.T) {
	f := newInsFx(t)
	idMeta := `{"pattern": "^[0-9]{8}$", "hint": "8 digits"}`
	var id int
	if err := f.Tx.Tx.QueryRowContext(f.Ctx, createLOVSQL, "identification_documents", "dl_card", "Driving licence", "Card", true, idMeta, f.creator).Scan(&id); err != nil || id == 0 {
		t.Fatalf("create: %v", err)
	}
	if codes(f.lovs("identification_documents", true)) != "national_id,passport,alien_id,dl_card" {
		t.Error("the new value is not at the end of the list")
	}
	f.ExpectCode("P0409", "lov_exists", "duplicate code", createLOVSQL, "identification_documents", "dl_card", "Again", nil, true, idMeta, f.creator)
	f.ExpectCode("P0404", "lov_type_not_found", "unknown list", createLOVSQL, "nope", "x", "X", nil, true, idMeta, f.creator)
	for _, code := range []string{"", "Upper", "has space", "dash-ed", "thiscodeiswaytoolongforit"} {
		f.ExpectCode("P0422", "invalid_code", "code "+code, createLOVSQL, "identification_documents", code, "X", nil, true, idMeta, f.creator)
	}
	f.ExpectCode("P0422", "name_required", "no name", createLOVSQL, "identification_documents", "ok_code", " ", nil, true, idMeta, f.creator)
	f.ExpectCode("P0422", "name_too_long", "long name", createLOVSQL, "identification_documents", "ok_code", strings.Repeat("n", 101), nil, true, idMeta, f.creator)
	f.ExpectCode("P0422", "description_too_long", "long description", createLOVSQL, "identification_documents", "ok_code", "N", strings.Repeat("d", 301), true, idMeta, f.creator)
	for label, meta := range map[string]string{
		"no pattern":    `{"hint": "x"}`,
		"bad regex":     `{"pattern": "([a-z"}`,
		"hint number":   `{"pattern": "^a$", "hint": 3}`,
		"not an object": `[1]`,
	} {
		f.ExpectCode("P0422", "invalid_metadata", "ID metadata "+label, createLOVSQL, "identification_documents", "ok_code", "N", nil, true, meta, f.creator)
	}
	for label, meta := range map[string]string{
		"no mandatory":  `{"image_only": false, "max_bytes": 10, "formats": ["pdf"]}`,
		"no image_only": `{"mandatory": true, "max_bytes": 10, "formats": ["pdf"]}`,
		"zero size":     `{"mandatory": true, "image_only": false, "max_bytes": 0, "formats": ["pdf"]}`,
		"over 5 MB":     `{"mandatory": true, "image_only": false, "max_bytes": 5242881, "formats": ["pdf"]}`,
		"fraction":      `{"mandatory": true, "image_only": false, "max_bytes": 10.5, "formats": ["pdf"]}`,
		"no formats":    `{"mandatory": true, "image_only": false, "max_bytes": 10, "formats": []}`,
		"bad format":    `{"mandatory": true, "image_only": false, "max_bytes": 10, "formats": ["gif"]}`,
		"string size":   `{"mandatory": true, "image_only": false, "max_bytes": "10", "formats": ["pdf"]}`,
	} {
		f.ExpectCode("P0422", "invalid_metadata", "document metadata "+label, createLOVSQL, "application_documents", "ok_code", "N", nil, true, meta, f.creator)
	}

	// Update: the code never changes; equal values are no change; the metadata is checked for the list.
	f.ExpectCode("P0422", "no_change", "nothing given", updateLOVSQL, "identification_documents", id, nil, nil, false, nil, nil, f.creator)
	f.ExpectCode("P0422", "no_change", "same values", updateLOVSQL, "identification_documents", id, "Driving licence", nil, false, nil, idMeta, f.creator)
	f.Exec(updateLOVSQL, "identification_documents", id, "Driving licence card", nil, false, false, nil, f.creator)
	rows := f.lovs("identification_documents", true)
	last := rows[len(rows)-1]
	if last.Code != "dl_card" || last.Name != "Driving licence card" || last.Enabled {
		t.Errorf("after the update: %+v", last)
	}
	f.Exec(updateLOVSQL, "identification_documents", id, nil, nil, false, true, `{"pattern": "^[0-9]{9}$"}`, f.creator)
	if f.StrRow(`SELECT metadata ->> 'pattern' FROM public.tbl_core_lov WHERE lov_id = $1`, id) != "^[0-9]{9}$" {
		t.Error("the metadata was not updated")
	}
	f.Exec(updateLOVSQL, "identification_documents", id, nil, "", true, nil, nil, f.creator)
	if !f.IsNull(`SELECT description FROM public.tbl_core_lov WHERE lov_id = $1`, id) {
		t.Error("a blank description did not clear it")
	}
	f.ExpectCode("P0422", "invalid_metadata", "update with document metadata on an ID type", updateLOVSQL, "identification_documents", id, nil, nil, false, nil, docMeta, f.creator)
	f.ExpectCode("P0404", "lov_not_found", "value of another list", updateLOVSQL, "application_documents", id, "X", nil, false, nil, nil, f.creator)
	f.ExpectCode("P0404", "lov_not_found", "unknown value", updateLOVSQL, "identification_documents", 999999, "X", nil, false, nil, nil, f.creator)
	f.ExpectCode("P0404", "lov_type_not_found", "unknown list", updateLOVSQL, "nope", id, "X", nil, false, nil, nil, f.creator)
}

// The documents of an application are read from the list at the moment of the submission: a new
// mandatory type is required, an optional one may be left out, a disabled one is refused, and the
// format and size rules of a type are enforced by the database.
func TestApplicationDocumentsFollowTheList(t *testing.T) {
	f := newInsFx(t)
	school := f.school("LOV Documents School", "047")
	files := func(extra ...string) string {
		list := []map[string]any{
			{"kind": "id_front", "storage_key": "k/1", "file_name": "a.jpg", "mime_type": "image/jpeg", "size_bytes": 100},
			{"kind": "id_back", "storage_key": "k/2", "file_name": "b.jpg", "mime_type": "image/jpeg", "size_bytes": 100},
			{"kind": "licence", "storage_key": "k/3", "file_name": "c.pdf", "mime_type": "application/pdf", "size_bytes": 100},
			{"kind": "photo", "storage_key": "k/4", "file_name": "d.png", "mime_type": "image/png", "size_bytes": 100},
		}
		for _, e := range extra {
			var m map[string]any
			if err := json.Unmarshal([]byte(e), &m); err != nil {
				t.Fatal(err)
			}
			list = append(list, m)
		}
		b, _ := json.Marshal(list)
		return string(b)
	}
	n := 0
	submit := func(filesJSON string) []any {
		n++
		tag := "doc" + string(rune('a'+n))
		return f.sub([]any{"First-" + tag, "E-" + tag, "P-" + tag, "N-" + tag, "L" + tag, school, nil, nil, nil, filesJSON, nil})
	}

	if err := f.submitErr(submit(files())); err != nil {
		t.Fatalf("the four seeded documents: %v", err)
	}
	// A new optional document: not required; when sent, its rules apply.
	var optID int
	if err := f.Tx.Tx.QueryRowContext(f.Ctx, createLOVSQL, "application_documents", "extra_doc", "Extra proof", nil, true, docMeta, f.creator).Scan(&optID); err != nil {
		t.Fatal(err)
	}
	if err := f.submitErr(submit(files())); err != nil {
		t.Fatalf("an optional document left out: %v", err)
	}
	if err := f.submitErr(submit(files(`{"kind":"extra_doc","storage_key":"k/5","file_name":"e.pdf","mime_type":"application/pdf","size_bytes":1000}`))); err != nil {
		t.Fatalf("an optional document sent: %v", err)
	}
	f.ExpectCode("P0422", "invalid_file", "wrong format for the document", submitSQL, submit(files(`{"kind":"extra_doc","storage_key":"k/5","file_name":"e.jpg","mime_type":"image/jpeg","size_bytes":10}`))...)
	f.ExpectCode("P0422", "invalid_file", "over the document's size", submitSQL, submit(files(`{"kind":"extra_doc","storage_key":"k/5","file_name":"e.pdf","mime_type":"application/pdf","size_bytes":1001}`))...)
	f.ExpectCode("P0422", "invalid_kind", "kind not in the list", submitSQL, submit(files(`{"kind":"not_a_doc","storage_key":"k/5","file_name":"e.pdf","mime_type":"application/pdf","size_bytes":10}`))...)
	f.ExpectCode("P0422", "photo_must_be_image", "pdf for an image-only document", submitSQL, submit(strings.Replace(files(), `"image/png"`, `"application/pdf"`, 1))...)
	f.ExpectCode("P0422", "invalid_file", "over the size of a seeded document", submitSQL, submit(strings.Replace(files(), `"size_bytes":100,"storage_key":"k/3"`, `"size_bytes":5242881,"storage_key":"k/3"`, 1))...)

	// Making it mandatory requires it; disabling a seeded mandatory document stops requiring it and refuses its kind.
	f.Exec(updateLOVSQL, "application_documents", optID, nil, nil, false, nil, `{"mandatory": true, "image_only": false, "max_bytes": 1000, "formats": ["pdf"]}`, f.creator)
	f.ExpectCode("P0422", "files_required", "a mandatory document missing", submitSQL, submit(files())...)
	f.Exec(updateLOVSQL, "application_documents", optID, nil, nil, false, false, nil, f.creator)
	f.ExpectCode("P0422", "invalid_kind", "a disabled document", submitSQL, submit(files(`{"kind":"extra_doc","storage_key":"k/5","file_name":"e.pdf","mime_type":"application/pdf","size_bytes":10}`))...)
	photoID := f.IntRow(`SELECT lov_id FROM public.tbl_core_lov WHERE code = 'photo'`)
	f.Exec(updateLOVSQL, "application_documents", photoID, nil, nil, false, false, nil, f.creator)
	f.ExpectCode("P0422", "invalid_kind", "the disabled photo kind", submitSQL, submit(files())...)
	var list []map[string]any
	json.Unmarshal([]byte(files()), &list)
	b, _ := json.Marshal(list[:3])
	noPhoto := string(b)
	if err := f.submitErr(submit(noPhoto)); err != nil {
		t.Fatalf("a submission without the disabled photo: %v", err)
	}
}
