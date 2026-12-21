package yunexpress

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUpload_MultipartAndFileGateway(t *testing.T) {
	var apiCalls int32
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			_, _ = w.Write([]byte(tokenJSON("tok-file", 7200)))
			return
		}
		atomic.AddInt32(&apiCalls, 1)
		http.Error(w, "wrong gateway", http.StatusInternalServerError)
	}))
	defer apiSrv.Close()

	type uploadCapture struct {
		path        string
		method      string
		contentType string
		header      http.Header
		body        []byte
	}
	capturedCh := make(chan uploadCapture, 1)
	fileSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			_, _ = w.Write([]byte(tokenJSON("tok-file", 7200)))
			return
		}
		body, _ := io.ReadAll(r.Body)
		capturedCh <- uploadCapture{r.URL.Path, r.Method, r.Header.Get("Content-Type"), r.Header.Clone(), body}
		_, _ = w.Write([]byte(`{"success":true,"code":"00000000","t":1731652725241,"result":{"fileId":"file-123"}}`))
	}))
	defer fileSrv.Close()

	cfg := validConfig()
	cfg.BaseURL = apiSrv.URL
	cfg.FileBaseURL = fileSrv.URL
	cfg.AcceptLanguage = "zh-CN"
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return time.UnixMilli(1700000000000) }

	out, err := c.doUpload(context.Background(), "File.Upload", "/v1/file/upload", &UploadRequest{
		FileName:    "label.png",
		ContentType: "image/png",
		Content:     []byte("PNGDATA"),
	}, nil)
	if err != nil {
		t.Fatalf("doUpload: %v", err)
	}
	var decoded struct {
		Envelope
		Result struct {
			FileID string `json:"fileId"`
		} `json:"result"`
	}
	if err := decodeAPIResponse("File.Upload", out, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Result.FileID != "file-123" {
		t.Fatalf("fileId = %q", decoded.Result.FileID)
	}
	if atomic.LoadInt32(&apiCalls) != 0 {
		t.Fatalf("api gateway was called %d times", apiCalls)
	}

	got := <-capturedCh
	if got.path != "/v1/file/upload" || got.method != http.MethodPost {
		t.Fatalf("upload request = %s %s", got.method, got.path)
	}
	if got.header.Get("token") != "tok-file" {
		t.Fatalf("token = %q", got.header.Get("token"))
	}
	if got.header.Get("Accept-Language") != "zh-CN" {
		t.Fatalf("Accept-Language = %q", got.header.Get("Accept-Language"))
	}
	wantSign := Sign("super-secret-value", 1700000000000, http.MethodPost, "/v1/file/upload", got.body)
	if got.header.Get("sign") != wantSign {
		t.Fatalf("multipart sign = %q, want raw-body sign %q", got.header.Get("sign"), wantSign)
	}
	mediaType, params, err := mime.ParseMediaType(got.contentType)
	if err != nil || !strings.HasPrefix(mediaType, "multipart/form-data") {
		t.Fatalf("content type = %q err=%v", got.contentType, err)
	}
	mr := multipart.NewReader(strings.NewReader(string(got.body)), params["boundary"])
	part, err := mr.NextPart()
	if err != nil {
		t.Fatalf("next part: %v", err)
	}
	if part.FormName() != "file" {
		t.Fatalf("form name = %q, want file", part.FormName())
	}
	if part.FileName() != "label.png" {
		t.Fatalf("filename = %q", part.FileName())
	}
	partData, _ := io.ReadAll(part)
	if string(partData) != "PNGDATA" {
		t.Fatalf("file content = %q", partData)
	}
	if _, err := mr.NextPart(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected single part, got err=%v", err)
	}
}

func TestUpload_InvalidRequest(t *testing.T) {
	cfg := validConfig()
	cfg.BaseURL = "http://127.0.0.1:1"
	cfg.FileBaseURL = "http://127.0.0.1:1"
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.doUpload(context.Background(), "File.Upload", "/v1/file/upload", nil, nil); err == nil {
		t.Fatal("expected error for nil upload")
	}
	if _, err := c.doUpload(context.Background(), "File.Upload", "/v1/file/upload", &UploadRequest{}, nil); err == nil {
		t.Fatal("expected error for empty upload content")
	}
}

func TestUpload_JSONResponseDecodeIntoTypedResponse(t *testing.T) {
	// Compile-time/usage check for the generated UploadResponse type.
	var resp UploadResponse
	raw := `{"success":true,"result":{"fileId":"abc"}}`
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Result == nil || resp.Result.FileID == nil || *resp.Result.FileID != "abc" {
		t.Fatalf("unexpected upload response: %+v", resp)
	}
}
