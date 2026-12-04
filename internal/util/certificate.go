package util

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"net"
	"time"
)

type HytaleCertificate struct {
	Certificate *x509.Certificate
	KeyPair     *ecdsa.PrivateKey
	Fingerprint string
}

func NewSelfSignedCertificate() (HytaleCertificate, error) {
	pk, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return HytaleCertificate{}, fmt.Errorf("generate EC key: %w", err)
	}

	now := time.Now().UTC()
	notBefore := now.Add(-5 * time.Minute)
	notAfter := now.AddDate(1, 0, 0)

	template := x509.Certificate{
		Subject:               pkix.Name{CommonName: "Hytale Server"},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  false,
		BasicConstraintsValid: true,
		SignatureAlgorithm:    x509.ECDSAWithSHA256,
	}

	bytes, err := x509.CreateCertificate(rand.Reader, &template, &template, pk.Public(), pk)
	if err != nil {
		return HytaleCertificate{}, fmt.Errorf("sign certificate: %w", err)
	}

	cert, err := x509.ParseCertificate(bytes)
	if err != nil {
		return HytaleCertificate{}, fmt.Errorf("parse generated certificate: %w", err)
	}

	return HytaleCertificate{
		Certificate: cert,
		KeyPair:     pk,
		Fingerprint: CertificateFingerprint(cert),
	}, nil
}

func CertificateFingerprint(cert *x509.Certificate) string {
	digest := sha256.Sum256(cert.Raw)
	return base64.RawURLEncoding.EncodeToString(digest[:])
}
