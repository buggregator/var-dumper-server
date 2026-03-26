package vardumper

import (
	"bytes"
	"encoding/base64"
	"strings"

	"github.com/roadrunner-server/errors"
)

// parseMessage parses raw TCP message from Symfony Var-Dumper client
// Format: base64_encode(serialize([Data, context])) + "\n"
func parseMessage(raw []byte) (string, map[string]interface{}, error) {
	const op = errors.Op("vardumper_parse_message")

	// Check for empty message
	if len(raw) == 0 {
		return "", nil, errors.E(op, errors.Str("empty message"))
	}

	// Strip trailing newline if present
	message := bytes.TrimRight(raw, "\n\r")

	// Strip any whitespace that may be embedded in the base64 payload
	cleaned := strings.NewReplacer("\r", "", "\n", "", " ", "", "\t", "").Replace(string(message))

	// Validate base64 encoding by attempting decode
	decoded, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		// Fallback: try without padding (some Symfony versions may omit it)
		decoded, err = base64.RawStdEncoding.DecodeString(cleaned)
		if err != nil {
			return "", nil, errors.E(op, errors.Errorf("invalid base64 encoding: %v", err))
		}
	}

	// Validate it looks like PHP serialized data
	// PHP serialized arrays start with "a:"
	if len(decoded) < 2 || decoded[0] != 'a' || decoded[1] != ':' {
		return "", nil, errors.E(op, errors.Str("invalid PHP serialized format: expected array"))
	}

	// Return the cleaned base64-encoded payload for PHP to deserialize
	// PHP will do: unserialize(base64_decode($payload))
	payload := cleaned

	// Extract basic context information (best-effort)
	context := extractBasicContext(decoded)

	return payload, context, nil
}

// extractBasicContext attempts to extract simple context values from PHP serialized data
// This is a best-effort extraction - complex objects will be handled by PHP
func extractBasicContext(data []byte) map[string]interface{} {
	context := make(map[string]interface{})

	// Try to extract timestamp if present
	// PHP serialized format for timestamp in context:
	// s:9:"timestamp";d:1234567890.123456;
	if idx := bytes.Index(data, []byte(`s:9:"timestamp";d:`)); idx != -1 {
		start := idx + 18 // length of s:9:"timestamp";d:
		end := bytes.IndexByte(data[start:], ';')
		if end > 0 {
			context["timestamp_raw"] = string(data[start : start+end])
		}
	}

	// Try to extract source file if present
	// s:4:"file";s:XX:"..."
	if idx := bytes.Index(data, []byte(`"file";s:`)); idx != -1 {
		// This is more complex due to string length prefix, skip for now
		// PHP will extract this properly
	}

	// Try to extract line number if present
	// s:4:"line";i:XX;
	if idx := bytes.Index(data, []byte(`"line";i:`)); idx != -1 {
		start := idx + 9
		end := bytes.IndexByte(data[start:], ';')
		if end > 0 {
			context["line_raw"] = string(data[start : start+end])
		}
	}

	if len(context) == 0 {
		return nil
	}
	return context
}
