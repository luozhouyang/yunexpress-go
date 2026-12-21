package yunexpress

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		Environment: EnvSandbox,
		AppID:       "app-id",
		AppSecret:   "super-secret-value",
		SourceKey:   "super-source-key",
	}
}

func TestNewValidation(t *testing.T) {
	t.Run("missing required fields", func(t *testing.T) {
		cfg := validConfig()
		cfg.AppSecret = ""
		_, err := New(cfg)
		if !errors.Is(err, ErrMissingConfig) {
			t.Fatalf("err = %v, want ErrMissingConfig", err)
		}
	})
	t.Run("invalid environment", func(t *testing.T) {
		cfg := validConfig()
		cfg.Environment = "staging"
		_, err := New(cfg)
		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want ErrInvalidConfig", err)
		}
	})
	t.Run("plain http remote base url rejected", func(t *testing.T) {
		cfg := validConfig()
		cfg.BaseURL = "http://example.com"
		_, err := New(cfg)
		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want ErrInvalidConfig", err)
		}
	})
	t.Run("local http base url allowed", func(t *testing.T) {
		cfg := validConfig()
		cfg.BaseURL = "http://127.0.0.1:8080/"
		cfg.FileBaseURL = "http://localhost:8081"
		c, err := New(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if c.baseURL != "http://127.0.0.1:8080" {
			t.Fatalf("baseURL = %q", c.baseURL)
		}
		if c.fileBaseURL != "http://localhost:8081" {
			t.Fatalf("fileBaseURL = %q", c.fileBaseURL)
		}
	})
	t.Run("base url with query rejected", func(t *testing.T) {
		cfg := validConfig()
		cfg.BaseURL = "https://proxy.example.com?x=1"
		if _, err := New(cfg); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want ErrInvalidConfig", err)
		}
	})
	t.Run("file base url with fragment rejected", func(t *testing.T) {
		cfg := validConfig()
		cfg.FileBaseURL = "https://proxy.example.com#frag"
		if _, err := New(cfg); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want ErrInvalidConfig", err)
		}
	})
	t.Run("negative timeout", func(t *testing.T) {
		cfg := validConfig()
		cfg.Timeout = -time.Second
		_, err := New(cfg)
		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("err = %v, want ErrInvalidConfig", err)
		}
	})
}

func TestNewDefaults(t *testing.T) {
	c, err := New(validConfig())
	if err != nil {
		t.Fatal(err)
	}
	if c.baseURL != sandboxBaseURL {
		t.Fatalf("baseURL = %q", c.baseURL)
	}
	if c.fileBaseURL != sandboxFileBaseURL {
		t.Fatalf("fileBaseURL = %q", c.fileBaseURL)
	}
	if c.cfg.Timeout != 30*time.Second {
		t.Fatalf("timeout = %v", c.cfg.Timeout)
	}
	if c.cfg.TokenRefreshSkew != 60*time.Second {
		t.Fatalf("skew = %v", c.cfg.TokenRefreshSkew)
	}
	if c.servicesNotNil() == false {
		t.Fatal("services not initialized")
	}
}

func (c *Client) servicesNotNil() bool {
	return c.Direct != nil && c.Issue != nil && c.File != nil && c.Tracking != nil &&
		c.Fee != nil && c.Basic != nil && c.B2B != nil && c.Return != nil
}

func TestNewProductionURLs(t *testing.T) {
	cfg := validConfig()
	cfg.Environment = EnvProduction
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if c.baseURL != "https://openapi.yunexpress.cn" || c.fileBaseURL != "https://openapi-file.yunexpress.cn" {
		t.Fatalf("unexpected production URLs: %q %q", c.baseURL, c.fileBaseURL)
	}
}

func TestConfigRedaction(t *testing.T) {
	cfg := validConfig()
	for _, s := range []string{cfg.String(), cfg.GoString()} {
		if strings.Contains(s, cfg.AppSecret) {
			t.Fatalf("secret leaked in %q", s)
		}
		if strings.Contains(s, cfg.SourceKey) {
			t.Fatalf("source key leaked in %q", s)
		}
		if !strings.Contains(s, "REDACTED") {
			t.Fatalf("expected REDACTED marker in %q", s)
		}
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("YUNEXPRESS_ENV", "production")
	t.Setenv("YUNEXPRESS_APP_ID", "id")
	t.Setenv("YUNEXPRESS_APP_SECRET", "secret")
	t.Setenv("YUNEXPRESS_SOURCE_KEY", "source")
	t.Setenv("YUNEXPRESS_ACCEPT_LANGUAGE", "en-US")
	t.Setenv("YUNEXPRESS_BASE_URL", "https://proxy.example.com")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Environment != EnvProduction || cfg.AppID != "id" || cfg.AppSecret != "secret" || cfg.SourceKey != "source" || cfg.AcceptLanguage != "en-US" || cfg.BaseURL != "https://proxy.example.com" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestConfigFromEnvDefaultsSandbox(t *testing.T) {
	t.Setenv("YUNEXPRESS_ENV", "")
	t.Setenv("YUNEXPRESS_APP_ID", "id")
	t.Setenv("YUNEXPRESS_APP_SECRET", "secret")
	t.Setenv("YUNEXPRESS_SOURCE_KEY", "source")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Environment != EnvSandbox {
		t.Fatalf("env = %q, want sandbox", cfg.Environment)
	}
}

func TestNewCustomHTTPClientIsRespected(t *testing.T) {
	cfg := validConfig()
	custom := &http.Client{Timeout: 123 * time.Millisecond}
	cfg.HTTPClient = custom
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if c.httpClient != custom {
		t.Fatal("custom HTTP client was not used")
	}
}

func TestNewFromEnv(t *testing.T) {
	t.Setenv("YUNEXPRESS_ENV", "sandbox")
	t.Setenv("YUNEXPRESS_APP_ID", "id")
	t.Setenv("YUNEXPRESS_APP_SECRET", "secret")
	t.Setenv("YUNEXPRESS_SOURCE_KEY", "source")
	c, err := NewFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c == nil || c.cfg.AppID != "id" {
		t.Fatalf("unexpected client: %+v", c)
	}
}
