# QUIC / WebTransport Real-Time Collaboration Boilerplate

A modern real-time collaborative text editor built with cutting-edge web technologies: **QUIC**, **HTTP/3**, **WebTransport**, and **Yjs CRDTs**.

---

## Table of Contents

1. [Introduction](#introduction)
2. [Understanding the Technology Stack](#understanding-the-technology-stack)
   - [What is QUIC?](#what-is-quic)
   - [What is HTTP/3?](#what-is-http3)
   - [What is WebTransport?](#what-is-webtransport)
   - [What are CRDTs and Yjs?](#what-are-crdts-and-yjs)
3. [Project Architecture](#project-architecture)
4. [How the Code Works](#how-the-code-works)
   - [Backend Deep Dive](#backend-deep-dive)
   - [Frontend Deep Dive](#frontend-deep-dive)
5. [The Broadcast System](#the-broadcast-system)
6. [Certificate Handling](#certificate-handling)

---

## Introduction

This project demonstrates how to build a **real-time collaborative application** using WebTransport over QUIC. Unlike traditional WebSocket-based solutions, this approach leverages the latest advancements in internet protocols to achieve:

- **Lower latency**: QUIC eliminates head-of-line blocking
- **Better performance**: Multiplexed streams without interference
- **Modern security**: TLS 1.3 built into the protocol
- **Conflict-free collaboration**: Yjs CRDTs handle concurrent edits

---

## Understanding the Technology Stack

### What is QUIC?

**QUIC** (Quick UDP Internet Connections) is a transport layer protocol originally developed by Google and now standardized by the IETF.

#### The Problem QUIC Solves

Traditional web communication uses **TCP** (Transmission Control Protocol). TCP has served us well, but it has limitations:

```
Traditional Stack:          QUIC Stack:
┌─────────────┐            ┌─────────────┐
│   HTTP/2    │            │   HTTP/3    │
├─────────────┤            ├─────────────┤
│    TLS      │            │    QUIC     │ ← TLS is built-in!
├─────────────┤            ├─────────────┤
│    TCP      │            │    UDP      │
├─────────────┤            ├─────────────┤
│     IP      │            │     IP      │
└─────────────┘            └─────────────┘
```

**TCP's Head-of-Line Blocking Problem:**

Imagine you're downloading three images over a single TCP connection. If one packet for Image A is lost, TCP must wait for that packet to be retransmitted before delivering ANY data—even if Image B and C's packets arrived perfectly. This is called **head-of-line blocking**.

```
TCP with 3 streams (Image A, B, C):
Time →
Packet lost for A ─────┐
                       ▼
Stream A: [1][2][X][waiting...][3] ← blocked
Stream B: [1][2][3] ← also blocked!
Stream C: [1][2][3] ← also blocked!
```

**QUIC's Solution:**

QUIC runs over **UDP** and implements its own reliability and congestion control. Each stream is independent:

```
QUIC with 3 streams:
Time →
Packet lost for A ─────┐
                       ▼
Stream A: [1][2][X][waiting...][3] ← only A waits
Stream B: [1][2][3] ← delivered immediately! ✓
Stream C: [1][2][3] ← delivered immediately! ✓
```

#### Key QUIC Features

| Feature | Benefit |
|---------|---------|
| **Multiplexed Streams** | Multiple independent data streams over one connection |
| **0-RTT Connection** | Can send data immediately on reconnection |
| **Built-in TLS 1.3** | Always encrypted, faster handshakes |
| **Connection Migration** | Works when switching WiFi to cellular |
| **Improved Congestion Control** | Better performance on lossy networks |

---

### What is HTTP/3?

**HTTP/3** is the third major version of the Hypertext Transfer Protocol. It's simply HTTP running over QUIC instead of TCP.

```
Evolution of HTTP:
┌─────────────────────────────────────────────────────────────┐
│ HTTP/1.1 (1997)  │ One request per TCP connection          │
│                  │ Had to open many connections             │
├──────────────────┼──────────────────────────────────────────┤
│ HTTP/2 (2015)    │ Multiplexing over single TCP connection │
│                  │ Still had head-of-line blocking         │
├──────────────────┼──────────────────────────────────────────┤
│ HTTP/3 (2022)    │ Multiplexing over QUIC                  │
│                  │ No head-of-line blocking!               │
└─────────────────────────────────────────────────────────────┘
```

In this project, the Go backend uses the `quic-go/http3` library to serve HTTP/3.

---

### What is WebTransport?

**WebTransport** is a web API that allows browsers to communicate with servers using QUIC directly. Think of it as a modern alternative to WebSockets, but with superpowers.

#### WebSockets vs WebTransport

| Feature | WebSocket | WebTransport |
|---------|-----------|--------------|
| **Protocol** | TCP | QUIC (UDP) |
| **Streams** | Single bidirectional | Multiple bi/unidirectional |
| **Head-of-line blocking** | Yes | No |
| **Datagrams** | No | Yes (unreliable messages) |
| **Connection Migration** | No | Yes |

#### Types of Communication in WebTransport

```
┌─────────────────────────────────────────────────────────────┐
│                    WebTransport Session                      │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  Bidirectional Streams (reliable, ordered)                  │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Client ←→ Server                                     │   │
│  │  Used for: Document updates, request/response         │   │
│  └──────────────────────────────────────────────────────┘   │
│                                                              │
│  Unidirectional Streams (reliable, ordered)                 │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Server → Client (only)                               │   │
│  │  Used for: Broadcasts, counter updates                │   │
│  └──────────────────────────────────────────────────────┘   │
│                                                              │
│  Datagrams (unreliable, unordered)                          │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Client ←→ Server                                     │   │
│  │  Used for: Game state, video frames                   │   │
│  └──────────────────────────────────────────────────────┘   │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

**In this project, we use:**
- **Bidirectional streams**: Client sends document updates to the server
- **Unidirectional streams**: Server broadcasts updates to all clients + sends counter

---

### What are CRDTs and Yjs?

#### The Problem: Concurrent Edits

When multiple users edit the same document simultaneously, conflicts can occur:

```
Initial document: "Hello"

User A types " World" at the end:  "Hello World"
User B types " There" at the end:  "Hello There"

What should the final result be?
- "Hello World There"?
- "Hello There World"?
- Something else?
```

Traditional approaches require a central server to decide the order, which adds latency and complexity.

#### CRDTs: Conflict-free Replicated Data Types

**CRDTs** are data structures designed so that **concurrent operations always converge to the same result**, regardless of the order they're applied.

```
User A's view:                    User B's view:
"Hello" + "World" = "Hello World" "Hello" + "There" = "Hello There"
        ↓                                 ↓
        └────────── Sync ─────────────────┘
                     ↓
              Both see: "Hello World There"
              (or "Hello There World" - but SAME for both!)
```

#### Yjs: A CRDT Implementation

**Yjs** is a high-performance CRDT library for JavaScript. In this project:

1. Each client has a `Y.Doc` (Yjs Document)
2. The document contains a `Y.Text` (shared text)
3. When a user types, Yjs creates an **update** (binary blob)
4. Updates are sent to the server
5. Server broadcasts updates to other clients
6. Each client applies updates using `Y.applyUpdate()`

```
┌─────────────┐         ┌─────────────┐         ┌─────────────┐
│  Client A   │         │   Server    │         │  Client B   │
│   Y.Doc     │         │  (Relay)    │         │   Y.Doc     │
└──────┬──────┘         └──────┬──────┘         └──────┬──────┘
       │                       │                       │
       │ User types "Hi"       │                       │
       │──────────────────────>│                       │
       │   (Yjs update blob)   │──────────────────────>│
       │                       │   (broadcast)         │
       │                       │                       │ Y.applyUpdate()
       │                       │                       │ Now shows "Hi"
```

---

## Project Architecture

```
┌─────────────────────────────────────────────────────────────────────────┐
│                              FRONTEND (React)                            │
│  ┌─────────────────────────────────────────────────────────────────┐    │
│  │                         App.tsx                                  │    │
│  │  ┌───────────────┐    ┌────────────────┐    ┌────────────────┐  │    │
│  │  │   Y.Doc       │    │  WebTransport  │    │   UI State     │  │    │
│  │  │   (Yjs)       │◄──►│   Connection   │◄──►│  (React)       │  │    │
│  │  └───────────────┘    └────────────────┘    └────────────────┘  │    │
│  └─────────────────────────────────────────────────────────────────┘    │
└───────────────────────────────────┬─────────────────────────────────────┘
                                    │
                          WebTransport (QUIC)
                                    │
┌───────────────────────────────────▼─────────────────────────────────────┐
│                              BACKEND (Go)                                │
│  ┌─────────────────────────────────────────────────────────────────┐    │
│  │                         main.go                                  │    │
│  │  ┌───────────────┐    ┌────────────────┐    ┌────────────────┐  │    │
│  │  │     Hub       │    │ WebTransport   │    │   HTTP/3       │  │    │
│  │  │  (Broadcast)  │◄──►│    Server      │◄──►│   Server       │  │    │
│  │  │  (History)    │    │                │    │                │  │    │
│  │  └───────────────┘    └────────────────┘    └────────────────┘  │    │
│  └─────────────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────────────┘
```

---

## How the Code Works

### Backend Deep Dive

The backend is written in **Go** and consists of three main files:

#### 1. `main.go` - The Server Core

```go
// Simplified structure of main.go

// 1. Certificate Generation
certFile, keyFile, err := generateCert()  // Creates TLS certificates

// 2. WebTransport Server Setup
wt := webtransport.Server{
    H3: http3.Server{
        Addr: ":4433",  // Port for QUIC/HTTP3
    },
}

// 3. HTTP Endpoints
http.HandleFunc("/cert-hash", ...)   // Returns certificate hash for browsers
http.HandleFunc("/counter", ...)     // WebTransport upgrade endpoint

// 4. Start Servers
wt.ListenAndServe()  // QUIC server
http.ListenAndServeTLS(...)  // TCP fallback for cert-hash endpoint
```

#### The Hub: Managing Connections

The **Hub** is the central brain for managing all connected clients:

```go
type Hub struct {
    sessions map[*Client]bool  // All connected clients
    history  [][]byte          // All document updates ever received
    mu       sync.Mutex        // Thread-safe access
}
```

**Hub Methods:**

| Method | Purpose |
|--------|---------|
| `Register()` | Adds a new client to the hub |
| `Unregister()` | Removes a client when they disconnect |
| `GetHistory()` | Returns all past updates (for new clients) |
| `Broadcast()` | Sends a message to all clients except sender |

#### The Client: Representing a Connection

```go
type Client struct {
    session *webtransport.Session  // The WebTransport connection
    id      int64                  // Unique identifier for logging
}
```

#### Session Handling: `handleSession()`

When a client connects, `handleSession()` manages their entire lifecycle:

```go
func handleSession(session *webtransport.Session) {
    // 1. Register the client
    client := hub.Register(session)
    
    // 2. Send all historical updates (so new clients catch up)
    history := hub.GetHistory()
    for _, msg := range history {
        // Open a unidirectional stream for each update
        stream, _ := session.OpenUniStream()
        stream.Write(msg)
        stream.Close()
    }
    
    // 3. Start the counter (demonstrates server-push)
    go func() {
        stream, _ := session.OpenUniStream()
        for {
            counter++
            stream.Write([]byte(fmt.Sprintf("Counter: %d", counter)))
            time.Sleep(1 * time.Second)
        }
    }()
    
    // 4. Listen for incoming updates from this client
    for {
        stream, _ := session.AcceptStream(...)  // Wait for client stream
        buf, _ := io.ReadAll(stream)            // Read the data
        hub.Broadcast(buf, client)              // Send to everyone else
    }
}
```

#### 2. `generate_cert.go` - TLS Certificate Generation

WebTransport **requires** TLS (HTTPS). For local development, we generate self-signed certificates:

```go
func generateCert() (certPath, keyPath string, err error) {
    // 1. Generate RSA private key
    priv, _ := rsa.GenerateKey(rand.Reader, 2048)
    
    // 2. Create certificate template
    template := x509.Certificate{
        NotBefore: time.Now(),
        NotAfter:  time.Now().Add(10 * 24 * time.Hour),  // Valid for 10 days
        DNSNames:  []string{"localhost"},
    }
    
    // 3. Self-sign the certificate
    certDER, _ := x509.CreateCertificate(...)
    
    // 4. Save to files
    pem.Encode(certFile, &pem.Block{Type: "CERTIFICATE", Bytes: certDER})
    pem.Encode(keyFile, &pem.Block{Type: "RSA PRIVATE KEY", ...})
}
```

**Why 10 days?** Browser WebTransport requires certificates to be valid for **14 days or less** when using `serverCertificateHashes`.

---

### Frontend Deep Dive

The frontend is a **React** application with TypeScript.

#### Key State Variables

```tsx
const [status, setStatus] = useState("Disconnected");     // Connection status
const [docText, setDocText] = useState("Type here...");   // Current document text
const [count, setCount] = useState(0);                    // Server counter
const [messages, setMessages] = useState<string[]>([]);   // Counter history

const transportRef = useRef<WebTransport>(null);          // WebTransport connection
const yDocRef = useRef<Y.Doc>(new Y.Doc());               // Yjs document
```

#### The Connection Flow

```tsx
const connect = async () => {
    // 1. Fetch certificate hash from server
    const response = await fetch("https://localhost:4433/cert-hash");
    const { hash } = await response.json();
    
    // 2. Create WebTransport connection with certificate pinning
    const transport = new WebTransport("https://localhost:4433/counter", {
        serverCertificateHashes: [{
            algorithm: "sha-256",
            value: hexToUint8Array(hash),  // Pin to our self-signed cert
        }],
    });
    
    // 3. Wait for connection
    await transport.ready;
    
    // 4. Start listening for incoming streams from server
    const reader = transport.incomingUnidirectionalStreams.getReader();
    while (true) {
        const { value: stream } = await reader.read();
        readStream(stream);  // Process each incoming stream
    }
};
```

#### Processing Incoming Streams

The server sends two types of messages on unidirectional streams:

```tsx
const readStream = async (stream) => {
    const { value } = await stream.getReader().read();
    
    // Detect message type by prefix
    const prefix = new TextDecoder().decode(value.slice(0, 8));
    
    if (prefix === "Counter:") {
        // It's a counter update
        setCount(parseInt(text.split(":")[1]));
    } else {
        // It's a Yjs document update
        Y.applyUpdate(yDocRef.current, value, 'remote');
    }
};
```

#### Sending Updates (Yjs Integration)

```tsx
// When user types in the textarea
const handleDocChange = (e) => {
    const newText = e.target.value;
    const yText = yDocRef.current.getText('shared');
    
    // Update the Yjs document
    yDocRef.current.transact(() => {
        yText.delete(0, yText.length);  // Clear
        yText.insert(0, newText);       // Insert new text
    });
};

// Yjs automatically triggers this when document changes
yDoc.on('update', (update, origin) => {
    if (origin !== 'remote') {
        // Only send if WE made the change (not a received update)
        syncDocument(update);
    }
    // Update UI
    setDocText(yText.toString());
});

// Send the update to server
const syncDocument = async (data: Uint8Array) => {
    const stream = await transport.createBidirectionalStream();
    const writer = stream.writable.getWriter();
    await writer.write(data);  // Send Yjs update blob
    await writer.close();
};
```

---

## The Broadcast System

The broadcast system is the heart of real-time collaboration. Here's how updates flow:

```
┌─────────────────────────────────────────────────────────────────┐
│                    BROADCAST FLOW                                │
└─────────────────────────────────────────────────────────────────┘

1. User A types "Hello"
   ┌──────────┐
   │ Client A │
   │  Y.Doc   │──► Yjs creates binary update blob
   └────┬─────┘
        │
        ▼
2. Update sent via Bidirectional Stream
   ════════════════════════════════════►
        │
        ▼
3. Server receives and processes
   ┌─────────────────────────────────┐
   │           SERVER                 │
   │  ┌───────────────────────────┐  │
   │  │          Hub              │  │
   │  ├───────────────────────────┤  │
   │  │ history.append(update)    │◄─┼── Store for new clients
   │  ├───────────────────────────┤  │
   │  │ for client in clients:    │  │
   │  │   if client != sender:    │  │
   │  │     client.send(update)   │──┼── Broadcast to others
   │  └───────────────────────────┘  │
   └─────────────────────────────────┘
        │
        ▼
4. Updates sent via Unidirectional Streams
   ◄════════════════════════════════════
        │
        ▼
5. Clients B and C receive update
   ┌──────────┐    ┌──────────┐
   │ Client B │    │ Client C │
   │  Y.Doc   │    │  Y.Doc   │
   │   ┌──────┴────┴──────┐   │
   │   │ Y.applyUpdate()  │   │
   │   │ Now shows "Hello"│   │
   │   └──────────────────┘   │
   └──────────┘    └──────────┘
```

### Why Exclude the Sender?

When Client A sends an update, the server broadcasts it to B and C, but **not back to A**. Why?

1. **Client A already applied the change locally** (when user typed)
2. Sending it back would cause **duplicate application**
3. Yjs updates are **idempotent** (safe to apply twice), but it wastes bandwidth

### History: Supporting Late Joiners

When a new client connects, they need to "catch up" with the current document state:

```go
// In handleSession()
history := hub.GetHistory()      // Get all past updates
for _, msg := range history {
    stream, _ := session.OpenUniStream()
    stream.Write(msg)            // Send each update
    stream.Close()
}
```

The new client receives all updates and applies them in order, reconstructing the full document.

---

## Certificate Handling

### The Trust Problem

Browsers don't trust self-signed certificates. Normally, you'd see a "Your connection is not private" error and need to click through "Advanced > Proceed anyway".

### The Solution: Automatic Certificate Acceptance via Hash Pinning

This project **automatically bypasses** the certificate warning using WebTransport's **Certificate Hash Pinning** feature. Here's exactly how it works:

#### Step 1: Backend Generates Certificate and Calculates Hash

**`generate_cert.go`** creates a self-signed certificate:
```go
derBytes, err := x509.CreateCertificate(...)  // Self-signed cert
```

**`main.go`** calculates its SHA-256 hash:
```go
hash := sha256.Sum256(cert.Certificate[0])
certHash := hex.EncodeToString(hash[:])
log.Printf("Certificate hash: %s", certHash)
```

#### Step 2: Backend Serves the Hash via HTTP Endpoint

```go
http.HandleFunc("/cert-hash", func(w http.ResponseWriter, r *http.Request) {
    json.NewEncoder(w).Encode(map[string]string{"hash": certHash})
})
```

#### Step 3: Frontend Fetches Hash and Pins to It

```tsx
// Fetch the hash dynamically
const response = await fetch("https://localhost:4433/cert-hash");
const { hash } = await response.json();

// Use the hash to trust this specific certificate
const transport = new WebTransport("https://localhost:4433/counter", {
    serverCertificateHashes: [
        {
            algorithm: "sha-256",
            value: hashBytes,  // The SHA-256 hash of the certificate
        },
    ],
});
```

### Why This Works

The `serverCertificateHashes` option is a **WebTransport-specific feature** that tells the browser:

> "I know this certificate isn't signed by a trusted CA, but I trust THIS SPECIFIC certificate because I know its exact hash."

This **bypasses** the normal certificate chain validation that would require either:
- A certificate from a trusted CA (Let's Encrypt, etc.)
- Manually clicking "Advanced > Proceed" in Chrome

### The Complete Flow

```
┌─────────────┐                         ┌─────────────┐
│   Browser   │                         │   Server    │
└──────┬──────┘                         └──────┬──────┘
       │                                       │
       │  1. fetch("/cert-hash") via TCP       │
       │──────────────────────────────────────>│
       │                                       │
       │  2. {"hash": "abc123..."}             │
       │<──────────────────────────────────────│
       │                                       │
       │  3. WebTransport connect (QUIC) with  │
       │     serverCertificateHashes=[hash]    │
       │──────────────────────────────────────>│
       │                                       │
       │  4. Browser checks: does the server's │
       │     certificate match the pinned hash?│
       │     YES → Trust it automatically! ✓   │
       │                                       │
       │  5. Connection established            │
       │<═════════════════════════════════════>│
```

### Important Limitations

| Requirement | Value | Reason |
|-------------|-------|--------|
| **Max certificate validity** | 14 days | Browser security requirement |
| **Hash algorithm** | SHA-256 only | WebTransport specification |
| **Browser support** | Chrome, Edge | Chromium-based browsers |

The 14-day limit is enforced by browsers for security. That's why `generate_cert.go` creates certificates valid for only **10 days**:

```go
NotAfter: time.Now().Add(time.Hour * 24 * 10), // 10 days
```

### Why Two Servers?

The Go backend runs **two** servers on the same port:

1. **QUIC/HTTP3 Server** (UDP port 4433): For WebTransport connections
2. **TCP/HTTPS Server** (TCP port 4433): For the `/cert-hash` endpoint

This is because `fetch()` in browsers uses TCP, not QUIC. We need a TCP endpoint to serve the certificate hash **before** the WebTransport (QUIC) connection can be established.

### Security Note

This approach is designed for **local development only**. In production, you should use:
- A proper certificate from a trusted CA (e.g., Let's Encrypt)
- Standard TLS validation (no hash pinning needed)

---

## Summary

| Component | Technology | Purpose |
|-----------|------------|---------|
| Transport | QUIC | Fast, multiplexed, encrypted transport |
| Protocol | HTTP/3 | HTTP over QUIC |
| API | WebTransport | Browser API for QUIC communication |
| Sync | Yjs (CRDT) | Conflict-free document collaboration |
| Backend | Go | High-performance server |
| Frontend | React + TypeScript | User interface |

This project demonstrates how modern web technologies can create a seamless real-time collaboration experience—something that would have been much more complex with traditional WebSocket-based solutions.

Happy coding! 🚀
