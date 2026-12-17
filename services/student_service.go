package services

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/db"
	"referral.garipro.com/models"
)

// RegisterStudent creates a student account from a name, an email address and a phone number. It does not
// sign anyone in: the student signs in with the one-time code as usual. A duplicate email or phone is 409
// account_exists.
func RegisterStudent(ctx *gin.Context, req models.RegisterStudentRequest) (*models.RegisterStudentResult, error) {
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
	}
	var row models.StudentRegisterRow
	if err := callJSONResultProcedure(ctx, "spo_student_register", params, &row); err != nil {
		return nil, fmt.Errorf("failed to register the student: %w", MapPurchaseDBError(err))
	}
	if row.UserID == 0 {
		return nil, fmt.Errorf("failed to register the student: the database did not return an id")
	}
	return &models.RegisterStudentResult{UserID: row.UserID}, nil
}
