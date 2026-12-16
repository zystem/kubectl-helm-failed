// Command kubectl-helm_failed is the kubectl plugin "kubectl helm-failed".
package main

import (
	"os"

	"github.com/zystem/kubectl-helm-failed/internal/cli"
)

// Set by -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	cli.Version, cli.Commit = version, commit
	os.Exit(cli.Run(os.Args[1:], cli.DefaultEnv()))
}
