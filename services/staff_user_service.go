package services

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

func trimmed(s string) string { return strings.TrimSpace(s) }

// CreateStaffUser creates a content creator (an enabled account that signs in with a code sent to its
// email or phone). The email and phone are normalised first; an email or phone that belongs to another
// account is 409 contact_taken.
func CreateStaffUser(ctx *gin.Context, actorID uint, req models.CreateStaffUserRequest) (*models.StaffUserResult, error) {
	var l fieldList
	first := checkPersonName(&l, "first_name", "first name", req.FirstName)
	last := checkPersonName(&l, "last_name", "last name", req.LastName)
	email := checkEmail(&l, "email", req.Email)
	phone := checkPhone(&l, "phone", req.Phone)
	if err := l.err(); err != nil {
		return nil, err
	}
	params := []db.OrderedParam{
		{Name: "p_first_name", Value: first},
		{Name: "p_last_name", Value: last},
		{Name: "p_email", Value: email},
		{Name: "p_phone", Value: phone},
		{Name: "p_role", Value: models.RoleContentCreator},
		{Name: "p_actor_id", Value: actorID},
	}
	var usrID sql.NullInt64
	out := map[string]interface{}{"p_usr_id": &usrID}
	if err := db.CallProcedureWithMultipleResults(ctx, "spo_user_create_staff", params, out); err != nil {
		return nil, fmt.Errorf("failed to create the user: %w", MapInstructorDBError(err))
	}
	if !usrID.Valid || usrID.Int64 <= 0 {
		return nil, fmt.Errorf("failed to create the user: the database did not return an id")
	}
	return &models.StaffUserResult{UsrID: uint(usrID.Int64), Role: models.RoleContentCreator}, nil
}
