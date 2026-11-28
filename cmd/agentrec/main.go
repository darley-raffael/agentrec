// Command agentrec stores structured data for AI agents in recfiles and
// exposes it through a CLI and an MCP server.
package main

import (
	"os"

	"github.com/darley-raffael/agentrec/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
