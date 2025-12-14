// Package main implements a WebTransport server for real-time collaboration.
// It provides a boilerplate for building applications using QUIC/HTTP3 with
// Yjs CRDT synchronization.
//
// File structure:
//   - main.go: Entry point, server setup, HTTP handlers
//   - config.go: Configuration constants and message types
//   - client.go: Client struct representing a connected session
//   - hub.go: Hub for managing clients and broadcasting messages
//   - session.go: WebTransport session handling logic
//   - generate_cert.go: Self-signed certificate generation
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
)

func main() {
	// Get port from environment or use default
	port := os.Getenv("PORT")
	if port == "" {
		port = DefaultPort
	}

	// Generate or load TLS certificate
	certFile, keyFile, err := generateCert()
	if err != nil {
		log.Fatalf("Failed to generate certificate: %v", err)
	}

	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Fatalf("Failed to load certificate: %v", err)
	}

	// Calculate and log certificate hash (needed by frontend)
	hash := sha256.Sum256(cert.Certificate[0])
	certHash := hex.EncodeToString(hash[:])
	log.Printf("Certificate hash: %s", certHash)

	// Create WebTransport server
	server := createWebTransportServer(port, cert, certHash)

	// Start servers with graceful shutdown
	runServers(server, port, certFile, keyFile)
}

// createWebTransportServer creates and configures the WebTransport server
func createWebTransportServer(port string, cert tls.Certificate, certHash string) *webtransport.Server {
	wt := &webtransport.Server{
		H3: http3.Server{
			Addr: ":" + port,
			TLSConfig: &tls.Config{
				Certificates: []tls.Certificate{cert},
			},
			QUICConfig: &quic.Config{
				MaxIncomingStreams:    MaxIncomingStreams,
				MaxIncomingUniStreams: MaxIncomingStreams,
			},
		},
		CheckOrigin: func(r *http.Request) bool {
			return true // Allow all origins for development
		},
	}

	// Register HTTP handlers
	http.HandleFunc("/cert-hash", createCertHashHandler(certHash))
	http.HandleFunc("/counter", createWebTransportHandler(wt))

	return wt
}

// createCertHashHandler returns an HTTP handler that serves the certificate hash
func createCertHashHandler(certHash string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{"hash": certHash}); err != nil {
			log.Printf("Failed to encode cert hash: %v", err)
		}
	}
}

// createWebTransportHandler returns an HTTP handler that upgrades to WebTransport
func createWebTransportHandler(wt *webtransport.Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := wt.Upgrade(w, r)
		if err != nil {
			log.Printf("WebTransport upgrade failed: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		go handleSession(session)
	}
}

// runServers starts both the QUIC and TCP servers with graceful shutdown
func runServers(wt *webtransport.Server, port, certFile, keyFile string) {
	// Set up graceful shutdown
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

	// Start TCP server for HTTPS requests (required for fetch /cert-hash)
	go func() {
		log.Printf("Listening on :%s (TCP/HTTPS)", port)
		if err := http.ListenAndServeTLS(":"+port, certFile, keyFile, nil); err != nil {
			if ctx.Err() == nil {
				log.Printf("TCP server error: %v", err)
			}
		}
	}()

	// Start QUIC/WebTransport server (main server)
	log.Printf("Listening on :%s (QUIC)", port)
	if err := wt.ListenAndServe(); err != nil {
		if ctx.Err() == nil {
			log.Fatalf("QUIC server error: %v", err)
		}
	}
}
