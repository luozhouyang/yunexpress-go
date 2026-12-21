package yunexpress

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"sort"
	"strconv"
)

// SignContent builds the canonical string that is signed for a request.
//
// The keys are sorted lexicographically. body is included only when it is
// non-empty. requestTarget is the exact path (and query string, when present)
// sent on the wire.
func SignContent(dateMs int64, method, requestTarget string, body []byte) string {
	type field struct {
		key   string
		value string
	}
	fields := []field{
		{key: "date", value: strconv.FormatInt(dateMs, 10)},
		{key: "method", value: method},
		{key: "uri", value: requestTarget},
	}
	if len(body) > 0 {
		fields = append(fields, field{key: "body", value: string(body)})
	}
	sort.Slice(fields, func(i, j int) bool { return fields[i].key < fields[j].key })
	out := make([]byte, 0, 128)
	for i, f := range fields {
		if i > 0 {
			out = append(out, '&')
		}
		out = append(out, f.key...)
		out = append(out, '=')
		out = append(out, f.value...)
	}
	return string(out)
}

// Sign returns the Base64-encoded HMAC-SHA256 signature for a request using
// the configured AppSecret as the key.
func Sign(appSecret string, dateMs int64, method, requestTarget string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write([]byte(SignContent(dateMs, method, requestTarget, body)))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
