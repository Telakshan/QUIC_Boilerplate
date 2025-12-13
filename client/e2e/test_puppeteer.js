import puppeteer from 'puppeteer';

(async () => {
  console.log("Starting Puppeteer test...");
  const browser = await puppeteer.launch({
    headless: true, // Set to false to see the browser
    args: [
      '--no-sandbox',
      '--disable-setuid-sandbox',
      '--ignore-certificate-errors',
      '--allow-insecure-localhost',
      // '--origin-to-force-quic-on=localhost:4433' // Optional, try without first
    ]
  });

  const page = await browser.newPage();

  // Capture console logs
  page.on('console', msg => console.log('PAGE LOG:', msg.text()));
  page.on('pageerror', err => console.log('PAGE ERROR:', err));

  try {
    console.log("Navigating to app...");
    await page.goto('http://localhost:3000');

    console.log("Waiting for page load...");
    await page.waitForSelector('text/QUIC / WebTransport Boilerplate');

    console.log("Clicking Start QUIC Stream...");
    const btn = await page.waitForSelector('button ::-p-text(Start QUIC Stream)');
    await btn.click();

    console.log("Waiting for connection...");
    // Wait for "Connected (QUIC)"
    try {
        await page.waitForSelector('text/Connected (QUIC)', { timeout: 10000 });
        console.log("Connected!");
    } catch (e) {
        console.log("Connection failed or timed out.");
        // Take screenshot
        await page.screenshot({ path: 'puppeteer_failure.png' });
        throw e;
    }

    // Verify Echo
    console.log("Sending echo message...");
    await page.type('input[placeholder="Type message..."]', 'Hello Puppeteer');

    const sendBtn = await page.waitForSelector('button ::-p-text(Send)');
    await sendBtn.click();

    console.log("Waiting for echo response...");
    try {
        await page.waitForSelector('text/Hello Puppeteer', { timeout: 5000 });
        console.log("Echo received!");
    } catch (e) {
        console.log("Echo verification failed.");
        await page.screenshot({ path: 'puppeteer_echo_failure.png' });
        throw e;
    }

    // Verify Counter
    console.log("Waiting for counter...");
    try {
        await page.waitForSelector('text/Counter: 1', { timeout: 5000 });
        console.log("Counter received!");
    } catch (e) {
        console.log("Counter verification failed.");
        throw e;
    }

    console.log("TEST PASSED");

  } catch (error) {
    console.error("Test failed:", error);
    process.exit(1);
  } finally {
    await browser.close();
  }
})();
