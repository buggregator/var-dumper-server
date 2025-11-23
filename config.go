package vardumper

import (
	"time"

	"github.com/roadrunner-server/errors"
)

// Config represents Var-Dumper server configuration
type Config struct {
	// TCP server address (default Symfony port 9912)
	Addr string `mapstructure:"addr"`
	// Connection read timeout
	ReadTimeout time.Duration `mapstructure:"read_timeout"`
	// Connection write timeout
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
	// Maximum dump size in bytes
	MaxMessageSize int64 `mapstructure:"max_message_size"`

	// Jobs integration
	Jobs JobsConfig `mapstructure:"jobs"`
}

// JobsConfig configures Jobs plugin integration
type JobsConfig struct {
	Pipeline string `mapstructure:"pipeline"` // Target pipeline in Jobs
	Priority int64  `mapstructure:"priority"` // Default priority for jobs
	Delay    int64  `mapstructure:"delay"`    // Default delay (0 = immediate)
	AutoAck  bool   `mapstructure:"auto_ack"` // Auto-acknowledge jobs
}

// InitDefaults sets default values for configuration
func (c *Config) InitDefaults() error {
	if c.Addr == "" {
		c.Addr = "127.0.0.1:9912"
	}

	if c.ReadTimeout == 0 {
		c.ReadTimeout = 60 * time.Second
	}

	if c.WriteTimeout == 0 {
		c.WriteTimeout = 10 * time.Second
	}

	if c.MaxMessageSize == 0 {
		c.MaxMessageSize = 10 * 1024 * 1024 // 10MB
	}

	// Jobs defaults
	if c.Jobs.Priority == 0 {
		c.Jobs.Priority = 10
	}

	return c.validate()
}

// validate checks configuration validity
func (c *Config) validate() error {
	const op = errors.Op("vardumper_config_validate")

	if c.Addr == "" {
		return errors.E(op, errors.Str("addr is required"))
	}

	if c.MaxMessageSize < 0 {
		return errors.E(op, errors.Str("max_message_size cannot be negative"))
	}

	if c.Jobs.Pipeline == "" {
		return errors.E(op, errors.Str("jobs.pipeline is required"))
	}

	return nil
}
