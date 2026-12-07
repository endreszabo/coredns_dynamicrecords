// drctl is a CLI client for the CoreDNS dynamicrecords plugin.
//
// Usage:
//
//	drctl <subcommand> [flags] [args]
//
// Subcommands:
//
//	add     Add DNS records via the HTTPS API
//	delete  Delete DNS records via the HTTPS API
//	stream  Stream DNS RRsets from stdin via the FrameStreams protocol
//	health  Check server health via the HTTPS API
package main

import (
	"fmt"
	"os"

	"github.com/endreszabo/coredns_dynamicrecords/client/cmd"
)

const usage = `drctl — CLI client for the CoreDNS dynamicrecords plugin

Usage:
  drctl <subcommand> [flags] [args]

Subcommands:
  add     Add DNS records via the HTTPS API (records from CLI args)
  delete  Delete DNS records via the HTTPS API (records from CLI args)
  stream  Stream DNS RRsets from stdin via the FrameStreams protocol
  health  Check server health via the HTTPS API

Run 'drctl <subcommand> -help' for subcommand-specific flags.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	var exitCode int
	switch os.Args[1] {
	case "add":
		exitCode = cmd.RunAdd(os.Args[2:])
	case "delete":
		exitCode = cmd.RunDelete(os.Args[2:])
	case "stream":
		exitCode = cmd.RunStream(os.Args[2:])
	case "health":
		exitCode = cmd.RunHealth(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		os.Exit(0)
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}

	os.Exit(exitCode)
}
