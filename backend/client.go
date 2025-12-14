package main

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/quic-go/webtransport-go"
)

var nextClientID int64

// Client represents a connected WebTransport session.
// Each client has a unique ID and maintains persistent streams for
// counter updates (one-way server-to-client communication).
type Client struct {
	Session       *webtransport.Session
	ID            int64
	counterStream *webtransport.SendStream
	counterOpen   bool
	streamMu      sync.Mutex
}

// NewClient creates a new client with a unique ID
func NewClient(session *webtransport.Session) *Client {
	return &Client{
		ID:      atomic.AddInt64(&nextClientID, 1),
		Session: session,
	}
}

// SendCounter sends a counter message on the persistent counter stream.
// The counter stream is kept open for continuous updates (unlike broadcasts
// which use stream-per-message for proper framing).
func (c *Client) SendCounter(msg []byte) error {
	c.streamMu.Lock()
	defer c.streamMu.Unlock()

	if !c.counterOpen {
		stream, err := c.Session.OpenUniStream()
		if err != nil {
			return fmt.Errorf("failed to open counter stream: %w", err)
		}
		c.counterStream = stream
		c.counterOpen = true
	}

	_, err := c.counterStream.Write(msg)
	return err
}

// Close closes all client streams
func (c *Client) Close() {
	c.streamMu.Lock()
	defer c.streamMu.Unlock()

	if c.counterOpen && c.counterStream != nil {
		c.counterStream.Close()
	}
}
