package yunexpress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Timestamp is a unix timestamp that may be encoded as either a JSON string or
// a JSON number by YunExpress. It stores seconds or milliseconds as provided
// by the API without interpreting the unit.
type Timestamp int64

// UnmarshalJSON accepts string, number, or null values.
func (t *Timestamp) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*t = 0
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return fmt.Errorf("yunexpress: invalid timestamp string: %w", err)
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*t = 0
			return nil
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			f, ferr := strconv.ParseFloat(s, 64)
			if ferr != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return fmt.Errorf("yunexpress: invalid timestamp %q", s)
			}
			v = int64(f)
		}
		*t = Timestamp(v)
		return nil
	}
	if v, err := strconv.ParseInt(string(data), 10, 64); err == nil {
		*t = Timestamp(v)
		return nil
	}
	f, err := strconv.ParseFloat(string(data), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Errorf("yunexpress: invalid timestamp %s", data)
	}
	*t = Timestamp(int64(f))
	return nil
}

// MarshalJSON encodes the timestamp as a JSON number.
func (t Timestamp) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatInt(int64(t), 10)), nil
}

// String returns the decimal representation of the timestamp.
func (t Timestamp) String() string {
	return strconv.FormatInt(int64(t), 10)
}

// FlexString accepts either a JSON string or a JSON number/boolean and stores
// it as a Go string. It is used for fields such as code whose JSON type varies
// between endpoints.
type FlexString string

// UnmarshalJSON accepts string, number, boolean, or null values.
func (s *FlexString) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*s = ""
		return nil
	}
	switch data[0] {
	case '"':
		var v string
		if err := json.Unmarshal(data, &v); err != nil {
			return fmt.Errorf("yunexpress: invalid string value: %w", err)
		}
		*s = FlexString(v)
		return nil
	case '{', '[':
		return fmt.Errorf("yunexpress: expected string or scalar, got %s", data)
	default:
		*s = FlexString(string(data))
		return nil
	}
}

// MarshalJSON encodes the value as a JSON string.
func (s FlexString) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(s))
}

// String returns the underlying string.
func (s FlexString) String() string {
	return string(s)
}

// Envelope contains the common top-level response fields returned by the
// YunExpress API. Individual response types embed Envelope.
type Envelope struct {
	T         Timestamp  `json:"t"`
	Success   *bool      `json:"success,omitempty"`
	Code      FlexString `json:"code,omitempty"`
	Message   string     `json:"msg,omitempty"`
	Masg      string     `json:"masg,omitempty"` // documented typo variant of msg on some endpoints
	RequestID string     `json:"request_id,omitempty"`
	Detail    any        `json:"detail,omitempty"`
}

// Ptr returns a pointer to v. It is convenient for constructing request
// structs whose fields are pointers.
func Ptr[T any](v T) *T {
	return &v
}

// FlexInt64 accepts either a JSON number or a numeric string and encodes as a
// JSON number. It is used for integer fields whose JSON representation varies
// in the official API documentation.
type FlexInt64 int64

// UnmarshalJSON accepts number, numeric string, or null values.
func (n *FlexInt64) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*n = 0
		return nil
	}
	s := string(data)
	if data[0] == '"' {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return fmt.Errorf("yunexpress: invalid integer value: %w", err)
		}
		s = strings.TrimSpace(str)
		if s == "" {
			*n = 0
			return nil
		}
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		*n = FlexInt64(v)
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
		return fmt.Errorf("yunexpress: invalid integer value %s", data)
	}
	*n = FlexInt64(int64(f))
	return nil
}

// MarshalJSON encodes the value as a JSON number.
func (n FlexInt64) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatInt(int64(n), 10)), nil
}

// String returns the decimal representation of the value.
func (n FlexInt64) String() string {
	return strconv.FormatInt(int64(n), 10)
}

// FlexFloat64 accepts either a JSON number or a numeric string and encodes as
// a JSON number. It is used for numeric fields whose JSON representation
// varies in the official API documentation.
type FlexFloat64 float64

// UnmarshalJSON accepts number, numeric string, or null values.
func (n *FlexFloat64) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*n = 0
		return nil
	}
	s := string(data)
	if data[0] == '"' {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return fmt.Errorf("yunexpress: invalid number value: %w", err)
		}
		s = strings.TrimSpace(str)
		if s == "" {
			*n = 0
			return nil
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Errorf("yunexpress: invalid number value %s", data)
	}
	*n = FlexFloat64(f)
	return nil
}

// MarshalJSON encodes the value as a JSON number.
func (n FlexFloat64) MarshalJSON() ([]byte, error) {
	return json.Marshal(float64(n))
}

// String returns the decimal representation of the value.
func (n FlexFloat64) String() string {
	return strconv.FormatFloat(float64(n), 'f', -1, 64)
}

// FlexBool accepts a JSON boolean, string ("true"/"false"/"1"/"0"), number
// (1/0), or null and encodes as a JSON boolean.
type FlexBool bool

// UnmarshalJSON accepts boolean, string, numeric, or null values.
func (b *FlexBool) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*b = false
		return nil
	}
	s := string(data)
	if data[0] == '"' {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return fmt.Errorf("yunexpress: invalid boolean value: %w", err)
		}
		s = strings.ToLower(strings.TrimSpace(str))
	}
	switch s {
	case "", "false", "0":
		*b = false
		return nil
	case "true", "1":
		*b = true
		return nil
	default:
		return fmt.Errorf("yunexpress: invalid boolean value %s", data)
	}
}

// MarshalJSON encodes the value as a JSON boolean.
func (b FlexBool) MarshalJSON() ([]byte, error) {
	if b {
		return []byte("true"), nil
	}
	return []byte("false"), nil
}

// String returns "true" or "false".
func (b FlexBool) String() string {
	return strconv.FormatBool(bool(b))
}
