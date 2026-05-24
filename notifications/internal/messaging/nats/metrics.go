package nats

import "time"

func (c *Consumer) recordFetch(result string, startedAt time.Time) {
	if c.metrics == nil {
		return
	}

	c.metrics.ObserveNATSFetch(result, time.Since(startedAt))
}

func (c *Consumer) recordMessage(result string, startedAt time.Time) {
	if c.metrics == nil {
		return
	}

	c.metrics.ObserveNATSMessage(result, time.Since(startedAt))
}
