// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTracestateRandomness(t *testing.T) {
	const validRV = "0123456789abcd"
	const validRVValue uint64 = 0x0123456789abcd

	testCases := []struct {
		name       string
		otts       string
		wantRandom uint64
		wantHasRV  bool
	}{
		{"rv at beginning", "rv:" + validRV, validRVValue, true},
		{"rv at beginning with more keys", "rv:" + validRV + ";th:0;other:value", validRVValue, true},
		{"rv in middle", "th:0;rv:" + validRV + ";other:value", validRVValue, true},
		{"rv at end", "th:0;other:value;rv:" + validRV, validRVValue, true},
		{"rv with max 56-bit value", "rv:0fffffffffffff", 0x0fffffffffffff, true},
		{"no rv key", "th:0;other:value", 0, false},
		{"empty string", "", 0, false},
		{"rv value too short", "rv:0123456789abc", 0, false},
		{"rv value too long", "rv:0123456789abcdef", 0, false},
		{"rv with invalid hex", "rv:0123456789abcg", 0, false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gotRandom, gotHasRV := tracestateRandomness(tc.otts)
			assert.Equal(t, tc.wantHasRV, gotHasRV)
			if tc.wantHasRV {
				assert.Equal(t, tc.wantRandom, gotRandom)
			}
		})
	}
}

func TestInsertOrUpdateTraceStateThKeyValue(t *testing.T) {
	testCases := []struct {
		name         string
		existingOtts string
		thkv         string
		want         string
	}{
		{"empty existing adds th at front", "", "th:123456789abcd", "th:123456789abcd"},
		{
			"no th in existing adds th at front",
			"rv:0123456789abcd;other:value",
			"th:fedcba98765432",
			"th:fedcba98765432;rv:0123456789abcd;other:value",
		},
		{
			"existing th is replaced",
			"rv:0123456789abcd;th:0ad;other:value",
			"th:0e1",
			"th:0e1;rv:0123456789abcd;other:value",
		},
		{"th at front is replaced", "th:0ad;rv:0123456789abcd", "th:0e1", "th:0e1;rv:0123456789abcd"},
		{"only th in existing is replaced", "th:0ad", "th:0e1", "th:0e1"},
		{
			"th substring in another key (path:0) is left intact; th prepended",
			"path:0;rv:0123456789abcd",
			"th:fedcba98765432",
			"th:fedcba98765432;path:0;rv:0123456789abcd",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := insertOrUpdateTraceStateThKeyValue(tc.existingOtts, tc.thkv)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestDeleteThFromOtts(t *testing.T) {
	testCases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"no th key", "rv:0123456789abcd;other:value", "rv:0123456789abcd;other:value"},
		{"only th", "th:0ad", ""},
		{"th at front", "th:0ad;rv:0123456789abcd", "rv:0123456789abcd"},
		{"th at front with multiple keys", "th:8;rv:01;other:v", "rv:01;other:v"},
		{"th in middle", "rv:0123456789abcd;th:0ad;other:value", "rv:0123456789abcd;other:value"},
		{"th at end", "rv:0123456789abcd;th:0ad", "rv:0123456789abcd"},
		{"th-prefixed key in another field is left intact", "path:0;rv:0123456789abcd", "path:0;rv:0123456789abcd"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := deleteThFromOtts(tc.in)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTracestateThreshold(t *testing.T) {
	testCases := []struct {
		name string
		in   string
		want uint64
		ok   bool
	}{
		{"th at front, full 14 hex", "th:80000000000000", 0x80000000000000, true},
		{"th at front, single hex (right-padded)", "th:8", 0x80000000000000, true},
		{"th at front with trailing keys", "th:8;rv:01;other:v", 0x80000000000000, true},
		{"th in middle", "rv:01;th:e666;other:v", 0xe6660000000000, true},
		{"th at end", "rv:01;th:ffff", 0xffff0000000000, true},
		{"th:0 is zero threshold", "th:0", 0, true},
		{"no th key", "rv:0123456789abcd", 0, false},
		{"empty otts", "", 0, false},
		{"th:: empty value", "th:", 0, false},
		{"th too long", "th:000000000000000", 0, false},
		{"th invalid hex", "th:g", 0, false},
		{"th-prefixed key in another field", "path:0;rv:01", 0, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tracestateThreshold(tc.in)
			assert.Equal(t, tc.ok, ok)
			if tc.ok {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestEncodeThreshold(t *testing.T) {
	testCases := []struct {
		name      string
		threshold uint64
		want      string
	}{
		{"zero", 0, "th:0"},
		{"half", 0x80000000000000, "th:8"},
		{"one third", 0xaaab0000000000, "th:aaab"},
		{"one tenth", 0xe6660000000000, "th:e666"},
		{"max-ish", 0xffff0000000000, "th:ffff"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := encodeThreshold(tc.threshold)
			assert.Equal(t, tc.want, got)
		})
	}
}
