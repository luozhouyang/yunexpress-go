package yunexpress

import (
	"net/http"
	"time"
)

// Client is a concurrency-safe client for the YunExpress Open API. Reuse a
// single Client across goroutines.
type Client struct {
	Direct   *DirectService
	Issue    *IssueService
	File     *FileService
	Tracking *TrackingService
	Fee      *FeeService
	Basic    *BasicService
	B2B      *B2BService
	Return   *ReturnService

	cfg              Config
	httpClient       *http.Client
	baseURL          string
	fileBaseURL      string
	now              func() time.Time
	auth             *tokenManager
	maxResponseBytes int64
}

// CloseIdleConnections closes idle HTTP connections held by the client, if
// the underlying http.Client supports it.
func (c *Client) CloseIdleConnections() {
	if c != nil && c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}
}
