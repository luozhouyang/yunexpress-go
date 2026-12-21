package yunexpress

import (
	"encoding/json"
	"testing"
)

func TestTimestampUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    int64
		wantErr bool
	}{
		{name: "string", in: `"1677055488822"`, want: 1677055488822},
		{name: "integer", in: `1678256920`, want: 1678256920},
		{name: "float encoded as number", in: `1678256920.0`, want: 1678256920},
		{name: "null", in: `null`, want: 0},
		{name: "empty string", in: `""`, want: 0},
		{name: "invalid", in: `"abc"`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var v struct {
				T Timestamp `json:"t"`
			}
			err := json.Unmarshal([]byte(`{"t":`+tt.in+`}`), &v)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", v.T)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if int64(v.T) != tt.want {
				t.Fatalf("Timestamp = %d, want %d", v.T, tt.want)
			}
		})
	}
}

func TestTimestampMarshal(t *testing.T) {
	b, err := json.Marshal(struct {
		T Timestamp `json:"t"`
	}{T: 12345})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"t":12345}` {
		t.Fatalf("marshal = %s", b)
	}
	if Timestamp(12345).String() != "12345" {
		t.Fatalf("String() = %q", Timestamp(12345).String())
	}
}

func TestFlexStringUnmarshal(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`"00000000"`, "00000000"},
		{`0`, "0"},
		{`200`, "200"},
		{`null`, ""},
		{`true`, "true"},
	}
	for _, tt := range tests {
		var v struct {
			C FlexString `json:"c"`
		}
		if err := json.Unmarshal([]byte(`{"c":`+tt.in+`}`), &v); err != nil {
			t.Fatalf("unmarshal %s: %v", tt.in, err)
		}
		if string(v.C) != tt.want {
			t.Fatalf("FlexString(%s) = %q, want %q", tt.in, v.C, tt.want)
		}
	}
	var v FlexString
	if err := json.Unmarshal([]byte(`{"a":1}`), &v); err == nil {
		t.Fatalf("expected error for object")
	}
}

func TestFlexStringMarshal(t *testing.T) {
	b, err := json.Marshal(struct {
		C FlexString `json:"c"`
	}{C: "00000000"})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"c":"00000000"}` {
		t.Fatalf("marshal = %s", b)
	}
}

func TestPtr(t *testing.T) {
	p := Ptr("x")
	if p == nil || *p != "x" {
		t.Fatalf("Ptr = %v", p)
	}
	n := Ptr(0)
	if n == nil || *n != 0 {
		t.Fatalf("Ptr int = %v", n)
	}
}

func TestEnvelopeDecode(t *testing.T) {
	var env Envelope
	raw := `{"t":"1677055488822","success":true,"code":"00000000","msg":"成功","request_id":"req-1"}`
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	if int64(env.T) != 1677055488822 || env.Success == nil || !*env.Success || env.Code != "00000000" || env.Message != "成功" || env.RequestID != "req-1" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
}
