package yunexpress

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

type exampleCatalog struct {
	APIs []exampleAPI `json:"apis"`
}

type exampleAPI struct {
	Service              string          `json:"service"`
	MethodName           string          `json:"methodName"`
	RequestKind          string          `json:"requestKind"`
	RequestExample       json.RawMessage `json:"requestExample"`
	ResponseExample      json.RawMessage `json:"responseExample"`
	ResponseExampleIssue string          `json:"responseExampleIssue"`
}

func loadExampleCatalog(t *testing.T) exampleCatalog {
	t.Helper()
	raw, err := os.ReadFile("internal/spec/catalog.json")
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var cat exampleCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatalf("parse catalog: %v", err)
	}
	return cat
}

func TestGeneratedModels_DecodeCatalogExamples(t *testing.T) {
	cat := loadExampleCatalog(t)
	clientType := reflect.TypeOf(&Client{})
	var problems []string
	for _, api := range cat.APIs {
		svcField, ok := clientType.Elem().FieldByName(api.Service)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s.%s: missing service field", api.Service, api.MethodName))
			continue
		}
		m, ok := svcField.Type.MethodByName(api.MethodName)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s.%s: missing method", api.Service, api.MethodName))
			continue
		}
		mt := m.Type
		if api.ResponseExampleIssue == "" && len(api.ResponseExample) > 0 && string(api.ResponseExample) != "null" {
			respPtr := reflect.New(mt.Out(0).Elem()).Interface()
			if err := json.Unmarshal(api.ResponseExample, respPtr); err != nil {
				problems = append(problems, fmt.Sprintf("%s.%s responseExample: %v", api.Service, api.MethodName, err))
			}
		}
		if api.RequestKind != "multipart" && len(api.RequestExample) > 0 && string(api.RequestExample) != "null" {
			// Method.Type includes the receiver as In(0), then context.Context,
			// then an optional request pointer, then variadic CallOption.
			if mt.NumIn() >= 4 {
				reqPtr := reflect.New(mt.In(2).Elem()).Interface()
				if err := json.Unmarshal(api.RequestExample, reqPtr); err != nil {
					problems = append(problems, fmt.Sprintf("%s.%s requestExample: %v", api.Service, api.MethodName, err))
				}
			}
		}
	}
	if len(problems) > 0 {
		t.Fatalf("catalog examples failed to decode into generated models:\n%s", strings.Join(problems, "\n"))
	}
}
