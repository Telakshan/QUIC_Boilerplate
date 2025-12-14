package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/webtransport-go"
)

func TestE2E(t *testing.T) {
	// 1. Build and start the server
	cmd := exec.Command("go", "run", ".")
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
		QUICConfig: &quic.Config{
			EnableDatagrams: true,
		},
	}

	_, conn, err := dialer.Dial(context.Background(), "https://127.0.0.1:4433/counter", nil)
	if err != nil {
		t.Fatalf("Failed to dial WebTransport: %v", err)
	}
	defer conn.CloseWithError(0, "closing")

	t.Log("Successfully connected via WebTransport!")

	// 3. Test Broadcast (Client 1 -> Client 2)

	// Connect Client 2
	_, conn2, err := dialer.Dial(context.Background(), "https://127.0.0.1:4433/counter", nil)
	if err != nil {
		t.Fatalf("Failed to dial Client 2: %v", err)
	}
	defer conn2.CloseWithError(0, "closing")

	// Client 1 sends update
	stream, err := conn.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("Failed to open bidirectional stream: %v", err)
	}
	// Note: We don't read from stream anymore, use fire-and-forget for updates
	// But we must close it to trigger the server read completion
	msg := "DocumentUpdatePayload"
	if _, err := stream.Write([]byte(msg)); err != nil {
		t.Fatalf("Failed to write to stream: %v", err)
	}
	stream.Close()

	t.Log("Client 1 sent update")

	// Client 2 should receive it via UniStream
	// We might receive "Counter: ..." messages first, so we loop
	found := false
	timeout := time.After(5 * time.Second)

	for !found {
		select {
		case <-timeout:
			t.Fatal("Timeout waiting for broadcast message on Client 2")
		default:
			// Non-blocking accept if possible? No, AcceptUniStream blocks.
			// But we have timeout via context?
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			uniStream, err := conn2.AcceptUniStream(ctx)
			cancel()

			if err != nil {
				// verify if timeout or error
				continue
			}

			// Do NOT use ReadAll, because one stream (Counter) is long-lived and never closes!
			// Detect stream type (Counter vs Update)
			chunk := make([]byte, 1024)
			n, err := uniStream.Read(chunk)
			if err != nil && err != io.EOF {
				continue
			}

			part := string(chunk[:n])
			if len(part) >= 8 && part[:8] == "Counter:" {
				continue
			}

			rest, _ := io.ReadAll(uniStream)
			full := part + string(rest)

			t.Logf("Client 2 received: %s", full)

			if full == msg {
				found = true
				t.Log("Broadcast test passed!")
			}
		}
	}

	// 4. Test History (Client 3 connects and gets history)
	_, conn3, err := dialer.Dial(context.Background(), "https://127.0.0.1:4433/counter", nil)
	if err != nil {
		t.Fatalf("Failed to dial Client 3: %v", err)
	}
	defer conn3.CloseWithError(0, "closing")

	foundHistory := false
	timeoutHistory := time.After(5 * time.Second)

	for !foundHistory {
		select {
		case <-timeoutHistory:
			t.Fatal("Timeout waiting for history on Client 3")
		default:
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			uniStream, err := conn3.AcceptUniStream(ctx)
			cancel()
			if err != nil {
				continue
			}

			chunk := make([]byte, 1024)
			n, err := uniStream.Read(chunk)
			if err != nil && err != io.EOF {
				continue
			}

			part := string(chunk[:n])
			if len(part) >= 8 && part[:8] == "Counter:" {
				continue
			}

			rest, _ := io.ReadAll(uniStream)
			full := part + string(rest)

			t.Logf("Client 3 received: %s", full)

			if full == msg {
				foundHistory = true
				t.Log("History test passed!")
			}
		}
	}
}
