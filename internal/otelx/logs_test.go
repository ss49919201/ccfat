package otelx

import (
	"context"
	"os"
	"testing"
)

func TestSetupLogsSchemaMerge(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "https://otlp.mackerelio.com:4318/v1/logs")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Mackerel-Api-Key=dummy")
	shutdown, err := SetupLogs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = os.Stderr
}
