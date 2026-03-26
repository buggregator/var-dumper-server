package vardumper

import (
	"context"
	"net"
	"sync"
	"sync/atomic"

	"github.com/roadrunner-server/endure/v2/dep"
	"github.com/roadrunner-server/errors"
	"go.uber.org/zap"
)

const (
	PluginName = "var-dumper"
)

// Logger interface for dependency injection
type Logger interface {
	NamedLogger(name string) *zap.Logger
}

// Configurer interface for configuration access
type Configurer interface {
	// UnmarshalKey takes a single key and unmarshal it into a Struct
	UnmarshalKey(name string, out any) error
	// Has checks if a config section exists
	Has(name string) bool
}

// Plugin is the Var-Dumper server plugin
type Plugin struct {
	mu  sync.RWMutex
	cfg *Config
	log *zap.Logger

	// Jobs plugin reference
	jobs Jobs

	// TCP server components
	listener     net.Listener
	serverCtx    context.Context
	cancelServer context.CancelFunc

	// Connection tracking
	clientCounter atomic.Int32
	activeConns   sync.WaitGroup
}

// Init initializes the plugin with configuration and logger
func (p *Plugin) Init(log Logger, cfg Configurer) error {
	const op = errors.Op("vardumper_plugin_init")

	// Check if plugin is enabled
	if !cfg.Has(PluginName) {
		return errors.E(op, errors.Disabled)
	}

	// Parse configuration
	err := cfg.UnmarshalKey(PluginName, &p.cfg)
	if err != nil {
		return errors.E(op, err)
	}

	// Initialize defaults
	if err := p.cfg.InitDefaults(); err != nil {
		return errors.E(op, err)
	}

	// Setup logger
	p.log = log.NamedLogger(PluginName)

	p.log.Info("Var-Dumper plugin initialized",
		zap.String("addr", p.cfg.Addr),
		zap.Int64("max_message_size", p.cfg.MaxMessageSize),
		zap.String("jobs_pipeline", p.cfg.Jobs.Pipeline),
	)

	return nil
}

// Serve starts the TCP server
func (p *Plugin) Serve() chan error {
	errCh := make(chan error, 2)

	p.mu.Lock()
	defer p.mu.Unlock()

	// Check if jobs plugin was collected
	if p.jobs == nil {
		errCh <- errors.E(errors.Op("vardumper_serve"), errors.Str("jobs plugin not available - ensure jobs plugin is enabled and loaded"))
		return errCh
	}

	// Create server context for graceful shutdown
	p.serverCtx, p.cancelServer = context.WithCancel(context.Background())

	// Create TCP listener
	var err error
	p.listener, err = net.Listen("tcp", p.cfg.Addr)
	if err != nil {
		errCh <- errors.E(errors.Op("vardumper_listen"), err)
		return errCh
	}

	p.log.Info("Var-Dumper TCP server started",
		zap.String("addr", p.cfg.Addr),
		zap.String("jobs_pipeline", p.cfg.Jobs.Pipeline),
	)

	// Start accept loop in goroutine
	go p.acceptLoop(errCh)

	return errCh
}

// acceptLoop handles incoming TCP connections
func (p *Plugin) acceptLoop(errCh chan error) {
	for {
		conn, err := p.listener.Accept()
		if err != nil {
			// Check if server is shutting down
			select {
			case <-p.serverCtx.Done():
				return
			default:
				p.log.Error("accept error", zap.Error(err))
				continue
			}
		}

		// Generate client ID
		clientID := int(p.clientCounter.Add(1))

		// Track active connection
		p.activeConns.Add(1)

		// Handle connection in goroutine
		go func(conn net.Conn, id int) {
			defer p.activeConns.Done()
			p.handleConnection(p.serverCtx, conn, id)
		}(conn, clientID)
	}
}

// Stop gracefully stops the plugin
func (p *Plugin) Stop(ctx context.Context) error {
	p.log.Info("stopping Var-Dumper plugin")

	doneCh := make(chan struct{}, 1)

	go func() {
		p.mu.Lock()
		defer p.mu.Unlock()

		// 1. Cancel server context (signal goroutines)
		if p.cancelServer != nil {
			p.cancelServer()
		}

		// 2. Close listener (stops accepting new connections)
		if p.listener != nil {
			_ = p.listener.Close()
		}

		// 3. Wait for active connections to finish
		p.activeConns.Wait()

		doneCh <- struct{}{}
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-doneCh:
		p.log.Info("Var-Dumper plugin stopped")
		return nil
	}
}

// Name returns plugin name for RoadRunner
func (p *Plugin) Name() string {
	return PluginName
}

// Collects declares dependencies on other plugins
func (p *Plugin) Collects() []*dep.In {
	return []*dep.In{
		dep.Fits(func(pp any) {
			// Collect Jobs plugin that implements Push method
			p.jobs = pp.(Jobs)
			p.log.Debug("collected jobs plugin")
		}, (*Jobs)(nil)),
	}
}

// pushToJobs sends dump data as job to Jobs plugin
func (p *Plugin) pushToJobs(dump *DumpData) error {
	const op = errors.Op("vardumper_push_to_jobs")

	if p.jobs == nil {
		return errors.E(op, errors.Str("jobs plugin not available - ensure jobs plugin is enabled and loaded before vardumper plugin"))
	}

	// Convert to jobs message
	msg, err := dumpToJobMessage(dump, &p.cfg.Jobs)
	if err != nil {
		return errors.E(op, err)
	}

	// Push directly to Jobs plugin
	err = p.jobs.Push(context.Background(), msg)
	if err != nil {
		return errors.E(op, err)
	}

	p.log.Debug("dump pushed to jobs",
		zap.String("uuid", dump.UUID),
		zap.String("pipeline", p.cfg.Jobs.Pipeline),
	)

	return nil
}
