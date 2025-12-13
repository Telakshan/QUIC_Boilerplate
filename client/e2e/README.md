# Frontend E2E Test

This test verifies the WebTransport connection and bidirectional echo functionality using Puppeteer.

## Prerequisites

- Bun
- Puppeteer (installed via `bun add puppeteer` in `client/`)

## Running the Test

1. Start the backend:
   ```bash
   cd backend
   go run .
   ```

2. Start the frontend:
   ```bash
   cd client
   bun dev
   ```

3. Run the test:
   ```bash
   cd client
   bun run e2e/test_puppeteer.js
   ```
