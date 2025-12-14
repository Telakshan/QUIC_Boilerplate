import { useEffect, useRef, useState } from "react";
import * as Y from "yjs";
import "./index.css";

function hexToUint8Array(hex: string) {
  return new Uint8Array(hex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
}

export function App() {
  const [messages, setMessages] = useState<string[]>([]);
  const [count, setCount] = useState<number>(0);
  const [status, setStatus] = useState<string>("Disconnected");
  const transportRef = useRef<WebTransport>(null);

  const yDocRef = useRef<Y.Doc>(new Y.Doc());
  const [docText, setDocText] = useState("Type here to sync...");

  // No separate serverText needed, docText IS the sync state

  useEffect(() => {
    const yDoc = yDocRef.current;
    const yText = yDoc.getText('shared');

    // Initial display
    setDocText(yText.toString() || "Type here to sync...");

    const updateHandler = (update: Uint8Array, origin: any) => {
      // If origin is 'remote', it applied an update from server, so DON'T send it back.
      if (origin !== 'remote') {
        syncDocument(update);
      }
      setDocText(yText.toString());
    };

    yDoc.on('update', updateHandler);

    return () => {
      yDoc.off('update', updateHandler);
    }
  }, []);

  const connect = async () => {
    try {
      setStatus('Connecting...');

      // Fetch the cert hash from the backend
      try {
        const response = await fetch("https://localhost:4433/cert-hash");
        if (!response.ok) throw new Error("Failed to fetch cert hash");
        const data = await response.json();
        const certHash = data.hash;

        const transport = new WebTransport("https://localhost:4433/counter", {
          serverCertificateHashes: [
            {
              algorithm: "sha-256",
              value: hexToUint8Array(certHash),
            },
          ],
        });

        transportRef.current = transport;

        await transport.ready;
        setStatus('Connected (QUIC)');

        // Handle incoming unidirectional streams
        const streams = transport.incomingUnidirectionalStreams;
        const reader = streams.getReader();

        while (true) {
          const { value: stream, done } = await reader.read();
          if (done) break;
          readStream(stream);
        }
      } catch (err: any) {
        console.error("Connection/Hash fetch failed", err);
        setStatus(`Error: ${err?.message}`);
        return;
      }

    } catch (error: any) {
      console.error("Connection failed", error);
      setStatus(`Error: ${error?.message}`);
    }
  };

  const readStream = async (stream: any) => {
    const reader = stream.getReader();

    try {
      while (true) {
        const { value, done } = await reader.read(); // value is Uint8Array
        if (done) break;

        // Check if it's "Counter:" text or Yjs binary
        // "Counter:" is [67, 111, 117, 110, 116, 101, 114, 58]
        // Yjs updates usually start with decoding struct, often not ASCII text logic

        const prefix = new TextDecoder().decode(value.slice(0, 8));
        if (prefix === "Counter:") {
          const text = new TextDecoder().decode(value);
          setMessages(prev => [...prev.slice(-9), text]);
          setCount(parseInt(text.split(":")[1]));
        } else {
          // Treat as Yjs Update
          Y.applyUpdate(yDocRef.current, value, 'remote');
        }
      }
    } catch (e) {
      console.error("Stream error", e);
    }
  };

  const syncDocument = async (data: Uint8Array) => {
    if (!transportRef.current) return;
    try {
      const stream = await transportRef.current.createBidirectionalStream();
      const writer = stream.writable.getWriter();

      await writer.write(data);
      await writer.close();
    } catch (e) {
      console.error("Sync failed", e);
    }
  };

  const handleDocChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    const newText = e.target.value;
    const yDoc = yDocRef.current;
    const yText = yDoc.getText('shared');

    yDoc.transact(() => {
      yText.delete(0, yText.length);
      yText.insert(0, newText);
    });
  };

  useEffect(() => {
    return () => {
      if (transportRef.current) {
        transportRef.current.close();
      }
    };
  }, []);

  return (
    <div style={{ padding: '20px', fontFamily: 'sans-serif' }}>
      <h1>QUIC / Yjs Real-Time Sync</h1>

      <h1>
        Counter: {count}
      </h1>

      <div style={{ marginBottom: '20px' }}>
        Status: <strong>{status}</strong>
      </div>

      <button
        onClick={connect}
        disabled={status.includes('Connected')}
        style={{ padding: '10px 20px', fontSize: '16px' }}
      >
        {status === 'Disconnected' ? 'Start QUIC Stream' : 'Running...'}
      </button>

      <h3>Shared Document (Yjs + WebTransport):</h3>
      <div style={{ marginBottom: '20px', display: 'flex', gap: '20px' }}>
        <div style={{ flex: 1 }}>
          <textarea
            value={docText}
            onChange={handleDocChange}
            disabled={!status.includes('Connected')}
            placeholder="Wait for connection..."
            style={{ width: '100%', height: '300px', padding: '10px' }}
          />
        </div>
      </div>

      <h3>Incoming Messages:</h3>
      <div style={{
        background: '#f4f4f4',
        padding: '10px',
        borderRadius: '5px',
        minHeight: '200px'
      }}>
        {messages.map((msg, i) => (
          <div key={i} style={{ borderBottom: '1px solid #ddd', color: 'black' }}>
            {msg}
          </div>
        ))}
      </div>
    </div>
  );
}

export default App;
