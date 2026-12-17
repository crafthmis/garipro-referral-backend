package controllers

import (
	"errors"
	"mime/multipart"
	"net/http"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/models"
	"referral.garipro.com/services"
)

// applicationUploadLimit is the room for one largest-size file per document type plus the form text.
func applicationUploadLimit(documents int) int64 {
	return int64(documents)*int64(services.StorageMaxBytes) + 1<<20
}

// respondInstructorError answers the errors of the instructor domain with their own status, code and
// data: an InstructorError, a SchoolError (school codes raised by the same procedures) or a
// StorageError (413, 415, 503, 422 for a file); anything else is 500.
func respondInstructorError(ctx *gin.Context, err error, failure string) {
	var ie *services.InstructorError
	if errors.As(err, &ie) {
		ctx.JSON(ie.Status, models.APIResponse{Success: false, Error: ie.Code, Message: ie.Message, Data: ie.Data})
		return
	}
	var se *services.SchoolError
	if errors.As(err, &se) {
		ctx.JSON(se.Status, models.APIResponse{Success: false, Error: se.Code, Message: se.Message, Data: se.Data})
		return
	}
	var st *services.StorageError
	if errors.As(err, &st) {
		ctx.JSON(st.Status, models.APIResponse{Success: false, Error: st.Code, Message: st.Message, Data: st.Data})
		return
	}
	ctx.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: failure, Message: err.Error()})
}

func instructorBadBody(ctx *gin.Context, err error) {
	ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request body", Message: err.Error()})
}

func notFoundCode(ctx *gin.Context, code, message string) {
	ctx.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: code, Message: message, Data: map[string]any{"code": code}})
}

// readApplicationUpload reads the text fields and the four files of a sign-up (multipart/form-data)
// with the body capped. The opened files are returned with a cleanup function the caller must run.
// On failure it has already answered and ok is false.
func readApplicationUpload(ctx *gin.Context, action string) (req models.SubmitApplicationRequest, cleanup func(), ok bool) {
	cleanup = func() {}
	docs, err := services.ApplicationDocumentTypes(ctx)
	if err != nil {
		respondInstructorError(ctx, err, action)
		return req, cleanup, false
	}
	limit := applicationUploadLimit(len(docs))
	if ctx.Request.ContentLength > limit {
		respondInstructorError(ctx, services.UploadTooLargeError(), action)
		return req, cleanup, false
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, limit)
	if err := ctx.Request.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			respondInstructorError(ctx, services.UploadTooLargeError(), action)
		} else {
			ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid upload; send multipart/form-data", Message: err.Error()})
		}
		return req, cleanup, false
	}
	var opened []multipart.File
	cleanup = func() {
		for _, f := range opened {
			f.Close()
		}
		if ctx.Request.MultipartForm != nil {
			ctx.Request.MultipartForm.RemoveAll()
		}
	}
	if err := ctx.ShouldBind(&req.ApplicationForm); err != nil {
		cleanup()
		instructorBadBody(ctx, err)
		return req, func() {}, false
	}
	req.Files = map[string]models.UploadFile{}
	for _, doc := range docs {
		kind := doc.Code
		fh, err := ctx.FormFile(kind)
		if err != nil {
			continue // a missing file is reported by the service as a field error
		}
		f, err := fh.Open()
		if err != nil {
			cleanup()
			ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Could not read the uploaded file", Message: err.Error()})
			return req, func() {}, false
		}
		opened = append(opened, f)
		req.Files[kind] = models.UploadFile{Name: fh.Filename, Size: fh.Size, Reader: f}
	}
	return req, cleanup, true
}

// SubmitInstructorApplication POST /api/instructor-applications (public, multipart).
func SubmitInstructorApplication(ctx *gin.Context) {
	const action = "Failed to send the application"
	req, cleanup, ok := readApplicationUpload(ctx, action)
	if !ok {
		return
	}
	defer cleanup()
	out, err := services.SubmitApplication(ctx, req, 0)
	if err != nil {
		respondInstructorError(ctx, err, action)
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Message: "Application received",
		Data: models.SubmitApplicationResult{ApplicationID: out.ApplicationID, Status: models.ApplicationStatusPending, Linked: out.Linked}})
}

// CreateStaffInstructor POST /api/staff/instructors (instructors.create, multipart): submit and approve at once.
func CreateStaffInstructor(ctx *gin.Context) {
	const action = "Failed to add the instructor"
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	req, cleanup, ok := readApplicationUpload(ctx, action)
	if !ok {
		return
	}
	defer cleanup()
	out, err := services.SubmitApplication(ctx, req, userID)
	if err != nil {
		respondInstructorError(ctx, err, action)
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Message: "Instructor added",
		Data: models.StaffInstructorResult{ApplicationID: out.ApplicationID, UsrID: out.UsrID, Status: models.ApplicationStatusApproved}})
}

// ListApplications GET /api/staff/applications (applications.read).
func ListApplications(ctx *gin.Context) {
	var req models.ApplicationListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	list, err := services.ListApplications(ctx, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to list applications")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

// GetApplication GET /api/staff/applications/:id (applications.read).
func GetApplication(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	app, err := services.ApplicationOrNotFound(ctx, id)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to get the application")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: app})
}

// EditApplication PUT /api/staff/applications/:id (applications.edit).
func EditApplication(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.EditApplicationRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	app, err := services.EditApplication(ctx, id, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to edit the application")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: app, Message: "Application updated"})
}

// ApproveApplication POST /api/staff/applications/:id/approve (applications.approve).
func ApproveApplication(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	out, err := services.ApproveApplication(ctx, id, userID)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to approve the application")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Application approved"})
}

// RejectApplication POST /api/staff/applications/:id/reject (applications.reject).
func RejectApplication(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.DecisionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.RejectApplication(ctx, id, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to reject the application")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Application rejected"})
}

// GetApplicationFileLink GET /api/staff/applications/:id/files/:fileId/link (applications.read_files).
func GetApplicationFileLink(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	fileID, ok := questionPathID(ctx, "fileId")
	if !ok {
		return
	}
	link, err := services.ApplicationFileLink(ctx, id, fileID, 0)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to get the file link")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: link})
}

// ListInstructors GET /api/staff/instructors (instructors.read).
func ListInstructors(ctx *gin.Context) {
	var req models.InstructorListRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid query", Message: err.Error()})
		return
	}
	list, err := services.ListInstructors(ctx, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to list instructors")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: list})
}

// GetInstructor GET /api/staff/instructors/:id (instructors.read).
func GetInstructor(ctx *gin.Context) {
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	d, err := services.InstructorOrNotFound(ctx, id)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to get the instructor")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: d})
}

// SuspendInstructor POST /api/staff/instructors/:id/suspend (instructors.suspend).
func SuspendInstructor(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.SuspendRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.SuspendInstructor(ctx, id, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to suspend the instructor")
		return
	}
	if out == nil {
		notFoundCode(ctx, "instructor_not_found", "Instructor not found")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Instructor suspended"})
}

// ReinstateInstructor POST /api/staff/instructors/:id/reinstate (instructors.reinstate).
func ReinstateInstructor(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.SuspendRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.ReinstateInstructor(ctx, id, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to reinstate the instructor")
		return
	}
	if out == nil {
		notFoundCode(ctx, "instructor_not_found", "Instructor not found")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Instructor reinstated"})
}

// ChangeInstructorPlacement PUT /api/staff/instructors/:id/placement (instructors.change_placement).
func ChangeInstructorPlacement(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	var req models.ChangePlacementRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.ChangePlacement(ctx, id, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to change the placement")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Placement changed"})
}

// CreateStaffUser POST /api/staff/users (staff_users.create).
func CreateStaffUser(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.CreateStaffUserRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.CreateStaffUser(ctx, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to create the user")
		return
	}
	ctx.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: out, Message: "User created"})
}

// GetMyInstructor GET /api/instructors/me (instructors.read_own).
func GetMyInstructor(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	me, err := services.GetMyInstructor(ctx, userID)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to get your profile")
		return
	}
	if me == nil {
		notFoundCode(ctx, "instructor_not_found", "Instructor not found")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: me})
}

// GetMyApplicationFileLink GET /api/instructors/me/applications/:id/files/:fileId/link (instructors.read_own).
func GetMyApplicationFileLink(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	id, ok := questionPathID(ctx, "id")
	if !ok {
		return
	}
	fileID, ok := questionPathID(ctx, "fileId")
	if !ok {
		return
	}
	link, err := services.ApplicationFileLink(ctx, id, fileID, userID)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to get the file link")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: link})
}

// ChangeMySchool PUT /api/instructors/me/school (instructors.change_own_school).
func ChangeMySchool(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.ChangeOwnSchoolRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.ChangeOwnSchool(ctx, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to change your school")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "School changed"})
}

// ChangeMyBranch PUT /api/instructors/me/branch (instructors.change_own_branch).
func ChangeMyBranch(ctx *gin.Context) {
	userID, ok := questionCaller(ctx)
	if !ok {
		return
	}
	var req models.SetOwnBranchRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		instructorBadBody(ctx, err)
		return
	}
	out, err := services.ChangeOwnBranch(ctx, userID, req)
	if err != nil {
		respondInstructorError(ctx, err, "Failed to change your branch")
		return
	}
	ctx.JSON(http.StatusOK, models.APIResponse{Success: true, Data: out, Message: "Branch changed"})
}
