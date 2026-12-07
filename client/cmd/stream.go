package cmd

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/endreszabo/coredns_dynamicrecords/client/internal/expiry"
	"github.com/endreszabo/coredns_dynamicrecords/client/internal/fstrmclient"
	"github.com/endreszabo/coredns_dynamicrecords/protocol"
)

const streamUsage = `Usage: drctl stream [flags]

Read DNS RRsets from stdin and stream them to one or more dynamicrecords
servers via the FrameStreams protocol. Each non-blank, non-comment line must
be a JSON object in the following format:

  {"op":"add","records":["name. ttl IN TYPE rdata",...]}
  {"op":"delete","records":["name. ttl IN TYPE rdata",...]}
  {"op":"add","records":[...],"replace":true}

The "expiry" field in the JSON is ignored; use --expiry instead.
Lines beginning with '#' and blank lines are skipped.

Flags:
`

// lineFrame is the JSON shape accepted on stdin. Expiry is parsed but
// overridden by the --expiry flag.
type lineFrame struct {
	Op      string   `json:"op"`
	Records []string `json:"records"`
	Replace bool     `json:"replace"`
}

// RunStream implements the "stream" subcommand. Returns exit code.
func RunStream(args []string) int {
	fs := flag.NewFlagSet("stream", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, streamUsage)
		fs.PrintDefaults()
	}

	var cf commonFlags
	cf.register(fs)

	var expiryStr string
	var replace bool
	fs.StringVar(&expiryStr, "expiry", "", "default expiry for add operations: Go duration (\"30m\") or Unix timestamp (required)")
	fs.BoolVar(&replace, "replace", false, "default replace flag for add operations")

	if err := fs.Parse(args); err != nil {
		return 2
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

	// One buffered channel per server.
	const chanBuf = 16
	chans := make([]chan protocol.FstrmFrame, len(servers))
	for i := range chans {
		chans[i] = make(chan protocol.FstrmFrame, chanBuf)
	}

	// errCounts tracks per-server fatal error counts.
	errCounts := make([]atomic.Int64, len(servers))

	var wg sync.WaitGroup
	for i, addr := range servers {
		wg.Add(1)
		go func(idx int, a string, ch <-chan protocol.FstrmFrame) {
			defer wg.Done()

			sess, err := fstrmclient.Dial(a, tlsCfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[%s] dial error: %v\n", a, err)
				errCounts[idx].Add(1)
				// Drain channel so the stdin reader never blocks on this server.
				for range ch {
				}
				return
			}

			for frame := range ch {
				resp, err := sess.Send(frame)
				if err != nil {
					fmt.Fprintf(os.Stderr, "[%s] send error: %v\n", a, err)
					errCounts[idx].Add(1)
					// Fatal — drain remaining frames and exit goroutine.
					for range ch {
					}
					sess.Close()
					return
				}
				if resp.OK {
					fmt.Printf("[%s] ACK  op=%-6s %s\n", a, frame.Op, resp.Message)
				} else {
					fmt.Printf("[%s] NACK op=%-6s %s\n", a, frame.Op, resp.Error)
					errCounts[idx].Add(1)
				}
			}

			if err := sess.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "[%s] close error: %v\n", a, err)
				errCounts[idx].Add(1)
			}
		}(i, addr, chans[i])
	}

	// Read stdin and fan out each frame to all server channels.
	scanner := bufio.NewScanner(os.Stdin)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		if line == "" || line[0] == '#' {
			continue
		}

		var lf lineFrame
		if err := json.Unmarshal([]byte(line), &lf); err != nil {
			fmt.Fprintf(os.Stderr, "line %d: invalid JSON: %v\n", lineNum, err)
			continue
		}
		if lf.Op == "" {
			fmt.Fprintf(os.Stderr, "line %d: missing \"op\" field\n", lineNum)
			continue
		}
		if len(lf.Records) == 0 {
			fmt.Fprintf(os.Stderr, "line %d: missing \"records\" field\n", lineNum)
			continue
		}

		// Use per-line replace if set, otherwise fall back to --replace flag.
		frameReplace := replace || lf.Replace

		frame := protocol.FstrmFrame{
			Op:      lf.Op,
			Records: lf.Records,
			Expiry:  exp,
			Replace: frameReplace,
		}

		for _, ch := range chans {
			ch <- frame
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "stdin read error: %v\n", err)
	}

	// Signal EOF to all server goroutines.
	for _, ch := range chans {
		close(ch)
	}
	wg.Wait()

	for i := range errCounts {
		if errCounts[i].Load() > 0 {
			return 1
		}
	}
	return 0
}
