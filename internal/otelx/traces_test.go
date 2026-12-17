package otelx

import (
	"context"
	"testing"
)

func TestSetupTracesSchemaMerge(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "https://otlp-vaxila.mackerelio.com/v1/traces")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Accept=*/*,Mackerel-Api-Key=dummy")
	shutdown, err := SetupTraces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
