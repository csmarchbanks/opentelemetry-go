// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ConsistentRateLimiting returns a Composable that wraps a delegate and
// ratchets its threshold up if the delegate's effective sample rate exceeds
// targetSpansPerSec. The current sample rate is estimated with exponential
// smoothing of inter-call intervals.
//
// If the delegate's threshold already keeps the rate within budget the
// returned threshold is unchanged.
//
// targetSpansPerSec <= 0 disables sampling entirely (equivalent to
// ConsistentAlwaysOff).
func ConsistentRateLimiting(delegate Composable, targetSpansPerSec float64, opts ...RateLimitingOption) Composable {
	cfg := rateLimitingConfig{
		adaptation: 30 * time.Second,
		clock:      time.Now,
	}
	for _, opt := range opts {
		opt.apply(&cfg)
	}
	return &rateLimitingComposable{
		delegate: delegate,
		target:   targetSpansPerSec,
		cfg:      cfg,
	}
}

// RateLimitingOption configures a ConsistentRateLimiting sampler.
type RateLimitingOption interface{ apply(*rateLimitingConfig) }

type rateLimitingConfig struct {
	adaptation time.Duration
	clock      func() time.Time
}

type rateLimitingOptionFn func(*rateLimitingConfig)

func (f rateLimitingOptionFn) apply(c *rateLimitingConfig) { f(c) }

// WithRateLimitingAdaptation sets the time constant of the exponential
// smoothing used to estimate the current sample rate. Defaults to 30s.
func WithRateLimitingAdaptation(d time.Duration) RateLimitingOption {
	return rateLimitingOptionFn(func(c *rateLimitingConfig) { c.adaptation = d })
}

// WithRateLimitingClock injects a clock; intended for tests.
func WithRateLimitingClock(clock func() time.Time) RateLimitingOption {
	return rateLimitingOptionFn(func(c *rateLimitingConfig) { c.clock = clock })
}

type rateLimitingComposable struct {
	delegate Composable
	target   float64
	cfg      rateLimitingConfig

	mu               sync.Mutex
	smoothedInterval float64
	lastT            time.Time
}

func (r *rateLimitingComposable) GetSamplingIntent(
	ctx context.Context,
	name string,
	kind trace.SpanKind,
	attrs []attribute.KeyValue,
	links []trace.Link,
) SamplingIntent {
	if r.target <= 0 {
		return SamplingIntent{ThresholdValid: false}
	}
	intent := r.delegate.GetSamplingIntent(ctx, name, kind, attrs, links)
	if !intent.ThresholdValid {
		return intent
	}
	limit := r.thresholdForBudget(r.cfg.clock())
	if limit > intent.Threshold {
		intent.Threshold = limit
	}
	return intent
}

// thresholdForBudget updates the smoothed call-interval and returns the
// threshold that would clamp the effective rate to r.target. Returns 0 if no
// limiting is needed at this point.
func (r *rateLimitingComposable) thresholdForBudget(now time.Time) uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.lastT.IsZero() {
		r.lastT = now
		r.smoothedInterval = 1.0 / r.target
		return 0
	}
	elapsed := now.Sub(r.lastT).Seconds()
	r.lastT = now
	if elapsed < 0 {
		elapsed = 0
	}
	adapt := r.cfg.adaptation.Seconds()
	if adapt <= 0 {
		adapt = 1
	}
	alpha := 1 - math.Exp(-elapsed/adapt)
	r.smoothedInterval = alpha*elapsed + (1-alpha)*r.smoothedInterval

	if r.smoothedInterval <= 0 {
		return maxAdjustedCount - 1 // smoothing degenerate: clamp hard
	}
	currentRate := 1.0 / r.smoothedInterval
	if currentRate <= r.target {
		return 0
	}
	p := r.target / currentRate
	threshold, _, ok := thresholdForProbability(p)
	if !ok {
		return maxAdjustedCount - 1
	}
	return threshold
}

func (r *rateLimitingComposable) Description() string {
	return fmt.Sprintf("ConsistentRateLimiting{target=%g/s,delegate=%s}", r.target, r.delegate.Description())
}
