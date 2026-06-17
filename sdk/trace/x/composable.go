// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"
	"encoding/binary"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Composable is implemented by samplers that participate in OTEP-250
// composite sampling. The threshold returned by GetSamplingIntent MUST NOT
// depend on parent SampledFlag or trace-id randomness; randomness is resolved
// only by the top-level Composite bridge.
//
// See https://github.com/open-telemetry/opentelemetry-specification/blob/v1.55.0/oteps/trace/0250-Composite_Samplers.md
type Composable interface {
	// GetSamplingIntent returns this sampler's intent. TraceID is intentionally
	// not provided; only the outermost Composite consumes randomness.
	GetSamplingIntent(
		parentCtx context.Context,
		name string,
		kind trace.SpanKind,
		attributes []attribute.KeyValue,
		links []trace.Link,
	) SamplingIntent

	// Description returns a human-readable description of the sampler.
	Description() string
}

// SamplingIntent is a Composable sampler's interim decision.
//
// Composite combines intents and consumes randomness once at the root.
type SamplingIntent struct {
	// Threshold is the rejection threshold in [0, 2^56). A span is sampled iff
	// the 56-bit randomness R is >= Threshold.
	Threshold uint64

	// ThresholdValid is false to represent the OTEP "null" threshold — a
	// non-probabilistic DROP. When false, Threshold's value is ignored.
	ThresholdValid bool

	// ThresholdReliable indicates whether 1/p computed from Threshold is a
	// usable adjusted count for downstream span-to-metrics processing. It is
	// false when the threshold was inferred (for example from a parent's
	// SampledFlag alone).
	ThresholdReliable bool

	// Attributes are applied to the span on a positive SamplingDecision. Optional.
	Attributes []attribute.KeyValue

	// UpdateTracestate, if non-nil, transforms the tracestate before the
	// Composite bridge writes the "ot=th:" sub-key. Inner samplers MUST NOT
	// add or modify "ot=th:" themselves — that is owned by the bridge.
	UpdateTracestate func(parent trace.TraceState, d sdktrace.SamplingDecision) trace.TraceState
}

// Composite wraps a Composable as a standard sdktrace.Sampler. Only the
// outermost Composite reads parent randomness and sets or clears the
// "ot=th:" tracestate sub-key. Nested Composables are queried via
// GetSamplingIntent only.
func Composite(c Composable) sdktrace.Sampler {
	return &compositeSampler{root: c}
}

type compositeSampler struct {
	root Composable
}

// ShouldSample implements sdktrace.Sampler.
func (cs *compositeSampler) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	intent := cs.root.GetSamplingIntent(p.ParentContext, p.Name, p.Kind, p.Attributes, p.Links)

	parentState := trace.SpanContextFromContext(p.ParentContext).TraceState()
	existingOtts := parentState.Get("ot")

	// Non-probabilistic drop: clear ot=th: and return Drop with the parent state.
	if !intent.ThresholdValid {
		return buildResult(parentState, existingOtts, intent, sdktrace.Drop)
	}

	randomness, hasRandomness := uint64(0), false
	if existingOtts != "" {
		randomness, hasRandomness = tracestateRandomness(existingOtts)
	}
	if !hasRandomness {
		randomness = binary.BigEndian.Uint64(p.TraceID[8:16]) & randomnessMask
	}

	decision := sdktrace.Drop
	if randomness >= intent.Threshold {
		decision = sdktrace.RecordAndSample
	}

	return buildResult(parentState, existingOtts, intent, decision)
}

// Description implements sdktrace.Sampler.
func (cs *compositeSampler) Description() string {
	return "Composite{" + cs.root.Description() + "}"
}

// buildResult assembles the final SamplingResult from the intent and the
// chosen decision: applies the intent's UpdateTracestate, then writes or
// strips "ot=th:" based on the decision and ThresholdReliable.
func buildResult(
	parentState trace.TraceState,
	existingOtts string,
	intent SamplingIntent,
	decision sdktrace.SamplingDecision,
) sdktrace.SamplingResult {
	state := parentState
	if intent.UpdateTracestate != nil {
		state = intent.UpdateTracestate(parentState, decision)
		existingOtts = state.Get("ot")
	}

	var newOtts string
	switch {
	case decision == sdktrace.Drop, !intent.ThresholdReliable, !intent.ThresholdValid:
		newOtts = deleteThFromOtts(existingOtts)
	default:
		newOtts = insertOrUpdateTraceStateThKeyValue(existingOtts, encodeThreshold(intent.Threshold))
	}

	if newOtts != existingOtts {
		state = writeOtts(state, newOtts)
	}

	res := sdktrace.SamplingResult{
		Decision:   decision,
		Tracestate: state,
	}
	if decision != sdktrace.Drop {
		res.Attributes = intent.Attributes
	}
	return res
}

// writeOtts replaces (or deletes) the "ot" entry on the supplied tracestate.
func writeOtts(state trace.TraceState, newOtts string) trace.TraceState {
	if newOtts == "" {
		return state.Delete("ot")
	}
	updated, err := state.Insert("ot", newOtts)
	if err != nil {
		otel.Handle(fmt.Errorf("could not update tracestate: %w", err))
		return state
	}
	return updated
}
