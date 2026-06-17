// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/trace"
)

func TestUpdatableProbability_InitialAndUpdate(t *testing.T) {
	u := UpdatableProbability(0.5)
	intent := u.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.Equal(t, uint64(0x80000000000000), intent.Threshold)

	u.Set(0.25)
	intent = u.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.Equal(t, uint64(0xc0000000000000), intent.Threshold)

	u.Set(0)
	intent = u.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.False(t, intent.ThresholdValid)
}

func TestUpdatableProbability_Description(t *testing.T) {
	u := UpdatableProbability(0.5)
	assert.Equal(t, "UpdatableProbability{ConsistentFixedThreshold{0.5}}", u.Description())
}

func TestUpdatableProbability_ConcurrentSetAndRead(t *testing.T) {
	u := UpdatableProbability(0.5)
	var wg sync.WaitGroup
	// Readers
	for range 8 {
		wg.Go(func() {
			for range 2000 {
				_ = u.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
			}
		})
	}
	// Writer cycling between probabilities.
	wg.Go(func() {
		probs := []float64{0.1, 0.5, 1, 0.01}
		for i := range 1000 {
			u.Set(probs[i%len(probs)])
		}
	})
	wg.Wait()
}
