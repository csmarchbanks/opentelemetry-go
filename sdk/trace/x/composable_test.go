// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// fixedIntent is a minimal Composable for testing Composite.
type fixedIntent struct {
	intent SamplingIntent
	desc   string
}

func (f *fixedIntent) GetSamplingIntent(
	context.Context, string, trace.SpanKind, []attribute.KeyValue, []trace.Link,
) SamplingIntent {
	return f.intent
}

func (f *fixedIntent) Description() string { return f.desc }

func mustTraceID(t *testing.T, hex string) trace.TraceID {
	t.Helper()
	id, err := trace.TraceIDFromHex(hex)
	require.NoError(t, err)
	return id
}

func mustState(t *testing.T, s string) trace.TraceState {
	t.Helper()
	ts, err := trace.ParseTraceState(s)
	require.NoError(t, err)
	return ts
}

func parentCtx(t *testing.T, traceID trace.TraceID, state trace.TraceState) context.Context {
	t.Helper()
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)
	return trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceState: state,
	}))
}

func TestComposite_DropOnInvalidThreshold(t *testing.T) {
	sampler := Composite(&fixedIntent{
		intent: SamplingIntent{ThresholdValid: false},
		desc:   "fixed",
	})
	tid := mustTraceID(t, "000000000000000000ffffffffffffff")
	state := mustState(t, "ot=th:abc,vendor=v")
	res := sampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, state),
		TraceID:       tid,
	})

	assert.Equal(t, sdktrace.Drop, res.Decision)
	// th must be stripped on Drop; vendor entry preserved.
	assert.Empty(t, res.Tracestate.Get("ot"))
	assert.Equal(t, "v", res.Tracestate.Get("vendor"))
}

func TestComposite_RecordAndSampleWritesThFromIntent(t *testing.T) {
	intent := SamplingIntent{
		Threshold:         0x80000000000000, // 0.5
		ThresholdValid:    true,
		ThresholdReliable: true,
	}
	sampler := Composite(&fixedIntent{intent: intent, desc: "fixed"})
	tid := mustTraceID(t, "000000000000000000ffffffffffffff")
	res := sampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, mustState(t, "vendor=v")),
		TraceID:       tid,
	})

	assert.Equal(t, sdktrace.RecordAndSample, res.Decision)
	assert.Equal(t, "th:8", res.Tracestate.Get("ot"))
	assert.Equal(t, "v", res.Tracestate.Get("vendor"))
}

func TestComposite_RecordAndSampleStripsThWhenUnreliable(t *testing.T) {
	intent := SamplingIntent{
		Threshold:         0,
		ThresholdValid:    true,
		ThresholdReliable: false,
	}
	sampler := Composite(&fixedIntent{intent: intent, desc: "fixed"})
	tid := mustTraceID(t, "00000000000000000080000000000000")
	res := sampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, mustState(t, "ot=th:0,vendor=v")),
		TraceID:       tid,
	})

	assert.Equal(t, sdktrace.RecordAndSample, res.Decision)
	assert.Empty(t, res.Tracestate.Get("ot"))
	assert.Equal(t, "v", res.Tracestate.Get("vendor"))
}

func TestComposite_RandomnessFromRv(t *testing.T) {
	// rv = 0x40... (below threshold 0x80...). TraceID has high low-56-bit
	// value, so without rv we'd sample; with rv we drop.
	intent := SamplingIntent{
		Threshold:         0x80000000000000,
		ThresholdValid:    true,
		ThresholdReliable: true,
	}
	sampler := Composite(&fixedIntent{intent: intent, desc: "fixed"})
	tid := mustTraceID(t, "000000000000000000ffffffffffffff")
	state := mustState(t, "ot=rv:40000000000000")
	res := sampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, state),
		TraceID:       tid,
	})

	assert.Equal(t, sdktrace.Drop, res.Decision)
}

func TestComposite_RandomnessFromTraceID(t *testing.T) {
	intent := SamplingIntent{
		Threshold:         0x80000000000000,
		ThresholdValid:    true,
		ThresholdReliable: true,
	}
	sampler := Composite(&fixedIntent{intent: intent, desc: "fixed"})
	// Low 56 bits of TraceID = 0x80... → R = 0x80..., R >= threshold → sample.
	tid := mustTraceID(t, "00000000000000000080000000000000")
	res := sampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, trace.TraceState{}),
		TraceID:       tid,
	})

	assert.Equal(t, sdktrace.RecordAndSample, res.Decision)
}

func TestComposite_UpdateTracestateRuns(t *testing.T) {
	called := false
	intent := SamplingIntent{
		Threshold:         0,
		ThresholdValid:    true,
		ThresholdReliable: true,
		UpdateTracestate: func(parent trace.TraceState, _ sdktrace.SamplingDecision) trace.TraceState {
			called = true
			// Inner samplers may add their own non-`ot` keys.
			updated, err := parent.Insert("inner", "1")
			if err != nil {
				return parent
			}
			return updated
		},
	}
	sampler := Composite(&fixedIntent{intent: intent, desc: "fixed"})
	tid := mustTraceID(t, "000000000000000000ffffffffffffff")
	res := sampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, mustState(t, "vendor=v")),
		TraceID:       tid,
	})

	assert.True(t, called, "UpdateTracestate should run")
	assert.Equal(t, sdktrace.RecordAndSample, res.Decision)
	assert.Equal(t, "1", res.Tracestate.Get("inner"))
	assert.Equal(t, "th:0", res.Tracestate.Get("ot"))
}

func TestComposite_AttributesOnlyOnSample(t *testing.T) {
	attrs := []attribute.KeyValue{attribute.String("k", "v")}
	intent := SamplingIntent{
		Threshold:         0,
		ThresholdValid:    true,
		ThresholdReliable: true,
		Attributes:        attrs,
	}
	sampler := Composite(&fixedIntent{intent: intent, desc: "fixed"})
	tid := mustTraceID(t, "000000000000000000ffffffffffffff")

	res := sampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, trace.TraceState{}),
		TraceID:       tid,
	})
	assert.Equal(t, attrs, res.Attributes)

	// On Drop the same intent should not propagate attributes.
	dropIntent := intent
	dropIntent.ThresholdValid = false
	dropSampler := Composite(&fixedIntent{intent: dropIntent, desc: "fixed"})
	res = dropSampler.ShouldSample(sdktrace.SamplingParameters{
		ParentContext: parentCtx(t, tid, trace.TraceState{}),
		TraceID:       tid,
	})
	assert.Equal(t, sdktrace.Drop, res.Decision)
	assert.Empty(t, res.Attributes)
}

func TestComposite_Description(t *testing.T) {
	s := Composite(&fixedIntent{desc: "Fixed{0.5}"})
	assert.Equal(t, "Composite{Fixed{0.5}}", s.Description())
}
