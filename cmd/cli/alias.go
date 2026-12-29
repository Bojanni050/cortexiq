// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

func aliasAddCmd(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 2 {
		return fmt.Errorf("usage: cortexiq alias add <alias> <target>")
	}
	return getBootstrap(cmd).Brain.AddEntityAlias(ctx, cmd.String("namespace"), cmd.Args().Get(0), cmd.Args().Get(1))
}

func aliasListCmd(ctx context.Context, cmd *cli.Command) error {
	aliases, err := getBootstrap(cmd).Brain.ListEntityAliases(ctx)
	if err != nil {
		return err
	}
	return printJSON(aliases)
}

func aliasRemoveCmd(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return fmt.Errorf("usage: cortexiq alias remove <alias>")
	}
	return getBootstrap(cmd).Brain.RemoveEntityAlias(ctx, cmd.String("namespace"), cmd.Args().Get(0))
}
