package models

// Purchase statuses.
const (
	PurchaseStatusPending = "pending"
	PurchaseStatusPaid    = "paid"
	PurchaseStatusFailed  = "failed"
)

// PaymentPurposeCourseCategory is the M-Pesa payment purpose of a course category purchase.
const PaymentPurposeCourseCategory = "course_category"

// StartPurchaseRequest is the body of POST /purchases. The amount is never taken from the client; Phone is
// the number that receives the M-Pesa prompt.
type StartPurchaseRequest struct {
	CategoryCode string `json:"category_code" binding:"required"`
	Phone        string `json:"phone"`
}

// Purchase is one course category purchase of a student.
type Purchase struct {
	PurchaseID         int64   `json:"purchase_id"`
	UserID             int64   `json:"user_id"`
	StudentName        string  `json:"student_name"`
	CategoryCode       string  `json:"category_code"`
	CategoryLabel      string  `json:"category_label"`
	Amount             float64 `json:"amount"`
	NetAmount          float64 `json:"net_amount"`
	VATAmount          float64 `json:"vat_amount"`
	Status             string  `json:"status"`
	MpesaPaymentID     *int64  `json:"mpesa_payment_id"`
	MpesaReceiptNumber *string `json:"mpesa_receipt_number"`
	PaidAt             *string `json:"paid_at"`
	DateCreated        string  `json:"date_created"`
}

// PurchaseFilters is the query of GET /purchases. Empty filters mean none; Limit 0 means no limit.
type PurchaseFilters struct {
	Status       string `form:"status"`
	CategoryCode string `form:"category_code"`
	Limit        int    `form:"limit"`
	Offset       int    `form:"offset"`
}

// PurchaseStartRow is the database answer of spo_purchase_start.
type PurchaseStartRow struct {
	PurchaseID int64   `json:"purchase_id"`
	Amount     float64 `json:"amount"`
}

// StartPurchaseResult answers POST /purchases: the purchase and the payment that paid (or is paying) it.
type StartPurchaseResult struct {
	PurchaseID int64                         `json:"purchase_id"`
	Amount     float64                       `json:"amount"`
	Payment    *InitiateMpesaPaymentResponse `json:"payment"`
}

// PurchaseListResponse is the list of purchases.
type PurchaseListResponse struct {
	Purchases []Purchase `json:"purchases"`
	Count     int        `json:"count"`
}

// RegisterStudentRequest is the body of POST /students/register.
type RegisterStudentRequest struct {
	FirstName string `json:"first_name" binding:"required"`
	LastName  string `json:"last_name"  binding:"required"`
	Email     string `json:"email"      binding:"required"`
	Phone     string `json:"phone"      binding:"required"`
}

// StudentRegisterRow is the database answer of spo_student_register.
type StudentRegisterRow struct {
	UserID uint `json:"user_id"`
}

// RegisterStudentResult answers POST /students/register (201). Nobody is signed in: the student signs in with
// the OTP as usual.
type RegisterStudentResult struct {
	UserID uint `json:"user_id"`
}
