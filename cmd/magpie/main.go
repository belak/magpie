package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/belak/x/slogx"
	"github.com/peterbourgon/ff/v4"
	"github.com/peterbourgon/ff/v4/ffhelp"
)

// version is stamped with -ldflags "-X main.version=...".
var version string

type rootConfig struct {
	logFormat slogx.Format
	logLevel  slogx.Level
}

func main() {
	rootFlags := ff.NewFlagSet("magpie")

	root := &rootConfig{
		logFormat: slogx.FormatJSON,
		logLevel:  slogx.LevelInfo,
	}
	rootFlags.ValueLong("log-format", &root.logFormat, "log output format (json, pretty, or text)")
	rootFlags.ValueLong("log-level", &root.logLevel, "log level (debug, info, warn, or error)")

	rootCmd := &ff.Command{
		Name:  "magpie",
		Usage: "magpie [FLAGS] <SUBCOMMAND> ...",
		Flags: rootFlags,
		Subcommands: []*ff.Command{
			newAdminCommand(rootFlags, os.Stdout),
			newServeCommand(rootFlags, root),
			newVersionCommand(),
		},
	}

	if err := run(context.Background(), rootCmd, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cmd *ff.Command, args []string) error {
	err := cmd.Parse(args, ff.WithEnvVarPrefix("MAGPIE"))
	if errors.Is(err, ff.ErrHelp) {
		fmt.Fprint(os.Stderr, ffhelp.Command(cmd.GetSelected()))
		return nil
	}
	if err != nil {
		fmt.Fprint(os.Stderr, ffhelp.Command(cmd.GetSelected()))
		return err
	}

	if cmd.GetSelected() == cmd {
		fmt.Fprint(os.Stderr, ffhelp.Command(cmd))
		return nil
	}

	return cmd.Run(ctx)
}
