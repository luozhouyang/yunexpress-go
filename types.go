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
	RequestID string     `json:"request_id,omitempty"`
	Detail    any        `json:"detail,omitempty"`
}

// Ptr returns a pointer to v. It is convenient for constructing request
// structs whose fields are pointers.
func Ptr[T any](v T) *T {
	return &v
}
