// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"
	"sync/atomic"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// UpdatableProbabilitySampler is a Composable whose underlying probability
// can be replaced at runtime. It is intended to be used as a stable plug-in
// point for dynamic configuration sources (for example, OpAMP).
//
// The sampling path is lock-free: GetSamplingIntent loads the current
// Composable from an atomic pointer and delegates. Set rebuilds the
// underlying Composable and stores the new pointer.
type UpdatableProbabilitySampler struct {
	current atomic.Pointer[Composable]
}

// UpdatableProbability returns an UpdatableProbabilitySampler initialized to
// the given probability. Probability semantics match ConsistentFixedThreshold:
// probabilities >= 1 always sample; probabilities <= 1/2^56 drop.
func UpdatableProbability(initial float64) *UpdatableProbabilitySampler {
	u := &UpdatableProbabilitySampler{}
	u.Set(initial)
	return u
}

// Set replaces the underlying Composable with one configured for the given
// probability. Safe for concurrent use with GetSamplingIntent.
func (u *UpdatableProbabilitySampler) Set(probability float64) {
	next := ConsistentFixedThreshold(probability)
	u.current.Store(&next)
}

// GetSamplingIntent delegates to the current Composable.
func (u *UpdatableProbabilitySampler) GetSamplingIntent(
	ctx context.Context,
	name string,
	kind trace.SpanKind,
	attrs []attribute.KeyValue,
	links []trace.Link,
) SamplingIntent {
	c := *u.current.Load()
	return c.GetSamplingIntent(ctx, name, kind, attrs, links)
}

// Description delegates to the current Composable.
func (u *UpdatableProbabilitySampler) Description() string {
	c := *u.current.Load()
	return "UpdatableProbability{" + c.Description() + "}"
}
