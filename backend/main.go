package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
)

var nextClientID int64

type Client struct {
	session *webtransport.Session
	id      int64
}

func main() {

	certFile, keyFile, err := generateCert()
	if err != nil {
		log.Fatal(err)
	}

	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Fatal(err)
	}

	hash := sha256.Sum256(cert.Certificate[0])
	certHash := hex.EncodeToString(hash[:])
	fmt.Printf("\n--- COPY THIS HASH TO FRONTEND ---\n")
	fmt.Printf("%s\n", certHash)
	fmt.Printf("----------------------------------\n\n")

	wt := webtransport.Server{
		H3: http3.Server{
			Addr: ":4433",
		},
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
	}

	http.HandleFunc("/cert-hash", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"hash": certHash})
	})

	http.HandleFunc("/counter", func(w http.ResponseWriter, r *http.Request) {
		session, err := wt.Upgrade(w, r)
		if err != nil {
			log.Printf("upgrading failed: %s", err)
			w.WriteHeader(500)
			return
		}

		go handleSession(session)
	})

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
	}

	wt.H3.TLSConfig = tlsConfig
	wt.H3.QUICConfig = &quic.Config{
		MaxIncomingStreams:    10000,
		MaxIncomingUniStreams: 10000,
	}

	log.Println("Listening on :4433 (QUIC)")

	// Start TCP server for HTTPS requests (required for fetch /cert-hash)
	go func() {
		log.Println("Listening on :4433 (TCP/HTTPS)")
		if err := http.ListenAndServeTLS(":4433", certFile, keyFile, nil); err != nil {
			log.Fatal(err)
		}
	}()

	// WebTransport requires HTTP/3 (QUIC), which mandates TLS.
	// We use the generated localhost certificates.
	if err := wt.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

// Hub maintains the set of active clients and message history
type Hub struct {
	sessions map[*Client]bool
	history  [][]byte
	mu       sync.Mutex
}

var hub = Hub{
	sessions: make(map[*Client]bool),
	history:  make([][]byte, 0),
}

func (h *Hub) Register(s *webtransport.Session) *Client {
	h.mu.Lock()
	defer h.mu.Unlock()

	newID := atomic.AddInt64(&nextClientID, 1)
	client := &Client{
		id:      newID,
		session: s,
	}

	h.sessions[client] = true
	return client
}

func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	delete(h.sessions, c)
	h.mu.Unlock()
}

func (h *Hub) GetHistory() [][]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	// Return a copy to be safe
	dst := make([][]byte, len(h.history))
	copy(dst, h.history)
	return dst
}

// Broadcast sends a message to all connected clients EXCEPT the sender
func (h *Hub) Broadcast(msg []byte, exclude *Client) {
	h.mu.Lock()
	h.history = append(h.history, msg) // Store update
	defer h.mu.Unlock()

	for c := range h.sessions { // Iterate over Clients
		if c == exclude {
			continue
		}
		go func(sess *webtransport.Session) {
			// Open a new unidirectional stream for the update
			stream, err := sess.OpenUniStream()
			if err != nil {
				return
			}
			defer stream.Close()
			stream.Write(msg)
		}(c.session) // Use the session from the Client struct
	}
}

func handleSession(session *webtransport.Session) {

	client := hub.Register(session)

	defer func() {
		hub.Unregister(client)
		session.CloseWithError(0, "session closed")
	}()

	// Send existing history to the new client
	history := hub.GetHistory()
	for _, msg := range history {
		go func(m []byte) {
			stream, err := session.OpenUniStream()
			if err != nil {
				return
			}
			defer stream.Close()
			stream.Write(m)
		}(msg)
	}

	// Start the counter stream (Server -> Client)
	go func() {
		stream, err := session.OpenUniStream()
		if err != nil {
			log.Printf("error opening stream: %s", err)
			return
		}
		defer stream.Close()

		fmt.Printf("Client %d connected\n", client.id)
		ticker := time.NewTicker(1 * time.Second)
		counter := 0

		for {
			select {
			case <-session.Context().Done():
				fmt.Printf("Client %d disconnected\n", client.id)
				return
			case <-ticker.C:
				counter++
				msg := fmt.Sprintf("Counter: %d", counter)
				// We don't use broadcast here, just local stream to this client
				_, err := stream.Write([]byte(msg))
				if err != nil {
					return
				}
			}
		}
	}()

	// Accept incoming streams (Client -> Server) and BROADCAST to all others
	for {
		stream, err := session.AcceptStream(session.Context())
		if err != nil {
			log.Printf("failed to accept stream: %v", err)
			return
		}
		go func(str *webtransport.Stream) {
			defer str.Close()
			// Read the whole message (document update)
			buf, err := io.ReadAll(str)
			if err != nil {
				log.Printf("read failed: %v", err)
				return
			}

			// Broadcast this message to EVERYONE ELSE
			hub.Broadcast(buf, client) // Pass the client struct for exclusion
		}(stream)
	}
}
