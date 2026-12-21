package yunexpress

import "testing"

func TestSignContent(t *testing.T) {
	tests := []struct {
		name   string
		date   int64
		method string
		target string
		body   []byte
		want   string
	}{
		{
			name:   "post with body sorts body first",
			date:   1651049235123,
			method: "POST",
			target: "/api/test",
			body:   []byte(`{"name":"zhangs"}`),
			want:   `body={"name":"zhangs"}&date=1651049235123&method=POST&uri=/api/test`,
		},
		{
			name:   "get without body omits body key and includes query in target",
			date:   1700000000000,
			method: "GET",
			target: "/v1/order/info/get?order_number=YT1",
			want:   `date=1700000000000&method=GET&uri=/v1/order/info/get?order_number=YT1`,
		},
		{
			name:   "post with empty body omits body key",
			date:   1700000000000,
			method: "POST",
			target: "/v1/x",
			body:   nil,
			want:   `date=1700000000000&method=POST&uri=/v1/x`,
		},
		{
			name:   "utf8 body is signed as raw bytes",
			date:   1651049235123,
			method: "POST",
			target: "/v1/order/package/create",
			body:   []byte(`{"product_code":"S1002","name":"中文"}`),
			want:   `body={"product_code":"S1002","name":"中文"}&date=1651049235123&method=POST&uri=/v1/order/package/create`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SignContent(tt.date, tt.method, tt.target, tt.body); got != tt.want {
				t.Fatalf("SignContent() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSign(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		date   int64
		method string
		target string
		body   []byte
		want   string
	}{
		{
			name:   "post body vector",
			secret: "test-secret",
			date:   1651049235123,
			method: "POST",
			target: "/api/test",
			body:   []byte(`{"name":"zhangs"}`),
			want:   "HaXrCIYTmuvPnT1HH9XcBX2pg15EUUya7aP0/qR2DJ4=",
		},
		{
			name:   "get query vector",
			secret: "test-secret",
			date:   1700000000000,
			method: "GET",
			target: "/v1/order/info/get?order_number=YT1",
			want:   "H0iBfsQ5jTr5XezSaMHlDV3ekjY9ChZNfvRLBXpc/uY=",
		},
		{
			name:   "utf8 body vector",
			secret: "secret",
			date:   1651049235123,
			method: "POST",
			target: "/v1/order/package/create",
			body:   []byte(`{"product_code":"S1002","name":"中文"}`),
			want:   "Ud8TA6q2KYGyyw/DXnRGLkq0HGiSk3gAs3/Oz2wA/ks=",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Sign(tt.secret, tt.date, tt.method, tt.target, tt.body); got != tt.want {
				t.Fatalf("Sign() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSignBodyIsNotMutated(t *testing.T) {
	body := []byte(`{"a":1}`)
	orig := string(body)
	_ = Sign("s", 1, "POST", "/x", body)
	if string(body) != orig {
		t.Fatalf("body mutated: %q", body)
	}
}
