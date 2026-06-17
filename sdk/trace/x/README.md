# Experimental Features

The Trace SDK contains features that have not yet stabilized in the OpenTelemetry specification.
These features are added to the OpenTelemetry Go Trace SDK prior to stabilization in the specification so that users can start experimenting with them and provide feedback.

These features may change in backwards incompatible ways as feedback is applied.
See the [Compatibility and Stability](#compatibility-and-stability) section for more information.

## Features

- [ProbabilitySampler](#probabilitysampler)
- [Composite Samplers (OTEP-250)](#composite-samplers-otep-250)

### ProbabilitySampler

`ProbabilitySampler` is a threshold-based sampler that conforms to the [OpenTelemetry specification's ProbabilitySampler](https://opentelemetry.io/docs/specs/otel/trace/sdk/#probabilitysampler).

It uses the least significant 56 bits of the trace ID (per [W3C Trace Context Level 2 Random Trace ID Flag](https://www.w3.org/TR/trace-context-2/#random-trace-id-flag)) for deterministic sampling decisions and propagates the sampling threshold via the `th` sub-key in the W3C `ot` tracestate vendor key.

#### Usage

```go
import (
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/x"
)

tp := sdktrace.NewTracerProvider(
	sdktrace.WithSampler(
		sdktrace.ParentBased(x.ProbabilitySampler(0.5)),
	),
)
```

### Composite Samplers (OTEP-250)

[OTEP-250](https://github.com/open-telemetry/opentelemetry-specification/blob/v1.55.0/oteps/trace/0250-Composite_Samplers.md) defines a `Composable` sampler framework that lets samplers be combined into trees while preserving consistent-probability semantics.
Samplers expose a `GetSamplingIntent` method; the outermost `Composite` resolves randomness once and writes the final `ot=th:` tracestate sub-key.

Provided composables:

- `ConsistentAlwaysOn` / `ConsistentAlwaysOff`
- `ConsistentFixedThreshold(p)` — the `Composable` equivalent of `ProbabilitySampler`
- `ConsistentParentBased(root)` — honors the parent's `ot=th:` or `SampledFlag`
- `ConsistentRuleBased(kind, OnMatch(pred, sampler)...)` — predicate-driven dispatch
- `ConsistentAnyOf(samplers...)` — samples if any child would (min-threshold)
- `ConsistentRateLimiting(delegate, targetSpansPerSec, opts...)` — raises the delegate's threshold to fit a budget
- `UpdatableProbability(initial)` — a `*UpdatableProbabilitySampler` whose probability can be replaced at runtime via `Set(p)`; intended for dynamic configuration sources like OpAMP

Predicate helpers: `AnySpan`, `IsRootSpan`, `HasLocalParent`, `HasRemoteParent`, `KindIs(SpanKind)`, plus `And`/`Or`/`Not` combinators.

#### Usage

```go
import (
    sdktrace "go.opentelemetry.io/otel/sdk/trace"
    "go.opentelemetry.io/otel/sdk/trace/x"
    "go.opentelemetry.io/otel/trace"
)

probability := x.UpdatableProbability(0.1)

tp := sdktrace.NewTracerProvider(
    sdktrace.WithSampler(x.Composite(
        x.ConsistentParentBased(
            x.ConsistentRuleBased(trace.SpanKindServer,
                x.OnMatch(x.AnySpan(), x.ConsistentAnyOf(
                    probability,
                    x.ConsistentRateLimiting(x.ConsistentAlwaysOn(), 1000),
                )),
            ),
        ),
    )),
)

// Later, in response to an OpAMP configuration message:
probability.Set(0.25)
```

## Compatibility and Stability

Experimental features do not fall within the scope of the OpenTelemetry Go versioning and stability [policy](../../../VERSIONING.md).
These features may be removed or modified in successive version releases, including patch versions.

When an experimental feature is promoted to a stable feature, a migration path will be included in the changelog entry of the release.
There is no guarantee that any environment variable feature flags that enabled the experimental feature will be supported by the stable version.
If they are supported, they may be accompanied with a deprecation notice stating a timeline for the removal of that support.
