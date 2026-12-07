package cmd

import (
	"flag"
	"fmt"
	"os"

	"github.com/miekg/dns"

	"github.com/endreszabo/coredns_dynamicrecords/client/internal/fanout"
	"github.com/endreszabo/coredns_dynamicrecords/client/internal/httpclient"
	"github.com/endreszabo/coredns_dynamicrecords/protocol"
)

const deleteUsage = `Usage: drctl delete [flags] "name. ttl IN TYPE rdata" [...]

Delete a batch of DNS records from one or more dynamicrecords servers via the
HTTPS API. The records must exactly match a previously added batch.

Flags:
`

// RunDelete implements the "delete" subcommand. Returns exit code.
func RunDelete(args []string) int {
	fs := flag.NewFlagSet("delete", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, deleteUsage)
		fs.PrintDefaults()
	}

	var cf commonFlags
	cf.register(fs)

	if err := fs.Parse(args); err != nil {
		return 2
	}

	records := fs.Args()
	if len(records) == 0 {
		fmt.Fprintln(os.Stderr, "error: at least one record argument is required")
		usageAndExit(fs)
	}

	// Validate records client-side.
	for i, r := range records {
		if _, err := dns.NewRR(r); err != nil {
			fmt.Fprintf(os.Stderr, "error: record %d %q: %v\n", i+1, r, err)
			return 1
		}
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
		return httpclient.DeleteRecords(addr, tlsCfg, records)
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
