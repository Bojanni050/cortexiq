// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
)

// AnnotateNamespaces adds "namespace": "/path" next to every namespace id in a
// JSON answer, so a reader sees where a memory belongs without a second lookup.
// It works on the finished answer, so a new tool or endpoint gets it for free.
// Anything it cannot improve is returned unchanged.
func (b *Brain) AnnotateNamespaces(ctx context.Context, data []byte) []byte {
	return annotateNamespaces(data, func(ids []int64) (map[int64]string, error) {
		rows, err := b.pool.Query(ctx, "SELECT id, slug FROM namespaces WHERE id = ANY($1)", ids)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		slugs := make(map[int64]string, len(ids))
		for rows.Next() {
			var id int64
			var slug string
			if err := rows.Scan(&id, &slug); err != nil {
				return nil, err
			}
			slugs[id] = slug
		}
		return slugs, rows.Err()
	})
}

func annotateNamespaces(data []byte, lookup func([]int64) (map[int64]string, error)) []byte {
	if !bytes.Contains(data, []byte(`"namespace_id"`)) && !bytes.Contains(data, []byte(`"NamespaceID"`)) {
		return data
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // ids and scores must come out the way they went in
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return data
	}
	if _, err := dec.Token(); err != io.EOF {
		return data // more than one document: leave it alone
	}

	type target struct {
		obj map[string]any
		id  int64
	}
	var targets []target
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, item := range v {
				walk(item)
			}
		case map[string]any:
			if _, taken := v["namespace"]; !taken {
				for _, key := range []string{"namespace_id", "NamespaceID"} {
					n, ok := v[key].(json.Number)
					if !ok {
						continue
					}
					if id, err := n.Int64(); err == nil {
						targets = append(targets, target{v, id})
						break
					}
				}
			}
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(doc)
	if len(targets) == 0 {
		return data
	}

	seen := make(map[int64]bool)
	var ids []int64
	for _, t := range targets {
		if !seen[t.id] {
			seen[t.id] = true
			ids = append(ids, t.id)
		}
	}
	slugs, err := lookup(ids)
	if err != nil {
		log.Printf("namespace paths: %v", err)
		return data
	}
	for _, t := range targets {
		if slug, ok := slugs[t.id]; ok {
			t.obj["namespace"] = slug
		}
	}

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return data
	}
	return bytes.TrimRight(out.Bytes(), "\n")
}
