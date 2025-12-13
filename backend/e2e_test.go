package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/quic-go/webtransport-go"
)

func TestE2E(t *testing.T) {
	// 1. Build and start the server
	cmd := exec.Command("go", "run", "main.go")
	// Ensure we kill the server when test ends
	defer func() {
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	}()

	// Capture output for debugging
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("Failed to start server: %v", err)
	}

	// Wait for server to be ready (poll /cert-hash)
	certHash := ""
	ready := false
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		Timeout: 1 * time.Second,
	}

	for i := 0; i < 50; i++ {
		resp, err := client.Get("https://127.0.0.1:4433/cert-hash")
		if err == nil && resp.StatusCode == 200 {
			var data map[string]string
			if err := json.NewDecoder(resp.Body).Decode(&data); err == nil {
				certHash = data["hash"]
				ready = true
				break
			}
			resp.Body.Close()
		} else {
			if err != nil {
				t.Logf("Wait retry: %v", err)
			} else {
				t.Logf("Wait retry: status %d", resp.StatusCode)
			}
		}
		time.Sleep(500 * time.Millisecond)
	}

	if !ready {
		t.Fatal("Server did not become ready or return cert hash in time")
	}

	t.Logf("Got certificate hash: %s", certHash)

	// 2. Connect with WebTransport using the hash
	// For Go client, we verify the hash manually if we want exact parity,
	// but InsecureSkipVerify is enough to prove the server is reachable via QUIC.
	// We check if the server accepts the connection.

	dialer := webtransport.Dialer{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}

	_, conn, err := dialer.Dial(context.Background(), "https://127.0.0.1:4433/counter", nil)
	if err != nil {
		t.Fatalf("Failed to dial WebTransport: %v", err)
	}
	defer conn.CloseWithError(0, "closing")

	t.Log("Successfully connected via WebTransport!")
}
