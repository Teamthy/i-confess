// Command bible-registry emits the reviewed translation registry as JSON.
//
// The registry in internal/bible/registry.go is the source of truth for
// every edition the platform has reviewed — identity, coverage, licence and
// the exact file and SHA-256 its text came from. The API serves the same
// document at GET /v1/bible/registry, which is what the web translations page
// reads; no client bundles a copy.
//
// Usage, from server/:
//
//	go run ./cmd/bible-registry [file]
//
// With no argument (or "-") it writes to stdout.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Teamthy/i-confess/internal/bible"
)

func main() {
	document, err := bible.RegistryJSON()
	if err != nil {
		fmt.Fprintln(os.Stderr, "bible-registry:", err)
		os.Exit(1)
	}
	if len(os.Args) < 2 || os.Args[1] == "-" {
		if _, err := os.Stdout.Write(document); err != nil {
			fmt.Fprintln(os.Stderr, "bible-registry:", err)
			os.Exit(1)
		}
		return
	}
	if err := os.WriteFile(os.Args[1], document, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "bible-registry:", err)
		os.Exit(1)
	}
	var registry bible.RegistryDocument
	if err := json.Unmarshal(document, &registry); err != nil {
		fmt.Fprintln(os.Stderr, "bible-registry:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "bible-registry: wrote %s (%d versions, %d languages)\n",
		os.Args[1], registry.VersionCount, registry.LanguageCount)
}
