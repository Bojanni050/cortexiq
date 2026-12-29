// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/urfave/cli/v3"
)

func reextractCmd(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return fmt.Errorf("one namespace path is required (see `namespaces`)")
	}
	opts := brain.ReextractOptions{Preview: cmd.Bool("preview"), Apply: cmd.Bool("apply"), Limit: int(cmd.Int("limit"))}
	for flag, at := range map[string]*time.Time{"from": &opts.From, "to": &opts.To} {
		if v := cmd.String(flag); v != "" {
			day, err := time.Parse(time.DateOnly, v)
			if err != nil {
				return fmt.Errorf("--%s wants YYYY-MM-DD: %w", flag, err)
			}
			*at = day
		}
	}
	rep, err := getBootstrap(cmd).Brain.Reextract(ctx, cmd.Args().First(), opts)
	if err != nil {
		return err
	}
	return printJSON(rep)
}
