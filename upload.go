package yunexpress

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
)

// UploadRequest is the request for File.Upload.
type UploadRequest struct {
	FileName    string
	ContentType string
	Content     []byte
}

func escapeQuotes(s string) string {
	return strings.NewReplacer("\\", "\\\\", `"`, `\"`).Replace(s)
}

func (c *Client) doUpload(ctx context.Context, op, path string, req *UploadRequest, opts []CallOption) ([]byte, error) {
	if req == nil || len(req.Content) == 0 {
		return nil, fmt.Errorf("%w: content is required", ErrInvalidUpload)
	}
	filename := strings.TrimSpace(req.FileName)
	if filename == "" {
		filename = "file"
	}
	contentType := strings.TrimSpace(req.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, escapeQuotes(filename)))
	header.Set("Content-Type", contentType)
	part, err := mw.CreatePart(header)
	if err != nil {
		return nil, fmt.Errorf("yunexpress: build multipart upload: %w", err)
	}
	if _, err := part.Write(req.Content); err != nil {
		return nil, fmt.Errorf("yunexpress: write multipart upload: %w", err)
	}
	if err := mw.Close(); err != nil {
		return nil, fmt.Errorf("yunexpress: close multipart upload: %w", err)
	}
	spec := requestSpec{
		op:          op,
		method:      http.MethodPost,
		path:        path,
		body:        buf.Bytes(),
		contentType: mw.FormDataContentType(),
		fileGateway: true,
		signBody:    true,
	}
	return c.execute(ctx, op, spec, opts)
}
