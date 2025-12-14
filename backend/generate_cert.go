package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log"
	"math/big"
	"os"
	"time"
)

const (
	certPath      = "certs/localhost.pem"
	keyPath       = "certs/localhost-key.pem"
	certValidDays = 10
	certRenewDays = 1 // Renew if less than this many days left
)

// generateCert generates a self-signed certificate if one doesn't exist or is expiring soon.
// Returns paths to the certificate and key files.
func generateCert() (string, string, error) {
	// Ensure certs directory exists
	if _, err := os.Stat("certs"); os.IsNotExist(err) {
		if err := os.Mkdir("certs", 0755); err != nil {
			return "", "", err
		}
	}

	// Check if existing cert is valid
	if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		x509Cert, err := x509.ParseCertificate(cert.Certificate[0])
		if err == nil {
			daysLeft := time.Until(x509Cert.NotAfter).Hours() / 24
			if daysLeft > certRenewDays {
				log.Printf("Using existing certificate (%.1f days remaining)", daysLeft)
				return certPath, keyPath, nil
			}
			log.Printf("Certificate expiring soon (%.1f days left), regenerating...", daysLeft)
		}
	}

	log.Println("Generating new self-signed certificate...")

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			Organization: []string{"WebTransport Boilerplate"},
			CommonName:   "localhost",
		},
		NotBefore: time.Now(),
		NotAfter:  time.Now().Add(time.Hour * 24 * certValidDays),

		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           nil,
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return "", "", err
	}

	certOut, err := os.Create(certPath)
	if err != nil {
		return "", "", err
	}
	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: derBytes}); err != nil {
		certOut.Close()
		return "", "", err
	}
	certOut.Close()

	keyOut, err := os.Create(keyPath)
	if err != nil {
		return "", "", err
	}
	privBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		keyOut.Close()
		return "", "", err
	}
	if err := pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: privBytes}); err != nil {
		keyOut.Close()
		return "", "", err
	}
	keyOut.Close()

	log.Printf("Generated new certificate valid for %d days", certValidDays)
	return certPath, keyPath, nil
}
