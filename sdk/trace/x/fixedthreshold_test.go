// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"math"
	mrand "math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestConsistentFixedThreshold_Description(t *testing.T) {
	for _, tc := range []struct {
		prob float64
		want string
	}{
		{0.5, "ConsistentFixedThreshold{0.5}"},
		{1. / 3, "ConsistentFixedThreshold{0.3333333333333333}"},
		{1, "ConsistentFixedThreshold{1}"},
		{1.5, "ConsistentFixedThreshold{1}"},
		{0, "ConsistentAlwaysOff"},
		{-0.5, "ConsistentAlwaysOff"},
		{math.NaN(), "ConsistentAlwaysOff"},
	} {
		require.Equal(t, tc.want, ConsistentFixedThreshold(tc.prob).Description())
	}
}

func TestConsistentFixedThreshold_ProducesIntent(t *testing.T) {
	c := ConsistentFixedThreshold(0.5)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.True(t, intent.ThresholdValid)
	assert.True(t, intent.ThresholdReliable)
	assert.Equal(t, uint64(0x80000000000000), intent.Threshold)
}

// EquivalenceWithProbabilitySampler is the safety net for the no-refactor
// strategy: ProbabilitySampler and Composite(ConsistentFixedThreshold(p))
// must agree on the Drop/RecordAndSample decision for any TraceID at any
// probability we ship.
func TestConsistentFixedThreshold_EquivalenceWithProbabilitySampler(t *testing.T) {
	probs := []float64{0.001, 0.01, 0.1, 0.25, 0.5, 0.75, 0.9, 0.99}
	r := mrand.New(mrand.NewSource(1)) //nolint:gosec // deterministic seed for the test
	for _, p := range probs {
		ps := ProbabilitySampler(p)
		cs := Composite(ConsistentFixedThreshold(p))
		for range 1000 {
			var tid trace.TraceID
			_, _ = r.Read(tid[:])
			// Avoid the invalid all-zero TraceID; flip a low bit if needed.
			if !tid.IsValid() {
				tid[15] |= 1
			}
			parent := parentCtx(t, tid, trace.TraceState{})
			params := sdktrace.SamplingParameters{
				ParentContext: parent,
				TraceID:       tid,
			}
			psRes := ps.ShouldSample(params)
			csRes := cs.ShouldSample(params)
			require.Equal(t, psRes.Decision, csRes.Decision, "p=%g tid=%x", p, tid)
		}
	}
}
