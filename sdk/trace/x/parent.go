// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ConsistentParentBased returns a Composable that honors the parent's
// sampling state, per OTEP-250.
//
// Dispatch:
//   - No parent (root span) or invalid parent context: delegate to root.
//   - Parent tracestate has a valid "ot=th:": return that threshold, reliable.
//   - Parent's SampledFlag is set (no "ot=th:"): return threshold 0, unreliable.
//   - Parent's SampledFlag is unset (no "ot=th:"): return ThresholdValid=false.
func ConsistentParentBased(root Composable) Composable {
	return &parentBasedComposable{root: root}
}

type parentBasedComposable struct {
	root Composable
}

func (p *parentBasedComposable) GetSamplingIntent(
	ctx context.Context,
	name string,
	kind trace.SpanKind,
	attrs []attribute.KeyValue,
	links []trace.Link,
) SamplingIntent {
	psc := trace.SpanContextFromContext(ctx)
	if !psc.IsValid() {
		return p.root.GetSamplingIntent(ctx, name, kind, attrs, links)
	}

	otts := psc.TraceState().Get("ot")
	if otts != "" {
		if threshold, ok := tracestateThreshold(otts); ok {
			return SamplingIntent{
				Threshold:         threshold,
				ThresholdValid:    true,
				ThresholdReliable: true,
			}
		}
	}

	if psc.IsSampled() {
		return SamplingIntent{
			Threshold:         0,
			ThresholdValid:    true,
			ThresholdReliable: false,
		}
	}
	return SamplingIntent{ThresholdValid: false}
}

func (p *parentBasedComposable) Description() string {
	return "ConsistentParentBased{" + p.root.Description() + "}"
}
