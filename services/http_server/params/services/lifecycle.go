package services

import (
	"context"
	"fmt"
	"time"
)

type ContainerStartConfig struct {
	Concurrency int `json:"concurrency" mapstructure:"concurrency"`
}

// CleanupConfig applies independently to each cleanup phase. It does not
// inherit an HTTP request lifetime, so disconnects cannot interrupt rollback.
type CleanupConfig struct {
	ContainerConcurrency int `json:"container_concurrency" mapstructure:"container_concurrency"`
	LinkConcurrency      int `json:"link_concurrency" mapstructure:"link_concurrency"`
	TimeoutSeconds       int `json:"timeout_seconds" mapstructure:"timeout_seconds"`
}

func (c CleanupConfig) Normalized() (CleanupConfig, error) {
	if c.ContainerConcurrency < 0 || c.LinkConcurrency < 0 || c.TimeoutSeconds < 0 || c.TimeoutSeconds > 86400 {
		return c, fmt.Errorf("services.cleanup: concurrency must be positive and timeout_seconds must be 1..86400 (0 uses defaults)")
	}
	if c.ContainerConcurrency == 0 {
		c.ContainerConcurrency = 8
	}
	if c.LinkConcurrency == 0 {
		c.LinkConcurrency = 4
	}
	if c.TimeoutSeconds == 0 {
		c.TimeoutSeconds = 300
	}
	return c, nil
}

// NewContext returns a standalone, bounded lifecycle for one cleanup phase.
func (c CleanupConfig) NewContext() (context.Context, context.CancelFunc, error) {
	settings, err := c.Normalized()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(settings.TimeoutSeconds)*time.Second)
	return ctx, cancel, nil
}

func (c ContainerStartConfig) ConcurrencyLimit() (int, error) {
	if c.Concurrency == 0 {
		return 8, nil
	}
	if c.Concurrency < 1 {
		return 0, fmt.Errorf("services.container_start.concurrency must be positive (0 uses the default 8)")
	}
	return c.Concurrency, nil
}

// LinkSetupConfig keeps network setup independent from Docker startup limits.
type LinkSetupConfig struct {
	CreateConcurrency     int `json:"create_concurrency" mapstructure:"create_concurrency"`
	NamespaceConcurrency  int `json:"namespace_concurrency" mapstructure:"namespace_concurrency"`
	ParametersConcurrency int `json:"parameters_concurrency" mapstructure:"parameters_concurrency"`
}

func (c LinkSetupConfig) Normalized() (LinkSetupConfig, error) {
	if c.CreateConcurrency < 0 || c.NamespaceConcurrency < 0 || c.ParametersConcurrency < 0 {
		return c, fmt.Errorf("services.link_setup concurrency values must be positive (0 uses the default 4)")
	}
	if c.CreateConcurrency == 0 {
		c.CreateConcurrency = 4
	}
	if c.NamespaceConcurrency == 0 {
		c.NamespaceConcurrency = 4
	}
	if c.ParametersConcurrency == 0 {
		c.ParametersConcurrency = 4
	}
	return c, nil
}
