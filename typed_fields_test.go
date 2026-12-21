package yunexpress

import (
	"encoding/json"
	"testing"
)

func TestGeneratedExamplePreservesTypedFields(t *testing.T) {
	cat := loadExampleCatalog(t)
	for _, api := range cat.APIs {
		if api.Service != "B2B" || api.MethodName != "GetOrderInfo" {
			continue
		}
		var resp B2BGetOrderInfoResponse
		if err := json.Unmarshal(api.ResponseExample, &resp); err != nil {
			t.Fatalf("decode B2B.GetOrderInfo example: %v", err)
		}
		if resp.Result == nil {
			t.Fatal("B2B.GetOrderInfo example result is nil")
		}
		if resp.Result.Sender == nil {
			t.Fatal("B2B.GetOrderInfo example result.sender was not decoded into Result.Sender")
		}
		return
	}
	t.Fatal("B2B.GetOrderInfo not found in catalog")
}

func TestEnvelopeMasgFieldPreserved(t *testing.T) {
	var env Envelope
	if err := json.Unmarshal([]byte(`{"success":true,"code":"00000000","masg":"处理成功"}`), &env); err != nil {
		t.Fatal(err)
	}
	if env.Masg != "处理成功" {
		t.Fatalf("Envelope.Masg = %q, want 处理成功", env.Masg)
	}
}

func TestFlexStringAcceptsResponseVariants(t *testing.T) {
	var v struct {
		SensitiveType *FlexString `json:"sensitive_type"`
	}
	if err := json.Unmarshal([]byte(`{"sensitive_type":0}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.SensitiveType == nil || v.SensitiveType.String() != "0" {
		t.Fatalf("sensitive_type = %v", v.SensitiveType)
	}
}

func TestFlexInt64RequestMarshalsNumber(t *testing.T) {
	var req ReForecastRequest
	if err := json.Unmarshal([]byte(`{"address_lines":["a"],"city":"x","country_code":"US","postal_code":"1","first_name":"A","phone_number":"1","province":"CA","declaration_info":[{"name_en":"item","quantity":"12","unit_price":"1.67","unit_weight":"1.456"}]}`), &req); err != nil {
		t.Fatalf("decode ReForecast request example: %v", err)
	}
	if len(req.DeclarationInfo) != 1 {
		t.Fatalf("declaration_info len = %d", len(req.DeclarationInfo))
	}
	item := req.DeclarationInfo[0]
	if item.Quantity == nil || int64(*item.Quantity) != 12 {
		t.Fatalf("quantity = %v", item.Quantity)
	}
	if item.UnitPrice == nil || float64(*item.UnitPrice) != 1.67 {
		t.Fatalf("unit_price = %v", item.UnitPrice)
	}
	if item.UnitWeight == nil || float64(*item.UnitWeight) != 1.456 {
		t.Fatalf("unit_weight = %v", item.UnitWeight)
	}
	b, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	if err := json.Unmarshal(b, &sent); err != nil {
		t.Fatal(err)
	}
	if sent["quantity"] != float64(12) {
		t.Fatalf("marshaled quantity = %v (%s), want numeric 12", sent["quantity"], b)
	}
}
