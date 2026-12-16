package db

import (
	"context"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// maintainedExtensions are the extensions every CortexIQ database carries. A new
// image brings a new version of their library, but the SQL objects in each
// database stay as they were until ALTER EXTENSION ... UPDATE runs in it.
var maintainedExtensions = []string{"pg_textsearch", "vector"}

// ExtensionStatus is one extension in one database. Installed is empty when the
// database does not have it, Available when the server does not offer it.
type ExtensionStatus struct {
	Name      string
	Installed string
	Available string
}

// Status describes how far one database is from what this build and this server
// expect of it.
type Status struct {
	Database       string
	Schema         int64
	SchemaWant     int64
	Extensions     []ExtensionStatus
	InvalidIndexes []string
}

// Problems lists what needs doing, in words for an operator. Empty means the
// database is up to date.
func (s Status) Problems() []string {
	var out []string
	switch {
	case s.Schema < s.SchemaWant:
		out = append(out, fmt.Sprintf("schema %d, this build expects %d", s.Schema, s.SchemaWant))
	case s.Schema > s.SchemaWant:
		out = append(out, fmt.Sprintf("schema %d is newer than this build (%d)", s.Schema, s.SchemaWant))
	}
	for _, e := range s.Extensions {
		switch {
		case e.Installed == "":
			out = append(out, e.Name+" is not installed")
		case e.Available == "":
			out = append(out, e.Name+" is not available on this server")
		case e.Installed != e.Available:
			out = append(out, fmt.Sprintf("%s %s, server has %s", e.Name, e.Installed, e.Available))
		}
	}
	for _, idx := range s.InvalidIndexes {
		out = append(out, "index "+idx+" is invalid")
	}
	return out
}

// Inspect reports on one database and changes nothing in it, migrations
// included. An empty name means the database in the DSN.
func Inspect(ctx context.Context, dsn, database string) (Status, error) {
	conn, err := connectTo(ctx, dsn, database)
	if err != nil {
		return Status{Database: database}, err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	s := Status{Database: conn.Config().Database}
	if s.SchemaWant, err = latestMigration(); err != nil {
		return s, err
	}
	var hasVersions bool
	if err := conn.QueryRow(ctx, "SELECT to_regclass('goose_db_version') IS NOT NULL").Scan(&hasVersions); err != nil {
		return s, fmt.Errorf("look for the schema version: %w", err)
	}
	if hasVersions {
		if err := conn.QueryRow(ctx,
			"SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied",
		).Scan(&s.Schema); err != nil {
			return s, fmt.Errorf("read the schema version: %w", err)
		}
	}

	rows, err := conn.Query(ctx, `
		SELECT n.name, coalesce(e.extversion, ''), coalesce(a.default_version, '')
		FROM unnest($1::text[]) WITH ORDINALITY AS n(name, ord)
		LEFT JOIN pg_extension e ON e.extname = n.name
		LEFT JOIN pg_available_extensions a ON a.name = n.name
		ORDER BY n.ord`, maintainedExtensions)
	if err != nil {
		return s, fmt.Errorf("read extensions: %w", err)
	}
	if s.Extensions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ExtensionStatus]); err != nil {
		return s, fmt.Errorf("read extensions: %w", err)
	}

	rows, err = conn.Query(ctx, `
		SELECT c.relname FROM pg_index i
		JOIN pg_class c ON c.oid = i.indexrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE NOT i.indisvalid AND n.nspname = current_schema()
		ORDER BY c.relname`)
	if err != nil {
		return s, fmt.Errorf("read indexes: %w", err)
	}
	if s.InvalidIndexes, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return s, fmt.Errorf("read indexes: %w", err)
	}
	return s, nil
}

// Upgrade brings one database up to date: migrations, then the extensions. The
// BM25 indexes are rebuilt when pg_textsearch changed, when one of them is
// invalid, or when reindex asks for it. It returns what it did; running it on a
// database that is up to date does nothing.
func Upgrade(ctx context.Context, dsn, database, embeddingModel string, vectorDim int, reindex bool) ([]string, error) {
	before, err := Inspect(ctx, dsn, database)
	if err != nil {
		return nil, err
	}
	if before.Schema > before.SchemaWant {
		return nil, fmt.Errorf("schema %d is newer than this build (%d): run the upgrade with the newer version", before.Schema, before.SchemaWant)
	}

	pool, err := OpenDatabase(ctx, dsn, database, embeddingModel, vectorDim)
	if err != nil {
		return nil, err
	}
	defer pool.Close()

	var done []string
	if before.Schema < before.SchemaWant {
		done = append(done, fmt.Sprintf("schema %d -> %d", before.Schema, before.SchemaWant))
	}

	err = withSchemaLock(ctx, pool, func() error {
		// Read again under the lock: the migrations may have created an
		// extension, and another process may have been here first.
		now, err := Inspect(ctx, dsn, database)
		if err != nil {
			return err
		}
		// One transaction: a failed REINDEX takes the extension update back with
		// it, so the next run still sees that there is work to do.
		conn, err := connectTo(ctx, dsn, database)
		if err != nil {
			return err
		}
		defer conn.Close(context.WithoutCancel(ctx))
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
		// Give up instead of queueing every query on the table behind us.
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '30s'"); err != nil {
			return err
		}

		var steps []string
		for _, e := range now.Extensions {
			if e.Installed == "" || e.Available == "" || e.Installed == e.Available {
				continue
			}
			if _, err := tx.Exec(ctx, "ALTER EXTENSION "+pgx.Identifier{e.Name}.Sanitize()+" UPDATE"); err != nil {
				return fmt.Errorf("update %s from %s to %s: %w", e.Name, e.Installed, e.Available, err)
			}
			steps = append(steps, fmt.Sprintf("%s %s -> %s", e.Name, e.Installed, e.Available))
			if e.Name == "pg_textsearch" {
				reindex = true
			}
		}

		rows, err := tx.Query(ctx, `
			SELECT c.relname, i.indisvalid FROM pg_index i
			JOIN pg_class c ON c.oid = i.indexrelid
			JOIN pg_am a ON a.oid = c.relam
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE a.amname = 'bm25' AND c.relkind = 'i' AND n.nspname = current_schema()
			ORDER BY c.relname`)
		if err != nil {
			return fmt.Errorf("list BM25 indexes: %w", err)
		}
		type index struct {
			Name  string
			Valid bool
		}
		indexes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[index])
		if err != nil {
			return fmt.Errorf("list BM25 indexes: %w", err)
		}
		for _, idx := range indexes {
			if !reindex && idx.Valid {
				continue
			}
			if _, err := tx.Exec(ctx, "REINDEX INDEX "+pgx.Identifier{idx.Name}.Sanitize()); err != nil {
				return fmt.Errorf("reindex %s: %w", idx.Name, err)
			}
			steps = append(steps, "reindexed "+idx.Name)
		}

		if err := tx.Commit(ctx); err != nil {
			return err
		}
		done = append(done, steps...)
		return nil
	})
	return done, err
}

func connectTo(ctx context.Context, dsn, database string) (*pgx.Conn, error) {
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("pgx.ParseConfig: %w", err)
	}
	if database != "" {
		config.Database = database
	}
	if config.ConnectTimeout == 0 {
		config.ConnectTimeout = 10 * time.Second
	}
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", config.Database, err)
	}
	return conn, nil
}

// latestMigration is the number of the newest migration compiled into this build.
func latestMigration() (int64, error) {
	files, err := fs.Glob(embedMigrations, "migrations/*.sql")
	if err != nil {
		return 0, err
	}
	var latest int64
	for _, f := range files {
		prefix, _, _ := strings.Cut(strings.TrimPrefix(f, "migrations/"), "_")
		n, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("migration %s has no number: %w", f, err)
		}
		latest = max(latest, n)
	}
	return latest, nil
}
