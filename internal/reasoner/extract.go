// Modifications copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/openai/openai-go"
)

// --- ReasonSameFact ---

func (o *OpenAI) ReasonSameFact(ctx context.Context, existing, candidate string) (bool, error) {
	if strings.TrimSpace(existing) == "" || strings.TrimSpace(candidate) == "" {
		return false, errors.New("reasoner: both facts must not be empty")
	}

	prompt := fmt.Sprintf(`Existing fact: %s

New fact: %s

Does the New fact contain any information that is not already in the Existing fact?
- A rewording, a different phrasing or a translation of the same information is NOT new information.
- A different or additional value, date, number, name, version, reason or detail IS new information.
- A different subject, role or scope IS new information, even when the value is identical (a sender versus a receiver, an administrator versus a user).

Output ONLY this JSON: {"same": true} when the New fact adds nothing, otherwise {"same": false}.`, existing, candidate)

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(prompt),
	}

	var valErr error
	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "same_fact", msgs)
		if err != nil {
			return false, err
		}
		var resp struct {
			Same *bool `json:"same"`
		}
		if err := decodeModelJSON(extractJSON(output), &resp); err != nil || resp.Same == nil {
			valErr = errors.New("parse same-fact response")
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}
		return *resp.Same, nil
	}
	return false, valErr
}

// maxFactsPerCall bounds how many facts one synthesis call may return, which also
// bounds the output tokens (and cost) per call.
const maxFactsPerCall = 6

// structuredPrompt builds the fact-synthesis prompt. subject, when set, is context
// for naming the project/area only; facts must still come from the Events.
func structuredPrompt(texts []string, subject string) string {
	eventsList := strings.Join(texts, "\n- ")

	subjectBlock := ""
	if s := strings.TrimSpace(subject); s != "" {
		subjectBlock = fmt.Sprintf(`
Subject context (what the Events belong to): %s
Use it ONLY to name the project or area in the summaries. Never take facts from it.
`, s)
	}

	return fmt.Sprintf(`Given these events, extract the durable facts they state.
%s
Events:
- %s

Output ONLY a JSON array. Each element is one fact:
[{"entity": "string or null", "property": "string or null", "value": "string or null", "summary": "string"}]

Rules:
- Output ONE fact for EACH distinct claim or topic in the Events. Two topics in the Events means two facts. Never merge separate topics into one fact, and never drop one.
- Do NOT split a single claim into pieces, and do not repeat the same information in two facts. At most %d facts.
- Every summary MUST be understandable on its own, without the Events and without knowing the conversation: name the project, product or subject explicitly (e.g. "CortexIQ", "Chronicle-Gaia"). Never use "the system", "the plugin", "the app", "it" or "this" as the subject.
- If the Events contain no durable information worth remembering (small talk, a status update without outcome, an action without subject or result, a bare question), output an empty array: []
- Turns that only keep the conversation going — picking an option from a list ("2"), confirming ("gedaan", "ok", "zo moet het goed zijn"), announcing a next step ("we gaan het zien") — are not facts about any system. Never describe such a turn as a feature, signal, reminder or design choice, and never make the text of a turn the subject of a fact. If the Events consist only of such turns, output an empty array: []
- Every summary MUST be specific and detailed. Keep the wording of the Events where it is correct and already self-contained. Rewrite only to remove first-person markers, pronouns such as "it" or "this", and temporary states. Keep subject and object exactly as the Events state them: never swap them.
- Write every summary and value in the language of the Events: Dutch Events give Dutch summaries, English Events give English summaries. Never translate. Keep "property" in English.
- When the Events give the reason, cause or purpose of something, or why an alternative was rejected, say it in the same summary.
- When a summary names a commit hash, file, id or short name, also say what it is or does, as far as the Events say that.
- Remove first-person markers ("I", "my", "we") — state facts about subjects, not the narrator.
- All values MUST come ONLY from the Events. Do not add outside details.
- If a field is not explicitly stated in the Events, use null for entity, property or value.
- PRESERVE specifics: proper nouns, library names, version numbers, file paths, commands, ports, configuration names (the names, not their values), technical terms, and quantities.
- A setting, default, limit, threshold or version value holds only at the moment it was observed. State it as something configured or measured then, never as a permanent property of the system, and never infer a design behind it. Even when the Events state such a value in the present tense, write it as an observation of the moment. Keep the same entity and property for the same attribute, so a later observation of it reads as a change rather than as a second fact.
- Do NOT replace specifics with vague words like "various", "components", "functionalities", "features", "certain".
- The entity should be the most specific subject (e.g., "pgxpool" not "the system").

BAD example (vague — DO NOT do this):
[{"entity": "CortexIQ", "property": "components", "value": "various functionalities", "summary": "CortexIQ comprises various components for different functionalities."}]

BAD example (verbatim copy — DO NOT do this):
[{"entity": "I", "property": "currently_testing", "value": "the CortexIQ memory system", "summary": "I am currently testing the CortexIQ memory system."}]

BAD example (not self-contained — DO NOT do this):
[{"entity": "plugin", "option": "pastReference", "value": null, "summary": "The plugin gained a pastReference option that enables recall."}]

BAD example (a setting stated as a permanent property — DO NOT do this):
[{"entity": "CortexIQ", "property": "assistant response limit", "value": "612 characters", "summary": "CortexIQ limits assistant responses to 612 characters."}]

BAD example (a conversational turn read as a system feature — DO NOT do this; for Events "2" and "gedaan" the correct output is []):
[{"entity": "CortexIQ", "property": "early response content", "value": "'2' and 'gedaan'", "summary": "CortexIQ includes the content '2' and 'gedaan' in early responses as a signal for user feedback."}]

GOOD example (the same setting written as an observation of the moment — DO this instead):
[{"entity": "CortexIQ", "property": "assistant response limit", "value": "612 characters", "summary": "CortexIQ was configured to limit assistant responses to 612 characters (600 from CORTEXIQ_ASSISTANT_MAX_CHARS plus a 12-character truncation marker)."}]

GOOD example (two topics in the Events become two specific facts):
[{"entity": "CortexIQ", "property": "database", "value": "PostgreSQL with pgvector", "summary": "CortexIQ uses PostgreSQL with pgvector extension for vector storage and HNSW indexes."},
 {"entity": "CortexIQ", "property": "consolidation interval", "value": "5 minutes", "summary": "CortexIQ was running background consolidation every 5 minutes with at most 100 episodes per run."}]`, subjectBlock, eventsList, maxFactsPerCall)
}

// parseStructuredFacts reads the model output into facts. It accepts the requested
// JSON array and, leniently, a single JSON object (the old format, which models
// sometimes still produce). Facts without a summary are dropped (that is how a model
// says "nothing durable here"), identical summaries are collapsed, and the result is
// capped at maxFactsPerCall.
func parseStructuredFacts(output string) ([]*StructuredFact, error) {
	raw := extractJSON(output)
	// JSON mode makes a model wrap the array in an object ({"facts": [...]}).
	// Left wrapped it decodes as one fact with no summary, which is dropped
	// silently: the run then stores nothing and reports no error at all.
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		raw = unwrapTopLevelArray(raw, "facts", "summary")
	}

	var jfs []jsonFact
	switch {
	case strings.HasPrefix(raw, "["):
		if err := decodeModelJSON(raw, &jfs); err != nil {
			return nil, parseError(err)
		}
	case strings.HasPrefix(raw, "{"):
		var one jsonFact
		if err := decodeModelJSON(raw, &one); err != nil {
			return nil, parseError(err)
		}
		jfs = []jsonFact{one}
	default:
		return nil, parseError(errors.New("no JSON array or object in the response"))
	}

	var facts []*StructuredFact
	seen := map[string]bool{}
	for _, jf := range jfs {
		sf := &StructuredFact{
			Entity:   ptrStr(jf.Entity),
			Property: ptrStr(jf.Property),
			Value:    ptrStr(jf.Value),
			Summary:  strings.TrimSpace(ptrStr(jf.Summary)),
		}
		key := strings.ToLower(sf.Summary)
		if sf.Summary == "" || seen[key] {
			continue
		}
		seen[key] = true
		facts = append(facts, sf)
		if len(facts) == maxFactsPerCall {
			break
		}
	}
	return facts, nil
}

// --- ReasonStructured ---

func (o *OpenAI) ReasonStructured(ctx context.Context, texts []string, subject string) ([]*StructuredFact, error) {
	if len(texts) == 0 {
		return nil, errors.New("reasoner: texts must not be empty")
	}

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(structuredPrompt(texts, subject) + missionBlock(ctx)),
	}

	const attempts = 2
	var valErr error
	for attempt := 0; attempt < attempts; attempt++ {
		output, err := o.chat(ctx, "structured", msgs)
		if err != nil {
			// A generation the provider failed on its side: resend as it asks,
			// without a warning about JSON it never complained about.
			var failed *ProviderContentError
			if errors.As(err, &failed) && attempt == 0 {
				valErr = err
				continue
			}
			return nil, err
		}

		facts, err := parseStructuredFacts(output)
		if err != nil {
			valErr = err
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		// Grounding: a fact should not be a (near-)verbatim copy of a source text,
		// so the model is asked once more. On the last attempt a copy that reads as
		// a statement is kept after all: a source that already is one short fact
		// (an imported memory) leaves nothing to rewrite. The answer is then final
		// even when nothing is left, because an error would bring the same episodes
		// back every round.
		last := attempt == attempts-1
		var good []*StructuredFact
		var groundErr error
		for _, sf := range facts {
			if err := validateFactGrounding(sf, texts); err != nil {
				groundErr = err
				if !last || !copyMayStand(sf.Summary) {
					continue
				}
			}
			good = append(good, sf)
		}
		if groundErr == nil || last {
			return good, nil
		}
		valErr = fmt.Errorf("grounding validation: %w", groundErr)
		msgs = append(msgs, openai.SystemMessage(retryWarning+" "+groundErr.Error()))
	}
	return nil, valErr
}

// --- ReasonRelationshipsBatch ---

func (o *OpenAI) ReasonRelationshipsBatch(ctx context.Context, facts []models.Fact) (map[int64][]*StructuredRelationship, error) {
	contents := make(map[int64]string, len(facts))
	var list strings.Builder
	for _, f := range facts {
		if f.Content == "" {
			continue
		}
		contents[f.ID] = f.Content
		fmt.Fprintf(&list, "[%d] %s\n", f.ID, f.Content)
	}
	if len(contents) == 0 {
		return nil, errors.New("reasoner: facts must not be empty")
	}

	prompt := fmt.Sprintf(`Given these facts, extract all directly stated relationships. Each fact starts with its id in square brackets.

Facts:
%s
Output ONLY a JSON array of objects:
[{"fact_id": 0, "from": "subject entity", "relation_type": "lowercase_type", "canonical_type": "vocabulary_type_or_null", "to": "object entity", "confidence": 0.0}]

Rules:
- "fact_id" must be the id of the fact the relationship is stated in. Treat every fact independently; never combine facts.
- Only extract relationships DIRECTLY stated in that fact.
- Do NOT infer transitive or implied relationships (e.g., if "Alice works at TechCorp in Paris", do NOT output Alice --located_in--> Paris).
- "from" and "to" must be entity names mentioned verbatim in that fact.
- relation_type must be a simple lowercase identifier (e.g., works_at, manages, knows). Prefer one of the vocabulary words below when it says exactly the same thing.
- "canonical_type" must be one of these words, or null: %s.
  Use it ONLY when it means the same as the relationship, in the same direction (from -> to), and the relationship is not negated. If the relationship is negated ("does not use"), reversed ("used by"), or no word fits exactly, use null. Never guess and never invent words.
- confidence must be between 0.7 and 1.0.
- If no relationships are explicitly stated in any fact, output: []`, list.String(), relationVocabularyList())

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(prompt),
	}

	var valErr error
	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "relationships", msgs)
		if err != nil {
			// The provider says the extraction has to run again, not that the
			// JSON was wrong: resending the same request is what it asks for, and
			// a warning about the previous answer would only confuse it.
			var failed *ProviderContentError
			if errors.As(err, &failed) && attempt == 0 {
				valErr = err
				continue
			}
			return nil, err
		}

		jrels, err := parseRelationships(output)
		if err != nil {
			valErr = err
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}
		return groundRelationships(jrels, contents), nil
	}
	return nil, valErr
}

// parseRelationships reads the model's answer to ReasonRelationshipsBatch. The
// prompt asks for a bare JSON array, and models regularly answer with something
// else that means the same: one relationship on its own ({"fact_id": 3124, ...})
// when a single one was found, or the array under a key ({"relationships": [...]}).
// Both used to fail with "cannot unmarshal object into Go value of type
// []reasoner.jsonRelationship" and cost the whole batch, and a retry usually
// produced the same shape again, so the answer is read in whichever shape it
// arrives. An answer that is none of these still surfaces as a parse error.
func parseRelationships(output string) ([]jsonRelationship, error) {
	return parseModelList[jsonRelationship](output, "relationships", "fact_id")
}

// groundRelationships keeps only well-formed relationships that are attributed to a
// known fact and whose entities appear verbatim in that fact's content. Anything
// else is dropped individually, so one bad item does not cost the whole batch.
func groundRelationships(jrels []jsonRelationship, contents map[int64]string) map[int64][]*StructuredRelationship {
	out := make(map[int64][]*StructuredRelationship)
	for _, jr := range jrels {
		content, ok := contents[jr.FactID]
		if !ok || jr.From == "" || jr.RelationType == "" || jr.To == "" {
			continue
		}
		if !stringsContains(content, jr.From) || !stringsContains(content, jr.To) {
			continue
		}
		conf := jr.Confidence
		if conf < 0.7 {
			conf = 0.7
		}
		if conf > 1.0 {
			conf = 1.0
		}
		out[jr.FactID] = append(out[jr.FactID], &StructuredRelationship{
			FromEntity:    jr.From,
			RelationType:  jr.RelationType,
			CanonicalType: CanonicalRelationType(jr.RelationType, jr.CanonicalType),
			ToEntity:      jr.To,
			Confidence:    conf,
		})
	}
	return out
}

// --- ReasonPatterns ---

// patternPrompt is kept separate from the call so the rules it states can be
// tested: this prompt is the only thing standing between "a summary of what the
// facts say" and "a regularity that recurs", and that distinction was worth
// getting wrong exactly once.
func patternPrompt(facts, relationships string) string {
	return fmt.Sprintf(`Below are facts and relationships from one memory. Find what RECURS in them.

A pattern is a regularity across separate items:
- something that happens every time a given condition holds,
- a condition that always produces the same effect,
- or the same structure showing up in systems that are otherwise unrelated.

It is NOT a summary. "These facts together say X about one system" is a
description; do not return it, even when it cites many facts.

Good: "Every internet-facing service sits behind Caddy; each backend binds to
      127.0.0.1 only."
Bad:  "The gateway uses Caddy for TLS and proxies to five containers."

Facts:
%s

Relationships:
%s

Output ONLY a JSON array of objects:
[{"pattern": "string", "coherence": 0.0, "source_facts": [1,2], "source_rels": [3,4]}]

Rules:
- Cite at least 2 facts AND at least 1 relationship. Fewer is not a pattern.
- source_facts IDs must come from the Facts list; source_rels IDs from the
  Relationships list.
- coherence is how consistently the cited sources say the same thing: 0.0 when
  they only touch the same subject, 1.0 only when they state it without a single
  exception. Do not use it as a confidence number.
- Every noun in the statement must be traceable to a cited source.
- Answer with the array itself, not wrapped in an object.
- If nothing recurs, output: []`, facts, relationships)
}

// patternSourcesAreEnough reports whether a candidate rests on a recurrence: at
// least two facts and one relationship. Fewer is a restatement of a single item
// or of connected entities, which is what the stage must not store.
func patternSourcesAreEnough(facts, rels int) bool {
	return facts >= 2 && rels >= 1
}

func (o *OpenAI) ReasonPatterns(ctx context.Context, facts []models.Fact, relationships []models.Relationship) ([]*StructuredPattern, error) {
	if len(facts) == 0 {
		return nil, nil
	}

	var factLines []string
	for _, f := range facts {
		factLines = append(factLines, fmt.Sprintf("[Fact %d] %s (confidence: %.2f)", f.ID, f.Content, f.Confidence))
	}

	var relLines []string
	for _, r := range relationships {
		relLines = append(relLines, fmt.Sprintf("[Rel %d] %s --%s--> %s (confidence: %.2f)", r.ID, r.FromEntity, r.RelationType, r.ToEntity, r.Confidence))
	}

	prompt := patternPrompt(strings.Join(factLines, "\n"), strings.Join(relLines, "\n")) + missionBlock(ctx)

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(patternSystemPrompt),
		openai.UserMessage(prompt),
	}

	factIDs := make(map[int64]bool)
	for _, f := range facts {
		factIDs[f.ID] = true
	}
	relIDs := make(map[int64]bool)
	for _, r := range relationships {
		relIDs[r.ID] = true
	}

	var result []*StructuredPattern
	var valErr error
	var raw string

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "patterns", msgs)
		if err != nil {
			return nil, err
		}
		raw = unwrapTopLevelArray(extractJSON(output), "patterns", "pattern")

		var jpats []jsonPattern
		if err := decodeModelJSON(raw, &jpats); err != nil {
			valErr = parseError(err)
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		var validated []*StructuredPattern
		validationFailed := false

		for _, jp := range jpats {
			if jp.Pattern == "" {
				continue
			}

			validFacts, badFacts := filterIDs(jp.SourceFacts, factIDs)
			validRels, badRels := filterIDs(jp.SourceRels, relIDs)

			if badFacts || badRels {
				validationFailed = true
				break
			}

			// The stage enforces the same rule; dropping it here too keeps the
			// contract visible to the model instead of failing silently later.
			if !patternSourcesAreEnough(len(validFacts), len(validRels)) {
				continue
			}

			// A missing or nonsensical score falls back to the middle. An explicit
			// 0.0 does not: that is the model saying the sources only share a
			// subject, which is the definition of "not a recurrence". Turning that
			// verdict into 0.5 is how a description gets stored as a pattern.
			coherence := float32(0.5)
			if jp.Coherence != nil {
				switch c := *jp.Coherence; {
				case c <= 0:
					continue
				case c <= 1:
					coherence = c
				}
			}

			validated = append(validated, &StructuredPattern{
				Content:        jp.Pattern,
				CoherenceScore: coherence,
				SourceFactIDs:  validFacts,
				SourceRelIDs:   validRels,
			})
		}

		if validationFailed {
			valErr = errors.New("pattern references non-existent source IDs")
			msgs = append(msgs, openai.SystemMessage(retryWarning+" Source IDs must be from the provided lists only."))
			continue
		}

		result = validated
		valErr = nil
		break
	}

	if valErr != nil {
		// Without the shape of the answer a parse failure is undiagnosable from
		// the log: the error names a byte offset, not what the model produced.
		// Two production rounds were spent guessing it. Keep it bounded so a
		// single bad answer cannot flood the log with memory contents.
		log.Printf("reason patterns: unreadable answer, %d bytes: %.240s", len(raw), raw)
		return nil, valErr
	}

	return result, nil
}

// --- ReasonContradiction ---

func (o *OpenAI) ReasonContradiction(ctx context.Context, entity, property string, older, newer Statement) (*ContradictionResult, error) {
	if entity == "" || property == "" || older.Value == "" || newer.Value == "" {
		return nil, errors.New("reasoner: entity, property and both values are required")
	}

	day := func(t time.Time) string {
		if t.IsZero() {
			return "unknown"
		}
		return t.UTC().Format("2006-01-02 15:04")
	}
	prompt := fmt.Sprintf(`Two statements in a memory store share an entity and a property. Classify how they relate.

Entity: %s
Property: %s

Older statement (recorded %s)
Value: %s
Sentence: %s

Newer statement (recorded %s)
Value: %s
Sentence: %s

Output ONLY this exact JSON structure:
{"classification": "replacement|contradiction|compatible", "confidence": 0.0, "explanation": "string"}

Rules, read the sentences and dates and not only the values:
- "compatible": nothing has to be corrected. Use it when both say the same thing in other words; when they are about different changes, events, releases, runs or objects (a project has many commits, so one commit hash does not replace another); when each records something that happened or was measured at its own moment and stays true as history; when they are variants or successive drafts of a work and nothing shows which one came last; or when both can simply hold at once.
- "replacement": both describe the current state of the same thing (a status, a list of open items, a version in use, a setting, an address) and the newer one is what holds now. The older statement is out of date. This includes a deliberate change to something still being worked on, such as a new tempo, key, style or design of a song or draft: be confident about it when the newer sentence says the value was changed or is new.
- "contradiction": they cannot both be true and the dates do not settle which one is right. A person has to decide. This is rare. Someone changing their mind or revising their own work is never a contradiction.
- confidence must be between 0.0 and 1.0.
- explanation must be a brief sentence justifying the classification.`, entity, property, day(older.RecordedAt), older.Value, older.Content, day(newer.RecordedAt), newer.Value, newer.Content)

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(prompt),
	}

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "contradiction", msgs)
		if err != nil {
			return nil, err
		}
		raw := extractJSON(output)

		var jc jsonContradiction
		if err := decodeModelJSON(raw, &jc); err != nil {
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		class := ContradictionClassification(jc.Classification)
		switch class {
		case ClassificationReplacement, ClassificationContradiction, ClassificationCompatible:
		default:
			msgs = append(msgs, openai.SystemMessage(retryWarning+" Classification must be one of: replacement, contradiction, compatible."))
			continue
		}

		conf := jc.Confidence
		if conf < 0 {
			conf = 0
		}
		if conf > 1 {
			conf = 1
		}

		return &ContradictionResult{
			Classification: class,
			Confidence:     conf,
			Explanation:    jc.Explanation,
		}, nil
	}

	return nil, errors.New("reasoner: failed to get valid contradiction classification after retries")
}

// --- ReasonCausalLinks ---

// parseCausalLinks reads the model's answer to ReasonCausalLinks. Like the
// relationships stage, the prompt asks for a bare array and the model sometimes
// answers with one link on its own ({"cause_id": 1, "effect_id": 2, ...}) or
// with the array under a key ({"causal_links": [...]}); "cannot unmarshal object
// into Go value of type []reasoner.jsonCausalLink" cost the whole batch each time.
// Anything that is none of these is still a parse error.
func parseCausalLinks(output string) ([]jsonCausalLink, error) {
	return parseModelList[jsonCausalLink](output, "causal_links", "cause_id")
}

func (o *OpenAI) ReasonCausalLinks(ctx context.Context, facts []models.Fact) ([]*StructuredCausalLink, error) {
	if len(facts) < 2 {
		return nil, nil
	}

	var factLines []string
	for _, f := range facts {
		factLines = append(factLines, fmt.Sprintf("[Fact %d] %s", f.ID, f.Content))
	}

	prompt := fmt.Sprintf(`Given these facts, identify cause-effect relationships between them.

Facts:
%s

Output ONLY a JSON array of objects:
[{"cause_id": 1, "effect_id": 2, "confidence": 0.9}]

Rules:
- cause_id and effect_id must be fact IDs from the list above.
- Only identify relationships where one fact DIRECTLY caused or led to another.
- Do NOT infer transitive or indirect causation.
- A fact can be both a cause and an effect of different facts.
- cause_id and effect_id must be different (no self-loops).
- confidence must be between 0.5 and 1.0.
- If no causal relationships are evident, output: []`, strings.Join(factLines, "\n"))

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(prompt),
	}

	factIDs := make(map[int64]bool)
	for _, f := range facts {
		factIDs[f.ID] = true
	}

	var result []*StructuredCausalLink
	var valErr error

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "causal_links", msgs)
		if err != nil {
			return nil, err
		}

		jlinks, err := parseCausalLinks(output)
		if err != nil {
			valErr = err
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		var validated []*StructuredCausalLink
		validationFailed := false

		for _, jl := range jlinks {
			if !factIDs[jl.CauseID] || !factIDs[jl.EffectID] {
				validationFailed = true
				break
			}
			if jl.CauseID == jl.EffectID {
				continue
			}

			conf := jl.Confidence
			if conf < 0.5 {
				conf = 0.5
			}
			if conf > 1.0 {
				conf = 1.0
			}

			validated = append(validated, &StructuredCausalLink{
				CauseFactID:  jl.CauseID,
				EffectFactID: jl.EffectID,
				Confidence:   conf,
			})
		}

		if validationFailed {
			valErr = errors.New("causal link references non-existent fact ID")
			msgs = append(msgs, openai.SystemMessage(retryWarning+" Fact IDs must be from the provided list only."))
			continue
		}

		result = validated
		valErr = nil
		break
	}

	if valErr != nil {
		return nil, valErr
	}

	return result, nil
}
