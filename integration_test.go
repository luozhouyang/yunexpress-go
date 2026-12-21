//go:build integration

package yunexpress

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sandboxConfigFile mirrors testdata/sandbox.example.json.
type sandboxConfigFile struct {
	Environment    string `json:"environment"`
	AppID          string `json:"appId"`
	AppSecret      string `json:"appSecret"`
	SourceKey      string `json:"sourceKey"`
	AcceptLanguage string `json:"acceptLanguage"`
}

// sandboxTestPNG is a valid 1x1 transparent PNG.
var sandboxTestPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0b, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x60, 0x00, 0x02, 0x00,
	0x00, 0x05, 0x00, 0x01, 0x7a, 0x5e, 0xab, 0x3f,
	0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44,
	0xae, 0x42, 0x60, 0x82,
}

// skipIfSandboxDisabled skips the current test when its name contains any
// comma-separated substring from YUNEXPRESS_SANDBOX_SKIP.
func skipIfSandboxDisabled(t *testing.T, name string) {
	t.Helper()
	raw := os.Getenv("YUNEXPRESS_SANDBOX_SKIP")
	lowerName := strings.ToLower(name)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(lowerName, strings.ToLower(part)) {
			t.Skipf("skipping %s: matched YUNEXPRESS_SANDBOX_SKIP entry %q", name, part)
		}
	}
}

// loadSandboxConfig loads sandbox credentials and refuses to return any
// non-sandbox configuration. Failure messages never include credentials.
func loadSandboxConfig(t *testing.T) Config {
	t.Helper()

	path := strings.TrimSpace(os.Getenv("YUNEXPRESS_SANDBOX_CONFIG"))
	if path == "" {
		path = filepath.Join("testdata", "sandbox.local.json")
	}

	var fileCfg sandboxConfigFile
	fileFound := false
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		fileFound = true
		if err := json.Unmarshal(raw, &fileCfg); err != nil {
			t.Fatalf("parse sandbox config %s: %v", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
		// Fall through to environment variables.
	default:
		t.Fatalf("read sandbox config %s: %v", path, err)
	}

	var cfg Config
	if fileFound {
		cfg = Config{
			Environment:    Environment(fileCfg.Environment),
			AppID:          strings.TrimSpace(fileCfg.AppID),
			AppSecret:      strings.TrimSpace(fileCfg.AppSecret),
			SourceKey:      strings.TrimSpace(fileCfg.SourceKey),
			AcceptLanguage: strings.TrimSpace(fileCfg.AcceptLanguage),
		}
	} else {
		env := strings.TrimSpace(os.Getenv("YUNEXPRESS_ENV"))
		appID := strings.TrimSpace(os.Getenv("YUNEXPRESS_APP_ID"))
		appSecret := strings.TrimSpace(os.Getenv("YUNEXPRESS_APP_SECRET"))
		sourceKey := strings.TrimSpace(os.Getenv("YUNEXPRESS_SOURCE_KEY"))
		if env == "" && appID == "" && appSecret == "" && sourceKey == "" {
			t.Skip("sandbox credentials not configured: create testdata/sandbox.local.json, set YUNEXPRESS_SANDBOX_CONFIG, or set YUNEXPRESS_ENV=sandbox with YUNEXPRESS_APP_ID, YUNEXPRESS_APP_SECRET and YUNEXPRESS_SOURCE_KEY")
		}
		cfg = Config{
			Environment:    Environment(env),
			AppID:          appID,
			AppSecret:      appSecret,
			SourceKey:      sourceKey,
			AcceptLanguage: strings.TrimSpace(os.Getenv("YUNEXPRESS_ACCEPT_LANGUAGE")),
		}
	}

	if env := strings.ToLower(strings.TrimSpace(string(cfg.Environment))); env != string(EnvSandbox) {
		t.Fatalf("refusing to run sandbox integration tests: environment must be %q, got %q", EnvSandbox, cfg.Environment)
	}
	cfg.Environment = EnvSandbox

	if cfg.AppID == "" || cfg.AppSecret == "" || cfg.SourceKey == "" {
		t.Fatal("sandbox config is incomplete: appId, appSecret and sourceKey are required")
	}
	return cfg
}

func newSandboxClient(t *testing.T) *Client {
	t.Helper()
	client, err := New(loadSandboxConfig(t))
	if err != nil {
		t.Fatalf("create sandbox client: %v", err)
	}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func sandboxContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func assertSandboxEnvelope(t *testing.T, op string, success *bool, code FlexString, msg string) {
	t.Helper()
	if success != nil && !*success {
		t.Fatalf("%s returned success=false (code=%q msg=%q)", op, code, msg)
	}
}

func sandboxNoPriceCode(code string) bool {
	switch code {
	case "02060004", "02060005", "02060006", "02060007", "02060008", "02060009",
		"02060010", "02060011", "02060012", "02060013", "02060014", "02060015", "02060016":
		return true
	default:
		return false
	}
}

func TestSandbox_ListCountries(t *testing.T) {
	skipIfSandboxDisabled(t, t.Name())
	client := newSandboxClient(t)
	ctx := sandboxContext(t)

	resp, err := client.Basic.ListCountries(ctx, WithAcceptLanguage("zh-CN"))
	if err != nil {
		t.Fatalf("Basic.ListCountries: %v", err)
	}
	if resp == nil {
		t.Fatal("Basic.ListCountries returned nil response")
	}
	assertSandboxEnvelope(t, "Basic.ListCountries", resp.Success, resp.Code, resp.Message)
	if resp.Result == nil || len(resp.Result.List) == 0 {
		t.Fatal("Basic.ListCountries returned an empty result list")
	}
	if resp.Result.List[0].CountryName == "" {
		t.Fatalf("Basic.ListCountries first item has empty country_name: %+v", resp.Result.List[0])
	}
}

func TestSandbox_ListProducts(t *testing.T) {
	skipIfSandboxDisabled(t, t.Name())
	client := newSandboxClient(t)
	ctx := sandboxContext(t)

	resp, err := client.Basic.ListProducts(ctx, &ListProductsRequest{
		CountryCode: Ptr("US"),
	})
	if err != nil {
		t.Fatalf("Basic.ListProducts: %v", err)
	}
	if resp == nil {
		t.Fatal("Basic.ListProducts returned nil response")
	}
	assertSandboxEnvelope(t, "Basic.ListProducts", resp.Success, resp.Code, resp.Message)
	if len(resp.Detail) == 0 {
		t.Fatal("Basic.ListProducts returned an empty detail list")
	}
	if resp.Detail[0].ProductCode == "" {
		t.Fatalf("Basic.ListProducts first item has empty product_code: %+v", resp.Detail[0])
	}
}

func TestSandbox_TrialPrice(t *testing.T) {
	skipIfSandboxDisabled(t, t.Name())
	client := newSandboxClient(t)
	ctx := sandboxContext(t)

	resp, err := client.Fee.TrialPrice(ctx, &TrialPriceRequest{
		CountryCode: Ptr("US"),
		Weight:      Ptr(1.2),
	})
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && sandboxNoPriceCode(apiErr.Code) {
			t.Skipf("sandbox has no price configured for the trial request (code %s: %s); authentication, GET query signing and error decoding succeeded", apiErr.Code, apiErr.Message)
		}
		t.Fatalf("Fee.TrialPrice: %v", err)
	}
	if resp == nil {
		t.Fatal("Fee.TrialPrice returned nil response")
	}
	assertSandboxEnvelope(t, "Fee.TrialPrice", resp.Success, resp.Code, resp.Message)
	if len(resp.Result) == 0 {
		t.Fatal("Fee.TrialPrice returned an empty result")
	}
}

func TestSandbox_CreatePackage_GetOrderInfo_Cancel(t *testing.T) {
	skipIfSandboxDisabled(t, t.Name())
	client := newSandboxClient(t)
	ctx := sandboxContext(t)

	productCode := strings.TrimSpace(os.Getenv("YUNEXPRESS_SANDBOX_PRODUCT_CODE"))
	if productCode == "" {
		productCode = "S1002"
	}
	customerOrderNumber := fmt.Sprintf("SDK-TEST-%d", time.Now().UnixNano())

	created, err := client.Direct.CreatePackage(ctx, &CreatePackageRequest{
		CustomerOrderNumber: Ptr(customerOrderNumber),
		ProductCode:         Ptr(productCode),
		WeightUnit:          Ptr("KG"),
		SizeUnit:            Ptr("CM"),
		LabelType:           Ptr("PDF"),
		Receiver: &CreatePackageRequestReceiver{
			FirstName:    Ptr("SDK"),
			LastName:     Ptr("Test"),
			CountryCode:  Ptr("US"),
			City:         Ptr("Los Angeles"),
			Province:     Ptr("CA"),
			PostalCode:   Ptr("90001"),
			AddressLines: []string{"123 Test Street"},
			PhoneNumber:  Ptr("2135550100"),
		},
		Packages: []CreatePackageRequestPackagesItem{
			{
				Weight: Ptr(0.2),
				Length: Ptr(10.0),
				Width:  Ptr(10.0),
				Height: Ptr(5.0),
			},
		},
		DeclarationInfo: []CreatePackageRequestDeclarationInfoItem{
			{
				NameEn:        Ptr("Test Goods"),
				Quantity:      Ptr(int64(1)),
				UnitPrice:     Ptr(10.0),
				UnitWeight:    Ptr(0.2),
				Currency:      Ptr("USD"),
				HSCode:        Ptr("610910"),
				OriginCountry: Ptr("CN"),
			},
		},
	})
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Code == "02030010" {
			t.Skipf("sandbox rejected receiver postal_code with 02030010 (%s) for letters/digits/spaces ZIPs; POST auth, signature and envelope decoding succeeded", apiErr.Message)
		}
		t.Fatalf("Direct.CreatePackage(%s): %v", customerOrderNumber, err)
	}
	if created == nil {
		t.Fatal("Direct.CreatePackage returned nil response")
	}
	assertSandboxEnvelope(t, "Direct.CreatePackage", created.Success, created.Code, created.Message)
	if created.Result == nil {
		t.Fatal("Direct.CreatePackage returned nil result")
	}
	if created.Result.WaybillNumber == nil || strings.TrimSpace(*created.Result.WaybillNumber) == "" {
		t.Fatal("Direct.CreatePackage returned an empty waybill_number")
	}
	waybill := strings.TrimSpace(*created.Result.WaybillNumber)

	cancelled := false
	t.Cleanup(func() {
		if cancelled {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		resp, err := client.Direct.CancelOrder(cleanupCtx, &CancelOrderRequest{
			WaybillNumber: Ptr(waybill),
		})
		if err != nil {
			t.Logf("cleanup: Direct.CancelOrder(%s) failed: %v", waybill, err)
			return
		}
		if resp != nil && resp.Success != nil && !*resp.Success {
			t.Logf("cleanup: Direct.CancelOrder(%s) returned success=false (code=%q msg=%q)", waybill, resp.Code, resp.Message)
		}
	})

	info, err := client.Direct.GetOrderInfo(ctx, &GetOrderInfoRequest{
		OrderNumber: Ptr(waybill),
	})
	if err != nil {
		t.Fatalf("Direct.GetOrderInfo(%s): %v", waybill, err)
	}
	if info == nil {
		t.Fatal("Direct.GetOrderInfo returned nil response")
	}
	assertSandboxEnvelope(t, "Direct.GetOrderInfo", info.Success, info.Code, info.Message)
	if info.Result == nil {
		t.Fatal("Direct.GetOrderInfo returned nil result")
	}

	cancelResp, err := client.Direct.CancelOrder(ctx, &CancelOrderRequest{
		WaybillNumber: Ptr(waybill),
	})
	if err != nil {
		t.Fatalf("Direct.CancelOrder(%s): %v", waybill, err)
	}
	if cancelResp == nil {
		t.Fatal("Direct.CancelOrder returned nil response")
	}
	assertSandboxEnvelope(t, "Direct.CancelOrder", cancelResp.Success, cancelResp.Code, cancelResp.Message)
	cancelled = true
}

func TestSandbox_GetOrderLabel(t *testing.T) {
	skipIfSandboxDisabled(t, t.Name())
	client := newSandboxClient(t)
	orderNumber := strings.TrimSpace(os.Getenv("YUNEXPRESS_SANDBOX_ORDER_NUMBER"))
	if orderNumber == "" {
		t.Skip("YUNEXPRESS_SANDBOX_ORDER_NUMBER is not set; skipping label test")
	}
	ctx := sandboxContext(t)

	resp, err := client.Direct.GetOrderLabel(ctx, &GetOrderLabelRequest{
		OrderNumber: Ptr(orderNumber),
	})
	if err != nil {
		t.Fatalf("Direct.GetOrderLabel(%s): %v", orderNumber, err)
	}
	if resp == nil {
		t.Fatal("Direct.GetOrderLabel returned nil response")
	}
	assertSandboxEnvelope(t, "Direct.GetOrderLabel", resp.Success, resp.Code, resp.Message)
	if resp.Result == nil {
		t.Fatal("Direct.GetOrderLabel returned nil result")
	}
}

func TestSandbox_UploadFile(t *testing.T) {
	skipIfSandboxDisabled(t, t.Name())
	client := newSandboxClient(t)
	ctx := sandboxContext(t)

	resp, err := client.File.Upload(ctx, &UploadRequest{
		FileName:    "sdk-test.png",
		ContentType: "image/png",
		Content:     sandboxTestPNG,
	})
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Code == "0200110" {
			t.Skipf("sandbox file service returned 0200110 (%s) for valid PNG/JPEG uploads; gateway auth and multipart field 'file' were accepted", apiErr.Message)
		}
		t.Fatalf("File.Upload: %v", err)
	}
	if resp == nil {
		t.Fatal("File.Upload returned nil response")
	}
	assertSandboxEnvelope(t, "File.Upload", resp.Success, resp.Code, resp.Message)
	if resp.Result == nil {
		t.Fatal("File.Upload returned nil result")
	}
	if resp.Result.FileID == nil || strings.TrimSpace(*resp.Result.FileID) == "" {
		t.Fatal("File.Upload returned an empty fileId")
	}
}
