package yunexpress

import (
	"encoding/json"
	"testing"
)

func TestFlexInt64UnmarshalAndMarshal(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		err  bool
	}{
		{`12`, 12, false},
		{`"12"`, 12, false},
		{`12.0`, 12, false},
		{`null`, 0, false},
		{`""`, 0, false},
		{`"abc"`, 0, true},
		{`{}`, 0, true},
	}
	for _, tt := range tests {
		var v struct {
			N FlexInt64 `json:"n"`
		}
		err := json.Unmarshal([]byte(`{"n":`+tt.in+`}`), &v)
		if tt.err {
			if err == nil {
				t.Errorf("FlexInt64(%s): expected error", tt.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("FlexInt64(%s): %v", tt.in, err)
			continue
		}
		if int64(v.N) != tt.want {
			t.Errorf("FlexInt64(%s) = %d, want %d", tt.in, v.N, tt.want)
		}
	}
	b, err := json.Marshal(struct {
		N FlexInt64 `json:"n"`
	}{N: 42})
	if err != nil || string(b) != `{"n":42}` {
		t.Fatalf("FlexInt64 marshal = %s err=%v", b, err)
	}
	if FlexInt64(7).String() != "7" {
		t.Errorf("String() = %q", FlexInt64(7).String())
	}
}

func TestFlexFloat64UnmarshalAndMarshal(t *testing.T) {
	tests := []struct {
		in   string
		want float64
		err  bool
	}{
		{`16.06`, 16.06, false},
		{`"16.06"`, 16.06, false},
		{`16`, 16, false},
		{`null`, 0, false},
		{`""`, 0, false},
		{`"abc"`, 0, true},
		{`true`, 0, true},
	}
	for _, tt := range tests {
		var v struct {
			N FlexFloat64 `json:"n"`
		}
		err := json.Unmarshal([]byte(`{"n":`+tt.in+`}`), &v)
		if tt.err {
			if err == nil {
				t.Errorf("FlexFloat64(%s): expected error", tt.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("FlexFloat64(%s): %v", tt.in, err)
			continue
		}
		if float64(v.N) != tt.want {
			t.Errorf("FlexFloat64(%s) = %v, want %v", tt.in, v.N, tt.want)
		}
	}
	b, err := json.Marshal(struct {
		N FlexFloat64 `json:"n"`
	}{N: 1.5})
	if err != nil || string(b) != `{"n":1.5}` {
		t.Fatalf("FlexFloat64 marshal = %s err=%v", b, err)
	}
	if FlexFloat64(1.5).String() != "1.5" {
		t.Errorf("String() = %q", FlexFloat64(1.5).String())
	}
}
