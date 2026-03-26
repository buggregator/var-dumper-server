package vardumper

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/roadrunner-server/api/v4/plugins/v4/jobs"
	"go.uber.org/zap"
)

type mockJobs struct {
	pushed []jobs.Message
	err    error
}

func (m *mockJobs) Push(_ context.Context, msg jobs.Message) error {
	if m.err != nil {
		return m.err
	}
	m.pushed = append(m.pushed, msg)
	return nil
}

func TestDumpToJobMessage_Success(t *testing.T) {
	dump := &DumpData{
		Event:      "DUMP_RECEIVED",
		UUID:       "dump-uuid-123",
		ClientID:   1,
		RemoteAddr: "127.0.0.1:12345",
		ReceivedAt: time.Now(),
		Payload:    "base64data",
		Context:    map[string]interface{}{"line_raw": "42"},
	}

	cfg := &JobsConfig{
		Pipeline: "vardumper-pipe",
		Priority: 5,
		Delay:    10,
		AutoAck:  true,
	}

	msg, err := dumpToJobMessage(dump, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if msg.Name() != "vardumper.dump" {
		t.Errorf("expected job name vardumper.dump, got %s", msg.Name())
	}
	if msg.Priority() != 5 {
		t.Errorf("expected priority 5, got %d", msg.Priority())
	}
	if msg.Delay() != 10 {
		t.Errorf("expected delay 10, got %d", msg.Delay())
	}
	if msg.AutoAck() != true {
		t.Error("expected auto_ack true")
	}
	if msg.GroupID() != "vardumper-pipe" {
		t.Errorf("expected group vardumper-pipe, got %s", msg.GroupID())
	}

	headers := msg.Headers()
	if v := headers["uuid"]; len(v) == 0 || v[0] != "dump-uuid-123" {
		t.Errorf("expected uuid header, got %v", v)
	}
	if v := headers["client_id"]; len(v) == 0 || v[0] != "1" {
		t.Errorf("expected client_id header '1', got %v", v)
	}
	if v := headers["payload_class"]; len(v) == 0 || v[0] != "vardumper:handler" {
		t.Errorf("expected payload_class header, got %v", v)
	}

	// Verify payload
	var decoded DumpData
	if err := json.Unmarshal(msg.Payload(), &decoded); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}
	if decoded.UUID != "dump-uuid-123" {
		t.Errorf("expected UUID in payload, got %s", decoded.UUID)
	}
	if decoded.Payload != "base64data" {
		t.Errorf("expected payload data, got %s", decoded.Payload)
	}
}

func TestDumpToJobMessage_UniqueIDs(t *testing.T) {
	dump := &DumpData{UUID: "test"}
	cfg := &JobsConfig{Pipeline: "test"}

	msg1, _ := dumpToJobMessage(dump, cfg)
	msg2, _ := dumpToJobMessage(dump, cfg)

	if msg1.ID() == msg2.ID() {
		t.Error("expected unique job IDs")
	}
}

func TestPushToJobs_Success(t *testing.T) {
	log, _ := zap.NewDevelopment()
	mock := &mockJobs{}
	p := &Plugin{
		jobs: mock,
		cfg:  &Config{Jobs: JobsConfig{Pipeline: "test", Priority: 10}},
		log:  log,
	}

	dump := &DumpData{UUID: "push-test", Payload: "data"}
	err := p.pushToJobs(dump)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(mock.pushed) != 1 {
		t.Fatalf("expected 1 push, got %d", len(mock.pushed))
	}
	if mock.pushed[0].Name() != "vardumper.dump" {
		t.Errorf("expected job name vardumper.dump, got %s", mock.pushed[0].Name())
	}
}

func TestPushToJobs_Error(t *testing.T) {
	log, _ := zap.NewDevelopment()
	mock := &mockJobs{err: errors.New("push failed")}
	p := &Plugin{
		jobs: mock,
		cfg:  &Config{Jobs: JobsConfig{Pipeline: "test", Priority: 10}},
		log:  log,
	}

	dump := &DumpData{UUID: "error-test"}
	err := p.pushToJobs(dump)
	if err == nil {
		t.Error("expected error, got nil")
	}
}

func TestPushToJobs_NilJobsPlugin(t *testing.T) {
	log, _ := zap.NewDevelopment()
	p := &Plugin{
		jobs: nil,
		cfg:  &Config{Jobs: JobsConfig{Pipeline: "test"}},
		log:  log,
	}

	dump := &DumpData{UUID: "nil-test"}
	err := p.pushToJobs(dump)
	if err == nil {
		t.Error("expected error for nil jobs plugin")
	}
}

func TestJobInterfaceMethods(t *testing.T) {
	job := &Job{
		Job:   "test.job",
		Ident: "job-123",
		Pld:   []byte(`{"key":"value"}`),
		Hdr:   map[string][]string{"h1": {"v1"}},
		Options: &JobOptions{
			Priority: 5,
			Pipeline: "pipe",
			Delay:    100,
			AutoAck:  true,
		},
	}

	if job.ID() != "job-123" {
		t.Errorf("ID() = %s, want job-123", job.ID())
	}
	if job.Name() != "test.job" {
		t.Errorf("Name() = %s, want test.job", job.Name())
	}
	if job.GroupID() != "pipe" {
		t.Errorf("GroupID() = %s, want pipe", job.GroupID())
	}
	if job.Priority() != 5 {
		t.Errorf("Priority() = %d, want 5", job.Priority())
	}
	if job.Delay() != 100 {
		t.Errorf("Delay() = %d, want 100", job.Delay())
	}
	if job.AutoAck() != true {
		t.Error("AutoAck() = false, want true")
	}
	if string(job.Payload()) != `{"key":"value"}` {
		t.Errorf("Payload() = %s", string(job.Payload()))
	}
	if job.Headers()["h1"][0] != "v1" {
		t.Error("Headers() missing h1")
	}
	if job.Offset() != 0 {
		t.Errorf("Offset() = %d", job.Offset())
	}
	if job.Partition() != 0 {
		t.Errorf("Partition() = %d", job.Partition())
	}
	if job.Topic() != "" {
		t.Errorf("Topic() = %s", job.Topic())
	}
	if job.Metadata() != "" {
		t.Errorf("Metadata() = %s", job.Metadata())
	}
}

func TestJobInterfaceMethods_NilOptions(t *testing.T) {
	job := &Job{Ident: "nil-opts"}

	if job.GroupID() != "" {
		t.Errorf("GroupID() should be empty, got %s", job.GroupID())
	}
	if job.Priority() != 10 {
		t.Errorf("Priority() should default to 10, got %d", job.Priority())
	}
	if job.Delay() != 0 {
		t.Errorf("Delay() should be 0, got %d", job.Delay())
	}
	if job.AutoAck() != false {
		t.Error("AutoAck() should be false")
	}
}

func TestJobUpdatePriority(t *testing.T) {
	job := &Job{Ident: "test"}
	job.UpdatePriority(42)

	if job.Options == nil {
		t.Fatal("Options should be created")
	}
	if job.Options.Priority != 42 {
		t.Errorf("expected priority 42, got %d", job.Options.Priority)
	}
}
