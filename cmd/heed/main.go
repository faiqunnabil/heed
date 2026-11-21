package main

import (
	"fmt"
	"io"
	"os"
)

var version = "dev"

const usageText = `heed - academic assistant for Discord

Usage:
  heed serve                    run the bot
  heed sync [--check]           sync tasks from Brone once (--check: fetch only, save nothing)
  heed secret set <name>        store an encrypted secret (value read from stdin)
  heed secret list              list stored secret names
  heed secret delete <name>     delete a secret
  heed keygen                   generate a new HEED_ENCRYPTION_KEY
  heed version                  print the version

Configuration is read from environment variables; see .env.example and the README.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	cmd, rest := args[0], args[1:]

	var err error
	switch cmd {
	case "serve":
		err = cmdServe(stderr)
	case "sync":
		err = cmdSync(rest, stdout, stderr)
	case "secret":
		err = cmdSecret(rest, stdin, stdout, stderr)
	case "keygen":
		err = cmdKeygen(stdout)
	case "version", "-v", "--version":
		fmt.Fprintln(stdout, "heed", version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
	default:
		fmt.Fprintf(stderr, "unknown command: %q\n\n%s", cmd, usageText)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}
