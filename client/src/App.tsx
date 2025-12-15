import { useCallback, useEffect, useRef, useState } from "react";
import * as Y from "yjs";
import "./index.css";
import { calculateDiff } from "./utils/Utils";

// Message type constants matching backend protocol
const MSG_TYPE_COUNTER = 0x01;
const MSG_TYPE_YJS_UPDATE = 0x02;

// Configuration
const RECONNECT_DELAY_MS = 2000;
const SERVER_URL = "https://localhost:4433";

function hexToUint8Array(hex: string): Uint8Array {
  const matches = hex.match(/.{1,2}/g);
  if (!matches) return new Uint8Array();
  return new Uint8Array(matches.map(byte => parseInt(byte, 16)));
}

export function App() {
  const [messages, setMessages] = useState<string[]>([]);
  const [count, setCount] = useState<number>(0);
  const [status, setStatus] = useState<string>("Disconnected");
  const [docText, setDocText] = useState<string>("");

  const transportRef = useRef<WebTransport | null>(null);
  const yDocRef = useRef<Y.Doc>(new Y.Doc());
  const isConnectingRef = useRef<boolean>(false);
  const shouldReconnectRef = useRef<boolean>(true);

  // Sync Yjs document to server
  const syncDocument = useCallback(async (data: Uint8Array) => {
    const transport = transportRef.current;
    if (!transport) return;

    try {
      const stream = await transport.createBidirectionalStream();
      const writer = stream.writable.getWriter();
      await writer.write(data);
      await writer.close();
    } catch (e) {
      console.error("Sync failed:", e);
    }
  }, []);

  // Process incoming stream data
  const readStream = useCallback(async (stream: ReadableStream<Uint8Array>) => {
    const reader = stream.getReader();

    try {
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        if (!value || value.length === 0) continue;

        // First byte is message type
        const msgType = value[0];
        const payload = value.slice(1);

        switch (msgType) {
          case MSG_TYPE_COUNTER: {
            const text = new TextDecoder().decode(payload);
            setMessages(prev => [...prev.slice(-9), text]);
            const counterValue = parseInt(text.split(":")[1]?.trim() || "0");
            if (!isNaN(counterValue)) {
              setCount(counterValue);
            }
            break;
          }
          case MSG_TYPE_YJS_UPDATE: {
            // Create a copy to ensure proper ArrayBuffer type
            const updateData = new Uint8Array(payload);
            Y.applyUpdate(yDocRef.current, updateData, 'remote');
            break;
          }
          default:
            console.warn("Unknown message type:", msgType);
        }
      }
    } catch (e) {
      // Stream closed or error - this is normal on disconnect
      if (!(e instanceof Error && e.message.includes('aborted'))) {
        console.error("Stream error:", e);
      }
    }
  }, []);

  // Main connection function
  const connect = useCallback(async () => {
    if (isConnectingRef.current) return;
    isConnectingRef.current = true;

    try {
      setStatus('Connecting...');

      // Fetch the cert hash from the backend
      const response = await fetch(`${SERVER_URL}/cert-hash`);
      if (!response.ok) {
        throw new Error(`Failed to fetch cert hash: ${response.status}`);
      }
      const data = await response.json();
      const certHash = data.hash;

      const hashBytes = hexToUint8Array(certHash);
      const transport = new WebTransport(`${SERVER_URL}/connect`, {
        serverCertificateHashes: [
          {
            algorithm: "sha-256",
            value: hashBytes.buffer.slice(hashBytes.byteOffset, hashBytes.byteOffset + hashBytes.byteLength) as ArrayBuffer,
          },
        ],
      });

      transportRef.current = transport;

      await transport.ready;
      setStatus('Connected (QUIC)');

      // Handle connection close for reconnection
      transport.closed.then(() => {
        setStatus('Disconnected');
        transportRef.current = null;

        if (shouldReconnectRef.current) {
          console.log(`Reconnecting in ${RECONNECT_DELAY_MS}ms...`);
          setTimeout(() => {
            isConnectingRef.current = false;
            connect();
          }, RECONNECT_DELAY_MS);
        }
      }).catch((err) => {
        console.error("Transport closed with error:", err);
      });

      // Handle incoming unidirectional streams
      const streams = transport.incomingUnidirectionalStreams;
      const reader = streams.getReader();

      while (true) {
        const { value: stream, done } = await reader.read();
        if (done) break;
        readStream(stream);
      }
    } catch (error) {
      console.error("Connection failed:", error);
      const errorMessage = error instanceof Error ? error.message : "Unknown error";
      setStatus(`Error: ${errorMessage}`);

      // Attempt reconnection on error
      if (shouldReconnectRef.current) {
        setTimeout(() => {
          isConnectingRef.current = false;
          connect();
        }, RECONNECT_DELAY_MS);
      }
    } finally {
      isConnectingRef.current = false;
    }
  }, [readStream]);

  // Handle document text changes with proper CRDT incremental updates
  const handleDocChange = useCallback((e: React.ChangeEvent<HTMLTextAreaElement>) => {
    const newText = e.target.value;
    const yDoc = yDocRef.current;
    const yText = yDoc.getText('shared');
    const oldText = yText.toString();

    // Skip if no change
    if (newText === oldText) return;

    // Calculate minimal diff to preserve CRDT merge semantics
    const { position, deleteCount, insertText } = calculateDiff(oldText, newText);

    // Apply only the changed portion
    yDoc.transact(() => {
      if (deleteCount > 0) {
        yText.delete(position, deleteCount);
      }
      if (insertText.length > 0) {
        yText.insert(position, insertText);
      }
    });
  }, []);

  // Setup Yjs document listeners
  useEffect(() => {
    const yDoc = yDocRef.current;
    const yText = yDoc.getText('shared');

    // Initial display
    const initialText = yText.toString();
    if (initialText) {
      setDocText(initialText);
    }

    const updateHandler = (update: Uint8Array, origin: unknown) => {
      // If origin is 'remote', don't send back
      if (origin !== 'remote') {
        syncDocument(update);
      }
      setDocText(yText.toString());
    };

    yDoc.on('update', updateHandler);

    return () => {
      yDoc.off('update', updateHandler);
    };
  }, [syncDocument]);

  // Cleanup on unmount
  useEffect(() => {
    return () => {
      shouldReconnectRef.current = false;
      if (transportRef.current) {
        transportRef.current.close();
        transportRef.current = null;
      }
    };
  }, []);

  const isConnected = status.includes('Connected');

  return (
    <div className="app-container">
      <h1>QUIC / Yjs Real-Time Sync</h1>

      <div className="counter-display">
        Counter: {count}
      </div>

      <div className="status-bar">
        Status: <strong className={isConnected ? 'status-connected' : 'status-disconnected'}>
          {status}
        </strong>
      </div>

      <button
        onClick={connect}
        disabled={isConnected || status === 'Connecting...'}
        className="connect-button"
      >
        {status === 'Disconnected' ? 'Start QUIC Stream' : 'Running...'}
      </button>

      <h3>Shared Document (Yjs + WebTransport):</h3>
      <div className="document-container">
        <textarea
          value={docText}
          onChange={handleDocChange}
          disabled={!isConnected}
          placeholder={isConnected ? "Start typing to sync..." : "Connect to start..."}
          className="document-textarea"
        />
      </div>

      <h3>Incoming Messages:</h3>
      <div className="messages-container">
        {messages.length === 0 ? (
          <div className="message-placeholder">No messages yet...</div>
        ) : (
          messages.map((msg, i) => (
            <div key={i} className="message-item">
              {msg}
            </div>
          ))
        )}
      </div>
    </div>
  );
}

export default App;
