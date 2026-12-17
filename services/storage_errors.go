package services

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var (
	// ErrStorageUnavailable: MinIO is not configured or cannot be reached (HTTP 503 storage_unavailable).
	ErrStorageUnavailable = errors.New("file storage is unavailable")
	// ErrFileTooLarge: the file is over StorageMaxBytes (HTTP 413 file_too_large).
	ErrFileTooLarge = errors.New("file is larger than 5 MB")
	// ErrUnsupportedFileType: the content is not PDF, JPEG or PNG (HTTP 415 unsupported_file_type).
	ErrUnsupportedFileType = errors.New("file type is not supported; use PDF, JPEG or PNG")
)

// StorageError is a client error (HTTP 4xx/503) from the file step. Code is the machine-readable
// reason (also in Data["code"]); Data carries field errors.
type StorageError struct {
	Status  int
	Code    string
	Message string
	Data    map[string]any
}

func (e *StorageError) Error() string { return e.Message }

func storageError(status int, code, message string, data map[string]any) *StorageError {
	if data == nil {
		data = map[string]any{}
	}
	data["code"] = code
	return &StorageError{Status: status, Code: code, Message: message, Data: data}
}

// AsStorageError returns the StorageError inside err, if any.
func AsStorageError(err error) (*StorageError, bool) {
	var se *StorageError
	if errors.As(err, &se) {
		return se, true
	}
	return nil, false
}

// StorageFieldError names one bad file field.
type StorageFieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// storageValidationError is the 422 validation_failed answer for a missing or empty file.
func storageValidationError(field, message string) *StorageError {
	return storageError(http.StatusUnprocessableEntity, "validation_failed", "The form needs a change",
		map[string]any{"fields": []StorageFieldError{{Field: field, Message: message}}})
}

func storageTooLarge() *StorageError {
	return storageError(http.StatusRequestEntityTooLarge, "file_too_large", "The file is larger than 5 MB", nil)
}

func storageUnsupportedType(allowPDF bool) *StorageError {
	msg := "Only JPEG and PNG photos can be uploaded"
	if allowPDF {
		msg = "Only PDF, JPEG and PNG files can be uploaded"
	}
	return storageError(http.StatusUnsupportedMediaType, "unsupported_file_type", msg, nil)
}

func storageUnavailable() *StorageError {
	return storageError(http.StatusServiceUnavailable, "storage_unavailable", "File storage is not available right now", nil)
}

// MapStorageError turns the storage sentinel errors into *StorageError (503, 413, 415); any other
// error is returned unchanged.
func MapStorageError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrStorageUnavailable):
		return storageUnavailable()
	case errors.Is(err, ErrFileTooLarge):
		return storageTooLarge()
	case errors.Is(err, ErrUnsupportedFileType):
		return storageUnsupportedType(true)
	}
	return err
}

// storageTooLargeFor is the 413 answer for a document type whose largest size is max bytes.
func storageTooLargeFor(max int64) *StorageError {
	if max >= StorageMaxBytes {
		return storageTooLarge()
	}
	size := fmt.Sprintf("%d KB", max/1024)
	if max%(1024*1024) == 0 {
		size = fmt.Sprintf("%d MB", max/(1024*1024))
	}
	return storageError(http.StatusRequestEntityTooLarge, "file_too_large", "The file is larger than "+size, nil)
}

// storageUnsupportedFor is the 415 answer for a file that the document type does not accept.
func storageUnsupportedFor(r FileRule) *StorageError {
	var names []string
	for _, f := range r.Formats {
		if f == "pdf" && r.ImageOnly {
			continue
		}
		names = append(names, strings.ToUpper(f))
	}
	if len(names) == 0 {
		return storageError(http.StatusUnsupportedMediaType, "unsupported_file_type", "This file type is not accepted", nil)
	}
	return storageError(http.StatusUnsupportedMediaType, "unsupported_file_type",
		"Only "+strings.Join(names, ", ")+" files can be uploaded", nil)
}
