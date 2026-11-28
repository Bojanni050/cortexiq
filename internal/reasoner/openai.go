// Modifications copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"unicode"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/observability"
	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/openai/openai-go/shared"
)

const systemPrompt = `You are a strict information extraction engine.

Rules:
- Extract ONLY what is explicitly stated in the provided text.
- You may use language understanding to interpret what is written.
- You may NOT infer, assume, generalize, or fill in gaps from your own knowledge.
- Text that states nothing — a greeting, an acknowledgement, a single token, a
  fragment of a sentence — contains no facts. Output nothing for it.
- Never invent a purpose, intent or design. Report a reason only when the text
  itself gives one.
- If a field cannot be found in the text, output null for that field.
- Never guess. Never approximate. Never complete missing information.
- When in doubt, output null.
- Output ONLY valid JSON matching the provided schema.
- No explanation. No preamble. No markdown. Just the JSON object.`

// patternSystemPrompt is the one call where connecting sources IS the task. The
// shared systemPrompt forbids generalizing, which is right for extraction and
// wrong for patterns: it left the model no legal move except merging several
// facts into one tidy sentence — exactly the descriptive restatements that filled
// /projects/infra. What survives is grounding: you may connect what is cited, you
// may not add context, purpose or intent of your own.
const patternSystemPrompt = `You are a pattern analyst.

Rules:
- A pattern is a regularity that recurs ACROSS the sources, not a summary of
  them. Several facts that describe one thing are a description, not a pattern.
- You may connect cited facts and relationships into one statement.
- Every noun, entity and action in the statement must be traceable to a cited
  source. You may NOT add context, purpose, intent, design or consequences.
- Never guess. If nothing recurs, output an empty list.
- Output ONLY valid JSON, an array, with no prose and no markdown fences.`

const retryWarning = "Your previous response was invalid or contained invented information. Follow the rules strictly. Output ONLY valid JSON matching the provided schema."

type OpenAI struct {
	client    openai.Client
	model     string
	maxTokens int
	jsonMode  bool
	// limitEnv names the setting that governs maxTokens for this client, so the
	// "raise ..." hint points at the limit that really applies.
	limitEnv string
}

// WithLimitEnv names the environment variable that sets this client's output
// limit; the out-of-tokens error then points at it instead of the reasoner's.
func (o *OpenAI) WithLimitEnv(name string) *OpenAI {
	o.limitEnv = name
	return o
}

func NewOpenAI(baseURL, apiKey, model string, maxTokens int, jsonMode bool) (*OpenAI, error) {
	if apiKey == "" {
		return nil, errors.New("reasoner: apiKey is required")
	}
	if model == "" {
		return nil, errors.New("reasoner: model is required")
	}

	client := openai.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey(apiKey),
	)

	return &OpenAI{
		client:    client,
		model:     model,
		maxTokens: maxTokens,
		jsonMode:  jsonMode,
	}, nil
}

// Chat performs a free-form chat completion for the reflect operation.
// It converts the generic ChatMessage list to the OpenAI format and calls the
// chat endpoint without JSON mode, returning natural language.
func (o *OpenAI) Chat(ctx context.Context, messages []ChatMessage) (string, error) {
	msgs := make([]openai.ChatCompletionMessageParamUnion, 0, len(messages))
	for _, m := range messages {
		switch m.Role {
		case "system":
			msgs = append(msgs, openai.SystemMessage(m.Content))
		case "assistant":
			msgs = append(msgs, openai.AssistantMessage(m.Content))
		default:
			msgs = append(msgs, openai.UserMessage(m.Content))
		}
	}
	return o.chat(ctx, "reflect", msgs)
}

// chat performs a single chat completion with the configured output constraints.
// max_tokens is only sent when greater than zero, so "unlimited" truly omits the
// field (sending 0 would request zero output). Native JSON output is requested
// only when jsonMode is enabled, since provider/model support varies.
func (o *OpenAI) chat(ctx context.Context, stage string, msgs []openai.ChatCompletionMessageParamUnion) (string, error) {
	params := openai.ChatCompletionNewParams{
		Model:    o.model,
		Messages: msgs,
	}
	if o.maxTokens > 0 {
		params.MaxTokens = openai.Int(int64(o.maxTokens))
	}
	if o.jsonMode {
		rf := shared.NewResponseFormatJSONObjectParam()
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{OfJSONObject: &rf}
	}

	resp, err := o.client.Chat.Completions.New(ctx, params)
	if err != nil {
		observability.RecordReasonerCall(stage, o.model, 0, 0, false)
		return "", fmt.Errorf("chat.completions call failed: %w", err)
	}
	if len(resp.Choices) == 0 {
		observability.RecordReasonerCall(stage, o.model, resp.Usage.PromptTokens, resp.Usage.CompletionTokens, false)
		return "", errors.New("reasoner: no response from LLM")
	}
	observability.RecordReasonerCall(stage, o.model, resp.Usage.PromptTokens, resp.Usage.CompletionTokens, true)
	choice := resp.Choices[0]
	content := strings.TrimSpace(choice.Message.Content)
	// A provider can send the whole message as content blocks: a reasoning block
	// followed by the answer. The SDK reads content as a string and only loosely
	// reports the mismatch, so the block list arrives stringified and every stage
	// that asked for JSON sees a list of blocks instead of its answer.
	if text, reasoningOnly, ok := flattenContentBlocks(content); ok {
		content = text
		// Nothing but reasoning came back. How long the model thought is not the
		// answer, so this is an answer problem, not something to parse further.
		if reasoningOnly && choice.FinishReason != "length" {
			return "", &ReasoningOnlyError{Model: o.model}
		}
	}
	// A reasoning model spends max_tokens on its thoughts before it writes an
	// answer. Capped below what it thinks, it stops at the limit with nothing to
	// show; that used to surface as "no JSON array or object in the response"
	// and hid the real cause. Retrying cannot help either, since the same budget
	// hits the same wall.
	if content == "" && choice.FinishReason == "length" {
		if o.maxTokens > 0 {
			env := o.limitEnv
			if env == "" {
				env = "CORTEXIQ_REASONER_MAX_TOKENS"
			}
			return "", fmt.Errorf("reasoner: %s used all %d output tokens without answering (a reasoning model counts its thoughts against max_tokens); raise %s or bind a non-reasoning model", o.model, o.maxTokens, env)
		}
		return "", fmt.Errorf("reasoner: %s hit the provider's output limit without answering; raise the model's output limit", o.model)
	}
	// A provider can fail a generation and still return 200 with the failure as
	// the content. Passing that on turns it into "cannot unmarshal object" at the
	// caller, which points at the wrong thing and hides what the provider said.
	if failed := providerContentError(content); failed != nil {
		return "", failed
	}
	return content, nil
}

// --- JSON response types ---

// looseText decodes a JSON string, number or boolean into its text form. Models
// sometimes emit a bare number where the schema asks for a string (for example
// "value": 612); rejecting the entire reply over that would drop otherwise good
// facts, so the scalar is converted instead. A JSON null leaves the pointer nil.
type looseText string

func (t *looseText) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*t = looseText(s)
		return nil
	}
	var bo bool
	if err := json.Unmarshal(b, &bo); err == nil {
		*t = looseText(strconv.FormatBool(bo))
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*t = looseText(n.String())
		return nil
	}
	return fmt.Errorf("expected a string, number or boolean, got %.40s", string(b))
}

type jsonFact struct {
	Entity   *looseText `json:"entity"`
	Property *looseText `json:"property"`
	Value    *looseText `json:"value"`
	Summary  *looseText `json:"summary"`
}

type jsonRelationship struct {
	FactID       int64  `json:"fact_id"`
	From         string `json:"from"`
	RelationType string `json:"relation_type"`
	// CanonicalType is the model's optional pick from RelationVocabulary; it is
	// validated (and may be overridden by a reviewed mapping) in CanonicalRelationType.
	CanonicalType string  `json:"canonical_type"`
	To            string  `json:"to"`
	Confidence    float32 `json:"confidence"`
}

type jsonPattern struct {
	Pattern     string   `json:"pattern"`
	Coherence   *float32 `json:"coherence"`
	SourceFacts []int64  `json:"source_facts"`
	SourceRels  []int64  `json:"source_rels"`
}

type jsonContradiction struct {
	Classification string  `json:"classification"`
	Confidence     float32 `json:"confidence"`
	Explanation    string  `json:"explanation"`
}

type jsonCausalLink struct {
	CauseID    int64   `json:"cause_id"`
	EffectID   int64   `json:"effect_id"`
	Confidence float32 `json:"confidence"`
}

type jsonGoalProgress struct {
	GoalID     int64   `json:"goal_id"`
	Assessment string  `json:"assessment"`
	Note       string  `json:"note"`
	Confidence float32 `json:"confidence"`
}

type jsonFailurePattern struct {
	Type        string  `json:"type"`
	FailureID   int64   `json:"failure_id"`
	Evidence    string  `json:"evidence"`
	PatternFact string  `json:"pattern_fact"`
	Confidence  float32 `json:"confidence"`
}

type jsonHypothesisEvidence struct {
	HypothesisID  int64   `json:"hypothesis_id"`
	Verdict       string  `json:"verdict"`
	Confidence    float32 `json:"confidence"`
	Reasoning     string  `json:"reasoning"`
	NewConfidence float32 `json:"new_confidence"`
}

// The list stages below are asked for a bare JSON array and are read in every
// shape parseModelList accepts (see there). The member fields name what a single
// element on its own looks like for that stage; the key is where a wrapped array
// is expected.

func parseGoalProgress(output string) ([]jsonGoalProgress, error) {
	return parseModelList[jsonGoalProgress](output, "assessments", "goal_id")
}

func parseFailurePatterns(output string) ([]jsonFailurePattern, error) {
	return parseModelList[jsonFailurePattern](output, "patterns", "failure_id", "pattern_fact")
}

func parseHypothesisEvidence(output string) ([]jsonHypothesisEvidence, error) {
	return parseModelList[jsonHypothesisEvidence](output, "evidence", "hypothesis_id")
}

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

		// Grounding: no fact may be a (near-)verbatim copy of a source text. On the
		// last attempt keep the facts that pass instead of losing all of them.
		var good []*StructuredFact
		var groundErr error
		for _, sf := range facts {
			if err := validateFactGrounding(sf, texts); err != nil {
				groundErr = err
				continue
			}
			good = append(good, sf)
		}
		if groundErr == nil {
			return good, nil
		}
		if attempt == attempts-1 && len(good) > 0 {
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

func (o *OpenAI) ReasonContradiction(ctx context.Context, entity, property, oldValue, newValue string) (*ContradictionResult, error) {
	if entity == "" || property == "" || oldValue == "" || newValue == "" {
		return nil, errors.New("reasoner: entity, property, oldValue, and newValue are required")
	}

	prompt := fmt.Sprintf(`Given two facts about the same entity and property, classify their relationship.

Entity: %s
Property: %s
Old value: %s
New value: %s

Output ONLY this exact JSON structure:
{"classification": "replacement|contradiction|compatible", "confidence": 0.0, "explanation": "string"}

Rules:
- "replacement": The new value replaces the old one (e.g., changed address, updated title, new phone number). The old value is no longer true.
- "contradiction": Both values cannot be true simultaneously, but it is unclear which is correct. Requires human resolution.
- "compatible": Both values can be true at the same time (e.g., multiple roles, parallel attributes). No conflict.
- confidence must be between 0.0 and 1.0.
- explanation must be a brief sentence justifying the classification.`, entity, property, oldValue, newValue)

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

// --- ReasonGoalProgress ---

func (o *OpenAI) ReasonGoalProgress(ctx context.Context, goals []models.Goal, facts []models.Fact) ([]*GoalProgressAssessment, error) {
	if len(goals) == 0 || len(facts) == 0 {
		return nil, nil
	}

	var goalLines []string
	for _, g := range goals {
		goalLines = append(goalLines, fmt.Sprintf("[Goal %d] %s", g.ID, g.Content))
	}

	var factLines []string
	for _, f := range facts {
		factLines = append(factLines, fmt.Sprintf("[Fact %d] %s", f.ID, f.Content))
	}

	prompt := fmt.Sprintf(`Given these active goals and recent facts, assess whether each fact indicates progress toward, completion of, or contradiction of any goal.

Active Goals:
%s

Recent Facts:
%s

Output ONLY a JSON array of objects:
[{"goal_id": 1, "assessment": "progress|suggested_complete|contradicted|irrelevant", "note": "brief explanation", "confidence": 0.9}]

Rules:
- goal_id must be a goal ID from the list above.
- Use "progress" if the fact indicates partial progress toward the goal.
- Use "suggested_complete" only if the fact strongly indicates the goal is fully achieved.
- Use "contradicted" if the fact contradicts or undermines the goal.
- Use "irrelevant" if the fact has no bearing on the goal.
- Only output assessments for goals where the facts are relevant. If no goals are affected, output: []
- confidence must be between 0.5 and 1.0.`, strings.Join(goalLines, "\n"), strings.Join(factLines, "\n"))

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(prompt),
	}

	goalIDs := make(map[int64]bool)
	for _, g := range goals {
		goalIDs[g.ID] = true
	}

	var result []*GoalProgressAssessment
	var valErr error

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "goal_progress", msgs)
		if err != nil {
			return nil, err
		}

		jassess, err := parseGoalProgress(output)
		if err != nil {
			valErr = err
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		var validated []*GoalProgressAssessment
		validationFailed := false

		for _, ja := range jassess {
			if !goalIDs[ja.GoalID] {
				validationFailed = true
				break
			}

			assess := ja.Assessment
			switch assess {
			case "progress", "suggested_complete", "contradicted", "irrelevant":
			default:
				assess = "irrelevant"
			}

			if assess == "irrelevant" {
				continue
			}

			conf := ja.Confidence
			if conf < 0.5 {
				conf = 0.5
			}
			if conf > 1.0 {
				conf = 1.0
			}

			validated = append(validated, &GoalProgressAssessment{
				GoalID:     ja.GoalID,
				Assessment: assess,
				Note:       ja.Note,
				Confidence: conf,
			})
		}

		if validationFailed {
			valErr = errors.New("goal progress assessment references non-existent goal ID")
			msgs = append(msgs, openai.SystemMessage(retryWarning+" Goal IDs must be from the provided list only."))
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

// --- ReasonFailurePatterns ---

func (o *OpenAI) ReasonFailurePatterns(ctx context.Context, failures []models.Failure, evidence []string) ([]*FailurePatternResult, error) {
	if len(failures) == 0 || len(evidence) == 0 {
		return nil, nil
	}

	var failureLines []string
	for _, f := range failures {
		failureLines = append(failureLines, fmt.Sprintf("[Failure %d] What: %s | Why: %s | Lesson: %s", f.ID, f.Content, f.Reason, f.Lesson))
	}

	prompt := fmt.Sprintf(`Given these past failures and recent evidence, detect whether any failure is being repeated, and extract higher-order failure patterns.

Past Failures:
%s

Recent Evidence:
- %s

Output ONLY a JSON array of objects:
[{"type": "repetition", "failure_id": 1, "evidence": "what evidence suggests the repeat", "pattern_fact": "", "confidence": 0.9}]

Rules for repetition detection:
- failure_id must be a failure ID from the list above.
- Only flag a repetition if the recent evidence clearly matches the same type of mistake.
- The evidence field must explain what in the recent text matches the failure pattern.

Rules for pattern extraction (higher-order):
- If you notice a recurring theme across multiple failures, output a pattern object:
  {"type": "pattern", "failure_id": 0, "evidence": "", "pattern_fact": "agent consistently fails at X type of task", "confidence": 0.8}
- Pattern facts must be general enough to cover multiple failures but specific enough to be actionable.
- If no repetitions or patterns are found, output: []
- confidence must be between 0.5 and 1.0.`, strings.Join(failureLines, "\n"), strings.Join(evidence, "\n- "))

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(prompt),
	}

	failureIDs := make(map[int64]bool)
	for _, f := range failures {
		failureIDs[f.ID] = true
	}

	var result []*FailurePatternResult
	var valErr error

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "failure_patterns", msgs)
		if err != nil {
			return nil, err
		}

		jpatterns, err := parseFailurePatterns(output)
		if err != nil {
			valErr = err
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		var validated []*FailurePatternResult
		validationFailed := false

		for _, jp := range jpatterns {
			switch jp.Type {
			case "repetition":
				if !failureIDs[jp.FailureID] {
					validationFailed = true
					break
				}
				if jp.Evidence == "" {
					continue
				}
				conf := jp.Confidence
				if conf < 0.5 {
					conf = 0.5
				}
				if conf > 1.0 {
					conf = 1.0
				}
				validated = append(validated, &FailurePatternResult{
					Type:       "repetition",
					FailureID:  jp.FailureID,
					Evidence:   jp.Evidence,
					Confidence: conf,
				})
			case "pattern":
				if jp.PatternFact == "" {
					continue
				}
				conf := jp.Confidence
				if conf < 0.5 {
					conf = 0.5
				}
				if conf > 1.0 {
					conf = 1.0
				}
				validated = append(validated, &FailurePatternResult{
					Type:        "pattern",
					PatternFact: jp.PatternFact,
					Confidence:  conf,
				})
			default:
				continue
			}
		}

		if validationFailed {
			valErr = errors.New("failure pattern references non-existent failure ID")
			msgs = append(msgs, openai.SystemMessage(retryWarning+" Failure IDs must be from the provided list only."))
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

// --- ReasonHypothesisEvidence ---

func (o *OpenAI) ReasonHypothesisEvidence(ctx context.Context, hypotheses []models.Hypothesis, facts []models.Fact) ([]*HypothesisEvidenceResult, error) {
	if len(hypotheses) == 0 || len(facts) == 0 {
		return nil, nil
	}

	var hypLines []string
	for _, h := range hypotheses {
		hypLines = append(hypLines, fmt.Sprintf("[Hypothesis %d] (status: %s, confidence: %.2f) %s", h.ID, h.Status, h.Confidence, h.Content))
	}

	var factLines []string
	for _, f := range facts {
		factLines = append(factLines, fmt.Sprintf("[Fact %d] %s", f.ID, f.Content))
	}

	prompt := fmt.Sprintf(`Given these open hypotheses and recent facts, assess whether each fact supports, weakens, or contradicts any hypothesis.

Open Hypotheses:
%s

Recent Facts:
%s

Output ONLY a JSON array of objects:
[{"hypothesis_id": 1, "verdict": "supports|weakens|contradicts|irrelevant", "confidence": 0.9, "reasoning": "brief explanation", "new_confidence": 0.7}]

Rules:
- hypothesis_id must be a hypothesis ID from the list above.
- Use "supports" if the fact provides evidence confirming or reinforcing the hypothesis.
- Use "weakens" if the fact provides evidence against but does not conclusively disprove the hypothesis.
- Use "contradicts" if the fact conclusively disproves the hypothesis.
- Use "irrelevant" if the fact has no bearing on the hypothesis.
- new_confidence is the suggested updated confidence for the hypothesis based on this evidence.
  - If supports: new_confidence should be higher than current confidence.
  - If weakens: new_confidence should be lower than current confidence.
  - If contradicts: new_confidence should be significantly lower (below 0.3).
- Only output assessments for hypotheses where the facts are relevant. If none are affected, output: []
- confidence must be between 0.5 and 1.0.
- new_confidence must be between 0.0 and 1.0.`, strings.Join(hypLines, "\n"), strings.Join(factLines, "\n"))

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(prompt),
	}

	hypIDs := make(map[int64]bool)
	for _, h := range hypotheses {
		hypIDs[h.ID] = true
	}

	var result []*HypothesisEvidenceResult
	var valErr error

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "hypothesis_evidence", msgs)
		if err != nil {
			return nil, err
		}

		jevidence, err := parseHypothesisEvidence(output)
		if err != nil {
			valErr = err
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		var validated []*HypothesisEvidenceResult
		validationFailed := false

		for _, je := range jevidence {
			if !hypIDs[je.HypothesisID] {
				validationFailed = true
				break
			}

			verdict := je.Verdict
			switch verdict {
			case "supports", "weakens", "contradicts", "irrelevant":
			default:
				verdict = "irrelevant"
			}

			if verdict == "irrelevant" {
				continue
			}

			conf := je.Confidence
			if conf < 0.5 {
				conf = 0.5
			}
			if conf > 1.0 {
				conf = 1.0
			}

			newConf := je.NewConfidence
			if newConf < 0 {
				newConf = 0
			}
			if newConf > 1 {
				newConf = 1
			}

			validated = append(validated, &HypothesisEvidenceResult{
				HypothesisID:  je.HypothesisID,
				Verdict:       verdict,
				Confidence:    conf,
				Reasoning:     je.Reasoning,
				NewConfidence: newConf,
			})
		}

		if validationFailed {
			valErr = errors.New("hypothesis evidence references non-existent hypothesis ID")
			msgs = append(msgs, openai.SystemMessage(retryWarning+" Hypothesis IDs must be from the provided list only."))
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

// --- ProposeCounterHypothesis ---

// jsonCounterHypothesis is the shape the critic model is asked to return.
type jsonCounterHypothesis struct {
	Content          string  `json:"content"`
	VerificationPlan string  `json:"verification_plan"`
	Confidence       float32 `json:"confidence"`
	Reasoning        string  `json:"reasoning"`
}

// counterPrompt is the adversarial brief. It is written so that agreement is not
// an acceptable answer: a counter that restates the original with "however" in
// front tells the reader nothing, and the point of the exercise is to make the
// belief testable rather than merely held.
func counterPrompt(h models.Hypothesis, evidence []models.Fact) string {
	var evidenceLines []string
	for _, f := range evidence {
		evidenceLines = append(evidenceLines, "- "+f.Content)
	}
	evidenceBlock := "No stored facts were given."
	if len(evidenceLines) > 0 {
		evidenceBlock = strings.Join(evidenceLines, "\n")
	}

	plan := h.VerificationPlan
	if plan == "" {
		plan = "(none was given)"
	}

	return fmt.Sprintf(`A hypothesis is held as a belief. Your job is to argue the opposite case as strongly as the evidence allows.

Hypothesis: %s
How it was meant to be verified: %s

Facts it was derived from:
%s

Write the strongest competing hypothesis: the belief that would be true INSTEAD of the one above if the original turns out to be wrong. It must be a genuine alternative, not the same claim restated with "however" in front of it, and not a vague "the opposite might be true".

Then give a verification plan that could DISTINGUISH the two: an observation, measurement or test whose outcome differs depending on which of the two beliefs holds. A plan that would also confirm the original is useless here.

Output ONLY a JSON object:
{"content": "the competing hypothesis, one or two sentences", "verification_plan": "what to check that would separate the two", "confidence": 0.4, "reasoning": "why this is the strongest opposing case"}

Rules:
- content must be falsifiable and specific. Name the thing, the condition, or the mechanism.
- verification_plan must produce a different outcome for the original than for the counter.
- confidence is your confidence in the COUNTER, between 0.05 and 0.95. Do not default to 0.5.
- reasoning is one or two sentences and is for the human reading the log, not for the model.
- If the hypothesis is already so well established that no honest counter exists, still produce the best one and say so in reasoning.`, h.Content, plan, evidenceBlock)
}

// validateCounterHypothesis rejects the two ways a critic can waste the call:
// an empty answer and a restatement of the original. A restatement is stored as
// a fake counter otherwise, which is worse than no counter at all because it
// looks like the belief survived a challenge it never faced.
func validateCounterHypothesis(jc jsonCounterHypothesis, original string) (*CounterHypothesis, error) {
	content := strings.TrimSpace(jc.Content)
	if content == "" {
		return nil, errors.New("content must not be empty")
	}
	if strings.EqualFold(content, strings.TrimSpace(original)) {
		return nil, errors.New("the counter must differ from the hypothesis; restating it is not an answer")
	}

	conf := jc.Confidence
	if conf < 0.05 {
		conf = 0.05
	}
	if conf > 0.95 {
		conf = 0.95
	}

	return &CounterHypothesis{
		Content:          content,
		VerificationPlan: strings.TrimSpace(jc.VerificationPlan),
		Confidence:       conf,
		Reasoning:        strings.TrimSpace(jc.Reasoning),
	}, nil
}

// ProposeCounterHypothesis asks a model to argue the other side.
func (o *OpenAI) ProposeCounterHypothesis(ctx context.Context, h models.Hypothesis, evidence []models.Fact) (*CounterHypothesis, error) {
	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(counterPrompt(h, evidence)),
	}

	var result *CounterHypothesis
	var valErr error

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "counter_hypothesis", msgs)
		if err != nil {
			return nil, err
		}
		raw := extractJSON(output)

		var jc jsonCounterHypothesis
		if err := decodeModelJSON(raw, &jc); err != nil {
			valErr = parseError(err)
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		validated, err := validateCounterHypothesis(jc, h.Content)
		if err != nil {
			valErr = err
			msgs = append(msgs, openai.SystemMessage(retryWarning+" "+err.Error()))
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

// --- ProposeHypotheses ---

// jsonProposedHypothesis is one entry the model may return when looking for a
// belief implied by the facts.
type jsonProposedHypothesis struct {
	Content          string  `json:"content"`
	VerificationPlan string  `json:"verification_plan"`
	Confidence       float32 `json:"confidence"`
	Reasoning        string  `json:"reasoning"`
	SourceFactIDs    []int64 `json:"source_fact_ids"`
}

// proposalPrompt asks for the one thing a consolidator can honestly produce: a
// belief the facts point at but do not state. The failure modes are named
// explicitly because both are tempting: dressing up a fact as a hypothesis, and
// inventing a belief to have something to show.
func proposalPrompt(facts []models.Fact, existing []string, max int) string {
	var factLines []string
	for _, f := range facts {
		factLines = append(factLines, fmt.Sprintf("#%d: %s", f.ID, f.Content))
	}
	factBlock := strings.Join(factLines, "\n")

	existingBlock := "None."
	if len(existing) > 0 {
		var lines []string
		for _, e := range existing {
			lines = append(lines, "- "+e)
		}
		existingBlock = strings.Join(lines, "\n")
	}

	return fmt.Sprintf(`You are looking for a belief that the stored facts imply but do not state.

Facts recorded recently:
%s

Hypotheses already on record (do not restate any of these, not even in different words):
%s

A fact says what happened. A hypothesis predicts, explains or generalises: "this will happen again", "this happens because of X", "this holds outside the case we saw". If a candidate only restates a fact, it is not a hypothesis.

Propose at most %d hypotheses, each one falsifiable and specific enough that a future observation could prove it wrong. For each, give a verification plan: the observation, measurement or test that would settle it. A plan that cannot fail is not a plan.

Rules:
- Use only the facts above. Do not introduce entities or events they do not mention.
- confidence is your honest confidence, at most 0.5. These are machine guesses awaiting evidence, not established beliefs.
- source_fact_ids lists the fact numbers the hypothesis rests on, and only those.
- If the facts hold no genuine uncertainty, return an empty list. An empty answer is a correct answer; inventing a belief costs a critic call and pollutes the log.

Output ONLY a JSON object:
{"hypotheses": [{"content": "the belief, one or two sentences", "verification_plan": "what to check that would settle it", "confidence": 0.4, "reasoning": "why the facts point here", "source_fact_ids": [12, 15]}]}`, factBlock, existingBlock, max)
}

// proposalParse accepts both shapes models actually return: the documented
// object and a bare array.
func proposalParse(raw string) ([]jsonProposedHypothesis, error) {
	var wrapped struct {
		Hypotheses []jsonProposedHypothesis `json:"hypotheses"`
	}
	if err := decodeModelJSON(raw, &wrapped); err == nil && wrapped.Hypotheses != nil {
		return wrapped.Hypotheses, nil
	}
	var list []jsonProposedHypothesis
	if err := decodeModelJSON(raw, &list); err == nil {
		return list, nil
	}
	return nil, fmt.Errorf("expected an object with a hypotheses array or a bare array")
}

// validateProposedHypotheses keeps the proposals that can be tested and drops
// the rest. A proposal without a verification plan is a guess with a title, and
// a near-restatement of something already on record is worse than nothing: it
// looks like new doubt while being the same doubt again.
func validateProposedHypotheses(raw []jsonProposedHypothesis, existing []string, facts []models.Fact, max int) []*ProposedHypothesis {
	if max <= 0 {
		return nil
	}
	seen := make([]string, 0, len(existing)+len(raw))
	seen = append(seen, existing...)
	factTexts := make([]string, 0, len(facts))
	knownFacts := make(map[int64]bool, len(facts))
	for _, f := range facts {
		factTexts = append(factTexts, f.Content)
		knownFacts[f.ID] = true
	}

	var out []*ProposedHypothesis
	for _, r := range raw {
		if len(out) >= max {
			break
		}
		content := strings.TrimSpace(r.Content)
		plan := strings.TrimSpace(r.VerificationPlan)
		if content == "" || plan == "" {
			continue
		}
		if similarText(content, seen) {
			continue
		}
		// A hypothesis built from facts will share their vocabulary, so only a
		// near-verbatim copy is a restatement here. "X happened" repeated as
		// "X happened" teaches nothing; "X will keep happening because Y" does.
		if similarTextAt(content, factTexts, factRestatementThreshold) {
			continue
		}
		conf := r.Confidence
		if conf <= 0 {
			conf = 0.3
		}
		if conf > 0.5 {
			conf = 0.5
		}
		// A belief may only rest on evidence the model was actually shown. An id
		// outside that set is fabricated, and a fabricated citation is not a
		// weak belief but a broken one: keep the real ids, and when none are
		// left do not create the hypothesis at all. Rejecting it instead would
		// put a row in the log implying it was weighed on evidence it never had.
		sources := r.SourceFactIDs
		if len(sources) > 0 {
			kept := make([]int64, 0, len(sources))
			for _, id := range sources {
				if knownFacts[id] {
					kept = append(kept, id)
				}
			}
			if len(kept) == 0 {
				continue
			}
			sources = kept
		}
		// A hypothesis without source facts is rejected the moment it is
		// created, so one that cites nothing would only produce a rejected row.
		// The model was shown facts; if it cannot point at one, it is guessing.
		if len(facts) > 0 && len(sources) == 0 {
			continue
		}
		out = append(out, &ProposedHypothesis{
			Content:          content,
			VerificationPlan: plan,
			Confidence:       conf,
			Reasoning:        strings.TrimSpace(r.Reasoning),
			SourceFactIDs:    sources,
		})
		seen = append(seen, content)
	}
	return out
}

// similarText reports whether s repeats anything in prior. It compares word
// sets rather than exact strings, because "de API is traag door X" and "de API
// is traag vanwege X" are the same belief written twice.
func similarText(s string, prior []string) bool {
	return similarTextAt(s, prior, restatementThreshold)
}

const (
	// restatementThreshold is for another hypothesis: the same belief written
	// twice, possibly with a different connective.
	restatementThreshold = 0.65
	// factRestatementThreshold is stricter, because a proposal always borrows
	// the words of the facts it was built from.
	factRestatementThreshold = 0.8
)

// similarTextAt is similarText with an explicit bar, so a comparison against
// facts can be stricter than one against other hypotheses.
func similarTextAt(s string, prior []string, threshold float64) bool {
	target := words(s)
	if len(target) == 0 {
		return true
	}
	for _, p := range prior {
		if strings.EqualFold(strings.TrimSpace(p), strings.TrimSpace(s)) {
			return true
		}
		other := words(p)
		if len(other) == 0 {
			continue
		}
		shared := 0
		for w := range target {
			if _, ok := other[w]; ok {
				shared++
			}
		}
		union := len(target) + len(other) - shared
		if union > 0 && float64(shared)/float64(union) >= threshold {
			return true
		}
	}
	return false
}

// words lowercases s and keeps the words that carry meaning. Short words are
// dropped so that "the", "and" and "van" cannot make two unrelated beliefs look
// alike.
func words(s string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len([]rune(w)) >= 4 {
			out[w] = struct{}{}
		}
	}
	return out
}

// ProposeHypotheses asks a model what the facts imply but do not say.
func (o *OpenAI) ProposeHypotheses(ctx context.Context, facts []models.Fact, existing []string, max int) ([]*ProposedHypothesis, error) {
	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(proposalPrompt(facts, existing, max)),
	}

	var result []*ProposedHypothesis
	var valErr error

	for attempt := 0; attempt < 2; attempt++ {
		output, err := o.chat(ctx, "hypothesis_proposal", msgs)
		if err != nil {
			return nil, err
		}
		raw := extractJSON(output)

		parsed, err := proposalParse(raw)
		if err != nil {
			valErr = parseError(err)
			msgs = append(msgs, openai.SystemMessage(retryWarning))
			continue
		}

		result = validateProposedHypotheses(parsed, existing, facts, max)
		valErr = nil
		break
	}

	if valErr != nil {
		return nil, valErr
	}
	return result, nil
}

// --- Helpers ---

func extractJSON(s string) string {
	s = strings.TrimSpace(s)

	trimmed := strings.TrimPrefix(s, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSuffix(trimmed, "```")
	trimmed = strings.TrimSpace(trimmed)

	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		// Take the first complete value: a model that closes its answer and then
		// keeps talking must not turn into a parse error about the prose.
		return repairJSONStrings(firstJSONValue(trimmed))
	}

	return repairJSONStrings(s)
}

// repairJSONStrings makes a model's almost-JSON parseable without changing what
// it meant. Two shapes show up in practice: a raw control character inside a
// string literal (a multi-line summary that was never escaped — "invalid
// character '\n' in string literal") and a backslash followed by a character
// JSON never allows (an over-eager markdown escape such as \` — "invalid
// character '`' in string escape code"). In both cases the intent is
// unambiguous, so the text is escaped rather than the whole reply thrown away.
func repairJSONStrings(s string) string {
	if !needsStringRepair(s) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s) + 16)

	inString, escaped := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]

		if !inString {
			switch {
			case c == '"':
				inString = true
			case c < 0x20 && c != '\n' && c != '\r' && c != '\t':
				b.WriteByte(' ')
				continue
			}
			b.WriteByte(c)
			continue
		}

		if escaped {
			b.WriteByte(c)
			escaped = false
			continue
		}

		switch {
		case c == '\\':
			// A backslash followed by a character JSON never allows there is an
			// escaping slip, not data: it is kept as a literal backslash, which
			// is the only repair that loses nothing. A backslash that does start
			// a legal escape is left untouched, even when the text reads like a
			// Windows path — "C:\users\bojan" cannot be told apart from the
			// escapes the model meant, so it stays an error for the retry path
			// rather than being silently turned into a backspace.
			if i+1 >= len(s) || !jsonEscapeStarts(s[i+1]) {
				b.WriteString(`\\`)
				continue
			}
			escaped = true
			b.WriteByte(c)
		case c == '"':
			inString = false
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\r':
			b.WriteString(`\r`)
		case c == '\t':
			b.WriteString(`\t`)
		case c < 0x20:
			fmt.Fprintf(&b, `\u%04x`, c)
		default:
			b.WriteByte(c)
		}
	}

	return b.String()
}

// needsStringRepair reports whether s holds anything repairJSONStrings would
// change: a control character, or a backslash that cannot start a JSON escape.
func needsStringRepair(s string) bool {
	if strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 }) {
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			continue
		}
		if i+1 >= len(s) || !jsonEscapeStarts(s[i+1]) {
			return true
		}
		i++ // skip the byte the escape consumed
	}
	return false
}

// jsonEscapeStarts reports whether c may legally follow a backslash in JSON.
func jsonEscapeStarts(c byte) bool {
	switch c {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't', 'u':
		return true
	}
	return false
}

func ptrStr(p *looseText) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

// groundingMaxOverlap is the share of a summary's words that may also occur in one
// source text before the summary counts as a copy. It was 0.80, which threw away
// correct, self-contained sentences and pushed the model to paraphrase, where
// subject and object can swap. A fact-fidelity run on 21 episodes (2026-11-18,
// eval/fidelity-2026-11-18) showed the gate would reject 24 facts of the most
// faithful model against 3 and 4 of the others. At 0.95 only a near-literal copy
// is refused; an exact copy is still caught by the substring check below.
const groundingMaxOverlap float32 = 0.95

func validateFactGrounding(sf *StructuredFact, texts []string) error {
	if sf.Summary == "" {
		return nil
	}

	// Anti-verbatim check: summary must not be a near-verbatim copy of any single source text
	summaryLower := strings.ToLower(sf.Summary)
	summaryWords := tokenize(summaryLower)
	if len(summaryWords) == 0 {
		return nil
	}

	for _, text := range texts {
		textLower := strings.ToLower(text)
		if strings.Contains(textLower, summaryLower) {
			return fmt.Errorf("summary is a verbatim copy of source text")
		}
		textWords := tokenize(textLower)
		if len(textWords) == 0 {
			continue
		}
		matches := 0
		for w := range summaryWords {
			if textWords[w] {
				matches++
			}
		}
		if float32(matches)/float32(len(summaryWords)) > groundingMaxOverlap {
			return fmt.Errorf("summary is too close to a verbatim copy of source text")
		}
	}

	return nil
}

func tokenize(s string) map[string]bool {
	words := make(map[string]bool)
	var buf strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf.WriteRune(unicode.ToLower(r))
		} else {
			if buf.Len() >= 3 {
				words[buf.String()] = true
			}
			buf.Reset()
		}
	}
	if buf.Len() >= 3 {
		words[buf.String()] = true
	}
	return words
}

func stringsContains(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

func filterIDs(ids []int64, valid map[int64]bool) (filtered []int64, hasInvalid bool) {
	for _, id := range ids {
		if valid[id] {
			filtered = append(filtered, id)
		} else {
			hasInvalid = true
		}
	}
	return
}
