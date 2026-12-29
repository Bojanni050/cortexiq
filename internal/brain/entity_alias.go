// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrAliasInvalid means an alias has no name, no target, a name that is too long, or
// points at itself.
var ErrAliasInvalid = errors.New("brain: an alias needs two different entity names")

// ErrAliasNotFound means the namespace has no alias with that name.
var ErrAliasNotFound = errors.New("brain: no such alias")

// EntityAlias says that new facts and relations naming Alias are written as Target.
type EntityAlias struct {
	Namespace string `json:"namespace"`
	Alias     string `json:"alias"`
	Target    string `json:"target"`
}

type aliasExecer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// resolveEntityAlias returns the name an entity is written as in a namespace. The
// nearest scope wins: the namespace itself, then its parents, then everywhere. A name
// without an alias comes back unchanged.
func resolveEntityAlias(ctx context.Context, q factRower, nsID int64, name string) (string, error) {
	key := entityKey(name)
	if key == "" {
		return name, nil
	}
	var target string
	err := q.QueryRow(ctx,
		`SELECT a.target
		   FROM entity_aliases a
		   LEFT JOIN namespaces s ON s.id = a.namespace_id
		   JOIN namespaces n ON n.id = $1
		  WHERE a.alias_key = $2
		    AND (a.namespace_id IS NULL OR n.slug = s.slug OR starts_with(n.slug, s.slug || '/'))
		  ORDER BY length(COALESCE(s.slug, '')) DESC
		  LIMIT 1`, nsID, key).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return name, nil
	}
	if err != nil {
		return "", fmt.Errorf("resolve entity alias: %w", err)
	}
	return target, nil
}

// recordEntityAlias stores key -> target in one scope. It keeps the scope free of
// chains and loops: target stops being an alias itself, and names that pointed at key
// now point at target.
func recordEntityAlias(ctx context.Context, q aliasExecer, scope *int64, key, target string) error {
	targetKey := entityKey(target)
	if key == "" || targetKey == "" || key == targetKey {
		return nil
	}
	steps := []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM entity_aliases WHERE namespace_id IS NOT DISTINCT FROM $1 AND alias_key = $2`,
			[]any{scope, targetKey}},
		{`UPDATE entity_aliases SET target = $3 WHERE namespace_id IS NOT DISTINCT FROM $1 AND lower(btrim(target)) = $2`,
			[]any{scope, key, target}},
		{`INSERT INTO entity_aliases (namespace_id, alias_key, target) VALUES ($1, $2, $3)
		  ON CONFLICT ((COALESCE(namespace_id, 0)), alias_key) DO UPDATE SET target = EXCLUDED.target`,
			[]any{scope, key, target}},
	}
	for _, s := range steps {
		if _, err := q.Exec(ctx, s.sql, s.args...); err != nil {
			return fmt.Errorf("record entity alias: %w", err)
		}
	}
	return nil
}

// aliasScopes turns the namespace paths of a request into alias scopes. "/" is the
// scope that applies everywhere; any other path covers itself and its descendants, so
// the paths are not expanded.
func (b *Brain) aliasScopes(ctx context.Context, paths []string) ([]*int64, error) {
	if len(paths) == 0 {
		return nil, ErrNamespacesRequired
	}
	var scopes []*int64
	for _, p := range paths {
		if err := validatePath(p); err != nil {
			return nil, fmt.Errorf("namespace %q: %w", p, err)
		}
		if p == "/" {
			return []*int64{nil}, nil
		}
		var id int64
		err := b.pool.QueryRow(ctx, `SELECT id FROM namespaces WHERE slug = $1`, p).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			// A parent that only exists through its children has no row to hang
			// an alias on; the rewrite still covers what is there now.
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("namespace %q: %w", p, err)
		}
		scopes = append(scopes, &id)
	}
	return scopes, nil
}

// AddEntityAlias makes new facts and relations in path that name alias be written as
// target. The target is kept as given, capitals included. Existing rows are left
// alone; MergeEntities and RenameEntity rewrite those.
func (b *Brain) AddEntityAlias(ctx context.Context, path, alias, target string) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	key, target := entityKey(alias), strings.TrimSpace(target)
	if key == "" || target == "" || key == entityKey(target) ||
		utf8.RuneCountInString(key) > maxEntityNameLen || utf8.RuneCountInString(target) > maxEntityNameLen {
		return ErrAliasInvalid
	}
	if err := mergeCrossNote(target, strings.TrimSpace(alias)); err != nil {
		return err
	}
	scopes, err := b.aliasScopes(ctx, []string{path})
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return fmt.Errorf("namespace %q does not exist", path)
	}
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("add entity alias: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a rollback after commit is a no-op
	if err := recordEntityAlias(ctx, tx, scopes[0], key, target); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListEntityAliases returns every alias, by namespace and name.
func (b *Brain) ListEntityAliases(ctx context.Context) ([]EntityAlias, error) {
	rows, err := b.pool.Query(ctx,
		`SELECT COALESCE(s.slug, '/'), a.alias_key, a.target
		   FROM entity_aliases a LEFT JOIN namespaces s ON s.id = a.namespace_id
		  ORDER BY 1, 2`)
	if err != nil {
		return nil, fmt.Errorf("list entity aliases: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[EntityAlias])
}

// RemoveEntityAlias drops one alias from one scope. Rows already written under the
// target stay as they are.
func (b *Brain) RemoveEntityAlias(ctx context.Context, path, alias string) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	scopes, err := b.aliasScopes(ctx, []string{path})
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return ErrAliasNotFound
	}
	tag, err := b.pool.Exec(ctx,
		`DELETE FROM entity_aliases WHERE namespace_id IS NOT DISTINCT FROM $1 AND alias_key = $2`,
		scopes[0], entityKey(alias))
	if err != nil {
		return fmt.Errorf("remove entity alias: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAliasNotFound
	}
	return nil
}
