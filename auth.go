package yunexpress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxAuthResponseBytes = 1 << 20 // 1 MiB is ample for a token response
	tokenInvalidCode     = "0200401002"
	tokenPath            = "/openapi/oauth2/token"
)

type tokenFlight struct {
	done  chan struct{}
	token string
	err   error
}

type tokenManager struct {
	mu        sync.Mutex
	now       func() time.Time
	token     string
	expiresAt time.Time
	inflight  *tokenFlight
}

func newTokenManager(now func() time.Time) *tokenManager {
	if now == nil {
		now = time.Now
	}
	return &tokenManager{now: now}
}

func (m *tokenManager) get(ctx context.Context, fetch func(context.Context) (string, time.Time, error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	for {
		m.mu.Lock()
		if m.token != "" && m.now().Before(m.expiresAt) {
			tok := m.token
			m.mu.Unlock()
			return tok, nil
		}
		if flight := m.inflight; flight != nil {
			m.mu.Unlock()
			select {
			case <-flight.done:
				// If the leader's context was canceled or timed out, waiters
				// with a live context retry with a fresh flight instead of
				// inheriting the leader's cancellation error.
				if flight.err != nil && ctx.Err() == nil &&
					(errors.Is(flight.err, context.Canceled) || errors.Is(flight.err, context.DeadlineExceeded)) {
					continue
				}
				return flight.token, flight.err
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		flight := &tokenFlight{done: make(chan struct{})}
		m.inflight = flight
		m.mu.Unlock()

		token, expiresAt, err := fetch(ctx)

		m.mu.Lock()
		if err == nil {
			m.token = token
			m.expiresAt = expiresAt
		}
		flight.token = token
		flight.err = err
		if m.inflight == flight {
			m.inflight = nil
		}
		m.mu.Unlock()
		close(flight.done)
		return token, err
	}
}

func (m *tokenManager) invalidate(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.token != "" && m.token == token {
		m.token = ""
		m.expiresAt = time.Time{}
	}
}

func (c *Client) ensureToken(ctx context.Context) (string, error) {
	return c.auth.get(ctx, c.fetchToken)
}

func (c *Client) invalidateToken(token string) {
	c.auth.invalidate(token)
}

func (c *Client) fetchToken(ctx context.Context) (string, time.Time, error) {
	payload := struct {
		GrantType string `json:"grantType"`
		AppID     string `json:"appId"`
		AppSecret string `json:"appSecret"`
		SourceKey string `json:"sourceKey"`
	}{
		GrantType: "client_credentials",
		AppID:     c.cfg.AppID,
		AppSecret: c.cfg.AppSecret,
		SourceKey: c.cfg.SourceKey,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("yunexpress: encode token request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+tokenPath, bytes.NewReader(body))
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	if c.cfg.AcceptLanguage != "" {
		req.Header.Set("Accept-Language", c.cfg.AcceptLanguage)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAuthResponseBytes+1))
	if err != nil {
		return "", time.Time{}, err
	}
	if int64(len(raw)) > maxAuthResponseBytes {
		return "", time.Time{}, &AuthError{
			HTTPStatus: resp.StatusCode,
			Message:    fmt.Sprintf("token response exceeds limit of %d bytes", maxAuthResponseBytes),
		}
	}
	rawText := string(raw)

	var tr struct {
		AccessToken string  `json:"accessToken"`
		ExpiresIn   float64 `json:"expiresIn"`
	}
	jsonErr := json.Unmarshal(raw, &tr)
	fields, fieldsErr := parseErrorEnvelope(raw)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		authErr := &AuthError{
			HTTPStatus: resp.StatusCode,
			RawBody:    sanitizeErrorBody(rawText),
		}
		if fieldsErr == nil {
			authErr.Code = string(fields.Code)
			authErr.Message = redactSensitive(fields.resolvedMessage())
		}
		if authErr.Message == "" {
			authErr.Message = redactSensitive(strings.TrimSpace(truncateText(rawText, 512)))
		}
		return "", time.Time{}, authErr
	}
	if jsonErr != nil {
		return "", time.Time{}, &AuthError{
			HTTPStatus: resp.StatusCode,
			Message:    "decode token response: " + jsonErr.Error(),
			RawBody:    sanitizeErrorBody(rawText),
		}
	}
	if strings.TrimSpace(tr.AccessToken) == "" {
		authErr := &AuthError{
			HTTPStatus: resp.StatusCode,
			Message:    "response missing accessToken",
			RawBody:    sanitizeErrorBody(rawText),
		}
		if fieldsErr == nil {
			authErr.Code = string(fields.Code)
			if msg := redactSensitive(fields.resolvedMessage()); msg != "" {
				authErr.Message = msg
			}
		}
		return "", time.Time{}, authErr
	}
	if tr.ExpiresIn <= 0 {
		return "", time.Time{}, &AuthError{
			HTTPStatus: resp.StatusCode,
			Message:    "response missing or invalid expiresIn",
			RawBody:    sanitizeErrorBody(rawText),
		}
	}
	expiresInSeconds := int64(tr.ExpiresIn)
	ttl := time.Duration(expiresInSeconds) * time.Second
	lead := c.cfg.TokenRefreshSkew
	if ttl <= lead {
		lead = ttl / 2
	}
	expiresAt := c.now().Add(ttl - lead)
	return tr.AccessToken, expiresAt, nil
}
