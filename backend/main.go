package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
)

// Message type constants for wire protocol
const (
	MsgTypeCounter   byte = 0x01
	MsgTypeYjsUpdate byte = 0x02
)

// Configuration constants
const (
	defaultPort        = "4433"
	counterInterval    = 1 * time.Second
	maxHistorySize     = 1000 // Limit history to prevent unbounded growth
	maxIncomingStreams = 10000
)

var nextClientID int64

// Client represents a connected WebTransport session
type Client struct {
	session         *webtransport.Session
	id              int64
	counterStream   *webtransport.SendStream // Persistent stream for counter
	broadcastStream *webtransport.SendStream // Persistent stream for broadcasts
	counterOpen     bool
	broadcastOpen   bool
	streamMu        sync.Mutex
}

// SendBroadcast sends a message on the persistent broadcast stream
func (c *Client) SendBroadcast(msg []byte) error {
	c.streamMu.Lock()
	defer c.streamMu.Unlock()

	if !c.broadcastOpen {
		stream, err := c.session.OpenUniStream()
		if err != nil {
			return fmt.Errorf("failed to open broadcast stream: %w", err)
		}
		c.broadcastStream = stream
		c.broadcastOpen = true
	}

	_, err := c.broadcastStream.Write(msg)
	return err
}

// SendCounter sends a counter message on the persistent counter stream
func (c *Client) SendCounter(msg []byte) error {
	c.streamMu.Lock()
	defer c.streamMu.Unlock()

	if !c.counterOpen {
		stream, err := c.session.OpenUniStream()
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

	if c.counterOpen {
		c.counterStream.Close()
	}
	if c.broadcastOpen {
		c.broadcastStream.Close()
	}
}

func main() {
	// Get port from environment or use default
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	certFile, keyFile, err := generateCert()
	if err != nil {
		log.Fatalf("Failed to generate certificate: %v", err)
	}

	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Fatalf("Failed to load certificate: %v", err)
	}

	hash := sha256.Sum256(cert.Certificate[0])
	certHash := hex.EncodeToString(hash[:])
	log.Printf("Certificate hash: %s", certHash)

	wt := webtransport.Server{
		H3: http3.Server{
			Addr: ":" + port,
		},
		CheckOrigin: func(r *http.Request) bool {
			return true // Allow all origins for development
		},
	}

	http.HandleFunc("/cert-hash", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{"hash": certHash}); err != nil {
			log.Printf("Failed to encode cert hash: %v", err)
		}
	})

	http.HandleFunc("/counter", func(w http.ResponseWriter, r *http.Request) {
		session, err := wt.Upgrade(w, r)
		if err != nil {
			log.Printf("WebTransport upgrade failed: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		go handleSession(session)
	})

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
	}

	wt.H3.TLSConfig = tlsConfig
	wt.H3.QUICConfig = &quic.Config{
		MaxIncomingStreams:    maxIncomingStreams,
		MaxIncomingUniStreams: maxIncomingStreams,
	}

	// Graceful shutdown handling
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("Shutting down gracefully...")
		cancel()
		wt.Close()
	}()

	log.Printf("Listening on :%s (QUIC)", port)

	// Start TCP server for HTTPS requests (required for fetch /cert-hash)
	go func() {
		log.Printf("Listening on :%s (TCP/HTTPS)", port)
		if err := http.ListenAndServeTLS(":"+port, certFile, keyFile, nil); err != nil {
			if ctx.Err() == nil { // Only log if not shutting down
				log.Printf("TCP server error: %v", err)
			}
		}
	}()

	// WebTransport requires HTTP/3 (QUIC), which mandates TLS.
	if err := wt.ListenAndServe(); err != nil {
		if ctx.Err() == nil { // Only log if not shutting down
			log.Fatalf("QUIC server error: %v", err)
		}
	}
}

// Hub maintains the set of active clients and message history
type Hub struct {
	sessions map[*Client]bool
	history  [][]byte
	mu       sync.RWMutex
}

var hub = Hub{
	sessions: make(map[*Client]bool),
	history:  make([][]byte, 0, maxHistorySize),
}

// Register adds a new client to the hub
func (h *Hub) Register(s *webtransport.Session) *Client {
	h.mu.Lock()
	defer h.mu.Unlock()

	newID := atomic.AddInt64(&nextClientID, 1)
	client := &Client{
		id:      newID,
		session: s,
	}

	h.sessions[client] = true
	log.Printf("Client %d registered (total: %d)", client.id, len(h.sessions))
	return client
}

// Unregister removes a client from the hub
func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.sessions, c)
	log.Printf("Client %d unregistered (total: %d)", c.id, len(h.sessions))
}

// GetHistory returns a copy of the history (thread-safe)
func (h *Hub) GetHistory() [][]byte {
	h.mu.RLock()
	defer h.mu.RUnlock()

	dst := make([][]byte, len(h.history))
	copy(dst, h.history)
	return dst
}

// Broadcast sends a message to all connected clients EXCEPT the sender
// Uses stream-per-message pattern for proper message boundaries
func (h *Hub) Broadcast(msg []byte, exclude *Client) {
	h.mu.Lock()

	// Store update with bounded history
	if len(h.history) >= maxHistorySize {
		// Remove oldest 10% when limit reached
		trimCount := maxHistorySize / 10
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

	// Send to all targets using stream-per-message
	for _, client := range targets {
		go func(c *Client, data []byte) {
			stream, err := c.session.OpenUniStream()
			if err != nil {
				log.Printf("Client %d: failed to open broadcast stream: %v", c.id, err)
				return
			}
			defer stream.Close()

			if _, err := stream.Write(data); err != nil {
				log.Printf("Client %d: broadcast write failed: %v", c.id, err)
			}
		}(client, msg)
	}
}

func handleSession(session *webtransport.Session) {
	client := hub.Register(session)

	defer func() {
		client.Close()
		hub.Unregister(client)
		session.CloseWithError(0, "session closed")
	}()

	// Send existing history to the new client (stream-per-message for proper framing)
	history := hub.GetHistory()
	log.Printf("Client %d: sending %d history items", client.id, len(history))
	for _, msg := range history {
		stream, err := session.OpenUniStream()
		if err != nil {
			log.Printf("Client %d: failed to open history stream: %v", client.id, err)
			return
		}
		if _, err := stream.Write(msg); err != nil {
			log.Printf("Client %d: failed to send history: %v", client.id, err)
			stream.Close()
			return
		}
		stream.Close()
	}

	// Start the counter stream (Server -> Client)
	go func() {
		ticker := time.NewTicker(counterInterval)
		defer ticker.Stop() // Prevent memory leak

		log.Printf("Client %d: connected, starting counter", client.id)
		counter := 0

		for {
			select {
			case <-session.Context().Done():
				log.Printf("Client %d: disconnected", client.id)
				return
			case <-ticker.C:
				counter++
				// Use message envelope: [type][payload]
				payload := fmt.Sprintf("Counter: %d", counter)
				msg := append([]byte{MsgTypeCounter}, []byte(payload)...)

				if err := client.SendCounter(msg); err != nil {
					log.Printf("Client %d: counter send failed: %v", client.id, err)
					return
				}
			}
		}
	}()

	// Accept incoming streams (Client -> Server) and BROADCAST to all others
	for {
		stream, err := session.AcceptStream(session.Context())
		if err != nil {
			if session.Context().Err() == nil {
				log.Printf("Client %d: failed to accept stream: %v", client.id, err)
			}
			return
		}
		go func(str *webtransport.Stream) {
			defer str.Close()

			buf, err := io.ReadAll(str)
			if err != nil {
				log.Printf("Client %d: read failed: %v", client.id, err)
				return
			}

			if len(buf) == 0 {
				return
			}

			// Wrap with message type envelope for broadcasts
			msg := append([]byte{MsgTypeYjsUpdate}, buf...)
			hub.Broadcast(msg, client)
		}(stream)
	}
}
