// Package mtls builds a *tls.Config for mTLS client connections.
package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
)

// Build returns a *tls.Config that presents the given client certificate and
// verifies the server against the provided CA. TLS 1.3 is the minimum version.
//
// NextProtos is intentionally left nil; callers must set it to the appropriate
// ALPN list before use:
//   - HTTPS:       []string{"h2", "http/1.1"}
//   - FrameStreams: []string{protocol.FstrmALPN}
func Build(certFile, keyFile, caFile string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load client cert/key: %w", err)
	}

	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("parse CA certificate from %s", caFile)
	}

	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      pool,
		MinVersion:   tls.VersionTLS13,
	}, nil
}
