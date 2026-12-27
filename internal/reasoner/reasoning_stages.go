// Modifications copyright (c) 2026 Bojan van der Heide
package reasoner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/openai/openai-go"
)

func parseGoalProgress(output string) ([]jsonGoalProgress, error) {
	return parseModelList[jsonGoalProgress](output, "assessments", "goal_id")
}

func parseFailurePatterns(output string) ([]jsonFailurePattern, error) {
	return parseModelList[jsonFailurePattern](output, "patterns", "failure_id", "pattern_fact")
}

func parseHypothesisEvidence(output string) ([]jsonHypothesisEvidence, error) {
	return parseModelList[jsonHypothesisEvidence](output, "evidence", "hypothesis_id")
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
[{"hypothesis_id": 1, "verdict": "supports|weakens|contradicts|irrelevant", "confidence": 0.9, "reasoning": "brief explanation", "new_confidence": 0.7, "fact_ids": [12, 15]}]

Rules:
- hypothesis_id must be a hypothesis ID from the list above.
- fact_ids must list the IDs of the facts your verdict rests on, and only those. Never list a fact that says nothing about the hypothesis. A "supports" without fact_ids is discarded.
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
				FactIDs:       je.FactIDs,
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
