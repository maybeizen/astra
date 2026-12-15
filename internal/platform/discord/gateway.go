package discord

import (
	"context"

	"github.com/maybeizen/astra/internal/apperr"
)

// OpenGateway opens the Discord gateway connection with the provided context.
func (c *DisgoClient) OpenGateway(ctx context.Context) error {
	if err := c.handle.OpenGateway(ctx); err != nil {
		return apperr.Wrap(apperr.CategoryExternalAPI, "open discord gateway", err)
	}
	c.logger.InfoContext(ctx, "discord gateway connected")
	return nil
}

// Close gracefully closes the Discord gateway and REST client within the context deadline.
func (c *DisgoClient) Close(ctx context.Context) {
	c.logger.InfoContext(ctx, "closing discord client")
	c.handle.Close(ctx)
}
