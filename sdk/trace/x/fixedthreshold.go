// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ConsistentFixedThreshold is the Composable equivalent of ProbabilitySampler.
// Wrap with Composite to use it as an sdktrace.Sampler.
//
// Probabilities >= 1 always sample with reliable adjusted count 1.
// Probabilities <= 1/2^56 (or NaN) yield a non-probabilistic drop (the OTEP
// "null" threshold) — equivalent to ConsistentAlwaysOff.
func ConsistentFixedThreshold(probability float64) Composable {
	threshold, _, ok := thresholdForProbability(probability)
	if !ok {
		return ConsistentAlwaysOff()
	}
	descProb := probability
	if descProb > 1 {
		descProb = 1
	}
	return &fixedThresholdComposable{
		threshold:   threshold,
		description: fmt.Sprintf("ConsistentFixedThreshold{%g}", descProb),
	}
}

type fixedThresholdComposable struct {
	threshold   uint64
	description string
}

func (f *fixedThresholdComposable) GetSamplingIntent(
	context.Context, string, trace.SpanKind, []attribute.KeyValue, []trace.Link,
) SamplingIntent {
	return SamplingIntent{
		Threshold:         f.threshold,
		ThresholdValid:    true,
		ThresholdReliable: true,
	}
}

func (f *fixedThresholdComposable) Description() string { return f.description }
