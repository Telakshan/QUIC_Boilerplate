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

// Message type constants (must match main.go)
const (
	testMsgTypeCounter   byte = 0x01
	testMsgTypeYjsUpdate byte = 0x02
)

func TestE2E(t *testing.T) {
	// 1. Build and start the server
	cmd := exec.Command("go", "run", ".")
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
				resp.Body.Close()
				break
			}
			resp.Body.Close()
		} else if err != nil {
			t.Logf("Wait retry %d: %v", i, err)
		}
		time.Sleep(200 * time.Millisecond)
	}

	if !ready {
		t.Fatal("Server did not become ready or return cert hash in time")
	}

	t.Logf("Got certificate hash: %s", certHash)

	// 2. Connect with WebTransport
	dialer := webtransport.Dialer{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
		QUICConfig: &quic.Config{
			EnableDatagrams: true,
		},
	}

	_, conn1, err := dialer.Dial(context.Background(), "https://127.0.0.1:4433/counter", nil)
	if err != nil {
		t.Fatalf("Failed to dial Client 1: %v", err)
	}
	defer conn1.CloseWithError(0, "closing")

	t.Log("Client 1 connected via WebTransport!")

	// 3. Connect Client 2
	_, conn2, err := dialer.Dial(context.Background(), "https://127.0.0.1:4433/counter", nil)
	if err != nil {
		t.Fatalf("Failed to dial Client 2: %v", err)
	}
	defer conn2.CloseWithError(0, "closing")

	t.Log("Client 2 connected!")

	// Give server time to set up streams
	time.Sleep(500 * time.Millisecond)

	// 4. Test Broadcast (Client 1 -> Client 2)
	stream, err := conn1.OpenStreamSync(context.Background())
	if err != nil {
		t.Fatalf("Failed to open bidirectional stream: %v", err)
	}

	testPayload := []byte("TestYjsDocumentUpdate")
	if _, err := stream.Write(testPayload); err != nil {
		t.Fatalf("Failed to write to stream: %v", err)
	}
	stream.Close()

	t.Log("Client 1 sent update")

	// 5. Client 2 should receive it via UniStream with message envelope
	found := false
	timeout := time.After(10 * time.Second)

	for !found {
		select {
		case <-timeout:
			t.Fatal("Timeout waiting for broadcast message on Client 2")
		default:
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			uniStream, err := conn2.AcceptUniStream(ctx)
			cancel()

			if err != nil {
				continue
			}

			// Read from stream
			buf := make([]byte, 4096)
			n, err := uniStream.Read(buf)
			if err != nil && err != io.EOF {
				continue
			}

			if n == 0 {
				continue
			}

			// Check message type
			msgType := buf[0]
			payload := buf[1:n]

			t.Logf("Client 2 received type=%d payload=%s", msgType, string(payload))

			if msgType == testMsgTypeYjsUpdate && string(payload) == string(testPayload) {
				found = true
				t.Log("Broadcast test passed!")
			}
		}
	}

	// 6. Test History (Client 3 connects and gets the previous update)
	_, conn3, err := dialer.Dial(context.Background(), "https://127.0.0.1:4433/counter", nil)
	if err != nil {
		t.Fatalf("Failed to dial Client 3: %v", err)
	}
	defer conn3.CloseWithError(0, "closing")

	t.Log("Client 3 connected, checking history...")

	foundHistory := false
	timeoutHistory := time.After(10 * time.Second)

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

			buf := make([]byte, 4096)
			n, err := uniStream.Read(buf)
			if err != nil && err != io.EOF {
				continue
			}

			if n == 0 {
				continue
			}

			msgType := buf[0]
			payload := buf[1:n]

			t.Logf("Client 3 received type=%d payload=%s", msgType, string(payload))

			if msgType == testMsgTypeYjsUpdate && string(payload) == string(testPayload) {
				foundHistory = true
				t.Log("History test passed!")
			}
		}
	}

	t.Log("All E2E tests passed!")
}
