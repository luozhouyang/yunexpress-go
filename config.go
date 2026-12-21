package yunexpress

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	sandboxBaseURL        = "https://openapi-sbx.yunexpress.cn"
	productionBaseURL     = "https://openapi.yunexpress.cn"
	sandboxFileBaseURL    = "https://openapi-file-sbx.yunexpress.cn"
	productionFileBaseURL = "https://openapi-file.yunexpress.cn"

	defaultTimeout          = 30 * time.Second
	defaultTokenRefreshSkew = 60 * time.Second
	defaultMaxResponseBytes = 32 << 20 // 32 MiB
)

// Environment selects the YunExpress API and file gateway endpoints.
type Environment string

const (
	// EnvSandbox selects the sandbox environment.
	EnvSandbox Environment = "sandbox"
	// EnvProduction selects the production environment.
	EnvProduction Environment = "production"
)

// Config configures a Client.
type Config struct {
	Environment      Environment
	AppID            string
	AppSecret        string
	SourceKey        string
	BaseURL          string
	FileBaseURL      string
	HTTPClient       *http.Client
	Timeout          time.Duration
	AcceptLanguage   string
	TokenRefreshSkew time.Duration
}

// ConfigFromEnv builds a Config from YUNEXPRESS_* environment variables.
// YUNEXPRESS_ENV defaults to sandbox when unset. Required variables are
// YUNEXPRESS_APP_ID, YUNEXPRESS_APP_SECRET and YUNEXPRESS_SOURCE_KEY.
func ConfigFromEnv() (Config, error) {
	env := strings.TrimSpace(os.Getenv("YUNEXPRESS_ENV"))
	if env == "" {
		env = string(EnvSandbox)
	}
	cfg := Config{
		Environment:    Environment(env),
		AppID:          os.Getenv("YUNEXPRESS_APP_ID"),
		AppSecret:      os.Getenv("YUNEXPRESS_APP_SECRET"),
		SourceKey:      os.Getenv("YUNEXPRESS_SOURCE_KEY"),
		BaseURL:        os.Getenv("YUNEXPRESS_BASE_URL"),
		FileBaseURL:    os.Getenv("YUNEXPRESS_FILE_BASE_URL"),
		AcceptLanguage: os.Getenv("YUNEXPRESS_ACCEPT_LANGUAGE"),
	}
	normalized, err := normalizeConfig(cfg)
	if err != nil {
		return Config{}, err
	}
	return normalized, nil
}

// NewFromEnv is a convenience wrapper around ConfigFromEnv and New.
func NewFromEnv() (*Client, error) {
	cfg, err := ConfigFromEnv()
	if err != nil {
		return nil, err
	}
	return New(cfg)
}

// New validates cfg and creates a concurrency-safe API client.
func New(cfg Config) (*Client, error) {
	cfg, err := normalizeConfig(cfg)
	if err != nil {
		return nil, err
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	c := &Client{
		cfg:              cfg,
		httpClient:       httpClient,
		baseURL:          cfg.BaseURL,
		fileBaseURL:      cfg.FileBaseURL,
		now:              time.Now,
		maxResponseBytes: defaultMaxResponseBytes,
	}
	c.auth = newTokenManager(func() time.Time { return c.now() })
	c.Direct = &DirectService{c: c}
	c.Issue = &IssueService{c: c}
	c.File = &FileService{c: c}
	c.Tracking = &TrackingService{c: c}
	c.Fee = &FeeService{c: c}
	c.Basic = &BasicService{c: c}
	c.B2B = &B2BService{c: c}
	c.Return = &ReturnService{c: c}
	return c, nil
}

func normalizeConfig(cfg Config) (Config, error) {
	env := Environment(strings.ToLower(strings.TrimSpace(string(cfg.Environment))))
	if env != EnvSandbox && env != EnvProduction {
		return cfg, fmt.Errorf("%w: environment must be %q or %q", ErrInvalidConfig, EnvSandbox, EnvProduction)
	}
	cfg.Environment = env
	if strings.TrimSpace(cfg.AppID) == "" || strings.TrimSpace(cfg.AppSecret) == "" || strings.TrimSpace(cfg.SourceKey) == "" {
		return cfg, fmt.Errorf("%w: appId, appSecret and sourceKey are required", ErrMissingConfig)
	}
	cfg.AcceptLanguage = strings.TrimSpace(cfg.AcceptLanguage)

	var baseOK bool
	cfg.BaseURL, baseOK = trimBaseURL(cfg.BaseURL)
	if cfg.BaseURL == "" {
		if env == EnvProduction {
			cfg.BaseURL = productionBaseURL
		} else {
			cfg.BaseURL = sandboxBaseURL
		}
		baseOK = true
	}
	if !baseOK {
		return cfg, fmt.Errorf("%w: BaseURL must be an HTTPS URL (HTTP is only allowed for loopback hosts)", ErrInvalidConfig)
	}
	cfg.FileBaseURL, baseOK = trimBaseURL(cfg.FileBaseURL)
	if cfg.FileBaseURL == "" {
		if env == EnvProduction {
			cfg.FileBaseURL = productionFileBaseURL
		} else {
			cfg.FileBaseURL = sandboxFileBaseURL
		}
		baseOK = true
	}
	if !baseOK {
		return cfg, fmt.Errorf("%w: FileBaseURL must be an HTTPS URL (HTTP is only allowed for loopback hosts)", ErrInvalidConfig)
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultTimeout
	} else if cfg.Timeout < 0 {
		return cfg, fmt.Errorf("%w: timeout must not be negative", ErrInvalidConfig)
	}
	if cfg.TokenRefreshSkew == 0 {
		cfg.TokenRefreshSkew = defaultTokenRefreshSkew
	} else if cfg.TokenRefreshSkew < 0 {
		return cfg, fmt.Errorf("%w: token refresh skew must not be negative", ErrInvalidConfig)
	}
	return cfg, nil
}

func trimBaseURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return raw, false
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Contains(raw, "?") || strings.Contains(raw, "#") {
		return raw, false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if scheme == "http" {
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			return raw, false
		}
	} else if scheme != "https" {
		return raw, false
	}
	u.Scheme = scheme
	u.Path = strings.TrimRight(u.Path, "/")
	return strings.TrimRight(u.String(), "/"), true
}

// String returns a redacted representation suitable for logs.
func (c Config) String() string {
	secret := "[REDACTED]"
	if c.AppSecret == "" {
		secret = ""
	}
	return fmt.Sprintf("yunexpress.Config{Environment:%s, AppID:%s, AppSecret:%s, SourceKey:%s, BaseURL:%s, FileBaseURL:%s, Timeout:%s, AcceptLanguage:%s, TokenRefreshSkew:%s}",
		c.Environment, c.AppID, secret, secret, c.BaseURL, c.FileBaseURL, c.Timeout, c.AcceptLanguage, c.TokenRefreshSkew)
}

// GoString implements fmt.GoStringer with redacted credentials.
func (c Config) GoString() string { return c.String() }
