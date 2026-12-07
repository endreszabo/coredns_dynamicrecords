package cmd

import (
	"flag"
	"fmt"
	"os"

	"github.com/miekg/dns"

	"github.com/endreszabo/coredns_dynamicrecords/client/internal/expiry"
	"github.com/endreszabo/coredns_dynamicrecords/client/internal/fanout"
	"github.com/endreszabo/coredns_dynamicrecords/client/internal/httpclient"
	"github.com/endreszabo/coredns_dynamicrecords/protocol"
)

const addUsage = `Usage: drctl add [flags] "name. ttl IN TYPE rdata" [...]

Add one or more DNS records (an RRset) to one or more dynamicrecords servers
via the HTTPS API. All records must share the same qname and qtype.

Flags:
`

// RunAdd implements the "add" subcommand. Returns exit code.
func RunAdd(args []string) int {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, addUsage)
		fs.PrintDefaults()
	}

	var cf commonFlags
	cf.register(fs)

	var expiryStr string
	var replace bool
	fs.StringVar(&expiryStr, "expiry", "", "record expiry: Go duration (\"30m\") or Unix timestamp (required)")
	fs.BoolVar(&replace, "replace", false, "replace all existing batches for this qname+qtype")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	records := fs.Args()
	if len(records) == 0 {
		fmt.Fprintln(os.Stderr, "error: at least one record argument is required")
		usageAndExit(fs)
	}

	// Validate records client-side before sending.
	for i, r := range records {
		if _, err := dns.NewRR(r); err != nil {
			fmt.Fprintf(os.Stderr, "error: record %d %q: %v\n", i+1, r, err)
			return 1
		}
	}

	if expiryStr == "" {
		fmt.Fprintln(os.Stderr, "error: --expiry is required")
		usageAndExit(fs)
	}
	exp, err := expiry.Parse(expiryStr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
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

	results := fanout.Do(servers, func(addr string) (protocol.APIResponse, error) {
		return httpclient.AddRecords(addr, tlsCfg, records, exp, replace)
	})

	exitCode := 0
	for _, r := range results {
		if r.Err != nil {
			printResult(r.Server, false, r.Err.Error())
			exitCode = 1
		} else if !r.Resp.OK {
			printResult(r.Server, false, r.Resp.Error)
			exitCode = 1
		} else {
			printResult(r.Server, true, r.Resp.Message)
		}
	}
	return exitCode
}
