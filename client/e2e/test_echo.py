from playwright.sync_api import Page, expect, sync_playwright
import time
import sys

def verify_quic_echo(page: Page):
    # Capture console logs
    page.on("console", lambda msg: print(f"Browser Console: {msg.text}"))
    page.on("pageerror", lambda err: print(f"Browser Error: {err}"))

    print("Navigating to app...")
    page.goto("http://localhost:3000")

    print("Waiting for page load...")
    expect(page.get_by_text("QUIC / WebTransport Boilerplate")).to_be_visible()

    # Check status
    status = page.get_by_text("Status:")
    expect(status).to_be_visible()

    print("Clicking Start QUIC Stream...")
    page.get_by_role("button", name="Start QUIC Stream").click()

    # Wait for connection (increase timeout just in case)
    print("Waiting for connection...")
    expect(page.get_by_text("Status: Connected (QUIC)")).to_be_visible(timeout=10000)

    # Verify Echo
    print("Sending echo message...")
    echo_input = page.get_by_placeholder("Type message...")
    echo_input.fill("Hello from Playwright")
    page.get_by_role("button", name="Send").click()

    print("Waiting for echo response...")
    expect(page.get_by_text("Hello from Playwright")).to_be_visible()

    # Verify Server Push (Counter)
    print("Waiting for counter...")
    expect(page.get_by_text("Counter: 1")).to_be_visible()

    print("Done!")

if __name__ == "__main__":
    print("Starting E2E Frontend Test...")
    with sync_playwright() as p:
        browser = p.chromium.launch(
            headless=True,
            args=[
                "--ignore-certificate-errors",
                "--allow-insecure-localhost"
            ]
        )
        # WebTransport in Chrome ignores standard ignore-cert flags, but we configured
        # the backend to use a short-lived ECDSA cert which seems to work with standard verification
        # or maybe the environment setup allows it.
        # Note: In a real CI environment, you might need to supply the cert hash or install the CA.

        context = browser.new_context(ignore_https_errors=True)
        page = context.new_page()
        try:
            verify_quic_echo(page)
        except Exception as e:
            print(f"Test failed: {e}")
            sys.exit(1)
        finally:
            browser.close()
