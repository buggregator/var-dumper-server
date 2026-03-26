package vardumper

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/roadrunner-server/api/v4/plugins/v4/jobs"
	"go.uber.org/zap"
)

type capturingJobs struct {
	messages []jobs.Message
}

func (c *capturingJobs) Push(_ context.Context, msg jobs.Message) error {
	c.messages = append(c.messages, msg)
	return nil
}

func newTestPlugin() (*Plugin, *capturingJobs) {
	log, _ := zap.NewDevelopment()
	capture := &capturingJobs{}
	cfg := &Config{
		Addr:           "127.0.0.1:0",
		ReadTimeout:    5 * time.Second,
		WriteTimeout:   5 * time.Second,
		MaxMessageSize: 1024 * 1024,
		Jobs:           JobsConfig{Pipeline: "test", Priority: 10},
	}
	p := &Plugin{
		cfg:  cfg,
		log:  log,
		jobs: capture,
	}
	return p, capture
}

func TestHandleConnection_ValidDump(t *testing.T) {
	p, capture := newTestPlugin()

	phpData := `a:1:{s:4:"test";s:5:"value";}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	// Create pipe to simulate connection
	server, client := net.Pipe()
	defer server.Close()

	done := make(chan struct{})
	go func() {
		p.serverCtx, p.cancelServer = context.WithCancel(context.Background())
		p.handleConnection(p.serverCtx, server, 1)
		close(done)
	}()

	// Write data
	client.Write([]byte(encoded + "\n"))
	client.Close()

	<-done

	if len(capture.messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(capture.messages))
	}

	var dump DumpData
	json.Unmarshal(capture.messages[0].Payload(), &dump)

	if dump.Event != "DUMP_RECEIVED" {
		t.Errorf("expected event DUMP_RECEIVED, got %s", dump.Event)
	}
	if dump.Payload != encoded {
		t.Errorf("expected payload %q, got %q", encoded, dump.Payload)
	}
	if dump.Error != nil {
		t.Errorf("expected no error, got %v", *dump.Error)
	}
	if dump.ClientID != 1 {
		t.Errorf("expected client_id 1, got %d", dump.ClientID)
	}
}

func TestHandleConnection_InvalidBase64(t *testing.T) {
	p, capture := newTestPlugin()

	server, client := net.Pipe()
	defer server.Close()

	done := make(chan struct{})
	go func() {
		p.serverCtx, p.cancelServer = context.WithCancel(context.Background())
		p.handleConnection(p.serverCtx, server, 2)
		close(done)
	}()

	client.Write([]byte("not-valid-base64!!!\n"))
	client.Close()

	<-done

	if len(capture.messages) != 1 {
		t.Fatalf("expected 1 message (error dump), got %d", len(capture.messages))
	}

	var dump DumpData
	json.Unmarshal(capture.messages[0].Payload(), &dump)

	if dump.Error == nil {
		t.Error("expected error in dump")
	}
	if dump.Payload != "" {
		t.Errorf("expected empty payload on error, got %q", dump.Payload)
	}
}

func TestHandleConnection_OversizedMessage(t *testing.T) {
	p, capture := newTestPlugin()
	p.cfg.MaxMessageSize = 50 // Very small limit

	phpData := `a:1:{s:4:"test";s:50:"this is a much longer value that exceeds the limit";}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	server, client := net.Pipe()
	defer server.Close()

	done := make(chan struct{})
	go func() {
		p.serverCtx, p.cancelServer = context.WithCancel(context.Background())
		p.handleConnection(p.serverCtx, server, 3)
		close(done)
	}()

	client.Write([]byte(encoded + "\n"))
	client.Close()

	<-done

	// Should push an error dump for oversized message
	if len(capture.messages) != 1 {
		t.Fatalf("expected 1 error message, got %d", len(capture.messages))
	}

	var dump DumpData
	json.Unmarshal(capture.messages[0].Payload(), &dump)
	if dump.Error == nil {
		t.Error("expected error for oversized message")
	}
}

func TestHandleConnection_EmptyConnection(t *testing.T) {
	p, capture := newTestPlugin()

	server, client := net.Pipe()
	defer server.Close()

	done := make(chan struct{})
	go func() {
		p.serverCtx, p.cancelServer = context.WithCancel(context.Background())
		p.handleConnection(p.serverCtx, server, 4)
		close(done)
	}()

	// Close immediately without sending data
	client.Close()

	<-done

	// No messages should be pushed (early return on read error with empty message)
	if len(capture.messages) != 0 {
		t.Errorf("expected 0 messages for empty connection, got %d", len(capture.messages))
	}
}

func TestHandleConnection_EOFWithoutNewline(t *testing.T) {
	p, capture := newTestPlugin()

	phpData := `a:0:{}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	server, client := net.Pipe()
	defer server.Close()

	done := make(chan struct{})
	go func() {
		p.serverCtx, p.cancelServer = context.WithCancel(context.Background())
		p.handleConnection(p.serverCtx, server, 5)
		close(done)
	}()

	// Send without trailing newline, then close
	client.Write([]byte(encoded))
	client.Close()

	<-done

	// Should still process the message
	if len(capture.messages) != 1 {
		t.Fatalf("expected 1 message for EOF without newline, got %d", len(capture.messages))
	}

	var dump DumpData
	json.Unmarshal(capture.messages[0].Payload(), &dump)
	if dump.Error != nil {
		t.Errorf("expected no error, got %v", *dump.Error)
	}
}
