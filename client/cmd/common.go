// Package cmd contains the subcommand implementations for drctl.
package cmd

import (
	"crypto/tls"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/endreszabo/coredns_dynamicrecords/client/internal/mtls"
)

// commonFlags holds flags shared across all subcommands.
type commonFlags struct {
	serverRaw string
	cert      string
	key       string
	ca        string
}

func (c *commonFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&c.serverRaw, "server", "", "comma-separated server address(es), e.g. host:8053,host2:8053 (required)")
	fs.StringVar(&c.cert, "cert", "", "client certificate PEM file (required)")
	fs.StringVar(&c.key, "key", "", "client private key PEM file (required)")
	fs.StringVar(&c.ca, "ca", "", "CA certificate PEM file for server verification (required)")
}

// servers splits the comma-separated server list and validates it is non-empty.
func (c *commonFlags) servers() ([]string, error) {
	if c.serverRaw == "" {
		return nil, fmt.Errorf("--server is required")
	}
	var out []string
	for _, s := range strings.Split(c.serverRaw, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("--server must contain at least one address")
	}
	return out, nil
}

// tlsConfig validates cert/key/ca flags and builds a *tls.Config.
func (c *commonFlags) tlsConfig() (*tls.Config, error) {
	if c.cert == "" {
		return nil, fmt.Errorf("--cert is required")
	}
	if c.key == "" {
		return nil, fmt.Errorf("--key is required")
	}
	if c.ca == "" {
		return nil, fmt.Errorf("--ca is required")
	}
	return mtls.Build(c.cert, c.key, c.ca)
}

// usageAndExit prints the flag set's usage text and exits with code 2.
func usageAndExit(fs *flag.FlagSet) {
	fs.Usage()
	os.Exit(2)
}

// printResult prints a single-server result line to stdout.
// Format:  server  OK/FAIL  message
func printResult(server string, ok bool, msg string) {
	status := "OK  "
	if !ok {
		status = "FAIL"
	}
	fmt.Printf("%-30s  %s  %s\n", server, status, msg)
}
