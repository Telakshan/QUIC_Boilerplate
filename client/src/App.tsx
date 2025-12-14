import { useEffect, useRef, useState } from "react";
import { APITester } from "./APITester";
import "./index.css";

import logo from "./logo.svg";
import reactLogo from "./react.svg";

function hexToUint8Array(hex: string) {
  return new Uint8Array(hex.match(/.{1,2}/g)!.map(byte => parseInt(byte, 16)));
}

export function App() {
  const [messages, setMessages] = useState<string[]>([]);
  const [count, setCount] = useState<number>(0);
  const [status, setStatus] = useState<string>("Disconnected");
  const transportRef = useRef<WebTransport>(null);

  const [docText, setDocText] = useState("Type here to sync...");
  const [serverText, setServerText] = useState("");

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
          // Handle the individual stream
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
    const decoder = new TextDecoder();

    try {
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;

        const text = decoder.decode(value);
        if (text.startsWith("Counter:")) {
          setMessages(prev => [...prev.slice(-9), text]);
          setCount(parseInt(text.split(":")[1]));
        } else {
          // It's a document update from the server (broadcast)
          setDocText(text);
          setServerText(text);
        }
      }
    } catch (e) {
      console.error("Stream error", e);
    }
  };

  const syncDocument = async (text: string) => {
    if (!transportRef.current) return;
    try {
      const stream = await transportRef.current.createBidirectionalStream();
      const writer = stream.writable.getWriter();
      // We don't read from this stream anymore, the update comes via broadcast (UniStream)

      await writer.write(new TextEncoder().encode(text));
      await writer.close();
    } catch (e) {
      console.error("Sync failed", e);
    }
  };

  const handleDocChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
    const newText = e.target.value;
    setDocText(newText);
    syncDocument(newText);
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
      <h1>QUIC / WebTransport Boilerplate</h1>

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

      <h3>Shared Document (Bidirectional Echo):</h3>
      <div style={{ marginBottom: '20px', display: 'flex', gap: '20px' }}>
        <div style={{ flex: 1 }}>
          <label style={{ display: 'block', marginBottom: '5px' }}>Your Version:</label>
          <textarea
            value={docText}
            onChange={handleDocChange}
            disabled={!status.includes('Connected')}
            style={{ width: '100%', height: '100px', padding: '10px' }}
          />
        </div>
        <div style={{ flex: 1 }}>
          <label style={{ display: 'block', marginBottom: '5px', color: 'black' }}>Server Echo:</label>
          <div style={{
            width: '100%',
            height: '100px',
            padding: '10px',
            background: '#eef',
            borderRadius: '4px',
            whiteSpace: 'pre-wrap',
            color: 'black'
          }}>
            {serverText}
          </div>
        </div>
      </div>

      <h3>Incoming Data (Server Push):</h3>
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
