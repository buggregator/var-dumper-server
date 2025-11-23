package vardumper

import "time"

// DumpData represents parsed var-dump data for Jobs
type DumpData struct {
	Event      string                 `json:"event"`                 // Always "DUMP_RECEIVED"
	UUID       string                 `json:"uuid"`                  // Unique dump identifier
	ClientID   int                    `json:"client_id"`             // TCP connection ID
	RemoteAddr string                 `json:"remote_addr"`           // Client IP:port
	ReceivedAt time.Time              `json:"received_at"`           // Server timestamp
	Payload    string                 `json:"payload"`               // base64-encoded serialized PHP data
	Context    map[string]interface{} `json:"context"`               // Parsed context (if available)
	Error      *string                `json:"error,omitempty"`       // Parse error if any
}
