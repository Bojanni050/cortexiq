// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

// --- Stage 1: Episodes -> Facts ---

// taggedConsolidationLimit bounds a tag-scoped run: it reads matching episodes
// from the start of the namespace, so this is how many one run will look at.
const taggedConsolidationLimit = 500

func (b *Brain) consolidateEpisodesToFacts(ctx context.Context, nsID int64, cp *models.ConsolidationProgress, tags []string) (created, deduped, read, skipped, clustersFound, nearMisses, refused, llmCalls, contradictionsFound, contradictionsAutoResolved int, errs []string) {
	nsCfg := b.namespaceRunConfig(ctx, nsID)
	var sql string
	var args []any
	var err error
	if len(tags) > 0 {
		sql, args, err = b.queries.FetchEpisodesByTags(nsID, 0, taggedConsolidationLimit, tags)
	} else {
		afterID := int64(0)
		if cp != nil {
			afterID = cp.LastEpisodeID
		}
		sql, args, err = b.queries.FetchEpisodes(nsID, afterID, nsCfg.BatchSize)
	}
	if err != nil {
		errs = append(errs, fmt.Sprintf("build fetch episodes: %v", err))
		return
	}

	rows, err := b.pool.Query(ctx, sql, args...)
	if err != nil {
		errs = append(errs, fmt.Sprintf("fetch episodes: %v", err))
		return
	}
	defer rows.Close()

	var episodes []models.Episode
	for rows.Next() {
		var e models.Episode
		if err := rows.Scan(&e.ID, &e.NamespaceID, &e.Content, &e.Embedding, &e.EmbeddingModel, &e.OccurredAt, &e.CreatedAt); err != nil {
			errs = append(errs, fmt.Sprintf("scan episode: %v", err))
			continue
		}
		episodes = append(episodes, e)
	}
	if err := rows.Err(); err != nil {
		errs = append(errs, fmt.Sprintf("episode rows: %v", err))
		return
	}

	read = len(episodes)
	if read == 0 {
		return
	}

	// done holds episodes whose cluster was fully handled. The checkpoint only
	// advances over a contiguous run of done episodes, so a failed cluster is
	// retried next run without blocking (or re-processing) everything before it.
	done := make(map[int64]bool)
	markDone := func(cluster []models.Episode) {
		for _, e := range cluster {
			done[e.ID] = true
		}
	}

	// An episode that states nothing — one token, a greeting, a clipped
	// acknowledgement — must not reach the extractor: asked for facts, it reads
	// a claim into the fragment. A bare "2" became "CortexIQ includes the content
	// '2' … as a signal or reminder". Skipped episodes count as done, otherwise
	// the checkpoint stops on them and nothing after them is ever consolidated.
	extractable, fragments := partitionFragments(episodes, nsCfg.MinEpisodeLength)
	markDone(fragments)
	skipped = len(fragments)

	// Cluster by vector similarity
	clusters := clusterEpisodes(extractable, nsCfg)
	clustersFound = len(clusters)

	scanErrs := len(errs)

	var subject string
	if len(clusters) > 0 {
		subject = b.namespaceSubject(ctx, nsID)
	}

	for _, cluster := range clusters {
		if ctx.Err() != nil {
			break
		}

		var texts []string
		var episodeIDs []int64
		for _, e := range cluster {
			texts = append(texts, e.Content)
			episodeIDs = append(episodeIDs, e.ID)
		}

		// Triage refuses work the extractor should not be given: a cluster of
		// acknowledgements holds no facts, and asked anyway the extractor will
		// sometimes read one into it. A triage episode counts as skipped so the
		// checkpoint moves past it, exactly like a fragment.
		if b.triage != nil {
			started := time.Now()
			tv, err := b.triage.Triage(ctx, texts)
			llmCalls++
			if b.config.TriageLog {
				b.logTriage(ctx, nsID, len(cluster), tv, err, time.Since(started))
			}
			if err != nil {
				errs = append(errs, fmt.Sprintf("triage: %v", err))
			} else if tv != nil && tv.Verdict == reasoner.TriageChatter {
				skipped += len(cluster)
				markDone(cluster)
				continue
			}
		}

		facts, err := b.reasoner.ReasonStructured(reasoner.WithMission(ctx, nsCfg.factMission), texts, subject)
		llmCalls++
		if err != nil {
			errs = append(errs, fmt.Sprintf("reason structured: %v", err))
			// A refused prompt is refused again next time: reported once, then
			// passed, so the checkpoint does not stop here for good. The episodes
			// stay; only no fact comes out of this cluster.
			if reasoner.IsContentRefusal(err) {
				markDone(cluster)
			}
			continue
		}

		// A cluster is done only when every one of its facts was handled; with no
		// facts (nothing durable in the episodes) it is done right away.
		clusterOK := true
		for _, sf := range facts {
			r, err := b.storeFactWithConfig(ctx, nsID, sf, episodeIDs, nsCfg)
			llmCalls += r.llmCalls
			if err != nil {
				errs = append(errs, err.Error())
				clusterOK = false
				continue
			}
			if r.created {
				created++
			}
			if r.deduped {
				deduped++
			}
			if r.refused {
				refused++
			}
			if r.nearMiss {
				nearMisses++
			}
			contradictionsFound += r.contradictions
			contradictionsAutoResolved += r.autoResolved
		}
		if clusterOK {
			markDone(cluster)
		}
	}

	// Rows that failed to scan are missing from `episodes`; advancing past them
	// would lose them, so only move the checkpoint when the fetch was clean.
	// The ids come from the whole fetched batch, fragments included: a skipped
	// fragment is done and must count when the checkpoint walks forward.
	if cp != nil && scanErrs == 0 {
		ids := make([]int64, len(episodes))
		for i, e := range episodes {
			ids[i] = e.ID
		}
		cp.LastEpisodeID = contiguousCheckpoint(ids, done, cp.LastEpisodeID)
	}
	return
}

// partitionFragments splits a fetched batch into the episodes worth extracting
// from and the ones that state nothing. minChars of 0 disables the filter. The
// length is measured in runes, so an accented sentence is not judged by its
// bytes. Callers must treat the fragments as done, or the consolidation
// checkpoint stops on them forever.
func partitionFragments(episodes []models.Episode, minChars int) (extractable, fragments []models.Episode) {
	if minChars <= 0 {
		return episodes, nil
	}
	for _, e := range episodes {
		if utf8.RuneCountInString(strings.TrimSpace(e.Content)) < minChars {
			fragments = append(fragments, e)
			continue
		}
		extractable = append(extractable, e)
	}
	return extractable, fragments
}

// contiguousCheckpoint returns the highest ID such that every ID up to and
// including it is done. ids must be ordered ascending (as fetched).
// If the first ID is not done, current is returned unchanged.
func contiguousCheckpoint(ids []int64, done map[int64]bool, current int64) int64 {
	next := current
	for _, id := range ids {
		if !done[id] {
			break
		}
		if id > next {
			next = id
		}
	}
	return next
}

func clusterEpisodes(episodes []models.Episode, cfg Config) [][]models.Episode {
	if len(episodes) == 0 {
		return nil
	}

	clustered := make(map[int64]bool)
	cache := make(trigramCache, len(episodes))
	var clusters [][]models.Episode

	for _, seed := range episodes {
		if clustered[seed.ID] {
			continue
		}

		cluster := []models.Episode{seed}
		clustered[seed.ID] = true

		if seed.Embedding.Slice() == nil {
			clusters = append(clusters, cluster)
			continue
		}

		for _, member := range clusterMembers(seed, episodes, clustered, cache, cfg) {
			cluster = append(cluster, member)
			clustered[member.ID] = true
		}

		clusters = append(clusters, cluster)
	}

	return clusters
}

// clusterMembers weighs the episodes still free against one seed and returns
// the ones that join its cluster.
//
// The semantic arm is the original rule and is never truncated: every episode
// with cosine at or above the similarity threshold joins, in batch order. With
// CandidateCap 0 that is the whole decision, so clustering behaves exactly as
// before.
//
// With a cap a second, lexical arm adds episodes the threshold misses: it weighs
// every other free episode by shared character trigrams, drops the ones below
// LexicalFloor, and adds the best cap of them. The cap bounds only these extras.
// Capping the semantic arm too would drop twins the threshold alone finds (measured
// with cortexiq eval cluster: cap 2 reached 15 of 20 twins, threshold-only 16).
// Without a floor the lexical arm pads every cluster to the cap with the least
// unrelated episodes, which is why the floor exists.
//
// The extractor then reads both texts in one call, which is the only place a
// twin can be merged instead of becoming a duplicate. Every fact the call
// produces is linked to every episode in the cluster, so extras widen
// provenance: keep the cap small.
func clusterMembers(seed models.Episode, episodes []models.Episode, clustered map[int64]bool, cache trigramCache, cfg Config) []models.Episode {
	seedVec := seed.Embedding.Slice()
	threshold := float32(cfg.SimilarityThreshold)

	var members []models.Episode
	inCluster := make(map[int64]bool)
	for _, candidate := range episodes {
		if clustered[candidate.ID] {
			continue
		}
		candVec := candidate.Embedding.Slice()
		if candVec == nil {
			continue
		}
		if cosineSimilarity(seedVec, candVec) >= threshold {
			members = append(members, candidate)
			inCluster[candidate.ID] = true
		}
	}

	cap := cfg.CandidateCap
	if cap <= 0 {
		return members
	}

	var lexical []clusterCandidate
	for _, candidate := range episodes {
		if clustered[candidate.ID] || inCluster[candidate.ID] {
			continue
		}
		score := trigramJaccard(cache.of(seed), cache.of(candidate))
		lexical = append(lexical, clusterCandidate{episode: candidate, score: score})
	}
	for _, c := range rankCandidates(lexical, float32(cfg.LexicalFloor), cap) {
		members = append(members, c.episode)
	}
	return members
}

// logTriage writes the outcome of one triage call. It logs sizes and the model's
// own reason, never the episode text: a log is read by more people than memory.
func (b *Brain) logTriage(ctx context.Context, nsID int64, episodes int, tv *reasoner.TriageResult, err error, took time.Duration) {
	slug := fmt.Sprintf("#%d", nsID)
	_ = b.pool.QueryRow(ctx, "SELECT slug FROM namespaces WHERE id = $1", nsID).Scan(&slug)
	switch {
	case err != nil:
		log.Printf("triage: namespace=%s episodes=%d error=%q took=%s (treated as durable)", slug, episodes, err.Error(), took.Round(time.Millisecond))
	case tv == nil:
		log.Printf("triage: namespace=%s episodes=%d verdict=none took=%s (treated as durable)", slug, episodes, took.Round(time.Millisecond))
	default:
		reason := tv.Reason
		if len(reason) > 200 {
			reason = reason[:200]
		}
		log.Printf("triage: namespace=%s episodes=%d verdict=%s reason=%q took=%s", slug, episodes, tv.Verdict, reason, took.Round(time.Millisecond))
	}
}

// storeResult describes what storeFact did with one synthesized fact.
type storeResult struct {
	created, deduped bool
	// refused says the fact's value was rejected earlier and the rejection
	// stands, so nothing was stored. The episodes still count as handled.
	refused bool
	// nearMiss says the fact was stored as new while a near-twin already existed.
	nearMiss       bool
	contradictions int
	autoResolved   int
	llmCalls       int
}

// storeFact embeds one synthesized fact and either folds it into an existing
// duplicate (reinforcing that one) or inserts it, links its source episodes and
// checks it for contradictions.
func (b *Brain) storeFact(ctx context.Context, nsID int64, sf *reasoner.StructuredFact, episodeIDs []int64) (storeResult, error) {
	return b.storeFactWithConfig(ctx, nsID, sf, episodeIDs, b.config)
}

// storeFactWithConfig is storeFact with an explicit configuration, so the
// consolidation run can pass its per-namespace resolved config.
func (b *Brain) storeFactWithConfig(ctx context.Context, nsID int64, sf *reasoner.StructuredFact, episodeIDs []int64, cfg Config) (storeResult, error) {
	var r storeResult

	vec, err := b.embedder.Embed(ctx, sf.Summary)
	if err != nil {
		return r, fmt.Errorf("embed fact: %w", err)
	}

	out, err := b.findDuplicateWithConfig(ctx, nsID, vec, sf.Summary, cfg)
	r.llmCalls += out.LLMCalls
	if err != nil {
		return r, fmt.Errorf("check duplicate: %w", err)
	}
	if out.Merged {
		if out.DupDormant {
			// The same claim, seen again after the fact went quiet. A rejection made
			// while it slept still stands: a revival is a way in like any other.
			if err := checkRejectedValue(ctx, b.pool, factInsert{
				Origin: originConsolidation, NamespaceID: nsID, Content: sf.Summary,
			}); err != nil {
				if errors.Is(err, ErrRejectedValue) {
					r.refused = true
					return r, nil
				}
				return r, err
			}
			if err := b.reviveFact(ctx, out.DupID); err != nil {
				return r, err
			}
		}
		b.reinforceFact(ctx, out.DupID, episodeIDs)
		r.deduped = true
		return r, nil
	}
	// The fact is stored as new. If something close was already there, this is
	// where a duplicate was born, and the run reports it.
	r.nearMiss = out.BestScore >= dedupNearMissFloor

	confidence := calculateConfidence(len(episodeIDs), sf.Entity != "" && sf.Property != "")
	validFrom := b.sourceValidFrom(ctx, episodeIDs)

	factID, err := b.insertFact(ctx, b.pool, factInsert{
		Origin:         originConsolidation,
		NamespaceID:    nsID,
		Content:        sf.Summary,
		Embedding:      vec,
		EmbeddingModel: b.embedder.Model(),
		Confidence:     confidence,
		Entity:         strPtrOrNull(sf.Entity),
		Property:       strPtrOrNull(sf.Property),
		Value:          strPtrOrNull(sf.Value),
		ValidFrom:      &validFrom,
		Importance:     b.sourceImportance(ctx, episodeIDs),
		Tags:           b.sourceTags(ctx, episodeIDs),
		ExternalRefs:   b.sourceRefs(ctx, episodeIDs),

		SourceEpisodeIDs: episodeIDs,
	})
	if errors.Is(err, ErrRejectedValue) {
		r.refused = true
		return r, nil
	}
	if err != nil {
		return r, err
	}
	r.created = true

	// Stage 4: Contradiction detection
	newFact := &models.Fact{
		ID:          factID,
		NamespaceID: nsID,
		Content:     sf.Summary,
		Confidence:  confidence,
		Entity:      strPtrOrNull(sf.Entity),
		Property:    strPtrOrNull(sf.Property),
		Value:       strPtrOrNull(sf.Value),
	}
	r.contradictions, r.autoResolved, _ = b.DetectContradictions(ctx, nsID, newFact)
	return r, nil
}

// reviveFact brings a fact back that was ended only because it went unused. The
// guard on expired_by_disuse_at means it never touches a fact that was ended for
// another reason. The gap is not kept on the row: from here on the fact reads as
// valid, including for an as-of query that falls inside the gap.
func (b *Brain) reviveFact(ctx context.Context, factID int64) error {
	if _, err := b.pool.Exec(ctx,
		`UPDATE facts SET valid_until = NULL, known_until = NULL, expired_by_disuse_at = NULL,
		        strength = 1.0, updated_at = now()
		  WHERE id = $1 AND expired_by_disuse_at IS NOT NULL AND deleted_at IS NULL`, factID,
	); err != nil {
		return fmt.Errorf("revive fact %d: %w", factID, err)
	}
	return nil
}

// reinforceFact records that an existing fact was observed again: it resets the
// decay clock and strength, nudges confidence towards 1 and links the new
// episodes as sources. The update and the links are one statement, so a fact is
// never reinforced without the episodes that reinforced it, or the other way
// round. Confidence is nudged only by an episode that was not yet a source of
// the fact: reading the same episode again (a rebuild) is not new evidence.
// An older episode processed late moves a consolidated fact's valid_from back.
// Best effort — a failure here must not fail consolidation.
func (b *Brain) reinforceFact(ctx context.Context, factID int64, episodeIDs []int64) {
	_, _ = b.pool.Exec(ctx,
		`WITH reinforced AS (
		   UPDATE facts SET confidence = CASE
		            WHEN EXISTS (SELECT 1 FROM unnest($6::bigint[]) AS e
		                          WHERE NOT EXISTS (SELECT 1 FROM fact_sources s
		                                             WHERE s.fact_id = $1 AND s.episode_id = e))
		            THEN LEAST(1.0, confidence + (1 - confidence) * $2)
		            ELSE confidence END,
		          strength = 1.0,
		          valid_from = CASE WHEN origin = $7
		            THEN LEAST(valid_from, (SELECT MIN(occurred_at) FROM episodes WHERE id = ANY($6)))
		            ELSE valid_from END,
		          importance = GREATEST(importance, $3),
		          tags = (SELECT COALESCE(array_agg(DISTINCT t ORDER BY t), '{}') FROM unnest(tags || $4) AS t),
		          external_refs = (SELECT COALESCE(array_agg(DISTINCT r ORDER BY r), '{}') FROM unnest(external_refs || $5::text[]) AS r),
		          updated_at = now()
		   WHERE id = $1
		   RETURNING id
		 )
		 INSERT INTO fact_sources (fact_id, episode_id)
		 SELECT reinforced.id, e FROM reinforced, unnest($6::bigint[]) AS e
		 ON CONFLICT DO NOTHING`,
		factID, reinforceStep, b.sourceImportance(ctx, episodeIDs), b.sourceTags(ctx, episodeIDs), b.sourceRefs(ctx, episodeIDs),
		idsOrEmpty(episodeIDs), originConsolidation,
	)
}

// sourceValidFrom is when a fact's statement was first made: the earliest of its
// source episodes, so a memory from April consolidated in December does not read
// as true since December. Never later than now; now when there are no sources or
// the lookup fails.
func (b *Brain) sourceValidFrom(ctx context.Context, episodeIDs []int64) time.Time {
	now := time.Now().UTC()
	var first *time.Time
	if err := b.pool.QueryRow(ctx,
		"SELECT MIN(occurred_at) FROM episodes WHERE id = ANY($1)", idsOrEmpty(episodeIDs),
	).Scan(&first); err != nil || first == nil || first.After(now) {
		return now
	}
	return first.UTC()
}

// sourceTags is the union of the tags on the given source episodes, sorted so
// the stored array is deterministic. It is how a fact keeps its topics after
// consolidation: recall returns mostly facts, so a tag that only lives on the
// episode it came from would stop filtering the moment the episode is
// consolidated. Best effort — tags are annotation and must never fail
// consolidation; an empty result is an empty array, never NULL.
func (b *Brain) sourceTags(ctx context.Context, episodeIDs []int64) []string {
	tags := []string{}
	if len(episodeIDs) == 0 {
		return tags
	}
	if err := b.pool.QueryRow(ctx,
		`SELECT COALESCE(array_agg(DISTINCT t ORDER BY t), '{}')
		   FROM episodes e, unnest(e.tags) AS t
		  WHERE e.id = ANY($1)`, episodeIDs,
	).Scan(&tags); err != nil {
		return []string{}
	}
	return tags
}

// sourceImportance is the highest importance among the given source episodes: a
// fact is as important as the most important thing it was derived from. Falls
// back to the neutral default when there are no sources or the lookup fails —
// importance is a ranking hint and must never fail consolidation.
func (b *Brain) sourceImportance(ctx context.Context, episodeIDs []int64) float32 {
	if len(episodeIDs) == 0 {
		return DefaultImportance
	}
	var imp *float32
	if err := b.pool.QueryRow(ctx,
		"SELECT MAX(importance) FROM episodes WHERE id = ANY($1)", episodeIDs,
	).Scan(&imp); err != nil || imp == nil {
		return DefaultImportance
	}
	return *imp
}

// reinforceStep is the fraction of the remaining confidence gap closed each time
// an existing fact is observed again.
const reinforceStep = 0.2

func calculateConfidence(observationCount int, hasStructuredFields bool) float32 {
	if observationCount == 0 {
		return 0.0
	}
	base := float32(observationCount) / float32(observationCount+2)
	if hasStructuredFields {
		base = base + (1-base)*0.3
	}
	if base > 1.0 {
		base = 1.0
	}
	return base
}

func cosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float32
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (float32(math.Sqrt(float64(normA))) * float32(math.Sqrt(float64(normB))))
}

func strPtrOrNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// --- Stage 2: Facts -> Relationships ---

// relationshipBatchGivesUp is how many runs in a row one batch may fail with an
// answer that cannot be read before it is written off. Three lets a transient
// oddity pass and still keeps a poison batch to hours instead of days: in
// November 2026 one unreadable batch froze a whole namespace for four days,
// because the checkpoint only moves over a contiguous run of done facts.
const relationshipBatchGivesUp = 3

// noteRelationshipFailure counts one more unreadable answer for a batch.
