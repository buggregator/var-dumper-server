package vardumper

import (
	"encoding/base64"
	"testing"
)

func TestParseMessage_ValidPHPSerialized(t *testing.T) {
	// PHP serialized array: a:1:{s:4:"test";s:5:"value";}
	phpData := `a:1:{s:4:"test";s:5:"value";}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	payload, ctx, err := parseMessage([]byte(encoded + "\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if payload != encoded {
		t.Errorf("expected payload %q, got %q", encoded, payload)
	}

	// No context keys expected from this simple data
	if ctx != nil {
		t.Errorf("expected nil context for data without timestamp/line, got %v", ctx)
	}
}

func TestParseMessage_EmptyMessage(t *testing.T) {
	_, _, err := parseMessage([]byte{})
	if err == nil {
		t.Error("expected error for empty message")
	}
}

func TestParseMessage_InvalidBase64(t *testing.T) {
	_, _, err := parseMessage([]byte("not-valid-base64!!!"))
	if err == nil {
		t.Error("expected error for invalid base64")
	}
}

func TestParseMessage_NotPHPArray(t *testing.T) {
	// Valid base64 but not PHP serialized array
	encoded := base64.StdEncoding.EncodeToString([]byte("just a string"))
	_, _, err := parseMessage([]byte(encoded))
	if err == nil {
		t.Error("expected error for non-PHP-array data")
	}
}

func TestParseMessage_StripsTrailingNewline(t *testing.T) {
	phpData := `a:0:{}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	// With \r\n
	payload, _, err := parseMessage([]byte(encoded + "\r\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if payload != encoded {
		t.Errorf("expected cleaned payload %q, got %q", encoded, payload)
	}
}

func TestParseMessage_Base64WithWhitespace(t *testing.T) {
	phpData := `a:0:{}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	// Insert spaces and tabs
	withSpaces := encoded[:2] + " " + encoded[2:4] + "\t" + encoded[4:]

	payload, _, err := parseMessage([]byte(withSpaces + "\n"))
	if err != nil {
		t.Fatalf("unexpected error with whitespace in base64: %v", err)
	}
	if payload != encoded {
		t.Errorf("expected cleaned payload %q, got %q", encoded, payload)
	}
}

func TestParseMessage_Base64WithoutPadding(t *testing.T) {
	// a:0:{} encodes to YTowOnt9 (no padding needed)
	// a:1:{s:1:"a";s:1:"b";} needs padding
	phpData := `a:1:{s:1:"a";s:1:"b";}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))
	// Strip padding
	noPadding := encoded
	for len(noPadding) > 0 && noPadding[len(noPadding)-1] == '=' {
		noPadding = noPadding[:len(noPadding)-1]
	}

	// Should still decode via fallback
	_, _, err := parseMessage([]byte(noPadding + "\n"))
	if err != nil {
		t.Fatalf("expected fallback to handle unpadded base64: %v", err)
	}
}

func TestParseMessage_WithTimestampContext(t *testing.T) {
	// PHP serialized data containing timestamp
	phpData := `a:2:{s:4:"data";s:4:"test";s:9:"timestamp";d:1234567890.123456;}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	_, ctx, err := parseMessage([]byte(encoded + "\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx == nil {
		t.Fatal("expected non-nil context with timestamp")
	}
	if v, ok := ctx["timestamp_raw"]; !ok || v != "1234567890.123456" {
		t.Errorf("expected timestamp_raw 1234567890.123456, got %v", v)
	}
}

func TestParseMessage_WithLineContext(t *testing.T) {
	phpData := `a:1:{s:4:"line";i:42;}`
	encoded := base64.StdEncoding.EncodeToString([]byte(phpData))

	_, ctx, err := parseMessage([]byte(encoded + "\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx == nil {
		t.Fatal("expected non-nil context with line")
	}
	if v, ok := ctx["line_raw"]; !ok || v != "42" {
		t.Errorf("expected line_raw 42, got %v", v)
	}
}

func TestExtractBasicContext_NoContextFields(t *testing.T) {
	data := []byte(`a:1:{s:4:"data";s:5:"hello";}`)
	ctx := extractBasicContext(data)
	if ctx != nil {
		t.Errorf("expected nil for data without context fields, got %v", ctx)
	}
}

func TestExtractBasicContext_BothFields(t *testing.T) {
	data := []byte(`a:2:{s:9:"timestamp";d:1700000000.5;s:4:"line";i:100;}`)
	ctx := extractBasicContext(data)

	if ctx == nil {
		t.Fatal("expected non-nil context")
	}
	if v := ctx["timestamp_raw"]; v != "1700000000.5" {
		t.Errorf("expected timestamp_raw 1700000000.5, got %v", v)
	}
	if v := ctx["line_raw"]; v != "100" {
		t.Errorf("expected line_raw 100, got %v", v)
	}
}
