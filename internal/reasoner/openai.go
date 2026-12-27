// Modifications copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
	// gate, when set, is asked before every call and can refuse it.
	gate func(context.Context) error
}

// WithGate returns a copy of the client that asks gate before every call to the
// model. The original, which others may share, is not changed.
func (o *OpenAI) WithGate(gate func(context.Context) error) *OpenAI {
	c := *o
	c.gate = gate
	return &c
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

	if o.gate != nil {
		if err := o.gate(ctx); err != nil {
			return "", err
		}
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
	FactIDs       []int64 `json:"fact_ids"`
}

// The list stages below are asked for a bare JSON array and are read in every
// shape parseModelList accepts (see there). The member fields name what a single
// element on its own looks like for that stage; the key is where a wrapped array
// is expected.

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

// copyMaxRunes bounds the copy copyMayStand lets through: a fact is one
// sentence or two, not a stored paragraph.
const copyMaxRunes = 300

// speakerWords mark a sentence as talk (someone speaking about themselves or to
// someone) rather than a statement about a subject. Dutch and English.
var speakerWords = map[string]bool{
	"i": true, "me": true, "my": true, "we": true, "our": true, "you": true, "your": true,
	"ik": true, "mij": true, "mijn": true, "wij": true, "ons": true, "onze": true, "je": true, "jij": true, "jouw": true,
}

// copyMayStand reports whether a copied sentence is good enough to store as a
// fact when the model cannot word it otherwise: short, no question, and written
// about a subject instead of by a speaker.
func copyMayStand(summary string) bool {
	if utf8.RuneCountInString(summary) > copyMaxRunes || strings.Contains(summary, "?") {
		return false
	}
	words := strings.FieldsFunc(strings.ToLower(summary), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, w := range words {
		if speakerWords[w] {
			return false
		}
	}
	return true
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
