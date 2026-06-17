// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ConsistentRuleBased returns a Composable that dispatches to the first rule
// whose Predicate matches. If no rule matches, the intent of
// ConsistentAlwaysOff is returned.
//
// If kind is trace.SpanKindUnspecified the kind filter is disabled and every
// kind is eligible. Otherwise rules are only evaluated when the span kind
// matches.
func ConsistentRuleBased(kind trace.SpanKind, rules ...PredicatedSampler) Composable {
	return &ruleBasedComposable{
		kind:  kind,
		rules: rules,
	}
}

type ruleBasedComposable struct {
	kind  trace.SpanKind
	rules []PredicatedSampler
}

func (r *ruleBasedComposable) GetSamplingIntent(
	ctx context.Context,
	name string,
	kind trace.SpanKind,
	attrs []attribute.KeyValue,
	links []trace.Link,
) SamplingIntent {
	if r.kind != trace.SpanKindUnspecified && r.kind != kind {
		return SamplingIntent{ThresholdValid: false}
	}
	for _, rule := range r.rules {
		if rule.Predicate.SpanMatches(ctx, name, kind, attrs, links) {
			return rule.Sampler.GetSamplingIntent(ctx, name, kind, attrs, links)
		}
	}
	return SamplingIntent{ThresholdValid: false}
}

func (r *ruleBasedComposable) Description() string {
	var b strings.Builder
	_, _ = b.WriteString("ConsistentRuleBased{")
	if r.kind != trace.SpanKindUnspecified {
		_, _ = b.WriteString("kind=")
		_, _ = b.WriteString(r.kind.String())
		_, _ = b.WriteString(",")
	}
	_, _ = b.WriteString("rules=[")
	for i, rule := range r.rules {
		if i > 0 {
			_, _ = b.WriteString(",")
		}
		_, _ = b.WriteString(rule.Predicate.Description())
		_, _ = b.WriteString("->")
		_, _ = b.WriteString(rule.Sampler.Description())
	}
	_, _ = b.WriteString("]}")
	return b.String()
}
