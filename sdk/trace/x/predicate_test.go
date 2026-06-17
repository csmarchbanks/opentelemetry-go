// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otel/trace"
)

func TestPredicate_AnySpan(t *testing.T) {
	p := AnySpan()
	assert.True(t, p.SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))
	assert.Equal(t, "AnySpan", p.Description())
}

func TestPredicate_IsRootSpan(t *testing.T) {
	p := IsRootSpan()
	// No parent → root.
	assert.True(t, p.SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))

	tid := mustTraceID(t, "00000000000000000080000000000000")
	ctx := parentCtx(t, tid, trace.TraceState{})
	assert.False(t, p.SpanMatches(ctx, "", trace.SpanKindUnspecified, nil, nil))
}

func TestPredicate_LocalRemoteParent(t *testing.T) {
	tid := mustTraceID(t, "00000000000000000080000000000000")
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)

	localCtx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: tid, SpanID: spanID,
	}))
	remoteCtx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: tid, SpanID: spanID, Remote: true,
	}))

	assert.True(t, HasLocalParent().SpanMatches(localCtx, "", trace.SpanKindUnspecified, nil, nil))
	assert.False(t, HasLocalParent().SpanMatches(remoteCtx, "", trace.SpanKindUnspecified, nil, nil))
	assert.False(t, HasLocalParent().SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))

	assert.True(t, HasRemoteParent().SpanMatches(remoteCtx, "", trace.SpanKindUnspecified, nil, nil))
	assert.False(t, HasRemoteParent().SpanMatches(localCtx, "", trace.SpanKindUnspecified, nil, nil))
	assert.False(t, HasRemoteParent().SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))
}

func TestPredicate_KindIs(t *testing.T) {
	p := KindIs(trace.SpanKindServer)
	assert.True(t, p.SpanMatches(t.Context(), "", trace.SpanKindServer, nil, nil))
	assert.False(t, p.SpanMatches(t.Context(), "", trace.SpanKindClient, nil, nil))
	assert.Contains(t, p.Description(), "server")
}

func TestPredicate_Combinators(t *testing.T) {
	yes := AnySpan()
	no := Not(yes)

	assert.True(t, And().SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))
	assert.True(t, And(yes, yes).SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))
	assert.False(t, And(yes, no).SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))

	assert.False(t, Or().SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))
	assert.True(t, Or(no, yes).SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))
	assert.False(t, Or(no, no).SpanMatches(t.Context(), "", trace.SpanKindUnspecified, nil, nil))
}
