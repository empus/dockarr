package docker

import (
	"context"
	"fmt"

	"github.com/moby/moby/client"
)

// Start starts a stopped container.
func (c *Client) Start(ctx context.Context, id string) error {
	if _, err := c.api.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("start %s: %w", id, err)
	}
	return nil
}

// Stop stops a container, waiting for its configured stop timeout.
func (c *Client) Stop(ctx context.Context, id string) error {
	if _, err := c.api.ContainerStop(ctx, id, client.ContainerStopOptions{}); err != nil {
		return fmt.Errorf("stop %s: %w", id, err)
	}
	return nil
}

// Restart stops and starts a container.
func (c *Client) Restart(ctx context.Context, id string) error {
	if _, err := c.api.ContainerRestart(ctx, id, client.ContainerRestartOptions{}); err != nil {
		return fmt.Errorf("restart %s: %w", id, err)
	}
	return nil
}
