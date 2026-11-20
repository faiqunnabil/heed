// Command ubot is a self-hosted academic assistant bot for Discord.
package main

import (
	"fmt"
	"io"
	"os"
)

// version is overridden at build time: -ldflags "-X main.version=v0.1.0".
var version = "dev"

const usageText = `ubot - asisten akademik untuk Discord

Pemakaian:
  ubot serve                    jalankan bot
  ubot sync [--check]           sinkronkan tugas dari Brone sekali (--check: hanya uji, tidak menyimpan)
  ubot secret set <nama>        simpan secret terenkripsi (nilai dibaca dari stdin)
  ubot secret list              tampilkan nama secret yang tersimpan
  ubot secret delete <nama>     hapus secret
  ubot keygen                   buat UBOT_ENCRYPTION_KEY baru
  ubot version                  tampilkan versi

Konfigurasi lewat environment variable; lihat .env.example dan README.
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
		fmt.Fprintln(stdout, "ubot", version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
	default:
		fmt.Fprintf(stderr, "perintah tidak dikenal: %q\n\n%s", cmd, usageText)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}
