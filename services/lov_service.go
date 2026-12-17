package services

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// lovDBStatus maps the code words the list-of-values procedures raise.
var lovDBStatus = map[string]struct {
	status  int
	message string
}{
	"lov_type_not_found": {http.StatusNotFound, "That list does not exist"},
	"lov_not_found":      {http.StatusNotFound, "That value does not exist"},
	"lov_exists":         {http.StatusConflict, "A value with that code already exists in this list"},
	"no_change":          {http.StatusUnprocessableEntity, "Nothing was changed"},
}

// lovDBFields maps the validation words of the list-of-values procedures to their field.
var lovDBFields = map[string]InstructorFieldError{
	"invalid_code":         {"code", "The code must be 1 to 20 characters of a-z, 0-9 and underscore"},
	"name_required":        {"name", "The name is required"},
	"name_too_long":        {"name", "The name is too long (100 characters at most)"},
	"description_too_long": {"description", "The description is too long (300 characters at most)"},
}

// MapLOVDBError turns the exceptions of the list-of-values procedures into InstructorErrors (404, 409,
// 422 validation_failed with data.fields). Anything else comes back unchanged.
func MapLOVDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	code := pgErr.Message
	if f, ok := lovDBFields[code]; ok {
		return instructorValidationError([]InstructorFieldError{f})
	}
	if code == "invalid_metadata" {
		msg := strings.TrimSpace(pgErr.Detail)
		if msg == "" {
			msg = "The metadata is not valid for this list"
		}
		return instructorValidationError([]InstructorFieldError{{Field: "metadata", Message: msg}})
	}
	if m, ok := lovDBStatus[code]; ok {
		return instructorError(m.status, code, m.message, nil)
	}
	return MapInstructorDBError(err)
}

// GetLOVs returns the values of a list in their stored order: the enabled ones, or all of them
// (includeDisabled, for the admin). An unknown list is 404 lov_type_not_found.
func GetLOVs(ctx *gin.Context, typeName string, includeDisabled bool) ([]models.LOVValue, error) {
	var list []models.LOVValue
	params := []db.OrderedParam{{Name: "p_type_name", Value: typeName}, {Name: "p_include_disabled", Value: includeDisabled}}
	if err := db.CallFunctionWithOptions(ctx, "fnc_get_lovs_by_type_name", params, &list, jsonOption); err != nil {
		return nil, fmt.Errorf("failed to read the list: %w", MapLOVDBError(err))
	}
	if list == nil {
		list = []models.LOVValue{}
	}
	for i := range list {
		if list[i].Metadata == nil {
			list[i].Metadata = map[string]any{}
		}
	}
	return list, nil
}

func lovByID(list []models.LOVValue, id uint) *models.LOVValue {
	for i := range list {
		if list[i].LovID == id {
			return &list[i]
		}
	}
	return nil
}

func metadataParam(m map[string]any) db.TypedParam {
	if m == nil {
		m = map[string]any{}
	}
	return db.TypedParam{Value: m, Type: db.JSONParamType}
}

// CreateLOV adds a value to a list (the database checks the code, the name and the metadata for the
// type) and returns it.
func CreateLOV(ctx *gin.Context, typeName string, actorID uint, req models.CreateLOVRequest) (*models.LOVValue, error) {
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	var description any
	if req.Description != nil {
		description = strings.TrimSpace(*req.Description)
	}
	params := []db.OrderedParam{
		{Name: "p_type_name", Value: typeName},
		{Name: "p_code", Value: strings.TrimSpace(req.Code)},
		{Name: "p_name", Value: strings.TrimSpace(req.Name)},
		{Name: "p_description", Value: description},
		{Name: "p_enabled", Value: enabled},
		{Name: "p_metadata", Value: metadataParam(req.Metadata)},
		{Name: "p_actor_id", Value: actorID},
	}
	var lovID sql.NullInt64
	out := map[string]interface{}{"p_lov_id": &lovID}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_lov_create", params, out); err != nil {
		return nil, fmt.Errorf("failed to add the value: %w", MapLOVDBError(err))
	}
	if !lovID.Valid || lovID.Int64 <= 0 {
		return nil, fmt.Errorf("failed to add the value: the database did not return an id")
	}
	return lovAfter(ctx, typeName, uint(lovID.Int64))
}

// UpdateLOV edits a value of a list (the code cannot change) and returns it. Nothing to change is
// 422 no_change.
func UpdateLOV(ctx *gin.Context, typeName string, lovID, actorID uint, req models.UpdateLOVRequest) (*models.LOVValue, error) {
	var name, description, enabled, metadata any
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		description = strings.TrimSpace(*req.Description)
	}
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.Metadata != nil {
		metadata = metadataParam(req.Metadata)
	}
	params := []db.OrderedParam{
		{Name: "p_type_name", Value: typeName},
		{Name: "p_lov_id", Value: lovID},
		{Name: "p_name", Value: name},
		{Name: "p_description", Value: description},
		{Name: "p_description_given", Value: req.Description != nil},
		{Name: "p_enabled", Value: enabled},
		{Name: "p_metadata", Value: metadata},
		{Name: "p_actor_id", Value: actorID},
	}
	if err := db.CallProcedure(ctx, "spo_lov_update", params); err != nil {
		return nil, fmt.Errorf("failed to change the value: %w", MapLOVDBError(err))
	}
	return lovAfter(ctx, typeName, lovID)
}

func lovAfter(ctx *gin.Context, typeName string, lovID uint) (*models.LOVValue, error) {
	list, err := GetLOVs(ctx, typeName, true)
	if err != nil {
		return nil, err
	}
	v := lovByID(list, lovID)
	if v == nil {
		return nil, instructorError(http.StatusNotFound, "lov_not_found", lovDBStatus["lov_not_found"].message, nil)
	}
	return v, nil
}

// metadataInto decodes the metadata map of a value into a typed struct.
func metadataInto(m map[string]any, out any) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// ApplicationDocumentTypes returns the enabled application documents with their parsed rules, in list
// order. The largest size is capped at StorageMaxBytes whatever the list says.
func ApplicationDocumentTypes(ctx *gin.Context) ([]models.DocumentType, error) {
	list, err := GetLOVs(ctx, models.LOVTypeApplicationDocuments, false)
	if err != nil {
		return nil, err
	}
	docs := make([]models.DocumentType, 0, len(list))
	for _, v := range list {
		var meta models.DocumentTypeMetadata
		if err := metadataInto(v.Metadata, &meta); err != nil {
			return nil, fmt.Errorf("the document type %s has unreadable rules: %w", v.Code, err)
		}
		if meta.MaxBytes <= 0 || meta.MaxBytes > StorageMaxBytes {
			meta.MaxBytes = StorageMaxBytes
		}
		docs = append(docs, models.DocumentType{Code: v.Code, Name: v.Name, DocumentTypeMetadata: meta})
	}
	return docs, nil
}

// FindIDType returns the enabled ID type with the code and its rules, or nil when there is none
// (unknown or disabled). An empty code means the default (national_id).
func FindIDType(ctx *gin.Context, code string) (*models.LOVValue, *models.IDTypeMetadata, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		code = models.DefaultIDTypeCode
	}
	list, err := GetLOVs(ctx, models.LOVTypeIdentificationDocuments, false)
	if err != nil {
		return nil, nil, err
	}
	for i := range list {
		if list[i].Code == code {
			var meta models.IDTypeMetadata
			if err := metadataInto(list[i].Metadata, &meta); err != nil {
				return nil, nil, fmt.Errorf("the ID type %s has unreadable rules: %w", code, err)
			}
			return &list[i], &meta, nil
		}
	}
	return nil, nil, nil
}
