package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"heed/internal/config"
	"heed/internal/present"
	"heed/internal/secrets"
)

func cmdKeygen(stdout io.Writer) error {
	k, err := secrets.GenerateKey()
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s=%s\n", config.EnvEncryptionKey, k)
	return nil
}

func cmdSync(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "fetch only, do not save anything")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := loadConfig(config.ModeCLI)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	log := cfg.Log.NewLogger(stderr)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	rt, err := newRuntime(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer rt.close()

	if *check {
		items, err := rt.brone.Fetch(ctx)
		if err != nil {
			return err
		}
		sort.Slice(items, func(i, j int) bool { return items[i].DueAt.Before(items[j].DueAt) })
		fmt.Fprintf(stdout, "OK: %d items found in Brone (nothing saved)\n", len(items))
		now := rt.clock.Now()
		shown := 0
		for _, it := range items {
			if it.DueAt.Before(now) {
				continue
			}
			fmt.Fprintf(stdout, "  - %s | %s | %s\n", present.DueLine(it.DueAt, cfg.Timezone), it.Course, it.Title)
			shown++
			if shown == 10 {
				break
			}
		}
		return nil
	}

	rep, err := rt.syncer.Run(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Sync complete: %d fetched, %d new, %d updated, %d reopened, %d removed, %d ignored\n",
		rep.Fetched, rep.Added, rep.Updated, rep.Reopened, rep.Removed, rep.Ignored)
	return nil
}

func cmdSecret(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: heed secret set|list|delete")
	}
	cfg, err := loadConfig(config.ModeCLI)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	log := cfg.Log.NewLogger(stderr)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rt, err := newRuntime(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer rt.close()

	switch args[0] {
	case "set":
		if len(args) != 2 {
			return errors.New("usage: heed secret set <name>   (value read from stdin)")
		}
		value, err := readSecret(stdin, stderr, args[1])
		if err != nil {
			return err
		}
		if err := rt.vault.Set(ctx, args[1], value); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Secret %q saved (encrypted).\n", args[1])
	case "list":
		names, err := rt.vault.Names(ctx)
		if err != nil {
			return err
		}
		if len(names) == 0 {
			fmt.Fprintln(stdout, "(no secrets stored)")
		}
		for _, n := range names {
			fmt.Fprintln(stdout, n)
		}
	case "delete":
		if len(args) != 2 {
			return errors.New("usage: heed secret delete <name>")
		}
		if err := rt.vault.Delete(ctx, args[1]); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Secret %q deleted.\n", args[1])
	default:
		return fmt.Errorf("unknown subcommand: %q", args[0])
	}
	return nil
}

func readSecret(stdin io.Reader, stderr io.Writer, name string) (string, error) {
	if f, ok := stdin.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			fmt.Fprintf(stderr, "Enter the value for %q (input is VISIBLE; piping it in is safer, see the README): ", name)
		}
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "", errors.New("empty value")
	}
	return line, nil
}
