package main

import (
	"log"
	"sync"

	"github.com/quic-go/webtransport-go"
)

// Hub maintains the set of active clients and message history.
// It handles client registration/unregistration and message broadcasting.
type Hub struct {
	sessions map[*Client]bool
	history  [][]byte
	mu       sync.RWMutex
}

// Global hub instance
var hub = Hub{
	sessions: make(map[*Client]bool),
	history:  make([][]byte, 0, MaxHistorySize),
}

// Register adds a new client to the hub and returns the Client instance
func (h *Hub) Register(session *webtransport.Session) *Client {
	h.mu.Lock()
	defer h.mu.Unlock()

	client := NewClient(session)
	h.sessions[client] = true
	log.Printf("Client %d registered (total: %d)", client.ID, len(h.sessions))
	return client
}

// Unregister removes a client from the hub
func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.sessions, c)
	log.Printf("Client %d unregistered (total: %d)", c.ID, len(h.sessions))
}

// GetHistory returns a thread-safe copy of the message history.
// New clients use this to catch up on previous updates.
func (h *Hub) GetHistory() [][]byte {
	h.mu.RLock()
	defer h.mu.RUnlock()

	dst := make([][]byte, len(h.history))
	copy(dst, h.history)
	return dst
}

// Broadcast sends a message to all connected clients EXCEPT the sender.
// Uses stream-per-message pattern for proper message boundaries.
// Each message gets its own stream that is opened, written to, and closed.
func (h *Hub) Broadcast(msg []byte, exclude *Client) {
	h.mu.Lock()

	// Store update with bounded history
	if len(h.history) >= MaxHistorySize {
		// Remove oldest 10% when limit reached
		trimCount := MaxHistorySize / 10
		h.history = h.history[trimCount:]
		log.Printf("Trimmed history, removed %d old entries", trimCount)
	}
	h.history = append(h.history, msg)

	// Copy targets to avoid holding lock during sends
	targets := make([]*Client, 0, len(h.sessions))
	for c := range h.sessions {
		if c != exclude {
			targets = append(targets, c)
		}
	}
	h.mu.Unlock()

	// Send to all targets using stream-per-message pattern
	for _, client := range targets {
		go sendBroadcastToClient(client, msg)
	}
}

// sendBroadcastToClient sends a message to a single client.
// Opens a new stream, writes the message, and closes the stream.
func sendBroadcastToClient(c *Client, data []byte) {
	stream, err := c.Session.OpenUniStream()
	if err != nil {
		log.Printf("Client %d: failed to open broadcast stream: %v", c.ID, err)
		return
	}
	defer stream.Close()

	if _, err := stream.Write(data); err != nil {
		log.Printf("Client %d: broadcast write failed: %v", c.ID, err)
	}
}
