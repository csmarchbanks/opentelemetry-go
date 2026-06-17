// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x // import "go.opentelemetry.io/otel/sdk/trace/x"

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Predicate is a span matcher used by ConsistentRuleBased. Predicates MUST NOT
// inspect the parent SampledFlag or the low 56 bits of the trace ID.
type Predicate interface {
	SpanMatches(
		parentCtx context.Context,
		name string,
		kind trace.SpanKind,
		attributes []attribute.KeyValue,
		links []trace.Link,
	) bool
	Description() string
}

// PredicatedSampler pairs a Predicate with a Composable. ConsistentRuleBased
// walks an ordered list of these and dispatches to the first match.
type PredicatedSampler struct {
	Predicate Predicate
	Sampler   Composable
}

// OnMatch constructs a PredicatedSampler.
func OnMatch(p Predicate, c Composable) PredicatedSampler {
	return PredicatedSampler{Predicate: p, Sampler: c}
}

type predicateFunc struct {
	desc string
	fn   func(context.Context, string, trace.SpanKind, []attribute.KeyValue, []trace.Link) bool
}

func (p *predicateFunc) SpanMatches(
	ctx context.Context, name string, kind trace.SpanKind,
	attrs []attribute.KeyValue, links []trace.Link,
) bool {
	return p.fn(ctx, name, kind, attrs, links)
}

func (p *predicateFunc) Description() string { return p.desc }

// AnySpan returns a Predicate that matches every span.
func AnySpan() Predicate {
	return &predicateFunc{
		desc: "AnySpan",
		fn: func(context.Context, string, trace.SpanKind, []attribute.KeyValue, []trace.Link) bool {
			return true
		},
	}
}

// IsRootSpan returns a Predicate that matches spans with no parent or an
// invalid parent context.
func IsRootSpan() Predicate {
	return &predicateFunc{
		desc: "IsRootSpan",
		fn: func(ctx context.Context, _ string, _ trace.SpanKind, _ []attribute.KeyValue, _ []trace.Link) bool {
			return !trace.SpanContextFromContext(ctx).IsValid()
		},
	}
}

// HasLocalParent returns a Predicate that matches spans whose parent is
// in-process (not remote).
func HasLocalParent() Predicate {
	return &predicateFunc{
		desc: "HasLocalParent",
		fn: func(ctx context.Context, _ string, _ trace.SpanKind, _ []attribute.KeyValue, _ []trace.Link) bool {
			psc := trace.SpanContextFromContext(ctx)
			return psc.IsValid() && !psc.IsRemote()
		},
	}
}

// HasRemoteParent returns a Predicate that matches spans whose parent was
// extracted from an inbound carrier.
func HasRemoteParent() Predicate {
	return &predicateFunc{
		desc: "HasRemoteParent",
		fn: func(ctx context.Context, _ string, _ trace.SpanKind, _ []attribute.KeyValue, _ []trace.Link) bool {
			psc := trace.SpanContextFromContext(ctx)
			return psc.IsValid() && psc.IsRemote()
		},
	}
}

// KindIs returns a Predicate that matches spans of the given SpanKind.
func KindIs(kind trace.SpanKind) Predicate {
	return &predicateFunc{
		desc: "KindIs{" + kind.String() + "}",
		fn: func(_ context.Context, _ string, k trace.SpanKind, _ []attribute.KeyValue, _ []trace.Link) bool {
			return k == kind
		},
	}
}

// And returns a Predicate that matches when all the given Predicates match.
// With no arguments And matches every span.
func And(predicates ...Predicate) Predicate {
	return &predicateFunc{
		desc: combineDesc("And", predicates),
		fn: func(ctx context.Context, name string, kind trace.SpanKind, attrs []attribute.KeyValue, links []trace.Link) bool {
			for _, p := range predicates {
				if !p.SpanMatches(ctx, name, kind, attrs, links) {
					return false
				}
			}
			return true
		},
	}
}

// Or returns a Predicate that matches when any of the given Predicates match.
// With no arguments Or matches no span.
func Or(predicates ...Predicate) Predicate {
	return &predicateFunc{
		desc: combineDesc("Or", predicates),
		fn: func(ctx context.Context, name string, kind trace.SpanKind, attrs []attribute.KeyValue, links []trace.Link) bool {
			for _, p := range predicates {
				if p.SpanMatches(ctx, name, kind, attrs, links) {
					return true
				}
			}
			return false
		},
	}
}

// Not returns a Predicate that matches when the supplied Predicate does not.
func Not(p Predicate) Predicate {
	return &predicateFunc{
		desc: "Not{" + p.Description() + "}",
		fn: func(ctx context.Context, name string, kind trace.SpanKind, attrs []attribute.KeyValue, links []trace.Link) bool {
			return !p.SpanMatches(ctx, name, kind, attrs, links)
		},
	}
}

func combineDesc(op string, predicates []Predicate) string {
	var b strings.Builder
	_, _ = b.WriteString(op)
	_, _ = b.WriteString("{")
	for i, p := range predicates {
		if i > 0 {
			_, _ = b.WriteString(",")
		}
		_, _ = b.WriteString(p.Description())
	}
	_, _ = b.WriteString("}")
	return b.String()
}
