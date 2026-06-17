// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/trace"
)

func TestConsistentRuleBased_FirstMatchWins(t *testing.T) {
	first := &fixedIntent{
		intent: SamplingIntent{ThresholdValid: true, ThresholdReliable: true, Threshold: 0x10},
		desc:   "first",
	}
	second := &fixedIntent{
		intent: SamplingIntent{ThresholdValid: true, ThresholdReliable: true, Threshold: 0x20},
		desc:   "second",
	}

	c := ConsistentRuleBased(
		trace.SpanKindUnspecified,
		OnMatch(AnySpan(), first),
		OnMatch(AnySpan(), second),
	)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindServer, nil, nil)
	assert.Equal(t, uint64(0x10), intent.Threshold)
}

func TestConsistentRuleBased_NoMatchReturnsOff(t *testing.T) {
	never := Not(AnySpan())
	c := ConsistentRuleBased(
		trace.SpanKindUnspecified,
		OnMatch(never, ConsistentAlwaysOn()),
	)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindServer, nil, nil)
	assert.False(t, intent.ThresholdValid)
}

func TestConsistentRuleBased_KindFilter(t *testing.T) {
	on := ConsistentAlwaysOn()

	// Only Server-kind spans are eligible.
	c := ConsistentRuleBased(
		trace.SpanKindServer,
		OnMatch(AnySpan(), on),
	)

	server := c.GetSamplingIntent(t.Context(), "", trace.SpanKindServer, nil, nil)
	assert.True(t, server.ThresholdValid)

	client := c.GetSamplingIntent(t.Context(), "", trace.SpanKindClient, nil, nil)
	assert.False(t, client.ThresholdValid)
}

func TestConsistentRuleBased_Description(t *testing.T) {
	c := ConsistentRuleBased(
		trace.SpanKindServer,
		OnMatch(AnySpan(), ConsistentAlwaysOn()),
	)
	d := c.Description()
	assert.Contains(t, d, "ConsistentRuleBased")
	assert.Contains(t, d, "kind=server")
	assert.Contains(t, d, "AnySpan->ConsistentAlwaysOn")
}
