package services_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"referral.garipro.com/services"
)

var (
	pngBytes  = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)
	jpegBytes = append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), bytes.Repeat([]byte{1}, 64)...)
	pdfBytes  = append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 64)...)
)

type putCall struct {
	key, contentType string
	body             []byte
}

func swapStorage(t *testing.T, putErr error) *[]putCall {
	t.Helper()
	calls := &[]putCall{}
	oldPut, oldPresign, oldRemove := services.PutObjectFn, services.PresignObjectFn, services.RemoveObjectFn
	services.PutObjectFn = func(ctx context.Context, key string, r io.Reader, size int64, ct string) error {
		b, _ := io.ReadAll(r)
		if int64(len(b)) != size {
			t.Errorf("put body %d bytes, size %d", len(b), size)
		}
		*calls = append(*calls, putCall{key, ct, b})
		return putErr
	}
	t.Cleanup(func() {
		services.PutObjectFn, services.PresignObjectFn, services.RemoveObjectFn = oldPut, oldPresign, oldRemove
	})
	return calls
}

func TestSniffFileType(t *testing.T) {
	for _, c := range []struct {
		head      []byte
		mime, ext string
		ok        bool
	}{
		{pngBytes, "image/png", ".png", true},
		{jpegBytes, "image/jpeg", ".jpg", true},
		{pdfBytes, "application/pdf", ".pdf", true},
		{[]byte("GIF89a......"), "", "", false},
		{[]byte("<html>hi</html>"), "", "", false},
		{nil, "", "", false},
	} {
		mime, ext, ok := services.SniffFileType(c.head)
		if mime != c.mime || ext != c.ext || ok != c.ok {
			t.Errorf("sniff %q: %q %q %v", c.head[:min(len(c.head), 6)], mime, ext, ok)
		}
	}
}

func TestCleanFileNameAndKey(t *testing.T) {
	if got := services.CleanFileName(`C:\x\my id (front).JPG`, ".png"); got != "my_id_front.png" {
		t.Errorf("clean: %q", got)
	}
	if got := services.CleanFileName("../../..", ".pdf"); got != "file.pdf" {
		t.Errorf("clean empty: %q", got)
	}
	if got := services.CleanFileName(strings.Repeat("a", 300), ".pdf"); len(got) > 100 {
		t.Errorf("clean long: %d", len(got))
	}
	key, err := services.BuildStorageKey("applications", "id.png")
	if err != nil || !strings.HasPrefix(key, "applications/") || !strings.HasSuffix(key, "/id.png") || len(key) != len("applications/")+32+len("/id.png") {
		t.Errorf("key %q err %v", key, err)
	}
	if _, err := services.BuildStorageKey("../x", "id.png"); err == nil {
		t.Error("bad folder accepted")
	}
	if _, err := services.BuildStorageKey("applications", "a/b.png"); err == nil {
		t.Error("bad name accepted")
	}
}

func TestStoreFileSuccess(t *testing.T) {
	calls := swapStorage(t, nil)
	f, err := services.StoreFile(context.Background(), "applications", true, bytes.NewReader(pdfBytes), int64(len(pdfBytes)), "../Licence Copy.exe")
	if err != nil {
		t.Fatal(err)
	}
	if f.MimeType != "application/pdf" || f.FileName != "Licence_Copy.pdf" || f.Size != int64(len(pdfBytes)) || !strings.HasPrefix(f.Key, "applications/") {
		t.Errorf("stored %+v", f)
	}
	if len(*calls) != 1 || (*calls)[0].key != f.Key || !bytes.Equal((*calls)[0].body, pdfBytes) || (*calls)[0].contentType != "application/pdf" {
		t.Errorf("put calls %+v", *calls)
	}
}

func storageErr(t *testing.T, err error) *services.StorageError {
	t.Helper()
	se, ok := services.AsStorageError(err)
	if !ok {
		t.Fatalf("not a StorageError: %v", err)
	}
	return se
}

func TestStoreFileRefusals(t *testing.T) {
	calls := swapStorage(t, nil)
	ctx := context.Background()

	_, err := services.StoreFile(ctx, "applications", true, nil, 0, "x.png")
	if se := storageErr(t, err); se.Status != 422 || se.Code != "validation_failed" {
		t.Errorf("missing file: %+v", se)
	}
	_, err = services.StoreFile(ctx, "applications", true, bytes.NewReader(nil), 10, "x.png")
	if se := storageErr(t, err); se.Status != 422 {
		t.Errorf("empty body: %+v", se)
	}
	big := bytes.NewReader(pngBytes)
	_, err = services.StoreFile(ctx, "applications", true, big, services.StorageMaxBytes+1, "x.png")
	if se := storageErr(t, err); se.Status != 413 || se.Code != "file_too_large" {
		t.Errorf("too large: %+v", se)
	}
	_, err = services.StoreFile(ctx, "applications", true, bytes.NewReader([]byte("GIF89a123456789")), 15, "x.gif")
	if se := storageErr(t, err); se.Status != 415 || se.Code != "unsupported_file_type" {
		t.Errorf("gif: %+v", se)
	}
	_, err = services.StoreFile(ctx, "applications", false, bytes.NewReader(pdfBytes), int64(len(pdfBytes)), "x.pdf")
	if se := storageErr(t, err); se.Status != 415 {
		t.Errorf("pdf not allowed: %+v", se)
	}
	if _, err = services.StoreFile(ctx, "applications", false, bytes.NewReader(jpegBytes), int64(len(jpegBytes)), "p.jpg"); err != nil {
		t.Errorf("jpeg photo: %v", err)
	}
	if len(*calls) != 1 {
		t.Errorf("a refused file reached storage: %d puts", len(*calls))
	}
}

func TestStoreFileStorageDown(t *testing.T) {
	swapStorage(t, services.ErrStorageUnavailable)
	_, err := services.StoreFile(context.Background(), "applications", true, bytes.NewReader(pngBytes), int64(len(pngBytes)), "x.png")
	if se := storageErr(t, err); se.Status != 503 || se.Code != "storage_unavailable" {
		t.Errorf("down: %+v", se)
	}
	swapStorage(t, errors.New("connection reset"))
	_, err = services.StoreFile(context.Background(), "applications", true, bytes.NewReader(pngBytes), int64(len(pngBytes)), "x.png")
	if se := storageErr(t, err); se.Status != 503 {
		t.Errorf("other put failure: %+v", se)
	}
}

func TestMapStorageErrorAndHooks(t *testing.T) {
	if se := storageErr(t, services.MapStorageError(services.ErrFileTooLarge)); se.Status != 413 {
		t.Errorf("too large map: %+v", se)
	}
	if se := storageErr(t, services.MapStorageError(services.ErrUnsupportedFileType)); se.Status != 415 {
		t.Errorf("unsupported map: %+v", se)
	}
	other := errors.New("boom")
	if services.MapStorageError(other) != other || services.MapStorageError(nil) != nil {
		t.Error("other errors must pass through")
	}

	var gotExpiry time.Duration
	var removed string
	oldP, oldR := services.PresignObjectFn, services.RemoveObjectFn
	t.Cleanup(func() { services.PresignObjectFn, services.RemoveObjectFn = oldP, oldR })
	services.PresignObjectFn = func(_ context.Context, key, name string, exp time.Duration) (string, error) {
		gotExpiry = exp
		return "https://signed.example.invalid/" + key, nil
	}
	services.RemoveObjectFn = func(_ context.Context, key string) error { removed = key; return errors.New("gone wrong") }

	u, err := services.PresignObject(context.Background(), "applications/k/a.png", "a.png", 0)
	if err != nil || gotExpiry != 5*time.Minute || !strings.HasSuffix(u, "applications/k/a.png") {
		t.Errorf("presign %q %v expiry %v", u, err, gotExpiry)
	}
	services.RemoveStoredFile(context.Background(), "applications/k/a.png") // best effort: no panic, no error
	services.RemoveStoredFile(context.Background(), "")
	if removed != "applications/k/a.png" {
		t.Errorf("removed %q", removed)
	}
}
