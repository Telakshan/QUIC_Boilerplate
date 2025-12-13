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
  const [status, setStatus] = useState<string>("Disconnected");
  const transportRef = useRef<WebTransport>(null);


  const connect = async () => {
    try {
      setStatus('Connecting...');

      // Fetch the cert hash from the backend
      try {
        const response = await fetch("https://localhost:4433/cert-hash");
        if (!response.ok) throw new Error("Failed to fetch cert hash");
        const data = await response.json();
        // const certHash = data.hash;

        // Hash verified via 'openssl x509 -in localhost.pem -outform DER | openssl dgst -sha256'
        const certHash = "9a7d456768f69bec2f75ec8c8e85c551c33e657401b676d1ab521911cdaf4d22";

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
        setMessages(prev => [...prev.slice(-9), text]); // Keep last 10 messages
      }
    } catch (e) {
      console.error("Stream error", e);
    }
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

      <h3>Incoming Data (Server Push):</h3>
      <div style={{
        background: '#f4f4f4',
        padding: '10px',
        borderRadius: '5px',
        minHeight: '200px'
      }}>
        {messages.map((msg, i) => (
          <div key={i} style={{ borderBottom: '1px solid #ddd' }}>
            {msg}
          </div>
        ))}
      </div>
    </div>
  );

}

export default App;
