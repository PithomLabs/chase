package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/pithomlabs/chase/internal/keygen"
)

// chase-keygen is an agent-run helper for the zero-CLI key provisioning path.
// It writes key material only to files created with mode 0600 and never prints
// private key values to stdout or stderr.
func main() {
	dir := flag.String("dir", "", "private temporary output directory")
	kid := flag.String("kid", "core-v1", "Core signing key id")
	flag.Parse()
	if strings.TrimSpace(*dir) == "" {
		fmt.Fprintln(os.Stderr, "usage: chase-keygen -dir <private-temp-dir> -kid <kid>")
		os.Exit(2)
	}
	if err := keygen.WriteKeyFiles(*dir, *kid); err != nil {
		fmt.Fprintln(os.Stderr, "chase-keygen:", err)
		os.Exit(1)
	}
	fmt.Println("key files prepared (values withheld): core.env, agent.env, workers.env")
}
