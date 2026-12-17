package services

// File storage on MinIO (S3-compatible) for the instructor application files (adapted from the LMS
// document storage, without any tenant code).
//
// Objects live in one bucket (MINIO_BUCKET, "garipro-referral"):
//   <folder>/<random 32 hex>/<clean file name>
// The database keeps only the key; files are served through short-lived presigned GET URLs.
//
// PutObjectFn, PresignObjectFn and RemoveObjectFn do the actual MinIO calls and are swapped in tests.
// Callers use PutObject, PresignObject, RemoveObject and StoreFile.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"referral.garipro.com/models"
)

// StorageMaxBytes is the largest file accepted (5 MB).
const StorageMaxBytes = 5242880

// StoragePresignExpiry is how long a presigned download URL stays valid.
const StoragePresignExpiry = 5 * time.Minute

// storageMaxFileNameLen caps the cleaned file name, extension included.
const storageMaxFileNameLen = 100

// storageSniffBytes is how many leading bytes decide the file type.
const storageSniffBytes = 512

// Per-call time limits: the gin context has no Done channel, so a stalled MinIO would hold the
// request forever without these.
const (
	storagePutTimeout     = 60 * time.Second
	storagePresignTimeout = 10 * time.Second
	storageRemoveTimeout  = 15 * time.Second
)

// Swappable in tests.
var (
	PutObjectFn     func(ctx context.Context, key string, r io.Reader, size int64, contentType string) error = minioPutObject
	PresignObjectFn func(ctx context.Context, key, fileName string, expiry time.Duration) (string, error)    = minioPresignObject
	RemoveObjectFn  func(ctx context.Context, key string) error                                              = minioRemoveObject
)

// StoredFile is a file that has been put in storage and now needs its database row.
type StoredFile struct {
	Key      string
	FileName string
	MimeType string
	Size     int64
}

var storageTypesBySniff = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
}

// SniffFileType detects the file type from its first bytes (at most 512 are looked at). It returns
// the MIME type and the extension (with the dot); ok is false for anything but PDF, JPEG or PNG.
// The client's declared type and file name are ignored.
func SniffFileType(head []byte) (mime string, ext string, ok bool) {
	if len(head) == 0 {
		return "", "", false
	}
	if len(head) > storageSniffBytes {
		head = head[:storageSniffBytes]
	}
	detected := http.DetectContentType(head)
	if i := strings.IndexByte(detected, ';'); i >= 0 {
		detected = detected[:i]
	}
	detected = strings.TrimSpace(detected)
	ext, ok = storageTypesBySniff[detected]
	if !ok {
		return "", "", false
	}
	return detected, ext, true
}

// CleanFileName makes a safe stored file name: the base name only, the client's extension replaced
// by ext (the sniffed one), only [A-Za-z0-9._-] kept, at most 100 characters. An empty result falls
// back to "file".
func CleanFileName(name, ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	ext = strings.TrimLeft(ext, ".")
	ext = strings.Trim(sanitizeNamePart(ext), "._-")
	if ext != "" {
		ext = "." + ext
	}
	base := strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	base = strings.TrimSpace(base)
	if dot := strings.LastIndexByte(base, '.'); dot > 0 {
		base = base[:dot]
	}
	stem := strings.Trim(sanitizeNamePart(base), "._-")
	if stem == "" {
		stem = "file"
	}
	maxStem := storageMaxFileNameLen - len(ext)
	if maxStem < 1 {
		maxStem = 1
	}
	if len(stem) > maxStem {
		stem = strings.TrimRight(stem[:maxStem], "._-")
		if stem == "" {
			stem = "file"[:min(len("file"), maxStem)]
		}
	}
	return stem + ext
}

// sanitizeNamePart keeps [A-Za-z0-9._-]; every other rune becomes "_" and runs of "_" collapse.
func sanitizeNamePart(s string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_'
		if !ok {
			r = '_'
		}
		if r == '_' {
			if lastUnderscore {
				continue
			}
			lastUnderscore = true
		} else {
			lastUnderscore = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isStorageKeySegment(s string, allowDot bool) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		case r == '.' && allowDot:
		default:
			return false
		}
	}
	return true
}

// BuildStorageKey returns "<folder>/<random 32 hex>/<clean file name>". cleanName must already be a
// CleanFileName result; folder is a plain segment such as "applications".
func BuildStorageKey(folder, cleanName string) (string, error) {
	if len(folder) > 64 || !isStorageKeySegment(folder, false) {
		return "", fmt.Errorf("build storage key: invalid folder")
	}
	if len(cleanName) > storageMaxFileNameLen || !isStorageKeySegment(cleanName, true) || strings.Trim(cleanName, ".") == "" {
		return "", fmt.Errorf("build storage key: invalid file name")
	}
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("build storage key: %w", err)
	}
	return folder + "/" + hex.EncodeToString(buf[:]) + "/" + cleanName, nil
}

// PutObject stores a file under key. size must be the exact byte count of r. Limited to 60 seconds.
func PutObject(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	if size > StorageMaxBytes {
		return ErrFileTooLarge
	}
	callCtx, cancel := context.WithTimeout(ctx, storagePutTimeout)
	defer cancel()
	return PutObjectFn(callCtx, key, r, size, contentType)
}

// PresignObject returns a GET URL valid for expiry (StoragePresignExpiry when expiry <= 0) that
// downloads the object as an attachment named fileName. Signed for the public endpoint.
func PresignObject(ctx context.Context, key, fileName string, expiry time.Duration) (string, error) {
	if expiry <= 0 {
		expiry = StoragePresignExpiry
	}
	callCtx, cancel := context.WithTimeout(ctx, storagePresignTimeout)
	defer cancel()
	return PresignObjectFn(callCtx, key, fileName, expiry)
}

// RemoveObject deletes the object under key (undo a put when the database step fails).
func RemoveObject(ctx context.Context, key string) error {
	callCtx, cancel := context.WithTimeout(ctx, storageRemoveTimeout)
	defer cancel()
	return RemoveObjectFn(callCtx, key)
}

// FileRule is what a document type allows: the formats (jpeg, png, pdf), image-only (no PDF whatever
// the formats say) and the largest size. It comes from the application_documents list.
type FileRule struct {
	Formats   []string
	ImageOnly bool
	MaxBytes  int64
}

// DefaultFileRule accepts PDF, JPEG and PNG up to StorageMaxBytes.
func DefaultFileRule(allowPDF bool) FileRule {
	formats := []string{"jpeg", "png"}
	if allowPDF {
		formats = append(formats, "pdf")
	}
	return FileRule{Formats: formats, MaxBytes: StorageMaxBytes}
}

// RuleOf returns the file rule of an application document type.
func RuleOf(d models.DocumentType) FileRule {
	return FileRule{Formats: d.Formats, ImageOnly: d.ImageOnly, MaxBytes: d.MaxBytes}
}

func (r FileRule) allows(mime string) bool {
	want := ""
	switch mime {
	case "image/jpeg":
		want = "jpeg"
	case "image/png":
		want = "png"
	case "application/pdf":
		if r.ImageOnly {
			return false
		}
		want = "pdf"
	}
	for _, f := range r.Formats {
		if f == want {
			return true
		}
	}
	return false
}

func (r FileRule) maxBytes() int64 {
	if r.MaxBytes <= 0 || r.MaxBytes > StorageMaxBytes {
		return StorageMaxBytes
	}
	return r.MaxBytes
}

// StoreFile checks the file (present, not empty, within 5 MB, JPEG/PNG or, with allowPDF, PDF) and
// puts it under "<folder>/<random>/<clean name>". The errors are *StorageError values (422
// validation_failed, 413 file_too_large, 415 unsupported_file_type, 503 storage_unavailable). On
// success the caller records the row and, when that fails, calls RemoveStoredFile.
func StoreFile(ctx context.Context, folder string, allowPDF bool, file io.Reader, size int64, fileName string) (*StoredFile, error) {
	return StoreFileWithRule(ctx, folder, DefaultFileRule(allowPDF), file, size, fileName)
}

// StoreFileWithRule is StoreFile with the rule of a document type (formats, image-only, largest size).
func StoreFileWithRule(ctx context.Context, folder string, rule FileRule, file io.Reader, size int64, fileName string) (*StoredFile, error) {
	if file == nil || size <= 0 {
		return nil, storageValidationError("file", "Attach a file")
	}
	if size > rule.maxBytes() {
		return nil, storageTooLargeFor(rule.maxBytes())
	}
	head := make([]byte, storageSniffBytes)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("failed to read the uploaded file: %w", err)
	}
	if n == 0 {
		return nil, storageValidationError("file", "The file is empty")
	}
	head = head[:n]
	mime, ext, ok := SniffFileType(head)
	if !ok || !rule.allows(mime) {
		return nil, storageUnsupportedFor(rule)
	}
	cleanName := CleanFileName(fileName, ext)
	key, err := BuildStorageKey(folder, cleanName)
	if err != nil {
		return nil, fmt.Errorf("failed to build the storage key: %w", err)
	}
	body := io.MultiReader(bytes.NewReader(head), file)
	if err := PutObject(ctx, key, body, size, mime); err != nil {
		mapped := MapStorageError(err)
		if _, isStorage := AsStorageError(mapped); isStorage {
			return nil, mapped
		}
		return nil, fmt.Errorf("failed to store the file: %w", storageUnavailableWrap(err))
	}
	return &StoredFile{Key: key, FileName: cleanName, MimeType: mime, Size: size}, nil
}

// storageUnavailableWrap turns an unknown put failure into the 503 error (the storage broke); the
// cause stays in the chain for the log.
func storageUnavailableWrap(err error) error {
	return fmt.Errorf("%w: %v", storageUnavailable(), err)
}

// RemoveStoredFile deletes a stored object, best effort: a failure is only logged (never the key's
// file name or the cause's details beyond the error text).
func RemoveStoredFile(ctx context.Context, key string) {
	if key == "" {
		return
	}
	if err := RemoveObject(ctx, key); err != nil {
		log.Printf("[storage] could not remove a stored object: %v", strings.ReplaceAll(err.Error(), key, "<key>"))
	}
}

// ---------------------------------------------------------------------------
// MinIO client (lazy)
// ---------------------------------------------------------------------------

// StorageDefaultRegion is used when MINIO_REGION is unset. A region is always set on the clients so
// minio-go never asks the server for the bucket location, which keeps presigning a local computation.
const StorageDefaultRegion = "us-east-1"

// StorageConfig is the MinIO setting read from the MINIO_* environment.
type StorageConfig struct {
	Endpoint       string
	AccessKey      string
	SecretKey      string
	UseSSL         bool
	Bucket         string
	Region         string
	PublicEndpoint string
	PublicUseSSL   bool
}

// StorageConfigFromEnv reads MINIO_* (config.EnvSetup copies config/env.json into the process
// environment). ok is false when a required value is missing.
func StorageConfigFromEnv() (StorageConfig, bool) {
	cfg := StorageConfig{
		Endpoint:       strings.TrimSpace(os.Getenv("MINIO_ENDPOINT")),
		AccessKey:      strings.TrimSpace(os.Getenv("MINIO_ACCESS_KEY")),
		SecretKey:      strings.TrimSpace(os.Getenv("MINIO_SECRET_KEY")),
		Bucket:         strings.TrimSpace(os.Getenv("MINIO_BUCKET")),
		Region:         strings.TrimSpace(os.Getenv("MINIO_REGION")),
		PublicEndpoint: strings.TrimSpace(os.Getenv("MINIO_PUBLIC_ENDPOINT")),
	}
	cfg.UseSSL, _ = strconv.ParseBool(strings.TrimSpace(os.Getenv("MINIO_USE_SSL")))
	if cfg.PublicEndpoint == "" {
		cfg.PublicEndpoint, cfg.PublicUseSSL = cfg.Endpoint, cfg.UseSSL
	} else {
		cfg.PublicUseSSL, _ = strconv.ParseBool(strings.TrimSpace(os.Getenv("MINIO_PUBLIC_USE_SSL")))
	}
	if cfg.Region == "" {
		cfg.Region = StorageDefaultRegion
	}
	if cfg.Endpoint == "" || cfg.AccessKey == "" || cfg.SecretKey == "" || cfg.Bucket == "" {
		return cfg, false
	}
	return cfg, true
}

// storageState is a ready storage: client talks to MinIO (put, remove), public only signs download
// URLs for the public endpoint and never makes a request.
type storageState struct {
	client *minio.Client
	public *minio.Client
	bucket string
}

const (
	storageRetryAfter  = 5 * time.Second
	storageInitTimeout = 10 * time.Second
)

var (
	storageMu       sync.Mutex // guards the fields below, never held over a network call
	storageReady    *storageState
	storageFailedAt time.Time
	storageLastErr  error
)

func newMinioClient(endpoint string, useSSL bool, cfg StorageConfig) (*minio.Client, error) {
	return minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: useSSL,
		Region: cfg.Region,
	})
}

func initStorage(ctx context.Context, cfg StorageConfig) (*storageState, error) {
	client, err := newMinioClient(cfg.Endpoint, cfg.UseSSL, cfg)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStorageUnavailable, err)
	}
	public, err := newMinioClient(cfg.PublicEndpoint, cfg.PublicUseSSL, cfg)
	if err != nil {
		return nil, fmt.Errorf("%w: public endpoint: %v", ErrStorageUnavailable, err)
	}
	initCtx, cancel := context.WithTimeout(ctx, storageInitTimeout)
	defer cancel()
	exists, err := client.BucketExists(initCtx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("%w: check bucket: %v", ErrStorageUnavailable, err)
	}
	if !exists {
		if err := client.MakeBucket(initCtx, cfg.Bucket, minio.MakeBucketOptions{Region: cfg.Region}); err != nil {
			code := minio.ToErrorResponse(err).Code
			if code != "BucketAlreadyOwnedByYou" && code != "BucketAlreadyExists" {
				return nil, fmt.Errorf("%w: create bucket: %v", ErrStorageUnavailable, err)
			}
		}
	}
	return &storageState{client: client, public: public, bucket: cfg.Bucket}, nil
}

// storage returns the shared storage, creating it on first use. After a failed init, calls within
// storageRetryAfter fail at once with ErrStorageUnavailable.
func storage(ctx context.Context) (*storageState, error) {
	storageMu.Lock()
	if st := storageReady; st != nil {
		storageMu.Unlock()
		return st, nil
	}
	if !storageFailedAt.IsZero() && time.Since(storageFailedAt) < storageRetryAfter {
		lastErr := storageLastErr
		storageMu.Unlock()
		return nil, lastErr
	}
	storageMu.Unlock()

	cfg, ok := StorageConfigFromEnv()
	if !ok {
		return nil, ErrStorageUnavailable
	}
	st, err := initStorage(ctx, cfg)
	if err != nil && !errors.Is(err, ErrStorageUnavailable) {
		err = fmt.Errorf("%w: %v", ErrStorageUnavailable, err)
	}

	storageMu.Lock()
	defer storageMu.Unlock()
	if storageReady != nil {
		return storageReady, nil
	}
	if err != nil {
		storageFailedAt, storageLastErr = time.Now(), err
		return nil, err
	}
	storageReady, storageFailedAt, storageLastErr = st, time.Time{}, nil
	return st, nil
}

func minioPutObject(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	st, err := storage(ctx)
	if err != nil {
		return err
	}
	if _, err = st.client.PutObject(ctx, st.bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType}); err != nil {
		return fmt.Errorf("store object: %w", err)
	}
	return nil
}

func minioPresignObject(ctx context.Context, key, fileName string, expiry time.Duration) (string, error) {
	st, err := storage(ctx)
	if err != nil {
		return "", err
	}
	name := sanitizeNamePart(path.Base(strings.ReplaceAll(fileName, "\\", "/")))
	if strings.Trim(name, "._-") == "" {
		name = "file"
	}
	params := url.Values{}
	params.Set("response-content-disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	u, err := st.public.PresignedGetObject(ctx, st.bucket, key, expiry, params)
	if err != nil {
		return "", fmt.Errorf("presign object: %w", err)
	}
	return u.String(), nil
}

func minioRemoveObject(ctx context.Context, key string) error {
	st, err := storage(ctx)
	if err != nil {
		return err
	}
	if err := st.client.RemoveObject(ctx, st.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("remove object: %w", err)
	}
	return nil
}
