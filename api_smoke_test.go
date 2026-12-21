package yunexpress

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type smokeCatalog struct {
	APIs []smokeAPI `json:"apis"`
}

type smokeAPI struct {
	Service        string          `json:"service"`
	MethodName     string          `json:"methodName"`
	Method         string          `json:"method"`
	Path           string          `json:"path"`
	Name           string          `json:"name"`
	ResponseSchema json.RawMessage `json:"responseSchema"`
}

func resultPlaceholder(schema map[string]any) any {
	props, _ := schema["properties"].(map[string]any)
	res, ok := props["result"].(map[string]any)
	if !ok {
		return nil
	}
	typ, _ := res["type"].(string)
	switch typ {
	case "object":
		return map[string]any{}
	case "array":
		return []any{}
	case "string":
		return ""
	case "integer", "number":
		return 0
	case "boolean":
		return false
	default:
		return nil
	}
}

func TestGeneratedMethods_SmokeAll68(t *testing.T) {
	raw, err := os.ReadFile("internal/spec/catalog.json")
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var cat smokeCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatalf("parse catalog: %v", err)
	}
	if len(cat.APIs) != 68 {
		t.Fatalf("catalog has %d APIs, want 68", len(cat.APIs))
	}

	var mu sync.Mutex
	captured := map[string]capturedRequest{}
	var tokenCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			atomic.AddInt32(&tokenCalls, 1)
			_, _ = w.Write([]byte(tokenJSON("smoke-token", 7200)))
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		captured[r.Method+" "+r.URL.Path] = capturedRequest{
			Method: r.Method, Path: r.URL.Path, RawQuery: r.URL.RawQuery,
			RequestURI: r.RequestURI, Header: r.Header.Clone(), Body: body,
		}
		mu.Unlock()

		api, ok := smokeAPIByKey(cat.APIs, r.Method, r.URL.Path)
		if !ok {
			http.Error(w, "unknown endpoint "+r.Method+" "+r.URL.Path, http.StatusNotFound)
			return
		}
		resp := map[string]any{"success": true, "code": "00000000", "msg": "ok", "t": 1700000000000}
		var schema map[string]any
		if len(api.ResponseSchema) > 0 && string(api.ResponseSchema) != "null" {
			_ = json.Unmarshal(api.ResponseSchema, &schema)
		}
		if ph := resultPlaceholder(schema); ph != nil {
			resp["result"] = ph
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := validConfig()
	cfg.BaseURL = srv.URL
	cfg.FileBaseURL = srv.URL
	cfg.Timeout = 5 * time.Second
	cfg.AcceptLanguage = "zh-CN"
	client, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.UnixMilli(1700000000000)
	client.now = func() time.Time { return fixed }

	clientVal := reflect.ValueOf(client)
	ctx := context.Background()
	for _, api := range cat.APIs {
		t.Run(api.Service+"."+api.MethodName, func(t *testing.T) {
			svc := clientVal.Elem().FieldByName(api.Service)
			if !svc.IsValid() {
				t.Fatalf("Client has no service field %q", api.Service)
			}
			m := svc.MethodByName(api.MethodName)
			if !m.IsValid() {
				t.Fatalf("service %s has no method %s", api.Service, api.MethodName)
			}
			mt := m.Type()
			if !mt.IsVariadic() {
				t.Fatalf("method %s.%s is not variadic ...CallOption", api.Service, api.MethodName)
			}
			numIn := mt.NumIn()
			if numIn != 2 && numIn != 3 {
				t.Fatalf("unexpected method signature %s", mt)
			}
			args := []reflect.Value{reflect.ValueOf(ctx)}
			if numIn == 3 {
				reqType := mt.In(1)
				if api.Service == "File" && api.MethodName == "Upload" {
					args = append(args, reflect.ValueOf(&UploadRequest{FileName: "smoke.png", ContentType: "image/png", Content: []byte("smoke")}))
				} else {
					args = append(args, reflect.Zero(reqType))
				}
			}
			args = append(args, reflect.MakeSlice(mt.In(numIn-1), 0, 0))
			outs := m.CallSlice(args)
			if len(outs) != 2 {
				t.Fatalf("method returned %d values, want 2", len(outs))
			}
			if !outs[1].IsNil() {
				t.Fatalf("call failed: %v", outs[1].Interface())
			}
			if outs[0].IsNil() {
				t.Fatal("response is nil")
			}

			mu.Lock()
			got, ok := captured[api.Method+" "+api.Path]
			mu.Unlock()
			if !ok {
				t.Fatalf("endpoint %s %s was not called", api.Method, api.Path)
			}
			if got.RawQuery != "" {
				t.Fatalf("unexpected query %q for nil request", got.RawQuery)
			}
			if got.Header.Get("token") != "smoke-token" {
				t.Fatalf("token header = %q", got.Header.Get("token"))
			}
			if got.Header.Get("date") != "1700000000000" {
				t.Fatalf("date header = %q", got.Header.Get("date"))
			}
			if got.Header.Get("Accept-Language") != "zh-CN" {
				t.Fatalf("Accept-Language = %q", got.Header.Get("Accept-Language"))
			}
			if api.Method == http.MethodGet {
				if len(got.Body) != 0 {
					t.Fatalf("GET request has body %q", got.Body)
				}
				if ct := got.Header.Get("Content-Type"); ct != "" {
					t.Fatalf("GET request Content-Type = %q", ct)
				}
			} else if api.Service != "File" {
				if ct := got.Header.Get("Content-Type"); ct != "application/json;charset=utf-8" {
					t.Fatalf("JSON Content-Type = %q", ct)
				}
			}
			wantSign := Sign(cfg.AppSecret, 1700000000000, api.Method, api.Path, got.Body)
			if got.Header.Get("sign") != wantSign {
				t.Fatalf("sign mismatch: got %q want %q body=%q", got.Header.Get("sign"), wantSign, got.Body)
			}
		})
	}

	if tokenCalls != 1 {
		t.Fatalf("token calls = %d, want 1 (token should be cached across all methods)", tokenCalls)
	}
	if len(captured) != 68 {
		t.Fatalf("captured %d unique endpoints, want 68", len(captured))
	}
}

func smokeAPIByKey(apis []smokeAPI, method, path string) (smokeAPI, bool) {
	for _, a := range apis {
		if a.Method == method && a.Path == path {
			return a, true
		}
	}
	return smokeAPI{}, false
}

func TestGeneratedMethods_NilServiceCallsFailGracefully(t *testing.T) {
	// Guard against a panic in reflection-based usage: all service pointers are
	// initialized by New.
	c, err := New(validConfig())
	if err != nil {
		t.Fatal(err)
	}
	if c.Direct == nil || c.Issue == nil || c.File == nil || c.Tracking == nil || c.Fee == nil || c.Basic == nil || c.B2B == nil || c.Return == nil {
		t.Fatal("one or more services are nil")
	}
}

func TestCatalogMethodCounts(t *testing.T) {
	raw, err := os.ReadFile("internal/spec/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var cat smokeCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, a := range cat.APIs {
		counts[a.Service]++
		if a.Name == "" {
			t.Errorf("api %s %s has no name", a.Service, a.MethodName)
		}
	}
	want := map[string]int{"Direct": 11, "Issue": 15, "File": 1, "Tracking": 8, "Fee": 3, "Basic": 8, "B2B": 12, "Return": 10}
	for svc, n := range want {
		if counts[svc] != n {
			t.Errorf("%s count = %d, want %d", svc, counts[svc], n)
		}
	}
	_ = fmt.Sprintf("")
	_ = strings.TrimSpace("")
}
