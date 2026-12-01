package tiktok

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

type flex struct {
	v   *float64
	bad string
}

func (f *flex) UnmarshalJSON(b []byte) error {
	*f = flex{}
	s := string(bytes.TrimSpace(b))
	if s == "null" {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(b, &s); err != nil {
			f.bad = string(b)
			return nil
		}
		s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
		if s == "" {
			return nil
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		f.bad = string(b)
		return nil
	}
	f.v = &v
	return nil
}

func (f *flex) value() *float64 {
	if f == nil {
		return nil
	}
	return f.v
}

func (f *flex) int64() (int64, bool) {
	v := f.value()
	if v == nil || *v != math.Trunc(*v) || math.Abs(*v) > 1<<53 {
		return 0, false
	}
	return int64(*v), true
}

type flexID string

func (id *flexID) UnmarshalJSON(b []byte) error {
	*id = ""
	s := string(bytes.TrimSpace(b))
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(b, &s); err != nil {
			return nil
		}
	}
	if _, err := strconv.ParseUint(s, 10, 64); err == nil {
		*id = flexID(s)
	}
	return nil
}
