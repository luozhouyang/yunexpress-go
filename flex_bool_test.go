package yunexpress

import (
	"encoding/json"
	"testing"
)

func TestFlexBoolUnmarshalAndMarshal(t *testing.T) {
	tests := []struct {
		in   string
		want bool
		err  bool
	}{
		{`true`, true, false},
		{`false`, false, false},
		{`"true"`, true, false},
		{`"false"`, false, false},
		{`"1"`, true, false},
		{`"0"`, false, false},
		{`1`, true, false},
		{`0`, false, false},
		{`null`, false, false},
		{`""`, false, false},
		{`"maybe"`, false, true},
		{`{}`, false, true},
	}
	for _, tt := range tests {
		var v struct {
			B FlexBool `json:"b"`
		}
		err := json.Unmarshal([]byte(`{"b":`+tt.in+`}`), &v)
		if tt.err {
			if err == nil {
				t.Errorf("FlexBool(%s): expected error", tt.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("FlexBool(%s): %v", tt.in, err)
			continue
		}
		if bool(v.B) != tt.want {
			t.Errorf("FlexBool(%s) = %v, want %v", tt.in, v.B, tt.want)
		}
	}
	b, err := json.Marshal(struct {
		B FlexBool `json:"b"`
	}{B: true})
	if err != nil || string(b) != `{"b":true}` {
		t.Fatalf("FlexBool marshal = %s err=%v", b, err)
	}
	if FlexBool(true).String() != "true" || FlexBool(false).String() != "false" {
		t.Errorf("String() = %q %q", FlexBool(true).String(), FlexBool(false).String())
	}
}
