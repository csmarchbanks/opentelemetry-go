// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"strconv"
	"strings"
)

// insertOrUpdateTraceStateThKeyValue inserts or updates the threshold (th) key-value
// in the OTel tracestate "ot" field.
func insertOrUpdateTraceStateThKeyValue(existingOtts, thkv string) string {
	if existingOtts == "" {
		return thkv
	}

	start := -1
	var end int
	if strings.HasPrefix(existingOtts, "th:") {
		start = 0
	} else if idx := strings.Index(existingOtts, ";th:"); idx != -1 {
		start = idx + 1
	}
	if start == -1 {
		return thkv + ";" + existingOtts
	}

	for end = start; end < len(existingOtts); end++ {
		if existingOtts[end] == ';' {
			end++
			break
		}
	}

	if end == len(existingOtts) {
		return strings.TrimSuffix(thkv+";"+existingOtts[0:start], ";")
	}
	return thkv + ";" + existingOtts[0:start] + existingOtts[end:]
}

// deleteThFromOtts returns otts with the "th:" sub-key removed, if present.
// Used by the Composite bridge when the final decision is Drop or when the
// intent's threshold is not reliable.
func deleteThFromOtts(otts string) string {
	if otts == "" {
		return ""
	}
	start := -1
	if strings.HasPrefix(otts, "th:") {
		start = 0
	} else if idx := strings.Index(otts, ";th:"); idx != -1 {
		start = idx + 1
	}
	if start == -1 {
		return otts
	}
	end := start
	for end < len(otts) && otts[end] != ';' {
		end++
	}
	if start == 0 {
		if end == len(otts) {
			return ""
		}
		return otts[end+1:]
	}
	if end == len(otts) {
		// th:... was the last sub-key; drop the preceding ';' too.
		return otts[:start-1]
	}
	// th:... was in the middle; consume its trailing ';'.
	return otts[:start] + otts[end+1:]
}

// encodeThreshold returns the "th:<hex>" tracestate sub-value for the given
// threshold in [0, 2^56). The hex is right-trimmed of trailing zeros per the
// OTEP-250 / consistent-probability sampling spec.
func encodeThreshold(threshold uint64) string {
	if threshold == 0 {
		return "th:0"
	}
	tvalue := strings.TrimRight(strconv.FormatUint(maxAdjustedCount+threshold, 16)[1:], "0")
	return "th:" + tvalue
}

// tracestateThreshold parses the "th:" sub-key from the OTel tracestate "ot"
// field. The value is a hex string of 1..14 lowercase hex digits, right-padded
// with zeros to form a 56-bit threshold. Returns ok=false when th is missing
// or malformed.
func tracestateThreshold(otts string) (threshold uint64, ok bool) {
	var start int
	switch {
	case strings.HasPrefix(otts, "th:"):
		start = 3
	default:
		idx := strings.Index(otts, ";th:")
		if idx == -1 {
			return 0, false
		}
		start = idx + 4
	}
	end := start
	for end < len(otts) && otts[end] != ';' {
		end++
	}
	hexLen := end - start
	if hexLen == 0 || hexLen > 14 {
		return 0, false
	}
	v, err := strconv.ParseUint(otts[start:end], 16, 64)
	if err != nil {
		return 0, false
	}
	// Right-pad: shift left by (14 - hexLen) * 4 bits.
	v <<= uint(4 * (14 - hexLen))
	return v, true
}

// tracestateRandomness determines whether there is a randomness "rv" sub-key in
// otts (the top-level OTel tracestate field). If present, "rv" is a 56-bit
// unsigned integer, encoded in 14 hex digits.
func tracestateRandomness(otts string) (randomness uint64, hasRandomness bool) {
	var start int
	if strings.HasPrefix(otts, "rv:") {
		start = 3
	} else if idx := strings.Index(otts, ";rv:"); idx != -1 {
		start = idx + 4
	} else {
		return 0, false
	}

	if len(otts) < start+14 || (len(otts) > start+14 && otts[start+14] != ';') {
		return 0, false
	}

	rv, err := strconv.ParseUint(otts[start:start+14], 16, 56)
	if err != nil {
		return 0, false
	}
	randomness = rv
	hasRandomness = true
	return randomness, hasRandomness
}
