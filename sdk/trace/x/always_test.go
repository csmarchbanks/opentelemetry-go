// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"testing"

	"github.com/stretchr/testify/assert"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestConsistentAlwaysOn(t *testing.T) {
	c := ConsistentAlwaysOn()
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.True(t, intent.ThresholdValid)
	assert.True(t, intent.ThresholdReliable)
	assert.Equal(t, uint64(0), intent.Threshold)
	assert.Equal(t, "ConsistentAlwaysOn", c.Description())

	// Through Composite, every TraceID samples.
	s := Composite(c)
	for _, hex := range []string{
		"00000000000000000000000000000001",
		"00000000000000000080000000000000",
		"000000000000000000ffffffffffffff",
	} {
		tid := mustTraceID(t, hex)
		res := s.ShouldSample(sdktrace.SamplingParameters{
			ParentContext: parentCtx(t, tid, trace.TraceState{}),
			TraceID:       tid,
		})
		assert.Equal(t, sdktrace.RecordAndSample, res.Decision, hex)
		assert.Equal(t, "th:0", res.Tracestate.Get("ot"), hex)
	}
}

func TestConsistentAlwaysOff(t *testing.T) {
	c := ConsistentAlwaysOff()
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.False(t, intent.ThresholdValid)
	assert.False(t, intent.ThresholdReliable)
	assert.Equal(t, "ConsistentAlwaysOff", c.Description())

	s := Composite(c)
	tid := mustTraceID(t, "000000000000000000ffffffffffffff")
	res := s.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, mustState(t, "ot=th:abc")),
		TraceID:       tid,
	})
	assert.Equal(t, sdktrace.Drop, res.Decision)
	assert.Empty(t, res.Tracestate.Get("ot"))
}
