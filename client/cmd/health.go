package cmd

import (
	"flag"
	"fmt"
	"os"
	"sync"

	"github.com/endreszabo/coredns_dynamicrecords/client/internal/httpclient"
)

const healthUsage = `Usage: drctl health [flags]

Check the health of one or more dynamicrecords servers via GET /health.

Flags:
`

// RunHealth implements the "health" subcommand. Returns exit code.
func RunHealth(args []string) int {
	fs := flag.NewFlagSet("health", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, healthUsage)
		fs.PrintDefaults()
	}

	var cf commonFlags
	cf.register(fs)

	if err := fs.Parse(args); err != nil {
		return 2
	}

	servers, err := cf.servers()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	tlsCfg, err := cf.tlsConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	type healthResult struct {
		server string
		body   string
		err    error
	}

	ch := make(chan healthResult, len(servers))
	var wg sync.WaitGroup
	for _, addr := range servers {
		wg.Add(1)
		go func(a string) {
			defer wg.Done()
			body, err := httpclient.Health(a, tlsCfg)
			ch <- healthResult{server: a, body: body, err: err}
		}(addr)
	}
	wg.Wait()
	close(ch)

	// Collect and sort by server for stable output.
	results := make([]healthResult, 0, len(servers))
	for r := range ch {
		results = append(results, r)
	}
	// Simple insertion sort (small N).
	for i := 1; i < len(results); i++ {
		for j := i; j > 0 && results[j].server < results[j-1].server; j-- {
			results[j], results[j-1] = results[j-1], results[j]
		}
	}

	exitCode := 0
	for _, r := range results {
		fmt.Printf("=== %s ===\n", r.server)
		if r.err != nil {
			fmt.Fprintf(os.Stderr, "FAIL: %v\n", r.err)
			exitCode = 1
		} else {
			fmt.Println(r.body)
		}
	}
	return exitCode
}
