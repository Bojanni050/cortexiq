// Package memoryspace keeps the list of memoryspaces: strictly separated
// memories inside one CortexIQ instance, each in its own Postgres database.
// Namespaces order memories within a memoryspace; a memoryspace is the boundary.
package memoryspace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Default names the memoryspace that lives in the main database. It has no row.
const Default = "default"

var (
	// ErrNotFound means no memoryspace has that name.
	ErrNotFound = errors.New("memoryspace not found")
	// ErrExists means the name is taken.
	ErrExists = errors.New("memoryspace already exists")
	// ErrInvalidName means the name cannot be used.
	ErrInvalidName = errors.New("invalid memoryspace name: use 1-30 lowercase letters, digits or '-', starting with a letter")
)

// namePattern is narrow because the name becomes part of a database name.
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,29}$`)

// Normalize turns the ways of saying "the default memoryspace" into "" and
// checks every other name.
func Normalize(name string) (string, error) {
	if name == "" || name == Default {
		return "", nil
	}
	if !namePattern.MatchString(name) {
		return "", fmt.Errorf("%q: %w", name, ErrInvalidName)
	}
	return name, nil
}

// Memoryspace is one registered memoryspace.
type Memoryspace struct {
	Name     string `json:"name"`
	Database string `json:"database"`
	// Host is the Postgres server the database lives on; empty means the server
	// of the main database.
	Host      string    `json:"host,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Store reads and writes the list in the main database.
type Store struct{ pool *pgxpool.Pool }

// NewStore wraps the pool of the main database.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// databaseName derives the database from the main one, so two instances on one
// Postgres server cannot end up sharing a memoryspace.
func databaseName(main, name string) string {
	suffix := "_ms_" + strings.ReplaceAll(name, "-", "_")
	// Postgres cuts identifiers at 63 bytes, silently.
	if max := 63 - len(suffix); len(main) > max {
		main = main[:max]
	}
	return main + suffix
}

// Create makes the database for a new memoryspace and registers it. The schema is
// set up when the memoryspace is first opened.
func (s *Store) Create(ctx context.Context, name string) (Memoryspace, error) {
	normalized, err := Normalize(name)
	if err != nil {
		return Memoryspace{}, err
	}
	if normalized == "" {
		return Memoryspace{}, fmt.Errorf("%q: %w", Default, ErrExists)
	}
	if _, err := s.Get(ctx, normalized); err == nil {
		return Memoryspace{}, fmt.Errorf("%q: %w", normalized, ErrExists)
	} else if !errors.Is(err, ErrNotFound) {
		return Memoryspace{}, err
	}

	var main string
	if err := s.pool.QueryRow(ctx, "SELECT current_database()").Scan(&main); err != nil {
		return Memoryspace{}, fmt.Errorf("read database name: %w", err)
	}
	m := Memoryspace{Name: normalized, Database: databaseName(main, normalized)}

	// An existing database is refused, not adopted: it may hold the memories of
	// something else.
	if _, err := s.pool.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{m.Database}.Sanitize()); err != nil {
		return Memoryspace{}, fmt.Errorf("create database %s (the database user needs CREATEDB): %w", m.Database, err)
	}
	if err := s.pool.QueryRow(ctx,
		"INSERT INTO memoryspaces (name, database) VALUES ($1, $2) RETURNING created_at",
		m.Name, m.Database,
	).Scan(&m.CreatedAt); err != nil {
		return Memoryspace{}, fmt.Errorf("register memoryspace %q (database %s was created and is unused): %w", m.Name, m.Database, err)
	}
	return m, nil
}

// Get looks one memoryspace up by name.
func (s *Store) Get(ctx context.Context, name string) (Memoryspace, error) {
	m := Memoryspace{Name: name}
	err := s.pool.QueryRow(ctx,
		"SELECT database, host, created_at FROM memoryspaces WHERE name = $1", name,
	).Scan(&m.Database, &m.Host, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Memoryspace{}, fmt.Errorf("%q: %w", name, ErrNotFound)
	}
	if err != nil {
		return Memoryspace{}, fmt.Errorf("look up memoryspace %q: %w", name, err)
	}
	return m, nil
}

// List returns the registered memoryspaces by name, without the default one.
func (s *Store) List(ctx context.Context) ([]Memoryspace, error) {
	// Read through to_jsonb: `memoryspace status` lists before the main database
	// is migrated, when the host column may not exist yet.
	rows, err := s.pool.Query(ctx,
		"SELECT name, database, coalesce(to_jsonb(m)->>'host', ''), created_at FROM memoryspaces m ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("list memoryspaces: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Memoryspace])
}

// drop removes the database on the server it lives on. On the main server
// "IF EXISTS" would succeed for a database that is elsewhere and leave it there.
func (s *Store) drop(ctx context.Context, m Memoryspace) error {
	stmt := "DROP DATABASE IF EXISTS " + pgx.Identifier{m.Database}.Sanitize() + " WITH (FORCE)"
	if m.Host == "" {
		_, err := s.pool.Exec(ctx, stmt)
		return err
	}
	dsn, err := db.ForHost(s.pool.Config().ConnString(), m.Host)
	if err != nil {
		return err
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return err
	}
	// A database cannot be dropped from a connection to itself, and the main one
	// need not exist on that server.
	config.Database = "postgres"
	config.ConnectTimeout = 10 * time.Second
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	_, err = conn.Exec(ctx, stmt)
	return err
}

// Delete drops the database of a memoryspace and takes it off the list:
// everything stored in it is gone for good. Deleting one that is already gone is
// not an error. The default memoryspace cannot be deleted.
func (s *Store) Delete(ctx context.Context, name string) error {
	normalized, err := Normalize(name)
	if err != nil {
		return err
	}
	if normalized == "" {
		return fmt.Errorf("%q cannot be deleted: %w", Default, ErrInvalidName)
	}
	m, err := s.Get(ctx, normalized)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	// The database goes first: when that fails the row is still there to try
	// again. FORCE closes the connections a running server holds.
	if err := s.drop(ctx, m); err != nil {
		return fmt.Errorf("drop database %s: %w", m.Database, err)
	}
	if _, err := s.pool.Exec(ctx, "DELETE FROM memoryspaces WHERE name = $1", normalized); err != nil {
		return fmt.Errorf("unregister memoryspace %q: %w", normalized, err)
	}
	return nil
}
