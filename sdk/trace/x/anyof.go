// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// ConsistentAnyOf returns a Composable that samples if any of the supplied
// Composables would. The combined threshold is the lexicographic minimum of
// the delegates' valid thresholds (more permissive wins). With no delegates
// the result is equivalent to ConsistentAlwaysOff.
//
// Attributes are merged (last write wins on key conflict). UpdateTracestate
// chains are run in argument order. Order does not affect the combined
// threshold.
func ConsistentAnyOf(samplers ...Composable) Composable {
	return &anyOfComposable{samplers: samplers}
}

type anyOfComposable struct {
	samplers []Composable
}

func (a *anyOfComposable) GetSamplingIntent(
	ctx context.Context,
	name string,
	kind trace.SpanKind,
	attrs []attribute.KeyValue,
	links []trace.Link,
) SamplingIntent {
	intents := make([]SamplingIntent, 0, len(a.samplers))
	for _, s := range a.samplers {
		intents = append(intents, s.GetSamplingIntent(ctx, name, kind, attrs, links))
	}

	out := SamplingIntent{ThresholdValid: false}
	for _, intent := range intents {
		if !intent.ThresholdValid {
			continue
		}
		if !out.ThresholdValid || intent.Threshold < out.Threshold {
			out.Threshold = intent.Threshold
			out.ThresholdValid = true
			out.ThresholdReliable = intent.ThresholdReliable
		} else if intent.Threshold == out.Threshold && intent.ThresholdReliable {
			// Tie on threshold: reliable beats unreliable.
			out.ThresholdReliable = true
		}
	}

	out.Attributes = mergeAttributes(intents)
	out.UpdateTracestate = chainTracestate(intents)
	return out
}

func (a *anyOfComposable) Description() string {
	var b strings.Builder
	_, _ = b.WriteString("ConsistentAnyOf{")
	for i, s := range a.samplers {
		if i > 0 {
			_, _ = b.WriteString(",")
		}
		_, _ = b.WriteString(s.Description())
	}
	_, _ = b.WriteString("}")
	return b.String()
}

func mergeAttributes(intents []SamplingIntent) []attribute.KeyValue {
	total := 0
	for _, intent := range intents {
		total += len(intent.Attributes)
	}
	if total == 0 {
		return nil
	}
	// Last write wins on key conflict.
	merged := make([]attribute.KeyValue, 0, total)
	for _, intent := range intents {
		for _, kv := range intent.Attributes {
			replaced := false
			for i, existing := range merged {
				if existing.Key == kv.Key {
					merged[i] = kv
					replaced = true
					break
				}
			}
			if !replaced {
				merged = append(merged, kv)
			}
		}
	}
	return merged
}

func chainTracestate(intents []SamplingIntent) func(trace.TraceState, sdktrace.SamplingDecision) trace.TraceState {
	hasUpdater := false
	for _, intent := range intents {
		if intent.UpdateTracestate != nil {
			hasUpdater = true
			break
		}
	}
	if !hasUpdater {
		return nil
	}
	return func(state trace.TraceState, d sdktrace.SamplingDecision) trace.TraceState {
		for _, intent := range intents {
			if intent.UpdateTracestate != nil {
				state = intent.UpdateTracestate(state, d)
			}
		}
		return state
	}
}
