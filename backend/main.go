package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"

	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
)

func main() {

	certFile := "certs/localhost.pem"
	keyFile := "certs/localhost-key.pem"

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
			Addr:            ":4433",
			EnableDatagrams: true,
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

	log.Printf("EnableDatagrams: %v", wt.H3.EnableDatagrams)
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

func handleSession(session *webtransport.Session) {
	defer session.CloseWithError(0, "session closed")

	// Start the counter stream (Server -> Client)
	go func() {
		stream, error := session.OpenUniStream()
		if error != nil {
			log.Printf("error opening stream: %s", error)
			return
		}
		defer stream.Close()

		fmt.Println("Client connected")

		ticker := time.NewTicker(1 * time.Second)
		counter := 0

		for {
			select {
			case <-session.Context().Done():
				fmt.Println("Client disconnected")
				return
			case <-ticker.C:
				counter++
				msg := fmt.Sprintf("Counter: %d", counter)

				_, err := stream.Write([]byte(msg))
				if err != nil {
					log.Printf("error writing to stream: %s", err)
					return
				}
			}
		}
	}()

	// Accept incoming streams (Client -> Server) and echo back
	for {
		stream, err := session.AcceptStream(session.Context())
		if err != nil {
			log.Printf("failed to accept stream: %v", err)
			return
		}
		go func(str *webtransport.Stream) {
			defer str.Close()
			_, err := io.Copy(str, str)
			if err != nil {
				log.Printf("echo failed: %v", err)
			}
		}(stream)
	}
}
