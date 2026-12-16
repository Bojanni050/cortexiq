package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/Bojanni050/cortexiq/internal/config"
	"github.com/Bojanni050/cortexiq/internal/db"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/urfave/cli/v3"
)

// isMaintenanceCmd reports whether this is `memoryspace status` or `memoryspace
// upgrade`. They run without the usual bootstrap, which migrates the main
// database on the way in: status must change nothing, and upgrade must report
// what it changed.
func isMaintenanceCmd(args []string) bool {
	if firstCommand(args) != "memoryspace" {
		return false
	}
	i := slices.Index(args, "memoryspace")
	return i+1 < len(args) && (args[i+1] == "status" || args[i+1] == "upgrade")
}

func maintenanceConfig() (*config.Config, error) {
	filename := os.Getenv(config.ConfigEnvVar)
	if filename == "" {
		filename = ".env"
	}
	cfg, err := config.NewFromFile(filename)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	return cfg, nil
}

// registeredMemoryspaces reads the list from the main database. A main database
// that was never migrated has no list yet, which is not an error here.
func registeredMemoryspaces(ctx context.Context, dsn string) ([]memoryspace.Memoryspace, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	var exists bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('memoryspaces') IS NOT NULL").Scan(&exists); err != nil {
		return nil, fmt.Errorf("look for memoryspaces: %w", err)
	}
	if !exists {
		return nil, nil
	}
	return memoryspace.NewStore(pool).List(ctx)
}

func memoryspaceStatusCmd(ctx context.Context, cmd *cli.Command) error {
	cfg, err := maintenanceConfig()
	if err != nil {
		return err
	}
	return statusAll(ctx, os.Stdout, cfg.StoreDSN)
}

func statusAll(ctx context.Context, out io.Writer, dsn string) error {
	behind, total := 0, 0
	report := func(name, database, host string) {
		total++
		var s db.Status
		target, err := db.ForHost(dsn, host)
		if err == nil {
			s, err = db.Inspect(ctx, target, database)
		}
		if err != nil {
			behind++
			fmt.Fprintf(out, "%-30s ERROR  %v\n", name, err)
			return
		}
		if problems := s.Problems(); len(problems) > 0 {
			behind++
			fmt.Fprintf(out, "%-30s BEHIND %s\n", name, strings.Join(problems, "; "))
			return
		}
		versions := []string{fmt.Sprintf("schema %d", s.Schema)}
		for _, e := range s.Extensions {
			versions = append(versions, e.Name+" "+e.Installed)
		}
		fmt.Fprintf(out, "%-30s ok     %s\n", name, strings.Join(versions, ", "))
	}

	report(memoryspace.Default, "", "")
	list, err := registeredMemoryspaces(ctx, dsn)
	if err != nil {
		return err
	}
	for _, m := range list {
		report(m.Name, m.Database, m.Host)
	}
	if behind > 0 {
		return fmt.Errorf("%d of %d databases need attention", behind, total)
	}
	return nil
}

func memoryspaceUpgradeCmd(ctx context.Context, cmd *cli.Command) error {
	cfg, err := maintenanceConfig()
	if err != nil {
		return err
	}
	return upgradeAll(ctx, os.Stdout, cfg, cmd.Bool("reindex"))
}

func upgradeAll(ctx context.Context, out io.Writer, cfg *config.Config, reindex bool) error {
	failed, total := 0, 0
	run := func(name, database, host string) bool {
		total++
		var done []string
		target, err := db.ForHost(cfg.StoreDSN, host)
		if err == nil {
			done, err = db.Upgrade(ctx, target, database, cfg.EmbeddingModel, cfg.VectorDim, reindex)
		}
		switch {
		case err != nil:
			failed++
			fmt.Fprintf(out, "%-30s FAILED %v\n", name, err)
			return false
		case len(done) == 0:
			fmt.Fprintf(out, "%-30s ok     nothing to do\n", name)
		default:
			fmt.Fprintf(out, "%-30s ok     %s\n", name, strings.Join(done, "; "))
		}
		return true
	}

	// The main database first: it holds the list of the others, and a problem
	// there is a reason not to touch the rest.
	if !run(memoryspace.Default, "", "") {
		return errors.New("the main database could not be upgraded; the memoryspaces were not touched")
	}
	list, err := registeredMemoryspaces(ctx, cfg.StoreDSN)
	if err != nil {
		return err
	}
	// One that fails does not hold up the others.
	for _, m := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		run(m.Name, m.Database, m.Host)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d databases failed", failed, total)
	}
	return nil
}
