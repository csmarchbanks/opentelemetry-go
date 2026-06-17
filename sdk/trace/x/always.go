// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ConsistentAlwaysOn returns a Composable that samples every span. Its
// threshold is 0 with reliable adjusted count 1.
func ConsistentAlwaysOn() Composable { return alwaysOnComposable{} }

type alwaysOnComposable struct{}

func (alwaysOnComposable) GetSamplingIntent(
	context.Context, string, trace.SpanKind, []attribute.KeyValue, []trace.Link,
) SamplingIntent {
	return SamplingIntent{
		Threshold:         0,
		ThresholdValid:    true,
		ThresholdReliable: true,
	}
}

func (alwaysOnComposable) Description() string { return "ConsistentAlwaysOn" }

// ConsistentAlwaysOff returns a Composable that drops every span, with a
// non-probabilistic (unreliable) threshold.
func ConsistentAlwaysOff() Composable { return alwaysOffComposable{} }

type alwaysOffComposable struct{}

func (alwaysOffComposable) GetSamplingIntent(
	context.Context, string, trace.SpanKind, []attribute.KeyValue, []trace.Link,
) SamplingIntent {
	return SamplingIntent{ThresholdValid: false}
}

func (alwaysOffComposable) Description() string { return "ConsistentAlwaysOff" }
