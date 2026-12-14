package logger

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestLoggerFormatsAndLevels(t *testing.T) {
	var buf bytes.Buffer
	log := NewWithWriter(&buf, "warn", "json")
	log.Info("ignored info message")
	if buf.Len() != 0 {
		t.Fatalf("expected info log to be filtered at warn level, got %s", buf.String())
	}

	log.Warn("emitted warning", "component", "test")
	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("expected valid JSON log line, got error: %v", err)
	}
	if parsed["msg"] != "emitted warning" {
		t.Fatalf("unexpected msg field: %v", parsed["msg"])
	}
}
