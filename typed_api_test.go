package yunexpress

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestTypedQueryParams_EncodingAndSigning(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"success":true,"code":"00000000","result":null}`))
	})
	ctx := context.Background()

	if _, err := c.Basic.ListProducts(ctx, &ListProductsRequest{CountryCode: Ptr("US")}); err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	got := (*captured)[0]
	if got.RawQuery != "country_code=US" {
		t.Fatalf("query = %q, want country_code=US", got.RawQuery)
	}
	assertSignedHeaders(t, got, "tok-1", http.MethodGet, "/v1/basic-data/products/getlist?country_code=US", nil)

	if _, err := c.Basic.ListProducts(ctx, nil); err != nil {
		t.Fatalf("ListProducts nil: %v", err)
	}
	got = (*captured)[1]
	if got.RawQuery != "" {
		t.Fatalf("nil request query = %q, want empty", got.RawQuery)
	}

	if _, err := c.Fee.TrialPrice(ctx, &TrialPriceRequest{
		CountryCode: Ptr("US"),
		Weight:      Ptr(1.2),
		Pieces:      Ptr(float64(2)),
		Length:      Ptr(1.364),
	}); err != nil {
		t.Fatalf("TrialPrice: %v", err)
	}
	got = (*captured)[2]
	wantQuery := "country_code=US&length=1.364&pieces=2&weight=1.2"
	if got.RawQuery != wantQuery {
		t.Fatalf("TrialPrice query = %q, want %q", got.RawQuery, wantQuery)
	}
	assertSignedHeaders(t, got, "tok-1", http.MethodGet, "/v1/price-trial/get?"+wantQuery, nil)

	if _, err := c.Basic.ListCountries(ctx); err != nil {
		t.Fatalf("ListCountries: %v", err)
	}
	got = (*captured)[3]
	if got.RawQuery != "" || got.Path != "/v1/basic-data/countries/getlist" {
		t.Fatalf("ListCountries request = %s?%s", got.Path, got.RawQuery)
	}
}

func TestTypedCreatePackage_JSONBodyAndSigning(t *testing.T) {
	c, captured, _ := newSignedTestClient(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		_, _ = w.Write([]byte(`{"success":true,"code":"00000000","result":{"waybill_number":"YT123","customer_order_number":"C1","track_type":"Y"}}`))
	})
	resp, err := c.Direct.CreatePackage(context.Background(), &CreatePackageRequest{
		ProductCode:         Ptr("S1002"),
		CustomerOrderNumber: Ptr(""),
		Receiver: &CreatePackageRequestReceiver{
			CountryCode:  Ptr("US"),
			City:         Ptr("Test City"),
			AddressLines: []string{"1 Test St"},
			PostalCode:   Ptr("10001"),
			FirstName:    Ptr("Test"),
		},
		Packages: []CreatePackageRequestPackagesItem{{Weight: Ptr(1.2)}},
		DeclarationInfo: []CreatePackageRequestDeclarationInfoItem{{
			NameEn:     Ptr("Item"),
			Quantity:   Ptr(int64(1)),
			UnitPrice:  Ptr(1.5),
			UnitWeight: Ptr(0.1),
		}},
	})
	if err != nil {
		t.Fatalf("CreatePackage: %v", err)
	}
	if resp.Result == nil || resp.Result.WaybillNumber == nil || *resp.Result.WaybillNumber != "YT123" {
		t.Fatalf("unexpected result: %+v", resp.Result)
	}
	got := (*captured)[0]
	var sent map[string]any
	if err := json.Unmarshal(got.Body, &sent); err != nil {
		t.Fatalf("request body is not JSON: %v (%s)", err, got.Body)
	}
	// Nil optional fields must be omitted, while an explicitly empty string
	// must be preserved so "auto-generate" semantics work.
	if _, exists := sent["sender"]; exists {
		t.Errorf("nil optional sender was sent: %s", got.Body)
	}
	if v, ok := sent["customer_order_number"]; !ok || v != "" {
		t.Errorf("customer_order_number = %v (present=%v), want explicit empty string", v, ok)
	}
	if sent["product_code"] != "S1002" || sent["weight_unit"] != nil {
		t.Errorf("unexpected body: %s", got.Body)
	}
	if !strings.Contains(string(got.Body), `"address_lines":["1 Test St"]`) {
		t.Errorf("address_lines missing: %s", got.Body)
	}
	assertSignedHeaders(t, got, "tok-1", http.MethodPost, "/v1/order/package/create", got.Body)
}
