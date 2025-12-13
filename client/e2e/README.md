# Frontend E2E Test

This test verifies the WebTransport connection and bidirectional echo functionality.

## Prerequisites

- Python 3.x
- Playwright: `pip install playwright`
- Playwright browsers: `playwright install chromium`

## Running the Test

1. Start the backend:
   ```bash
   cd backend
   go run main.go
   ```

2. Start the frontend:
   ```bash
   cd client
   bun dev
   ```

3. Run the test:
   ```bash
   python client/e2e/test_echo.py
   ```
