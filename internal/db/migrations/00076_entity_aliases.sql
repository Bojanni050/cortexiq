-- +goose Up
-- An alias says that one entity name means another. It is applied when a fact or a
-- relation is written, so a merge or rename done once is not undone by the next
-- extraction. A NULL namespace applies everywhere; otherwise the namespace and its
-- descendants.
CREATE TABLE entity_aliases (
    id           BIGSERIAL   PRIMARY KEY,
    namespace_id BIGINT      NULL REFERENCES namespaces(id) ON DELETE CASCADE,
    alias_key    TEXT        NOT NULL,
    target       TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX entity_aliases_scope_key ON entity_aliases (COALESCE(namespace_id, 0), alias_key);

-- +goose Down
DROP TABLE IF EXISTS entity_aliases;
