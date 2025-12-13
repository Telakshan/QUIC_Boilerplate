# QUIC / WebTransport Boilerplate

This project demonstrates a WebTransport application with a Go backend and a React/Bun frontend. It supports bidirectional streams (echo) and server-initiated unidirectional streams.

## Prerequisites

- Go 1.20+
- Bun (latest)
- Google Chrome (or Chromium-based browser)

## Running the Application

### 1. Start the Backend

The backend runs on `https://localhost:4433`. It generates a self-signed ECDSA certificate on startup (valid for 10 days) to support WebTransport hash pinning.

```bash
cd backend
go run .
```

You will see output indicating the server is listening and the certificate hash.

### 2. Start the Frontend

The frontend runs on `http://localhost:3000`.

```bash
cd client
bun install
bun dev
```

### 3. Open in Browser

1.  Open [http://localhost:3000](http://localhost:3000) in Chrome.
2.  **Crucial Step:** Because the backend uses a self-signed certificate, the browser will likely block the initial fetch request for the certificate hash.
    *   If you see `Error: Failed to fetch cert hash...`, open [https://localhost:4433/cert-hash](https://localhost:4433/cert-hash) in a new tab.
    *   You will see a security warning ("Your connection is not private").
    *   Click **Advanced** -> **Proceed to localhost (unsafe)**.
    *   Once you see the JSON response (`{"hash": "..."}`), close the tab and return to the app.
3.  Click **Start QUIC Stream**.
4.  You should see "Connected (QUIC)" and receive counter updates.
5.  Type a message in the Echo Test box and click Send to test bidirectional streams.

## Running Tests

### Backend E2E Test

The backend E2E test verifies the Go server logic using a Go client.

```bash
cd backend
go test -v e2e_test.go
```

### Frontend E2E Test (Puppeteer)

The frontend E2E test verifies the full stack using a headless Chromium browser via Puppeteer.

1.  Start the backend (`go run .` in `backend/`).
2.  Start the frontend (`bun dev` in `client/`).
3.  Run the test script:

```bash
cd client
bun run e2e/test_puppeteer.js
```

## Troubleshooting

-   **TLS Handshake Error (Backend):** This is normal if the browser rejects the certificate. Follow the "Crucial Step" above to trust the certificate for the session.
-   **ERR_QUIC_PROTOCOL_ERROR:** This often means the certificate hash pinning failed. Ensure the backend generated a fresh certificate (restart backend) and the frontend fetched the correct hash (reload frontend).
-   **ERR_METHOD_NOT_SUPPORTED:** This can happen if the browser and server WebTransport versions are incompatible or if the certificate validity is too long (must be < 14 days for hash pinning). The backend is configured to generate 10-day valid certificates.
