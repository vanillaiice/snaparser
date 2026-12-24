/*
Snaparser imports Snapchat JSON exports and serves an embedded archive browser.
*/
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"
	"github.com/vanillaiice/snaparser/v2/db"
	"github.com/vanillaiice/snaparser/v2/frontend"
	"github.com/vanillaiice/snaparser/v2/parser"
)

const version = "2.1.1"

func main() {
	if err := newApp().Run(context.Background(), os.Args); err != nil {
		log.Print(err)

		// A double-clicked binary has no arguments and its console closes on exit.
		if len(os.Args) == 1 {
			fmt.Fprint(os.Stderr, "\nPress Enter to close...")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		}

		os.Exit(1)
	}
}

func newApp() *cli.Command {
	var configPath string

	source := configSources(&configPath)

	return &cli.Command{
		Name:    "snaparser",
		Suggest: true,
		Version: version,
		Authors: []any{"vanillaiice <vanillaiice1@proton.me>"},
		Usage:   "browse and search a local Snapchat export (serves the archive when run without a command)",
		Flags: append([]cli.Flag{
			&cli.StringFlag{
				Name: "config", Aliases: []string{"c"}, Value: defaultConfigFile,
				Destination: &configPath, Usage: "TOML configuration file (optional at the default path)",
			},
		}, serveFlags(source, true, true)...),
		Action: serve,
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			return ctx, validateConfig(configPath, c.IsSet("config"))
		},
		Commands: []*cli.Command{
			{
				Name:  "import",
				Usage: "create or replace an archive database from a Snapchat export folder or .zip",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "data", Sources: source("data"), Usage: "Snapchat export: a .zip, or the unzipped root containing json/ and chat_media/"},
					extractFlag(source("extract_to")),
					databaseFlag(source("db")),
				},
				Action: importCommand,
			},
			{
				Name:   "serve",
				Usage:  "browse an imported archive in the embedded web frontend",
				Flags:  serveFlags(source, false, false),
				Action: serve,
			},
		},
	}
}

// serveFlags returns the server flags. The root command (run with no subcommand,
// e.g. by double-clicking the binary) uses local flags so they do not leak into
// import, and opens the browser by default.
func serveFlags(source func(string) cli.ValueSourceChain, local, open bool) []cli.Flag {
	flags := []cli.Flag{
		databaseFlag(source("db")),
		&cli.StringFlag{Name: "data", Sources: source("data"), Usage: "import this export folder or .zip before serving (replaces the selected archive)"},
		extractFlag(source("extract_to")),
		&cli.StringFlag{
			Name: "listen", Value: "127.0.0.1:8080", Sources: source("server.listen"),
			Usage: "HTTP listen address",
			Validator: func(address string) error {
				if strings.TrimSpace(address) == "" {
					return errors.New("listen address must not be empty")
				}

				return nil
			},
		},
		&cli.StringFlag{
			Name: "allowed-hosts", Sources: source("server.allowed_hosts"),
			Usage: "comma-separated host names to accept besides localhost, IP addresses, and the listen host",
		},
		timeoutFlag("read-header-timeout", 5*time.Second, source),
		timeoutFlag("read-timeout", 15*time.Second, source),
		timeoutFlag("write-timeout", 30*time.Second, source),
		timeoutFlag("idle-timeout", 60*time.Second, source),
		timeoutFlag("shutdown-timeout", 5*time.Second, source),
		&cli.BoolFlag{Name: "open", Value: open, Usage: "open the archive in the default web browser once the server is listening"},
	}

	if local {
		for _, flag := range flags {
			switch f := flag.(type) {
			case *cli.StringFlag:
				f.Local = true
			case *cli.DurationFlag:
				f.Local = true
			case *cli.BoolFlag:
				f.Local = true
			}
		}
	}

	return flags
}

func importArchive(ctx context.Context, data, extractTo, path string) (int, string, error) {
	directory, err := parser.ResolveExport(ctx, data, extractTo)
	if err != nil {
		return 0, "", err
	}

	// Parse every supplied file before opening the database or running migrations.
	backup, err := parser.LoadBackup(directory)
	if err != nil {
		return 0, "", err
	}

	store, err := db.Open(path)
	if err != nil {
		return 0, "", fmt.Errorf("open archive: %w", err)
	}

	defer store.Close()

	if err := store.Import(ctx, backup); err != nil {
		return 0, "", err
	}

	return len(backup.Filenames), backup.ExportDirectory, nil
}

func importCommand(ctx context.Context, c *cli.Command) error {
	if strings.TrimSpace(c.String("data")) == "" {
		return errors.New("import requires --data or a nonempty data value in the TOML configuration")
	}

	count, directory, err := importArchive(ctx, c.String("data"), c.String("extract-to"), c.String("db"))
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(c.Root().Writer, "Imported %d JSON files from %s into %s\n", count, directory, c.String("db"))

	return err
}

func serve(ctx context.Context, c *cli.Command) error {
	if c.String("data") != "" {
		if err := importCommand(ctx, c); err != nil {
			return err
		}
	}

	viewer, err := frontend.OpenArchive(ctx, c.String("db"))
	if err != nil {
		return err
	}

	defer viewer.Close()

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)

	defer stop()

	server := &http.Server{
		Addr: c.String("listen"), Handler: checkHost(viewer, c.String("listen"), c.String("allowed-hosts")),
		ReadHeaderTimeout: c.Duration("read-header-timeout"),
		ReadTimeout:       c.Duration("read-timeout"),
		WriteTimeout:      c.Duration("write-timeout"),
		IdleTimeout:       c.Duration("idle-timeout"),
	}

	done := make(chan struct{})

	defer close(done)

	shutdown := make(chan error, 1)

	go func() {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), c.Duration("shutdown-timeout"))

			defer cancel()

			shutdown <- server.Shutdown(shutdownCtx)

		case <-done:
		}
	}()

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}

	url := "http://" + listener.Addr().String()

	log.Printf("Snaparser archive: %s (press Ctrl+C or close this window to stop)", url)

	if c.Bool("open") {
		if err := openBrowser(url); err != nil {
			log.Printf("Could not open a browser automatically: %v", err)
		}
	}

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return <-shutdown
}
