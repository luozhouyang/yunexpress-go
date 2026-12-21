// Command yunexpress-gen generates the typed YunExpress SDK services, models,
// and API catalog documentation from internal/spec/catalog.json.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type Catalog struct {
	Services []string `json:"services"`
	APIs     []API    `json:"apis"`
}

type API struct {
	ID              string          `json:"id"`
	Service         string          `json:"service"`
	Category        string          `json:"category"`
	SubCategory     string          `json:"subCategory"`
	MethodName      string          `json:"methodName"`
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	Method          string          `json:"method"`
	Path            string          `json:"path"`
	InterfaceType   int             `json:"interfaceType"`
	UseFileGateway  bool            `json:"useFileGateway"`
	RequestKind     string          `json:"requestKind"`
	Query           []QueryParam    `json:"query"`
	RequestSchema   *Schema         `json:"requestSchema"`
	ResponseSchema  *Schema         `json:"responseSchema"`
	RequestExample  json.RawMessage `json:"requestExample"`
	ResponseExample json.RawMessage `json:"responseExample"`
	ErrorCodes      []ErrorCode     `json:"errorCodes"`
	DocURL          string          `json:"docUrl"`
	UpdateTime      string          `json:"updateTime"`
}

type QueryParam struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Example     any    `json:"example"`
	Default     any    `json:"default"`
	Constraint  string `json:"constraint"`
}

type ErrorCode struct {
	Code        string `json:"code"`
	Description string `json:"description"`
	Solution    string `json:"solution"`
}

// Schema is a permissive JSON-schema representation covering the subset used
// by the catalog.
type Schema struct {
	Type         any                `json:"type"`
	Properties   map[string]*Schema `json:"properties"`
	Items        *Schema            `json:"items"`
	OneOf        []*Schema          `json:"oneOf"`
	Required     []string           `json:"required"`
	Nullable     bool               `json:"nullable"`
	Description  string             `json:"description"`
	Constraint   string             `json:"constraint"`
	Default      any                `json:"default"`
	DefaultValue any                `json:"defaultValue"`
	Enum         []any              `json:"enum"`
	// GoType optionally overrides the generated Go type for a scalar field
	// (for example FlexString, FlexInt64, or FlexFloat64).
	GoType string `json:"x-go-type"`
}

type fieldDef struct {
	Name     string
	Type     string
	Tag      string
	Embedded bool
	Doc      []string
}

type structDef struct {
	Name   string
	Doc    string
	Fields []fieldDef
}

type generator struct {
	catalog     *Catalog
	methodCount map[string]int
	baseNames   map[string]string
}

func (g *generator) apiKey(a API) string {
	return a.Service + "." + a.MethodName
}

func (g *generator) baseName(a API) string {
	return g.baseNames[g.apiKey(a)]
}

type serviceGen struct {
	g            *generator
	service      string
	structs      map[string]*structDef
	hasQuery     bool
	needsStrconv bool
}

func main() {
	specPath := flag.String("spec", "internal/spec/catalog.json", "path to catalog.json")
	outDir := flag.String("out", ".", "output directory for generated Go files")
	docsPath := flag.String("docs", "docs/API_CATALOG.md", "output path for the generated API catalog markdown")
	flag.Parse()

	if err := run(*specPath, *outDir, *docsPath); err != nil {
		fmt.Fprintln(os.Stderr, "yunexpress-gen:", err)
		os.Exit(1)
	}
}

func run(specPath, outDir, docsPath string) error {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return fmt.Errorf("read spec: %w", err)
	}
	var cat Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return fmt.Errorf("parse spec: %w", err)
	}
	if err := validateCatalog(&cat); err != nil {
		return err
	}

	g := &generator{
		catalog:     &cat,
		methodCount: make(map[string]int),
		baseNames:   make(map[string]string),
	}
	for _, a := range cat.APIs {
		g.methodCount[a.MethodName]++
	}
	// Method names are only unique within a service, not across the package.
	// The first service (in catalog service order, then path order) to define
	// a method keeps the bare <Method> type prefix; later services with the
	// same method name get a <Service><Method> prefix so generated models never
	// collide in package yunexpress.
	seenBase := make(map[string]string)
	methodOwner := make(map[string]string)
	for _, service := range cat.Services {
		var apis []API
		for _, a := range cat.APIs {
			if a.Service == service {
				apis = append(apis, a)
			}
		}
		sort.Slice(apis, func(i, j int) bool {
			if apis[i].Path != apis[j].Path {
				return apis[i].Path < apis[j].Path
			}
			return apis[i].MethodName < apis[j].MethodName
		})
		for _, a := range apis {
			wantKey := a.Service + "." + a.MethodName
			base := a.MethodName
			if _, taken := methodOwner[a.MethodName]; taken {
				base = a.Service + a.MethodName
			} else {
				methodOwner[a.MethodName] = wantKey
			}
			if prev, ok := seenBase[base]; ok {
				return fmt.Errorf("generated type base name %q collides for %s and %s", base, prev, wantKey)
			}
			seenBase[base] = wantKey
			g.baseNames[wantKey] = base
		}
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	for _, service := range cat.Services {
		var apis []API
		for _, a := range cat.APIs {
			if a.Service == service {
				apis = append(apis, a)
			}
		}
		sort.Slice(apis, func(i, j int) bool {
			if apis[i].Path != apis[j].Path {
				return apis[i].Path < apis[j].Path
			}
			return apis[i].MethodName < apis[j].MethodName
		})

		sg := &serviceGen{
			g:       g,
			service: service,
			structs: make(map[string]*structDef),
		}
		var methods strings.Builder
		for _, a := range apis {
			if err := sg.writeMethod(&methods, a); err != nil {
				return err
			}
		}

		lower := strings.ToLower(service)
		serviceFile := "service_" + lower + "_gen.go"
		modelsFile := "models_" + lower + "_gen.go"

		serviceSrc, err := sg.renderServiceFile(apis, methods.String())
		if err != nil {
			return fmt.Errorf("%s: %w", serviceFile, err)
		}
		if err := os.WriteFile(filepath.Join(outDir, serviceFile), serviceSrc, 0o644); err != nil {
			return err
		}

		modelsSrc, err := sg.renderModelsFile()
		if err != nil {
			return fmt.Errorf("%s: %w", modelsFile, err)
		}
		if err := os.WriteFile(filepath.Join(outDir, modelsFile), modelsSrc, 0o644); err != nil {
			return err
		}
	}

	docs := renderDocs(&cat, g)
	if dir := filepath.Dir(docsPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(docsPath, []byte(docs), 0o644); err != nil {
		return err
	}
	return nil
}

func validateCatalog(cat *Catalog) error {
	if len(cat.Services) == 0 {
		return fmt.Errorf("catalog has no services")
	}
	if len(cat.APIs) == 0 {
		return fmt.Errorf("catalog has no apis")
	}
	serviceSet := make(map[string]bool)
	for _, s := range cat.Services {
		if s == "" {
			return fmt.Errorf("empty service name")
		}
		if serviceSet[s] {
			return fmt.Errorf("duplicate service %q", s)
		}
		serviceSet[s] = true
	}
	ids := make(map[string]bool)
	methodPerService := make(map[string]string)
	for _, a := range cat.APIs {
		if !serviceSet[a.Service] {
			return fmt.Errorf("api %s.%s references unknown service %q", a.Service, a.MethodName, a.Service)
		}
		if a.ID != "" {
			if ids[a.ID] {
				return fmt.Errorf("duplicate api id %q", a.ID)
			}
			ids[a.ID] = true
		}
		if a.MethodName == "" || a.Method == "" || a.Path == "" {
			return fmt.Errorf("api %s.%s missing methodName/method/path", a.Service, a.MethodName)
		}
		key := a.Service + "." + a.MethodName
		if prev, ok := methodPerService[key]; ok {
			return fmt.Errorf("duplicate service method %s (ids %s, %s)", key, prev, a.ID)
		}
		methodPerService[key] = a.ID
		switch a.RequestKind {
		case "query", "json":
		case "multipart":
			if a.Service != "File" || a.MethodName != "Upload" {
				return fmt.Errorf("unsupported multipart api %s", key)
			}
		default:
			return fmt.Errorf("api %s has unknown requestKind %q", key, a.RequestKind)
		}
	}
	return nil
}

func (sg *serviceGen) writeMethod(b *strings.Builder, a API) error {
	base := sg.g.baseName(a)
	op := a.Service + "." + a.MethodName

	b.WriteString("// " + a.MethodName)
	if name := sanitizeComment(a.Name); name != "" {
		b.WriteString(" " + name)
	}
	b.WriteString("\n")
	if desc := sanitizeComment(a.Description); desc != "" {
		b.WriteString("//\n// " + desc + "\n")
	}
	b.WriteString("//\n// " + a.Method + " " + a.Path + "\n")
	if a.DocURL != "" {
		b.WriteString("// Doc: " + a.DocURL + "\n")
	}

	label := fmt.Sprintf("%s.%s", a.Service, a.MethodName)
	switch a.RequestKind {
	case "query":
		sg.hasQuery = true
		if len(a.Query) > 0 {
			reqName, qfields := sg.buildQueryRequest(a)
			if queryNeedsStrconv(a.Query) {
				sg.needsStrconv = true
			}
			b.WriteString(fmt.Sprintf("func (s *%sService) %s(ctx context.Context, req *%s, opts ...CallOption) (*%sResponse, error) {\n", a.Service, a.MethodName, reqName, base))
			b.WriteString("\tq := url.Values{}\n")
			b.WriteString("\tif req != nil {\n")
			for _, qf := range qfields {
				name := strconv.Quote(qf.Param.Name)
				field := "req." + qf.GoName
				b.WriteString(fmt.Sprintf("\t\tif %s != nil {\n", field))
				switch queryKind(qf.Param.Type) {
				case "number":
					b.WriteString(fmt.Sprintf("\t\t\tq.Set(%s, strconv.FormatFloat(*%s, 'f', -1, 64))\n", name, field))
				case "integer":
					b.WriteString(fmt.Sprintf("\t\t\tq.Set(%s, strconv.FormatInt(*%s, 10))\n", name, field))
				case "boolean":
					b.WriteString(fmt.Sprintf("\t\t\tq.Set(%s, strconv.FormatBool(*%s))\n", name, field))
				default:
					b.WriteString(fmt.Sprintf("\t\t\tq.Set(%s, *%s)\n", name, field))
				}
				b.WriteString("\t\t}\n")
			}
			b.WriteString("\t}\n")
			b.WriteString(fmt.Sprintf("\tconst op = %s\n", strconv.Quote(op)))
			b.WriteString(fmt.Sprintf("\tbody, err := s.c.doQuery(ctx, op, %s, %s, q, opts)\n", strconv.Quote(a.Method), strconv.Quote(a.Path)))
			b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
			b.WriteString(fmt.Sprintf("\tvar out %sResponse\n", base))
			b.WriteString("\tif err := decodeAPIResponse(op, body, &out); err != nil {\n\t\treturn nil, err\n\t}\n")
			b.WriteString("\treturn &out, nil\n}\n\n")
		} else {
			b.WriteString(fmt.Sprintf("func (s *%sService) %s(ctx context.Context, opts ...CallOption) (*%sResponse, error) {\n", a.Service, a.MethodName, base))
			b.WriteString("\tq := url.Values{}\n")
			b.WriteString(fmt.Sprintf("\tconst op = %s\n", strconv.Quote(op)))
			b.WriteString(fmt.Sprintf("\tbody, err := s.c.doQuery(ctx, op, %s, %s, q, opts)\n", strconv.Quote(a.Method), strconv.Quote(a.Path)))
			b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
			b.WriteString(fmt.Sprintf("\tvar out %sResponse\n", base))
			b.WriteString("\tif err := decodeAPIResponse(op, body, &out); err != nil {\n\t\treturn nil, err\n\t}\n")
			b.WriteString("\treturn &out, nil\n}\n\n")
		}
	case "json":
		reqName := sg.buildJSONRequest(a)
		b.WriteString(fmt.Sprintf("func (s *%sService) %s(ctx context.Context, req *%s, opts ...CallOption) (*%sResponse, error) {\n", a.Service, a.MethodName, reqName, base))
		b.WriteString(fmt.Sprintf("\tconst op = %s\n", strconv.Quote(op)))
		b.WriteString(fmt.Sprintf("\tbody, err := s.c.doJSON(ctx, op, %s, req, opts)\n", strconv.Quote(a.Path)))
		b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString(fmt.Sprintf("\tvar out %sResponse\n", base))
		b.WriteString("\tif err := decodeAPIResponse(op, body, &out); err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\treturn &out, nil\n}\n\n")
	case "multipart":
		// File.Upload uses the hand-written UploadRequest; only the response
		// models are generated.
		b.WriteString(fmt.Sprintf("func (s *%sService) %s(ctx context.Context, req *UploadRequest, opts ...CallOption) (*%sResponse, error) {\n", a.Service, a.MethodName, base))
		b.WriteString(fmt.Sprintf("\tconst op = %s\n", strconv.Quote(op)))
		b.WriteString(fmt.Sprintf("\tbody, err := s.c.doUpload(ctx, op, %s, req, opts)\n", strconv.Quote(a.Path)))
		b.WriteString("\tif err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString(fmt.Sprintf("\tvar out %sResponse\n", base))
		b.WriteString("\tif err := decodeAPIResponse(op, body, &out); err != nil {\n\t\treturn nil, err\n\t}\n")
		b.WriteString("\treturn &out, nil\n}\n\n")
	default:
		return fmt.Errorf("unsupported requestKind %q for %s", a.RequestKind, label)
	}

	// Every API gets a response model, including ones without a result.
	sg.buildResponse(a)
	return nil
}

type queryField struct {
	Param  QueryParam
	GoName string
}

func (sg *serviceGen) buildQueryRequest(a API) (string, []queryField) {
	base := sg.g.baseName(a)
	reqName := base + "Request"
	label := fmt.Sprintf("%s.%s", a.Service, a.MethodName)

	params := append([]QueryParam(nil), a.Query...)
	sort.Slice(params, func(i, j int) bool {
		gi := goName(params[i].Name)
		gj := goName(params[j].Name)
		if gi != gj {
			return gi < gj
		}
		return params[i].Name < params[j].Name
	})
	used := make(map[string]int)
	qfields := make([]queryField, 0, len(params))
	fields := make([]fieldDef, 0, len(params))
	for _, p := range params {
		fn := uniqueGoName(p.Name, used)
		qfields = append(qfields, queryField{Param: p, GoName: fn})
		fields = append(fields, fieldDef{
			Name: fn,
			Type: queryFieldType(p.Type),
			Tag:  jsonTag(p.Name),
			Doc:  queryFieldDoc(fn, p),
		})
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
	sort.Slice(qfields, func(i, j int) bool { return qfields[i].GoName < qfields[j].GoName })

	sg.registerStruct(&structDef{
		Name:   reqName,
		Doc:    fmt.Sprintf("%s holds the query parameters for %s.", reqName, label),
		Fields: fields,
	})
	return reqName, qfields
}

func (sg *serviceGen) buildJSONRequest(a API) string {
	base := sg.g.baseName(a)
	reqName := base + "Request"
	schema := a.RequestSchema
	if schema == nil {
		schema = &Schema{Type: "object"}
	}
	sg.addStruct(reqName, schema, "request", a, "request")
	return reqName
}

func (sg *serviceGen) buildResponse(a API) {
	base := sg.g.baseName(a)
	respName := base + "Response"
	label := fmt.Sprintf("%s.%s", a.Service, a.MethodName)
	fields := []fieldDef{{Name: "Envelope", Embedded: true}}
	if a.ResponseSchema != nil && a.ResponseSchema.Properties != nil {
		props := a.ResponseSchema.Properties
		used := map[string]int{"Envelope": 1}
		addPayload := func(jsonName, docName, suffix string, payload *Schema) {
			if payload == nil {
				return
			}
			ft, has := sg.payloadFieldType(base, suffix, payload, a)
			if !has {
				return
			}
			doc := fmt.Sprintf("%s holds the %s payload", docName, jsonName)
			if desc := sanitizeComment(payload.Description); desc != "" {
				doc += ": " + desc
			}
			doc += "."
			fields = append(fields, fieldDef{
				Name: docName,
				Type: ft,
				Tag:  jsonTag(jsonName),
				Doc:  []string{doc},
			})
			used[docName] = 1
		}
		if payload, ok := props["result"]; ok {
			addPayload("result", "Result", "Result", payload)
		}
		envelopeKeys := map[string]bool{
			"t": true, "success": true, "code": true, "msg": true,
			"message": true, "masg": true, "request_id": true, "detail": true,
		}
		if payload, ok := props["detail"]; ok {
			addPayload("detail", "Detail", "Detail", payload)
		}
		// Preserve any remaining documented top-level response fields (for
		// example B2B.GetOrderInfo's "sender") instead of silently dropping them.
		keys := make([]string, 0, len(props))
		for k := range props {
			if k == "result" || envelopeKeys[k] {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			goName := uniqueGoName(key, used)
			if envelopeKeys[key] || goName == "Envelope" {
				continue
			}
			addPayload(key, goName, goName, props[key])
		}
	}
	sort.Slice(fields, func(i, j int) bool {
		if fields[i].Embedded != fields[j].Embedded {
			return !fields[i].Embedded
		}
		return fields[i].Name < fields[j].Name
	})
	sg.registerStruct(&structDef{
		Name:   respName,
		Doc:    fmt.Sprintf("%s is the response payload for %s.", respName, label),
		Fields: fields,
	})
}

func (sg *serviceGen) payloadFieldType(base, suffix string, s *Schema, a API) (string, bool) {
	kind := schemaKind(s)
	switch kind {
	case "object":
		if len(s.Properties) == 0 {
			return "map[string]any", true
		}
		name := base + suffix
		sg.addStruct(name, s, "response", a, "result")
		return "*" + name, true
	case "array":
		if s.Items == nil {
			return "[]any", true
		}
		return "[]" + sg.payloadItemType(base+suffix+"Item", s.Items, a), true
	case "string", "integer", "number", "boolean":
		return "*" + primitiveGo(kind), true
	default:
		return "any", true
	}
}

func (sg *serviceGen) payloadItemType(name string, s *Schema, a API) string {
	kind := schemaKind(s)
	switch kind {
	case "object":
		if len(s.Properties) == 0 {
			return "any"
		}
		sg.addStruct(name, s, "response", a, "result")
		return name
	case "array":
		if s.Items == nil {
			return "[]any"
		}
		return "[]" + sg.payloadItemType(name+"Item", s.Items, a)
	case "string", "integer", "number", "boolean":
		return primitiveGo(kind)
	default:
		return "any"
	}
}

func (sg *serviceGen) registerStruct(sd *structDef) {
	if _, ok := sg.structs[sd.Name]; !ok {
		sg.structs[sd.Name] = sd
	}
}

func (sg *serviceGen) addStruct(name string, schema *Schema, mode string, a API, role string) {
	if _, ok := sg.structs[name]; ok {
		return
	}
	label := fmt.Sprintf("%s.%s", a.Service, a.MethodName)
	doc := fmt.Sprintf("%s is a model for %s.", name, label)
	switch role {
	case "request":
		doc = fmt.Sprintf("%s is the request body for %s.", name, label)
	case "result":
		doc = fmt.Sprintf("%s is the result model for %s.", name, label)
	}
	sd := &structDef{Name: name, Doc: doc}
	// Register before recursing so duplicate paths are not emitted twice.
	sg.structs[name] = sd

	if schema == nil {
		return
	}
	required := make(map[string]bool, len(schema.Required))
	for _, r := range schema.Required {
		required[r] = true
	}
	keys := make([]string, 0, len(schema.Properties))
	for k := range schema.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	used := make(map[string]int)
	fields := make([]fieldDef, 0, len(keys))
	for _, prop := range keys {
		ps := schema.Properties[prop]
		fn := uniqueGoName(prop, used)
		ft := sg.fieldType(name, fn, ps, mode, required[prop], false, a)
		fields = append(fields, fieldDef{
			Name: fn,
			Type: ft,
			Tag:  jsonTag(prop),
			Doc:  schemaFieldDoc(fn, ps, required[prop]),
		})
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
	sd.Fields = fields
}

func (sg *serviceGen) fieldType(parent, fieldName string, s *Schema, mode string, required, isItem bool, a API) string {
	if s == nil {
		return "any"
	}
	kind := schemaKind(s)
	if s.GoType != "" {
		if isItem {
			return s.GoType
		}
		if mode == "request" {
			return "*" + s.GoType
		}
		if required && !s.Nullable {
			return s.GoType
		}
		return "*" + s.GoType
	}
	switch kind {
	case "string", "integer", "number", "boolean":
		base := primitiveGo(kind)
		if isItem {
			return base
		}
		if mode == "request" {
			return "*" + base
		}
		if required && !s.Nullable {
			return base
		}
		return "*" + base
	case "object":
		if len(s.Properties) == 0 {
			if isItem {
				return "any"
			}
			return "map[string]any"
		}
		nested := parent + fieldName
		if isItem {
			nested += "Item"
			sg.addStruct(nested, s, mode, a, "nested")
			return nested
		}
		sg.addStruct(nested, s, mode, a, "nested")
		return "*" + nested
	case "array":
		if s.Items == nil {
			return "[]any"
		}
		itemFieldName := fieldName
		if isItem {
			itemFieldName += "Item"
		}
		return "[]" + sg.fieldType(parent, itemFieldName, s.Items, mode, false, true, a)
	default:
		return "any"
	}
}

func (sg *serviceGen) renderServiceFile(apis []API, methods string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by yunexpress-gen; DO NOT EDIT.\n\n")
	b.WriteString("package yunexpress\n\n")

	var imports []string
	if len(apis) > 0 {
		imports = append(imports, "context")
	}
	if sg.hasQuery {
		imports = append(imports, "net/url")
	}
	if sg.needsStrconv {
		imports = append(imports, "strconv")
	}
	if len(imports) > 0 {
		b.WriteString("import (\n")
		for _, imp := range imports {
			b.WriteString("\t" + strconv.Quote(imp) + "\n")
		}
		b.WriteString(")\n\n")
	}

	b.WriteString(fmt.Sprintf("// %sService provides access to the %s API group.\n", sg.service, sg.service))
	b.WriteString(fmt.Sprintf("type %sService struct {\n\tc *Client\n}\n\n", sg.service))
	b.WriteString(methods)

	return formatGo("service_"+strings.ToLower(sg.service)+"_gen.go", b.Bytes())
}

func (sg *serviceGen) renderModelsFile() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by yunexpress-gen; DO NOT EDIT.\n\n")
	b.WriteString("package yunexpress\n\n")

	names := make([]string, 0, len(sg.structs))
	for name := range sg.structs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sd := sg.structs[name]
		if sd.Doc != "" {
			b.WriteString("// " + sd.Doc + "\n")
		}
		b.WriteString("type " + sd.Name + " struct {\n")
		fields := append([]fieldDef(nil), sd.Fields...)
		sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
		for _, f := range fields {
			if f.Embedded {
				b.WriteString("\t" + f.Name + "\n")
				continue
			}
			for _, line := range f.Doc {
				b.WriteString("\t// " + line + "\n")
			}
			b.WriteString("\t" + f.Name + " " + f.Type + " " + f.Tag + "\n")
		}
		b.WriteString("}\n\n")
	}

	return formatGo("models_"+strings.ToLower(sg.service)+"_gen.go", b.Bytes())
}

func formatGo(name string, src []byte) ([]byte, error) {
	out, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("gofmt failed: %w\n%s", err, src)
	}
	return out, nil
}

func renderDocs(cat *Catalog, g *generator) string {
	var b strings.Builder
	b.WriteString("# YunExpress OpenAPI Catalog\n\n")
	b.WriteString("Generated from internal/spec/catalog.json by cmd/yunexpress-gen. Do not edit by hand.\n\n")
	b.WriteString("## Summary\n\n")
	b.WriteString(fmt.Sprintf("- Total endpoints: %d\n", len(cat.APIs)))
	b.WriteString(fmt.Sprintf("- Services: %d\n\n", len(cat.Services)))

	counts := make(map[string]int)
	for _, a := range cat.APIs {
		counts[a.Service]++
	}
	b.WriteString("| Service | Endpoints |\n| --- | ---: |\n")
	for _, s := range cat.Services {
		b.WriteString(fmt.Sprintf("| %s | %d |\n", s, counts[s]))
	}

	b.WriteString("\n## Endpoints\n\n")
	b.WriteString("| Service | SubCategory | Method | Path | Name | Go Method | Required query/body fields | Error code count | Doc link |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | ---: | --- |\n")

	for _, service := range cat.Services {
		var apis []API
		for _, a := range cat.APIs {
			if a.Service == service {
				apis = append(apis, a)
			}
		}
		sort.Slice(apis, func(i, j int) bool {
			if apis[i].Path != apis[j].Path {
				return apis[i].Path < apis[j].Path
			}
			return apis[i].MethodName < apis[j].MethodName
		})
		for _, a := range apis {
			goMethod := fmt.Sprintf("`%s.%s`", a.Service, a.MethodName)
			reqFields := requiredFields(a)
			reqCell := "-"
			if len(reqFields) > 0 {
				reqCell = "`" + strings.Join(reqFields, ", ") + "`"
			}
			docCell := "-"
			if a.DocURL != "" {
				docCell = fmt.Sprintf("[文档](%s)", a.DocURL)
			}
			b.WriteString(fmt.Sprintf("| %s | %s | %s | `%s` | %s | %s | %s | %d | %s |\n",
				mdCell(a.Service),
				mdCell(a.SubCategory),
				mdCell(a.Method),
				mdCell(a.Path),
				mdCell(a.Name),
				goMethod,
				reqCell,
				len(a.ErrorCodes),
				mdCell(docCell),
			))
		}
	}
	return b.String()
}

func requiredFields(a API) []string {
	var out []string
	switch a.RequestKind {
	case "query":
		for _, q := range a.Query {
			if q.Required {
				out = append(out, q.Name)
			}
		}
		sort.Strings(out)
	case "json":
		if a.RequestSchema != nil {
			out = append(out, a.RequestSchema.Required...)
		}
		sort.Strings(out)
	case "multipart":
		if a.RequestSchema != nil && len(a.RequestSchema.Required) > 0 {
			out = append(out, a.RequestSchema.Required...)
			sort.Strings(out)
		} else {
			out = []string{"file"}
		}
	}
	return out
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}

func queryFieldType(t string) string {
	switch queryKind(t) {
	case "number":
		return "*float64"
	case "integer":
		return "*int64"
	case "boolean":
		return "*bool"
	default:
		return "*string"
	}
}

func queryKind(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "number":
		return "number"
	case "integer", "int", "int32", "int64", "long":
		return "integer"
	case "boolean", "bool":
		return "boolean"
	default:
		return "string"
	}
}

func queryNeedsStrconv(params []QueryParam) bool {
	for _, p := range params {
		switch queryKind(p.Type) {
		case "number", "integer", "boolean":
			return true
		}
	}
	return false
}

func queryFieldDoc(goName string, p QueryParam) []string {
	lines := make([]string, 0, 5)
	first := goName
	if desc := sanitizeComment(p.Description); desc != "" {
		first += " " + desc
	} else {
		first += "."
	}
	lines = append(lines, first)
	if p.Required {
		lines = append(lines, "Required: true.")
	}
	if c := sanitizeComment(p.Constraint); c != "" {
		lines = append(lines, "Constraint: "+c)
	}
	if d := valueString(p.Default); d != "" {
		lines = append(lines, "Default: "+d)
	}
	if e := valueString(p.Example); e != "" {
		lines = append(lines, "Example: "+e)
	}
	return lines
}

func schemaFieldDoc(goName string, s *Schema, required bool) []string {
	lines := make([]string, 0, 6)
	first := goName
	desc := ""
	if s != nil {
		desc = sanitizeComment(s.Description)
	}
	if desc != "" {
		first += " " + desc
	} else {
		first += "."
	}
	lines = append(lines, first)
	if required {
		lines = append(lines, "Required: true.")
	}
	if s != nil {
		if c := sanitizeComment(s.Constraint); c != "" {
			lines = append(lines, "Constraint: "+c)
		}
		if d := valueString(s.Default, s.DefaultValue); d != "" {
			lines = append(lines, "Default: "+d)
		}
		if s.Nullable {
			lines = append(lines, "Nullable: true.")
		}
	}
	return lines
}

func valueString(vals ...any) string {
	for _, v := range vals {
		if v == nil {
			continue
		}
		var s string
		switch x := v.(type) {
		case string:
			s = sanitizeComment(x)
		case float64:
			s = strconv.FormatFloat(x, 'f', -1, 64)
		case bool:
			s = strconv.FormatBool(x)
		default:
			s = sanitizeComment(fmt.Sprint(x))
		}
		if s != "" {
			return s
		}
	}
	return ""
}

func sanitizeComment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Replace control/whitespace runs (including newlines) with single spaces
	// so generated line comments stay on one line.
	return strings.Join(strings.Fields(s), " ")
}

func schemaKind(s *Schema) string {
	if s == nil {
		return "any"
	}
	if k := kindFromType(s.Type); k != "" {
		return k
	}
	if len(s.OneOf) > 0 {
		for _, m := range s.OneOf {
			k := schemaKind(m)
			if k != "null" && k != "any" && k != "" {
				return k
			}
		}
	}
	if s.Properties != nil {
		return "object"
	}
	if s.Items != nil {
		return "array"
	}
	return "any"
}

func kindFromType(t any) string {
	switch v := t.(type) {
	case string:
		return normalizeKind(v)
	case []any:
		for _, item := range v {
			if str, ok := item.(string); ok {
				if k := normalizeKind(str); k != "" && k != "null" {
					return k
				}
			}
		}
	}
	return ""
}

func normalizeKind(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "string":
		return "string"
	case "integer":
		return "integer"
	case "number":
		return "number"
	case "boolean":
		return "boolean"
	case "object":
		return "object"
	case "array":
		return "array"
	case "null":
		return "null"
	}
	return ""
}

func primitiveGo(kind string) string {
	switch kind {
	case "string":
		return "string"
	case "integer":
		return "int64"
	case "number":
		return "float64"
	case "boolean":
		return "bool"
	default:
		return "any"
	}
}

var initialisms = map[string]string{
	"ID":   "ID",
	"URL":  "URL",
	"IOSS": "IOSS",
	"VAT":  "VAT",
	"CPSC": "CPSC",
	"B2B":  "B2B",
	"POD":  "POD",
	"SKU":  "SKU",
	"HS":   "HS",
	"EORI": "EORI",
}

// goName converts a JSON property/query name to an exported Go identifier.
func goName(name string) string {
	name = strings.TrimSpace(name)
	parts := splitName(name)
	var b strings.Builder
	for _, token := range parts {
		if token == "" {
			continue
		}
		up := strings.ToUpper(token)
		if ini, ok := initialisms[up]; ok {
			b.WriteString(ini)
			continue
		}
		if strings.HasSuffix(up, "S") {
			if ini, ok := initialisms[strings.TrimSuffix(up, "S")]; ok {
				b.WriteString(ini + "s")
				continue
			}
		}
		runes := []rune(token)
		if len(runes) == 0 {
			continue
		}
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	out := b.String()
	if out == "" {
		return "Field"
	}
	first := []rune(out)[0]
	if !unicode.IsLetter(first) && first != '_' {
		out = "Field" + out
	}
	return out
}

func splitName(name string) []string {
	var runs []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			runs = append(runs, string(cur))
			cur = nil
		}
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur = append(cur, r)
		} else {
			flush()
		}
	}
	flush()

	// Split camelCase runs into words so embedded initialisms (fileId -> FileID)
	// are normalized as well.
	var parts []string
	for _, run := range runs {
		runes := []rune(run)
		start := 0
		for i := 1; i < len(runes); i++ {
			prev, cur := runes[i-1], runes[i]
			if !unicode.IsUpper(cur) {
				continue
			}
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || (unicode.IsUpper(prev) && nextLower) {
				parts = append(parts, string(runes[start:i]))
				start = i
			}
		}
		parts = append(parts, string(runes[start:]))
	}
	return parts
}

func uniqueGoName(raw string, used map[string]int) string {
	base := goName(raw)
	if used[base] == 0 {
		used[base] = 1
		return base
	}
	for n := 2; ; n++ {
		cand := base + strconv.Itoa(n)
		if used[cand] == 0 {
			used[cand] = 1
			return cand
		}
	}
}

func jsonTag(jsonName string) string {
	return "`json:" + strconv.Quote(jsonName+",omitempty") + "`"
}
