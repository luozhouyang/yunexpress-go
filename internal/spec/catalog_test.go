package spec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type catalogFile struct {
	Services []string   `json:"services"`
	APICount int        `json:"apiCount"`
	APIs     []apiEntry `json:"apis"`
}

type apiEntry struct {
	ID              string          `json:"id"`
	Service         string          `json:"service"`
	MethodName      string          `json:"methodName"`
	Name            string          `json:"name"`
	Method          string          `json:"method"`
	Path            string          `json:"path"`
	RequestKind     string          `json:"requestKind"`
	UseFileGateway  bool            `json:"useFileGateway"`
	Query           []queryEntry    `json:"query"`
	RequestSchema   json.RawMessage `json:"requestSchema"`
	ResponseSchema  json.RawMessage `json:"responseSchema"`
	ResponseExample json.RawMessage `json:"responseExample"`
	RequestExample  json.RawMessage `json:"requestExample"`
	DocURL          string          `json:"docUrl"`
}

type queryEntry struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

func loadCatalog(t *testing.T) catalogFile {
	t.Helper()
	path := filepath.Join("catalog.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var c catalogFile
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("parse catalog: %v", err)
	}
	return c
}

func TestCatalogCompleteness(t *testing.T) {
	c := loadCatalog(t)
	if c.APICount != 68 || len(c.APIs) != 68 {
		t.Fatalf("apiCount=%d apis=%d, want 68", c.APICount, len(c.APIs))
	}
	wantServices := []string{"Direct", "Issue", "File", "Tracking", "Fee", "Basic", "B2B", "Return"}
	if len(c.Services) != len(wantServices) {
		t.Fatalf("services = %v", c.Services)
	}
	serviceSet := map[string]bool{}
	for _, s := range c.Services {
		serviceSet[s] = true
	}
	counts := map[string]int{}
	methods := map[string]int{}
	kinds := map[string]int{}
	seen := map[string]string{}
	for _, a := range c.APIs {
		if !serviceSet[a.Service] {
			t.Errorf("api %s has unknown service %q", a.ID, a.Service)
		}
		counts[a.Service]++
		methods[a.Method]++
		kinds[a.Method+"/"+a.RequestKind]++
		key := a.Service + "." + a.MethodName
		if prev, ok := seen[key]; ok {
			t.Errorf("duplicate Go method %s for %s and %s", key, prev, a.ID)
		}
		seen[key] = a.ID
		if a.MethodName == "" || a.MethodName[0] < 'A' || a.MethodName[0] > 'Z' {
			t.Errorf("methodName %q for %s is not exported", a.MethodName, a.ID)
		}
		if !strings.HasPrefix(a.Path, "/") {
			t.Errorf("path %q for %s must start with /", a.Path, a.ID)
		}
		if a.Method != "GET" && a.Method != "POST" {
			t.Errorf("unexpected method %q for %s", a.Method, a.ID)
		}
		if a.DocURL == "" {
			t.Errorf("api %s missing docUrl", a.ID)
		}
		for _, q := range a.Query {
			if q.Name == "" || strings.TrimSpace(q.Name) != q.Name {
				t.Errorf("api %s (%s) has unnormalized query name %q", a.ID, a.Name, q.Name)
			}
			if q.Type == "" {
				t.Errorf("api %s query %q has empty type", a.ID, q.Name)
			}
		}
		if a.Method == "GET" && a.RequestKind != "query" {
			t.Errorf("GET api %s requestKind=%q, want query", a.ID, a.RequestKind)
		}
		if a.Method == "POST" && a.RequestKind != "json" && a.RequestKind != "multipart" {
			t.Errorf("POST api %s requestKind=%q", a.ID, a.RequestKind)
		}
		if a.UseFileGateway != (a.Path == "/v1/file/upload") {
			t.Errorf("api %s useFileGateway=%v path=%s", a.ID, a.UseFileGateway, a.Path)
		}
		checkSchemaNames(t, a.ID, a.RequestSchema)
		checkSchemaNames(t, a.ID, a.ResponseSchema)
		if len(a.ResponseExample) > 0 && string(a.ResponseExample) != "null" {
			var v any
			if err := json.Unmarshal(a.ResponseExample, &v); err != nil {
				t.Errorf("api %s responseExample invalid: %v", a.ID, err)
			}
		}
		if len(a.RequestExample) > 0 && string(a.RequestExample) != "null" {
			var v any
			if err := json.Unmarshal(a.RequestExample, &v); err != nil {
				t.Errorf("api %s requestExample invalid: %v", a.ID, err)
			}
		}
	}
	wantCounts := map[string]int{"Direct": 11, "Issue": 15, "File": 1, "Tracking": 8, "Fee": 3, "Basic": 8, "B2B": 12, "Return": 10}
	for svc, want := range wantCounts {
		if counts[svc] != want {
			t.Errorf("service %s count = %d, want %d", svc, counts[svc], want)
		}
	}
	if methods["GET"] != 29 || methods["POST"] != 39 {
		t.Errorf("methods = %v, want GET=29 POST=39", methods)
	}
	if kinds["POST/multipart"] != 1 || kinds["POST/json"] != 38 || kinds["GET/query"] != 29 {
		t.Errorf("kinds = %v", kinds)
	}
}

func checkSchemaNames(t *testing.T, apiID string, raw json.RawMessage) {
	t.Helper()
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Errorf("api %s schema invalid JSON: %v", apiID, err)
		return
	}
	var walk func(any, string)
	walk = func(node any, path string) {
		switch v := node.(type) {
		case map[string]any:
			if props, ok := v["properties"].(map[string]any); ok {
				for name, child := range props {
					if name == "" || strings.TrimSpace(name) != name {
						t.Errorf("api %s schema %s has unnormalized property name %q", apiID, path, name)
					}
					walk(child, path+"."+name)
				}
			}
			if items, ok := v["items"]; ok {
				walk(items, path+"[]")
			}
			for _, comb := range []string{"oneOf", "anyOf", "allOf"} {
				if arr, ok := v[comb].([]any); ok {
					for _, child := range arr {
						walk(child, path+"."+comb)
					}
				}
			}
		}
	}
	walk(schema, "$")
}
