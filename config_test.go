package vardumper

import (
	"testing"
	"time"
)

func TestInitDefaults_SetsAllDefaults(t *testing.T) {
	cfg := &Config{}
	cfg.Jobs.Pipeline = "test"

	if err := cfg.InitDefaults(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Addr != "127.0.0.1:9912" {
		t.Errorf("expected default addr 127.0.0.1:9912, got %s", cfg.Addr)
	}
	if cfg.ReadTimeout != 60*time.Second {
		t.Errorf("expected default read_timeout 60s, got %v", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 10*time.Second {
		t.Errorf("expected default write_timeout 10s, got %v", cfg.WriteTimeout)
	}
	if cfg.MaxMessageSize != 10*1024*1024 {
		t.Errorf("expected default max_message_size 10MB, got %d", cfg.MaxMessageSize)
	}
	if cfg.Jobs.Priority != 10 {
		t.Errorf("expected default priority 10, got %d", cfg.Jobs.Priority)
	}
}

func TestInitDefaults_PreservesUserValues(t *testing.T) {
	cfg := &Config{
		Addr:           "0.0.0.0:8080",
		ReadTimeout:    30 * time.Second,
		WriteTimeout:   5 * time.Second,
		MaxMessageSize: 5 * 1024 * 1024,
		Jobs:           JobsConfig{Pipeline: "dumps", Priority: 5},
	}

	if err := cfg.InitDefaults(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Addr != "0.0.0.0:8080" {
		t.Errorf("addr overwritten: %s", cfg.Addr)
	}
	if cfg.ReadTimeout != 30*time.Second {
		t.Errorf("read_timeout overwritten: %v", cfg.ReadTimeout)
	}
	if cfg.Jobs.Priority != 5 {
		t.Errorf("priority overwritten: %d", cfg.Jobs.Priority)
	}
}

func TestValidate_MissingPipeline(t *testing.T) {
	cfg := &Config{
		Addr: "127.0.0.1:9912",
		Jobs: JobsConfig{Pipeline: ""},
	}
	if err := cfg.validate(); err == nil {
		t.Error("expected validation error for empty pipeline")
	}
}

func TestValidate_NegativeMaxMessageSize(t *testing.T) {
	cfg := &Config{
		Addr:           "127.0.0.1:9912",
		MaxMessageSize: -1,
		Jobs:           JobsConfig{Pipeline: "test"},
	}
	if err := cfg.validate(); err == nil {
		t.Error("expected validation error for negative max_message_size")
	}
}

func TestValidate_ValidConfig(t *testing.T) {
	cfg := &Config{
		Addr: "127.0.0.1:9912",
		Jobs: JobsConfig{Pipeline: "test"},
	}
	if err := cfg.validate(); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
