package main

import (
	"fmt"
	"io"
	"log"
	"time"

	"github.com/quic-go/webtransport-go"
)

// handleSession manages the lifecycle of a WebTransport session.
// It handles:
// 1. Client registration
// 2. Sending history to new clients
// 3. Running the counter stream
// 4. Accepting and broadcasting incoming messages
func handleSession(session *webtransport.Session) {
	client := hub.Register(session)

	defer func() {
		client.Close()
		hub.Unregister(client)
		session.CloseWithError(0, "session closed")
	}()

	// Send existing history to the new client
	sendHistoryToClient(session, client)

	// Start the counter stream (persistent, server-to-client)
	go runCounterStream(session, client)

	// Accept incoming streams (client-to-server) and broadcast to others
	acceptAndBroadcastStreams(session, client)
}

// sendHistoryToClient sends all historical updates to a newly connected client.
// Uses stream-per-message pattern for proper message framing.
func sendHistoryToClient(session *webtransport.Session, client *Client) {
	history := hub.GetHistory()
	log.Printf("Client %d: sending %d history items", client.ID, len(history))

	for _, msg := range history {
		stream, err := session.OpenUniStream()
		if err != nil {
			log.Printf("Client %d: failed to open history stream: %v", client.ID, err)
			return
		}
		if _, err := stream.Write(msg); err != nil {
			log.Printf("Client %d: failed to send history: %v", client.ID, err)
			stream.Close()
			return
		}
		stream.Close()
	}
}

// runCounterStream runs a persistent counter that sends updates every second.
// Uses a persistent stream since it's continuous one-way communication.
func runCounterStream(session *webtransport.Session, client *Client) {
	ticker := time.NewTicker(CounterInterval)
	defer ticker.Stop()

	log.Printf("Client %d: connected, starting counter", client.ID)
	counter := 0

	for {
		select {
		case <-session.Context().Done():
			log.Printf("Client %d: disconnected", client.ID)
			return
		case <-ticker.C:
			counter++
			// Use message envelope: [type][payload]
			payload := fmt.Sprintf("Counter: %d", counter)
			msg := append([]byte{MsgTypeCounter}, []byte(payload)...)

			if err := client.SendCounter(msg); err != nil {
				log.Printf("Client %d: counter send failed: %v", client.ID, err)
				return
			}
		}
	}
}

// acceptAndBroadcastStreams accepts incoming bidirectional streams from clients
// and broadcasts their content to all other connected clients.
func acceptAndBroadcastStreams(session *webtransport.Session, client *Client) {
	for {
		stream, err := session.AcceptStream(session.Context())
		if err != nil {
			if session.Context().Err() == nil {
				log.Printf("Client %d: failed to accept stream: %v", client.ID, err)
			}
			return
		}
		go handleIncomingStream(stream, client)
	}
}

// handleIncomingStream reads data from an incoming stream and broadcasts it.
func handleIncomingStream(stream *webtransport.Stream, client *Client) {
	defer stream.Close()

	buf, err := io.ReadAll(stream)
	if err != nil {
		log.Printf("Client %d: read failed: %v", client.ID, err)
		return
	}

	if len(buf) == 0 {
		return
	}

	// Wrap with message type envelope for broadcasts
	msg := append([]byte{MsgTypeYjsUpdate}, buf...)
	hub.Broadcast(msg, client)
}
