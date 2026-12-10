package main

import (
	"context"
	"fmt"

	"github.com/belak/x/versionx"
	"github.com/peterbourgon/ff/v4"
)

func newVersionCommand() *ff.Command {
	return &ff.Command{
		Name:      "version",
		Usage:     "magpie version",
		ShortHelp: "print version information",
		Exec: func(ctx context.Context, args []string) error {
			fmt.Printf("%s (%s)\n", versionx.Get(version), versionx.GoVersion())
			return nil
		},
	}
}
