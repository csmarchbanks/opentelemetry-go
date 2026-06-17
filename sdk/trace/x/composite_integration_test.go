// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// TestComposite_Integration assembles a realistic composite tree and
// verifies the final SamplingResult for representative inputs.
//
// Tree:
//
//	Composite(
//	  ConsistentParentBased(
//	    ConsistentRuleBased(SERVER,
//	      OnMatch(AnySpan(), ConsistentAnyOf(
//	        ConsistentFixedThreshold(0.01),
//	        ConsistentRateLimiting(ConsistentAlwaysOn(), 1000),
//	      )),
//	    ),
//	  ),
//	)
func TestComposite_Integration(t *testing.T) {
	tree := Composite(
		ConsistentParentBased(
			ConsistentRuleBased(
				trace.SpanKindServer,
				OnMatch(AnySpan(), ConsistentAnyOf(
					ConsistentFixedThreshold(0.01),
					ConsistentRateLimiting(ConsistentAlwaysOn(), 1000),
				)),
			),
		),
	)

	t.Run("root server span samples via AnyOf", func(t *testing.T) {
		// Root span (no parent) with high TraceID randomness → above the
		// 0.01 fixed threshold; AnyOf still samples because the rate-limited
		// AlwaysOn delegate yields threshold 0.
		tid := mustTraceID(t, "000000000000000000ffffffffffffff")
		res := tree.ShouldSample(sdktrace.SamplingParameters{
			ParentContext: t.Context(),
			TraceID:       tid,
			Kind:          trace.SpanKindServer,
		})
		assert.Equal(t, sdktrace.RecordAndSample, res.Decision)
		// ot=th: should be set from the (min) threshold = 0.
		assert.Equal(t, "th:0", res.Tracestate.Get("ot"))
	})

	t.Run("root client span is dropped by kind filter", func(t *testing.T) {
		tid := mustTraceID(t, "000000000000000000ffffffffffffff")
		res := tree.ShouldSample(sdktrace.SamplingParameters{
			ParentContext: t.Context(),
			TraceID:       tid,
			Kind:          trace.SpanKindClient,
		})
		assert.Equal(t, sdktrace.Drop, res.Decision)
	})

	t.Run("parent with ot=th:8 honors parent threshold", func(t *testing.T) {
		// Parent has th:8 = 0.5. Even though the rule-based tree wouldn't
		// match for kind=Client, ConsistentParentBased takes precedence for
		// non-root spans, honoring the parent's th.
		tid := mustTraceID(t, "000000000000000000ffffffffffffff")
		spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
		require.NoError(t, err)
		ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: tid, SpanID: spanID,
			TraceFlags: trace.FlagsSampled,
			TraceState: mustState(t, "ot=th:8"),
		}))
		res := tree.ShouldSample(sdktrace.SamplingParameters{
			ParentContext: ctx,
			TraceID:       tid,
			Kind:          trace.SpanKindClient, // wouldn't match rule, but parent wins
		})
		assert.Equal(t, sdktrace.RecordAndSample, res.Decision)
		assert.Equal(t, "th:8", res.Tracestate.Get("ot"))
	})

	t.Run("parent unsampled drops non-root spans", func(t *testing.T) {
		tid := mustTraceID(t, "000000000000000000ffffffffffffff")
		spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
		require.NoError(t, err)
		ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: tid, SpanID: spanID,
		}))
		res := tree.ShouldSample(sdktrace.SamplingParameters{
			ParentContext: ctx,
			TraceID:       tid,
			Kind:          trace.SpanKindServer,
		})
		assert.Equal(t, sdktrace.Drop, res.Decision)
	})
}

// TestComposite_OpAMPLikeUpdate emulates the downstream OpAMP workflow: a
// service rebinds the probability at runtime via UpdatableProbability and
// the next sampling decision reflects it immediately.
func TestComposite_OpAMPLikeUpdate(t *testing.T) {
	updatable := UpdatableProbability(1) // sample everything
	tree := Composite(ConsistentParentBased(updatable))

	tid := mustTraceID(t, "000000000000000000ffffffffffffff")
	res := tree.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: t.Context(),
		TraceID:       tid,
	})
	assert.Equal(t, sdktrace.RecordAndSample, res.Decision)

	// OpAMP delivers a new sampling rate; probability 0 → drop all.
	updatable.Set(0)
	res = tree.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: t.Context(),
		TraceID:       tid,
	})
	assert.Equal(t, sdktrace.Drop, res.Decision)
}
