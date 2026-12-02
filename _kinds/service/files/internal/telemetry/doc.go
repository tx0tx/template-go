// Package telemetry builds OpenTelemetry tracing and metrics providers that
// export over OTLP/HTTP. With no endpoint configured it exports nothing and
// costs nothing. It sets no global state: the providers are passed where used.
package telemetry
