package vardumper

import (
	"bufio"
	"context"
	"net"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// handleConnection processes a single TCP connection from Var-Dumper client
func (p *Plugin) handleConnection(ctx context.Context, conn net.Conn, clientID int) {
	defer conn.Close()

	remoteAddr := conn.RemoteAddr().String()
	p.log.Debug("new connection",
		zap.Int("client_id", clientID),
		zap.String("remote_addr", remoteAddr),
	)

	// Read message until newline (Var-Dumper protocol terminator)
	reader := bufio.NewReader(conn)

	// Set initial read deadline
	if err := conn.SetReadDeadline(time.Now().Add(p.cfg.ReadTimeout)); err != nil {
		p.log.Error("failed to set read deadline", zap.Error(err))
		return
	}

	// Read with size limit
	message := make([]byte, 0, 4096)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if len(message) == 0 && len(line) == 0 {
				p.log.Error("read error",
					zap.Int("client_id", clientID),
					zap.Error(err),
				)
				return
			}
			// EOF without newline - process what we have
			message = append(message, line...)
			break
		}

		message = append(message, line...)

		// Check size limit
		if int64(len(message)) > p.cfg.MaxMessageSize {
			p.log.Error("message too large",
				zap.Int("client_id", clientID),
				zap.Int64("size", int64(len(message))),
				zap.Int64("max", p.cfg.MaxMessageSize),
			)
			errStr := "message exceeds maximum size"
			p.pushErrorDump(clientID, remoteAddr, &errStr)
			return
		}

		// Message complete (ends with newline)
		break
	}

	// Parse message
	payload, parsedContext, err := parseMessage(message)

	var dumpData *DumpData
	if err != nil {
		// Create error dump data
		errStr := err.Error()
		dumpData = &DumpData{
			Event:      "DUMP_RECEIVED",
			UUID:       uuid.NewString(),
			ClientID:   clientID,
			RemoteAddr: remoteAddr,
			ReceivedAt: time.Now(),
			Payload:    "", // Empty on error
			Context:    nil,
			Error:      &errStr,
		}
		p.log.Warn("parse error",
			zap.Int("client_id", clientID),
			zap.Error(err),
		)
	} else {
		dumpData = &DumpData{
			Event:      "DUMP_RECEIVED",
			UUID:       uuid.NewString(),
			ClientID:   clientID,
			RemoteAddr: remoteAddr,
			ReceivedAt: time.Now(),
			Payload:    payload,
			Context:    parsedContext,
			Error:      nil,
		}
	}

	// Push to Jobs
	if err := p.pushToJobs(dumpData); err != nil {
		p.log.Error("failed to push to jobs",
			zap.Int("client_id", clientID),
			zap.String("uuid", dumpData.UUID),
			zap.Error(err),
		)
		return
	}

	p.log.Debug("dump processed",
		zap.Int("client_id", clientID),
		zap.String("uuid", dumpData.UUID),
		zap.Int("payload_size", len(payload)),
	)
}

// pushErrorDump creates and pushes an error dump to Jobs
func (p *Plugin) pushErrorDump(clientID int, remoteAddr string, errStr *string) {
	dumpData := &DumpData{
		Event:      "DUMP_RECEIVED",
		UUID:       uuid.NewString(),
		ClientID:   clientID,
		RemoteAddr: remoteAddr,
		ReceivedAt: time.Now(),
		Payload:    "",
		Context:    nil,
		Error:      errStr,
	}

	if err := p.pushToJobs(dumpData); err != nil {
		p.log.Error("failed to push error dump to jobs",
			zap.Int("client_id", clientID),
			zap.Error(err),
		)
	}
}
