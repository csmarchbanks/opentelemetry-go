// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/trace"
)

func TestConsistentParentBased_RootDelegates(t *testing.T) {
	root := &fixedIntent{
		intent: SamplingIntent{ThresholdValid: true, ThresholdReliable: true, Threshold: 0xabc},
		desc:   "root",
	}
	c := ConsistentParentBased(root)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindServer, nil, nil)

	assert.True(t, intent.ThresholdValid)
	assert.True(t, intent.ThresholdReliable)
	assert.Equal(t, uint64(0xabc), intent.Threshold)
}

func TestConsistentParentBased_HonorsParentTh(t *testing.T) {
	root := ConsistentAlwaysOff()
	c := ConsistentParentBased(root)

	// Parent has ot=th:8 → threshold 0x80000000000000, reliable.
	tid := mustTraceID(t, "00000000000000000080000000000000")
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)
	ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
		TraceState: mustState(t, "ot=th:8"),
	}))

	intent := c.GetSamplingIntent(ctx, "", trace.SpanKindServer, nil, nil)
	assert.True(t, intent.ThresholdValid)
	assert.True(t, intent.ThresholdReliable)
	assert.Equal(t, uint64(0x80000000000000), intent.Threshold)
}

func TestConsistentParentBased_SampledFlagWithoutTh(t *testing.T) {
	c := ConsistentParentBased(ConsistentAlwaysOff())

	tid := mustTraceID(t, "00000000000000000080000000000000")
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)
	ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	}))

	intent := c.GetSamplingIntent(ctx, "", trace.SpanKindServer, nil, nil)
	assert.True(t, intent.ThresholdValid)
	assert.False(t, intent.ThresholdReliable)
	assert.Equal(t, uint64(0), intent.Threshold)
}

func TestConsistentParentBased_ParentUnsampled(t *testing.T) {
	c := ConsistentParentBased(ConsistentAlwaysOn())

	tid := mustTraceID(t, "00000000000000000080000000000000")
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)
	ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: tid,
		SpanID:  spanID,
	}))

	intent := c.GetSamplingIntent(ctx, "", trace.SpanKindServer, nil, nil)
	assert.False(t, intent.ThresholdValid)
}

func TestConsistentParentBased_Description(t *testing.T) {
	c := ConsistentParentBased(ConsistentAlwaysOn())
	assert.Equal(t, "ConsistentParentBased{ConsistentAlwaysOn}", c.Description())
}
