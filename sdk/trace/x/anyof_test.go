// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestConsistentAnyOf_EmptyIsDrop(t *testing.T) {
	c := ConsistentAnyOf()
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.False(t, intent.ThresholdValid)
}

func TestConsistentAnyOf_MinThresholdWins(t *testing.T) {
	a := &fixedIntent{
		intent: SamplingIntent{Threshold: 0x80000000000000, ThresholdValid: true, ThresholdReliable: true},
		desc:   "0.5",
	}
	b := &fixedIntent{
		intent: SamplingIntent{Threshold: 0x10000000000000, ThresholdValid: true, ThresholdReliable: true},
		desc:   "0.9",
	}
	c := ConsistentAnyOf(a, b)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.True(t, intent.ThresholdValid)
	assert.True(t, intent.ThresholdReliable)
	assert.Equal(t, uint64(0x10000000000000), intent.Threshold)
}

func TestConsistentAnyOf_SkipsInvalid(t *testing.T) {
	off := ConsistentAlwaysOff()
	on := ConsistentAlwaysOn()
	c := ConsistentAnyOf(off, on)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.True(t, intent.ThresholdValid)
	assert.Equal(t, uint64(0), intent.Threshold)
}

func TestConsistentAnyOf_TieReliableWins(t *testing.T) {
	unreliable := &fixedIntent{
		intent: SamplingIntent{Threshold: 0x40, ThresholdValid: true, ThresholdReliable: false},
		desc:   "u",
	}
	reliable := &fixedIntent{
		intent: SamplingIntent{Threshold: 0x40, ThresholdValid: true, ThresholdReliable: true},
		desc:   "r",
	}
	c := ConsistentAnyOf(unreliable, reliable)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.True(t, intent.ThresholdReliable)
}

func TestConsistentAnyOf_AttributesMergeLastWriteWins(t *testing.T) {
	a := &fixedIntent{intent: SamplingIntent{
		Threshold: 0, ThresholdValid: true, ThresholdReliable: true,
		Attributes: []attribute.KeyValue{attribute.String("k", "first"), attribute.Int("only-a", 1)},
	}, desc: "a"}
	b := &fixedIntent{intent: SamplingIntent{
		Threshold: 0, ThresholdValid: true, ThresholdReliable: true,
		Attributes: []attribute.KeyValue{attribute.String("k", "second"), attribute.Int("only-b", 2)},
	}, desc: "b"}
	c := ConsistentAnyOf(a, b)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)

	keys := map[string]attribute.Value{}
	for _, kv := range intent.Attributes {
		keys[string(kv.Key)] = kv.Value
	}
	assert.Equal(t, "second", keys["k"].AsString())
	assert.Equal(t, int64(1), keys["only-a"].AsInt64())
	assert.Equal(t, int64(2), keys["only-b"].AsInt64())
}

func TestConsistentAnyOf_TracestateChainsInOrder(t *testing.T) {
	order := []string{}
	a := &fixedIntent{intent: SamplingIntent{
		Threshold: 0, ThresholdValid: true, ThresholdReliable: true,
		UpdateTracestate: func(s trace.TraceState, _ sdktrace.SamplingDecision) trace.TraceState {
			order = append(order, "a")
			updated, _ := s.Insert("a", "1")
			return updated
		},
	}, desc: "a"}
	b := &fixedIntent{intent: SamplingIntent{
		Threshold: 0, ThresholdValid: true, ThresholdReliable: true,
		UpdateTracestate: func(s trace.TraceState, _ sdktrace.SamplingDecision) trace.TraceState {
			order = append(order, "b")
			updated, _ := s.Insert("b", "2")
			return updated
		},
	}, desc: "b"}

	intent := ConsistentAnyOf(a, b).GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	res := intent.UpdateTracestate(trace.TraceState{}, sdktrace.RecordAndSample)
	assert.Equal(t, []string{"a", "b"}, order)
	assert.Equal(t, "1", res.Get("a"))
	assert.Equal(t, "2", res.Get("b"))
}

func TestConsistentAnyOf_Description(t *testing.T) {
	c := ConsistentAnyOf(ConsistentAlwaysOn(), ConsistentAlwaysOff())
	assert.Equal(t, "ConsistentAnyOf{ConsistentAlwaysOn,ConsistentAlwaysOff}", c.Description())
}
