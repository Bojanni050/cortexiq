# Fact fidelity: anthropic/claude-haiku-5-5

A = production prompt and gate. B = same prompt, no gate. Read the facts against the episode: subject and object right? detail kept? anything added?

## Episode 989

> Spike 16-11-2026: CortexIQ 0.1.88 (strato-vps, REST 127.0.0.1:18101) vergeleken met Hindsight 0.9.2 (contabo, 8888) als vervanger van Hindsight in Gaia. Beslissend verschil: CortexIQ filtert op occurred_at met from/to (half-open) en herkent Nederlandse datumzinnen over REST, terwijl Hindsight temporal_window alleen rankt (een venster van 1 dag gaf 54 hits over vijf dagen) en memories/list geen datumfilter heeft. Scoping moet met namespaces (array in REST); de enkelvoudige namespace is alleen een ranking-zetje. remember bewaart content, namespace, tags, occurred_at, external_key, external_refs en importance, maar gooit vrije metadata weg; external_key maakt de write idempotent (unchanged:true, andere inhoud geweigerd tenzij supersedes), dus gaia:kairos:<episode_id> is de spiegel-sleutel. DELETE /api/v1/episodes/:id purge hard en cascadeert naar afgeleide facts; facts en namespaces zijn niet los te verwijderen via REST (404/405). Consolidatie reageert binnen twee minuten maar levert even dunne facts als Hindsight. Op twintig Nederlandse vragen: CortexIQ mediaan 1.061 ms met ruwe episodes bovenaan, Hindsight 1.372 ms met een door emotionele gaia-herinneringen verzadigde top. Rapport: docs/spike-cortexiq.md (commits 85dd48e en f329e24). Volgorde blijft: MemoryStore-poort, terugkijk-route op CortexIQ, gaia-logos rebuilden, bojan/gaia importeren, Hindsight uit.

**A production** (numbers kept 13/13, invented [], gate would reject 0)

- In the Gaia spike of 16-11-2026, CortexIQ 0.1.88 (strato-vps, REST 127.0.0.1:18101) was compared with Hindsight 0.9.2 (contabo, port 8888) as a replacement for Hindsight in Gaia. The decisive difference was that CortexIQ filters on occurred_at with from/to (half-open) and recognises Dutch date phrases over REST, whereas Hindsight's temporal_window only ranks (a one-day window returned 54 hits over five days) and Hindsight's memories/list has no date filter.
- CortexIQ scoping must be done with namespaces, passed as an array in REST; a single namespace only acts as a ranking nudge.
- CortexIQ remember stores content, namespace, tags, occurred_at, external_key, external_refs and importance, and discards free-form metadata. Because external_key makes the write idempotent (unchanged:true, and different content is refused unless supersedes is given), gaia:kairos:<episode_id> is the mirror key.
- DELETE /api/v1/episodes/:id in CortexIQ purges hard and cascades to derived facts. Facts and namespaces cannot be deleted individually via REST, which returns 404/405.
- CortexIQ consolidation responds within two minutes but produces facts that are as thin as those produced by Hindsight.
- On twenty Dutch questions, CortexIQ had a median latency of 1.061 ms with raw episodes at the top, while Hindsight had 1.372 ms with a top result saturated by emotional gaia memories. The spike report is docs/spike-cortexiq.md (commits 85dd48e and f329e24).

**B variant** (numbers kept 11/13, invented [1-day], gate would reject 0)

- In the 16-11-2026 spike comparing CortexIQ 0.1.88 (strato-vps, REST 127.0.0.1:18101) with Hindsight 0.9.2 (contabo, 8888) as a replacement for Hindsight in Gaia, CortexIQ filtered on occurred_at with from/to (half-open) and recognized Dutch date phrases over REST. Hindsight 0.9.2 only ranked with temporal_window (a 1-day window returned 54 hits over five days), and its memories/list had no date filter.
- In the CortexIQ 0.1.88 spike, scoping had to be done with namespaces passed as an array in REST, and a single namespace only gave a ranking nudge.
- In the CortexIQ 0.1.88 spike, remember stored content, namespace, tags, occurred_at, external_key, external_refs and importance but discarded free metadata. external_key made the write idempotent (unchanged:true, and different content was refused unless supersedes was given), so gaia:kairos:<episode_id> was the mirror key. DELETE /api/v1/episodes/:id purged hard and cascaded to derived facts, while facts and namespaces could not be deleted via REST (404/405).
- In the CortexIQ 0.1.88 spike, consolidation responded within two minutes but produced facts just as thin as those from Hindsight 0.9.2.
- On twenty Dutch questions in the CortexIQ 0.1.88 spike, CortexIQ had a median of 1,061 ms with raw episodes at the top, while Hindsight 0.9.2 had a median of 1,372 ms with a top saturated by emotional gaia memories. The report is docs/spike-cortexiq.md (commits 85dd48e and f329e24).
- The Gaia migration order from the CortexIQ spike is: MemoryStore port, look-back route on CortexIQ, rebuild gaia-logos, import bojan/gaia, and then turn off Hindsight.

## Episode 1082

> Migratieplan Hindsight→CortexIQ in Gaia-Cloud vastgesteld op 18-11-2026 (plansessie): volgorde zoals de spike van 16-11 bepaalde (MemoryStore-poort → terugkijk-route → gaia-logos rebuild → bojan/gaia import → Hindsight uit). Twee beslissingen van Bo, beide 'meten gaat voor bouwen': (1) CortexIQ-fase 1 (quota recall over namespaces) wordt pas gebouwd nadat een fixture op de live strato-instance aantoonbaar maakt dat één luide namespace de rest verdringt — geen bewijs, geen bouw; (2) hosting van CortexIQ voor Gaia (strato via Tailscale vs eigen instance op contabo) wordt pas gekozen na een latency-meting contabo→strato, uit te voeren nadat de REST aan de tailnet-kant is gebonden (nu 127.0.0.1:18101). Fase 6 (agent_identity) voorlopig geschrapt: namespace + tag dekt de epistemic mark. Fase 0-huiskeeping: episode 980 (Mindstack, Vite-migratie) opnieuw aanleveren; oude hindsight-backups van 03-05 dienen alleen als formaat-referentie bij de verse export in fase 4.

**A production** (numbers kept 9/10, invented [], gate would reject 0)

- The Hindsight→CortexIQ migration plan in Gaia-Cloud was established on 18-11-2026 in a planning session, with the order determined by the 16-11 spike: MemoryStore-poort → terugkijk-route → gaia-logos rebuild → bojan/gaia import → Hindsight uit.
- Bo decided that CortexIQ phase 1 (quota recall over namespaces) will only be built after a fixture on the live strato instance demonstrates that one loud namespace displaces the others; without that evidence, it will not be built.
- The hosting choice for CortexIQ for Gaia (strato via Tailscale versus own instance on contabo) will be made only after a contabo→strato latency measurement, which is to be performed after the CortexIQ REST API is bound to the tailnet side (at the time of planning it was bound to 127.0.0.1:18101).
- CortexIQ phase 6 (agent_identity) was provisionally dropped because namespace + tag covers the epistemic mark.
- In CortexIQ phase 0 housekeeping, episode 980 (Mindstack, Vite migration) is to be re-delivered, and the old hindsight backups from 03-05 serve only as a format reference for the fresh export in phase 4.

**B variant** (numbers kept 9/10, invented [], gate would reject 0)

- The Hindsight→CortexIQ migration plan in Gaia-Cloud was established on 18-11-2026 in a planning session, with the order determined by the 16-11 spike: MemoryStore-poort → terugkijk-route → gaia-logos rebuild → bojan/gaia import → Hindsight uit.
- CortexIQ fase 1 (quota recall over namespaces) will only be built after a fixture on the live strato instance demonstrates that one loud namespace displaces the others; per Bo's decision, without evidence there is no build ("meten gaat voor bouwen").
- The hosting choice for CortexIQ for Gaia (strato via Tailscale vs own instance on contabo) will only be made after a contabo→strato latency measurement, which is to be carried out after the CortexIQ REST is bound to the tailnet side; at the time of the decision the REST was bound to 127.0.0.1:18101.
- CortexIQ fase 6 (agent_identity) was provisionally dropped, as the namespace + tag covers the epistemic mark.
- In the CortexIQ migration phase 0 housekeeping, Mindstack episode 980 (Vite migration) is to be resubmitted, and the old hindsight backups from 03-05 are to be used only as a format reference for the fresh export in phase 4.

## Episode 558

> Gap-analyse CortexIQ vs Hindsight voor Gaia-Cloud (2026-11): Gaia-Cloud hangt via src/hindsightClient.js aan Hindsight voor: (1) banks + cross-bank recall met per-bank quota (scores niet op één schaal), (2) willekeurige tags per memory-item die in recall-output terugkomen (gaia:* tags, memoryKindOf), (3) versiegelde invalidatie/superseding sync vanuit cognitionSync met reconcile, (4) provenance sources:['foundation:<id>'] voor Dual Recall, (5) async fire-and-forget retain, (6) agent_identity-enforcing. CortexIQ heeft inmiddels wél reflect, mental models, reranker, graph-arm, temporal recall en MMR — die eerdere gaten zijn gedicht.

**A production** (numbers kept 0/7, invented [], gate would reject 0)

- Gaia-Cloud connects to Hindsight via src/hindsightClient.js for banks and cross-bank recall with a per-bank quota (scores are not on a single scale), and Hindsight enforces agent_identity.
- Gaia-Cloud uses arbitrary tags per memory item in Hindsight, which come back in recall output (gaia:* tags and memoryKindOf).
- Gaia-Cloud depends on a sealed invalidation/superseding sync from cognitionSync with reconcile for Hindsight.
- Gaia-Cloud uses provenance sources:['foundation:<id>'] for Dual Recall.
- Gaia-Cloud calls Hindsight retain asynchronously as fire-and-forget.

**B variant** (numbers kept 4/7, invented [], gate would reject 0)

- Gaia-Cloud uses Hindsight via src/hindsightClient.js for banks and cross-bank recall with a per-bank quota, where recall scores are not on a single scale (gap analysis 2026-11).
- Gaia-Cloud uses Hindsight arbitrary tags per memory item, which come back in recall output, including gaia:* tags and memoryKindOf (gap analysis 2026-11).
- Gaia-Cloud uses a sealed invalidation/superseding sync from cognitionSync with reconcile to Hindsight (gap analysis 2026-11).
- Gaia-Cloud uses provenance sources:['foundation:<id>'] in Hindsight for Dual Recall (gap analysis 2026-11).
- Gaia-Cloud's Hindsight usage performs retain asynchronously as fire-and-forget and enforces agent_identity (gap analysis 2026-11).
- CortexIQ now includes reflect, mental models, reranker, graph-arm, temporal recall and MMR, which closed the earlier gaps identified in the CortexIQ vs Hindsight gap analysis for Gaia-Cloud (2026-11).

## Episode 36

> Beslissing 2026-10-08 (akkoord Bo): de provenance-prefix voor afgeleide records in Gaia-Cloud gaat van 'chronicle:' naar 'foundation:'. Canonieke id-vorm: 'foundation:<uuid>' met de kale ingest_object uuid (wat Foundation /api/ingest-logs/:id verwacht), niet Foundation's episode-vorm 'ingest:<uuid>'. Reden: 'chronicle:' is legacy (Foundation, niet Chronicle, is de rauwe laag) en is een routing key, geen label. Wordt in één migratie gedaan die ook de strip-bug in kairosRoutes.js fixt en de drie sources-kolommen (hypotheses/patterns/kairos_episodes) plus Hindsight-metadata backfillt; reconcile() wordt uitgebreid met Kairos-episodes. Plan: C:\Users\bojan\.opencode\plan\chronicle-prefix-provenance-plan.md.

**A production** (numbers kept 1/1, invented [], gate would reject 0)

- On 2026-10-08, Bo agreed that the provenance prefix for derived records in Gaia-Cloud changes from 'chronicle:' to 'foundation:', because 'chronicle:' is legacy, Foundation (not Chronicle) is the raw layer, and the prefix is a routing key rather than a label.
- The canonical provenance id for derived records in Gaia-Cloud is 'foundation:<uuid>' with the bare ingest_object uuid, which is what Foundation's /api/ingest-logs/:id expects, rather than Foundation's episode form 'ingest:<uuid>'.
- The change from 'chronicle:' to 'foundation:' in Gaia-Cloud is done in one migration that also fixes the strip-bug in kairosRoutes.js, backfills the three sources columns (hypotheses, patterns, kairos_episodes) plus Hindsight metadata, and extends reconcile() with Kairos episodes.
- The plan for the Gaia-Cloud provenance prefix change from 'chronicle:' to 'foundation:' is stored at C:\Users\bojan\.opencode\plan\chronicle-prefix-provenance-plan.md.

**B variant** (numbers kept 1/1, invented [], gate would reject 0)

- In Gaia-Cloud, the provenance prefix for derived records changes from 'chronicle:' to 'foundation:', as decided on 2026-10-08 and agreed by Bo.
- In Gaia-Cloud, the canonical id for derived records is 'foundation:<uuid>' with the bare ingest_object uuid, which is what Foundation /api/ingest-logs/:id expects, not Foundation's episode form 'ingest:<uuid>'.
- Gaia-Cloud's 'chronicle:' provenance prefix is legacy because Foundation, not Chronicle, is the raw layer, and the prefix is a routing key rather than a label.
- The Gaia-Cloud prefix migration is a single migration that also fixes the strip-bug in kairosRoutes.js and backfills the three sources columns (hypotheses, patterns, kairos_episodes) plus Hindsight metadata.
- The reconcile() function in Gaia-Cloud is extended with Kairos episodes as part of the same prefix provenance change.
- The plan for the Gaia-Cloud chronicle-prefix provenance change is stored at C:\Users\bojan\.opencode\plan\chronicle-prefix-provenance-plan.md.

## Episode 37

> Gaia-Cloud: de chronicle:->foundation: provenance-normalisatie is op 2026-10-08 geïmplementeerd (nieuwe seam src/foundationRef.js, synthesizer+kairosRoutes erop, cognitionSync.reconcile() pusht nu ook Kairos-episodes, migratie 010_normalize_sources_prefix.sql). Tests groen: gaia-api 1244/1244, cognition 49/49. Nog open: migratie toepassen op de VPS (npm run migrate in services/cognition) en daarna npm run reconcile:hindsight -- --apply --clear om de Hindsight-metadata te verversen.

**A production** (numbers kept 4/4, invented [], gate would reject 0)

- The chronicle->foundation provenance normalisation in Gaia-Cloud was implemented on 2026-10-08, adding the new seam src/foundationRef.js, wiring synthesizer and kairosRoutes to it, having cognitionSync.reconcile() also push Kairos episodes, and adding migration 010_normalize_sources_prefix.sql.
- At the time of the chronicle->foundation provenance normalisation in Gaia-Cloud, the tests were green: gaia-api passed 1244/1244 and cognition passed 49/49.
- Applying migration 010_normalize_sources_prefix.sql on the VPS, via npm run migrate in services/cognition, was still open for the Gaia-Cloud provenance normalisation.
- Refreshing the Hindsight metadata in Gaia-Cloud, via npm run reconcile:hindsight -- --apply --clear, was still open and was to be run after the migration on the VPS.

**B variant** (numbers kept 4/4, invented [], gate would reject 1)

- Gaia-Cloud: de chronicle:->foundation provenance-normalisatie is op 2026-10-08 geïmplementeerd, met de nieuwe seam src/foundationRef.js waarop synthesizer en kairosRoutes zijn aangesloten.
- In Gaia-Cloud pusht cognitionSync.reconcile() na de provenance-normalisatie ook Kairos-episodes.
- De Gaia-Cloud provenance-normalisatie omvat migratie 010_normalize_sources_prefix.sql.
- Na de Gaia-Cloud provenance-normalisatie waren de tests groen: gaia-api 1244/1244 en cognition 49/49.
- Voor Gaia-Cloud staat nog open: de migratie toepassen op de VPS met npm run migrate in services/cognition, en daarna npm run reconcile:hindsight -- --apply --clear uitvoeren om de Hindsight-metadata te verversen.

## Episode 38

> Reconcile dry-run Gaia-Cloud 2026-10-08: Hindsight actief gaia:hypothesis=2, gaia:pattern=0, gaia:kairos_episode=0; Cognition hypotheses=4, patterns=0, kairos=0. De foundation:-prefix-backfill bleek een no-op: de oude 'chronicle:'-prefix werd alleen door de Kairos-synthesizer geproduceerd en er zijn geen Kairos-episodes (GAIA_KAIROS_ENABLED staat uit), dus --apply --clear is overgeslagen (zou enkel versie-churn geven). De 4-vs-2 kan deels survey-artefact zijn: open_question/relationship/mental_model dragen andere tags en tellen niet als gaia:hypothesis.

**A production** (numbers kept 4/5, invented [], gate would reject 0)

- During the Gaia-Cloud reconcile dry-run on 2026-10-08, the Hindsight store had gaia:hypothesis=2, gaia:pattern=0 and gaia:kairos_episode=0.
- During the Gaia-Cloud reconcile dry-run on 2026-10-08, Cognition had hypotheses=4, patterns=0 and kairos=0.
- The Gaia-Cloud foundation:-prefix backfill was a no-op in the 2026-10-08 dry-run: the old 'chronicle:' prefix was produced only by the Kairos synthesizer and there were no Kairos episodes (GAIA_KAIROS_ENABLED off), so --apply --clear was skipped because it would only cause version churn.
- The difference between Gaia-Cloud Cognition's 4 hypotheses and Hindsight's 2 gaia:hypothesis entries may partly be a survey artifact, because open_question, relationship and mental_model entries carry different tags and are not counted as gaia:hypothesis.

**B variant** (numbers kept 4/5, invented [], gate would reject 0)

- In the Gaia-Cloud reconcile dry-run on 2026-10-08, Hindsight was active with gaia:hypothesis=2, gaia:pattern=0 and gaia:kairos_episode=0.
- In the Gaia-Cloud reconcile dry-run on 2026-10-08, Cognition reported hypotheses=4, patterns=0 and kairos=0.
- In the Gaia-Cloud reconcile dry-run on 2026-10-08, the foundation: prefix backfill was a no-op because the old 'chronicle:' prefix was only produced by the Kairos synthesizer and there were no Kairos episodes (GAIA_KAIROS_ENABLED was off), so --apply --clear was skipped since it would only cause version churn.
- The difference between Cognition hypotheses=4 and Hindsight gaia:hypothesis=2 in the Gaia-Cloud dry-run may partly be a survey artifact, because open_question, relationship and mental_model items carry other tags and do not count as gaia:hypothesis.

## Episode 81

> Gaia-Cloud aanvulling (commit 3f645dd, 2026-10-12): een op het verleden gerichte beurt raadpleegt nu zowel Hindsight als het transcript. recallRelevantContext (memory.js) kreeg een `pastReference`-optie die de recall-gate opent; turn.js geeft die door zodra de gesprekszoek-signalen (exactHistory/pastLookup/rememberedKnowledge) vuren. Reden: Bo's punt 'ze kijkt ook in Hindsight' — de twee gates (memoryPolicy.shouldRecall en de gesprekszoek-signalen) waren onafhankelijk, dus sommige lookup-formuleringen openden alleen het transcript. Let op: Hindsight draait sowieso al elke beurt via de mentale modellen (fetchMentalModelContext), ongeacht de gate. gaia-api 1433/1433 groen (+2).

**A production** (numbers kept 3/4, invented [], gate would reject 0)

- In Gaia-Cloud commit 3f645dd (2026-10-12), a past-referencing turn consults both Hindsight and the conversation transcript. recallRelevantContext in memory.js gained a `pastReference` option that opens the recall gate, and turn.js passes it through whenever the conversation-search signals (exactHistory/pastLookup/rememberedKnowledge) fire.
- In Gaia-Cloud, the two gates (memoryPolicy.shouldRecall and the conversation-search signals) were independent, so some lookup phrasings opened only the transcript and not Hindsight. This was done in response to Bo's point 'ze kijkt ook in Hindsight'.
- In Gaia-Cloud, Hindsight already runs every turn through the mental models (fetchMentalModelContext), regardless of the recall gate.
- At the time of commit 3f645dd in Gaia-Cloud, the gaia-api test suite was green with 1433 of 1433 tests passing, an increase of 2.

**B variant** (numbers kept 3/4, invented [], gate would reject 0)

- In Gaia-Cloud's memory.js, recallRelevantContext received a pastReference option that opens the recall gate.
- In Gaia-Cloud's turn.js, pastReference is passed to recallRelevantContext when the conversation-search signals exactHistory, pastLookup or rememberedKnowledge fire.
- Gaia-Cloud added pastReference because the two gates, memoryPolicy.shouldRecall and the conversation-search signals, were independent, so some lookup phrasings opened only the transcript and not Hindsight.
- In Gaia-Cloud, Hindsight is queried every turn through the mental models (fetchMentalModelContext), regardless of the recall gate.
- At Gaia-Cloud commit 3f645dd (2026-10-12), the gaia-api test suite measured 1433 of 1433 tests passing, an increase of 2.

## Episode 86

> Gaia-Cloud (2026-10-12, commit 8e26794, gedeployed): (1) recall-staart gemeten uit Hindsight's Prometheus-histogram (hindsight_http_duration_seconds, recall-endpoint): 27 recalls, mean 894ms, p50 ~1s, p90/p95 ~2,5s, p99 ~5s; 1 call (3,7%) boven 4s, 0 boven 8s. Kleine, niet-representatieve steekproef (grotendeels test-calls), buckets grof. (2) Observability: elke gefaalde Hindsight-call logt nu een content-loze regel {kind:'hindsight.call_failed', bank, op, reason:'timeout'|'unreachable', timeoutMs, ms} en throwt door — via een request()-wrapper rond fetchImpl in src/hindsightClient.js (alle 14 call-sites). Reden: memory.js slikte Hindsight-fouten stil in (best-effort -> []), dus missende context was onzichtbaar. Test test/hindsightCallLog.test.js (+3), gaia-api 1436/1436. Het is puur een logregel, geen gedragsverandering; verschijnt in de gaia-api containerlog.

**A production** (numbers kept 17/18, invented [2.5s 3.7], gate would reject 0)

- In Gaia-Cloud commit 8e26794 (deployed 2026-10-12), the Hindsight recall endpoint latency was measured from Hindsight's Prometheus histogram hindsight_http_duration_seconds as 27 recalls with mean 894ms, p50 ~1s, p90/p95 ~2.5s and p99 ~5s, with 1 call (3.7%) above 4s and 0 above 8s; this was a small, non-representative sample, mostly test calls, with coarse buckets.
- In Gaia-Cloud commit 8e26794, every failed Hindsight call in the Gaia AI-assistent gaia-api now logs a content-less line {kind:'hindsight.call_failed', bank, op, reason:'timeout'|'unreachable', timeoutMs, ms} and rethrows the error, via a request() wrapper around fetchImpl in src/hindsightClient.js covering all 14 call sites.
- In Gaia-Cloud commit 8e26794, the failed-call logging was added because memory.js silently swallowed Hindsight errors (best-effort, returning []), so missing context was invisible.
- Commit 8e26794 in Gaia-Cloud added 3 tests in test/hindsightCallLog.test.js, and the gaia-api test suite passed 1436 of 1436 tests; the change is a log line only, with no behavior change, and appears in the gaia-api container log.

**B variant** (numbers kept 18/18, invented [2.5s 3.7], gate would reject 0)

- In the Gaia AI-assistent project, the Hindsight recall endpoint latency, measured from Hindsight's Prometheus histogram hindsight_http_duration_seconds on 2026-10-12 after Gaia-Cloud commit 8e26794 was deployed, was: 27 recalls with mean 894ms, p50 ~1s, p90/p95 ~2.5s and p99 ~5s; 1 call (3.7%) was above 4s and 0 were above 8s.
- The Hindsight recall latency measurement in the Gaia AI-assistent project was a small, non-representative sample (largely test calls) with coarse histogram buckets.
- In the Gaia AI-assistent project, every failed Hindsight call now logs a content-less line with kind 'hindsight.call_failed', fields bank, op, reason ('timeout' or 'unreachable'), timeoutMs and ms, and then rethrows the error, via a request() wrapper around fetchImpl in src/hindsightClient.js covering all 14 call sites.
- In the Gaia AI-assistent project, the failed-call logging was added because memory.js silently swallowed Hindsight errors (best-effort, returning []), so missing context was invisible.
- The Hindsight failed-call logging in the Gaia AI-assistent project is a log line only with no behavior change, appears in the gaia-api container log, and was verified by test/hindsightCallLog.test.js (+3 tests) with gaia-api at 1436/1436 passing.

## Episode 560

> Beslissing: LongMemEval-harnas is uitgeschreven als docs/design-longmemeval.md in cortexiq (commit eb37c41, gepusht naar main 2026-11-02). Belangrijkste bevinding: internal/benchmark bestaat al en is eerlijk (ingest als episodes, antwoorden via reflect, beide judges) — het gat is de officiële dataset + fairness-protocol + publicatie. Kernregels: judge is een ander/sterker model dan het antwoordmodel, abstention krijgt een speciale judge-regel, geen benchmark-specifieke tuning, alleen de S-variant draaien flattert consolidatie (dus ook de M/day-variant), Hindsight-cijfers worden gequoteerd met bron als hun meting.

**A production** (numbers kept 2/2, invented [], gate would reject 0)

- The CortexIQ LongMemEval harness design was written up in docs/design-longmemeval.md in the cortexiq repository (commit eb37c41, pushed to main on 2026-11-02).
- CortexIQ's internal/benchmark already exists and is honest: it ingests as episodes, produces answers via reflect, and uses both judges. The remaining gaps for the LongMemEval benchmark are the official dataset, a fairness protocol, and publication.
- In the CortexIQ LongMemEval benchmark, the judge is a different and stronger model than the answer model, and abstention answers are assessed under a special judge rule.
- The CortexIQ LongMemEval benchmark rules prohibit benchmark-specific tuning.
- In the CortexIQ LongMemEval benchmark, running only the S variant makes consolidation flutter, so the M/day variant is also run.
- In the CortexIQ LongMemEval benchmark, Hindsight figures are quoted with their source as the measurement.

**B variant** (numbers kept 2/2, invented [], gate would reject 0)

- CortexIQ's LongMemEval harness design was written up in docs/design-longmemeval.md (commit eb37c41), which was pushed to main on 2026-11-02.
- CortexIQ's internal/benchmark already exists and is honest, ingesting data as episodes, producing answers via reflect, and using both judges.
- The gap in CortexIQ's LongMemEval benchmark work is the official dataset, a fairness protocol, and publication.
- In CortexIQ's LongMemEval harness, the judge is a different and stronger model than the answering model, and abstention answers are assessed under a special judge rule.
- CortexIQ's LongMemEval benchmark applies no benchmark-specific tuning, and running only the S-variant causes consolidation to flutter, so the M/day variant is also run.
- In CortexIQ's LongMemEval work, Hindsight figures are quoted with their source as the measurement.

## Episode 364

> Gaia Cloud now retains eligible Hindsight turns as a Hermes-style JSON array of role-labelled User and Assistant messages. Existing memoryworthiness/triviality gates, asynchronous fire-and-forget behavior, and identity/provenance metadata remain; no historical Hindsight data is rewritten. Deployed as commit bddbad5 on 2026-10-23.

**A production** (numbers kept 2/2, invented [], gate would reject 0)

- Gaia Cloud now retains eligible Hindsight turns as a Hermes-style JSON array of role-labelled User and Assistant messages.
- In Gaia Cloud's Hindsight turn retention, the existing memoryworthiness/triviality gates, asynchronous fire-and-forget behavior, and identity/provenance metadata remain.
- No historical Hindsight data is rewritten in Gaia Cloud.
- The Gaia Cloud Hindsight turn retention change was deployed as commit bddbad5 on 2026-10-23.

**B variant** (numbers kept 2/2, invented [], gate would reject 1)

- Gaia Cloud now retains eligible Hindsight turns as a Hermes-style JSON array of role-labelled User and Assistant messages.
- The existing memoryworthiness/triviality gates, asynchronous fire-and-forget behavior, and identity/provenance metadata of Gaia Cloud Hindsight remain in place after the change to the turn retention format.
- The change to the Gaia Cloud Hindsight turn retention format did not rewrite any historical Hindsight data.
- The Gaia Cloud Hindsight turn retention format change was deployed as commit bddbad5 on 2026-10-23.

## Episode 859

> CortexIQ BM25-repetitie op de productiedump (2026-11-11): CI op 3774ea9 groen. Dagelijkse prod-dump (47 MB, checksum OK; prod = 2.944 facts, 728 episodes, 128 MB, goose 60, bge-m3/dim 1024) in verse PG17-container met deploy/postgres-image: pg_restore 5 s, db.Open inclusief migratie 00061 335 ms, bm25-indexen aanwezig, tsvector-kolommen weg. Kwaliteit: BM25 wint bij inspectie van 3 van 15 queries (IDF: zeldzame tokens als 8445 en bge-m3 komen bovenaan, ts_rank_cd gaf generieke woorden); geen gelabelde eval gedraaid, vervolgstap is cortexiq eval recall. Snelheidswinst is op dit kleine corpus nog theoretisch. VPS-toegang was read-only (backuplijst, scp van dump); dump en container na afloop verwijderd. OPEN: prod nog op PG16 en niet geüpgraded; release-job voor cortexiq-postgres en arm64 nooit gedraaid; Bo moet de ssh- en scp-allow-regels en de oude gh-release-create-regel uit .claude/settings.local.json halen (bestand is in git gevolgd, niet committen). Commit van de docs: zie git log.

**A production** (numbers kept 17/21, invented [], gate would reject 0)

- On the CortexIQ production dump (2026-11-11), CI was green on commit 3774ea9. In an inspection of 15 queries, BM25 won in 3 of them. Rare tokens such as 8445 and bge-m3 ranked at the top under IDF, while ts_rank_cd returned generic words. No labeled evaluation was run.
- The daily CortexIQ production dump (47 MB, checksum OK) was restored into a fresh PG17 container built from deploy/postgres-image. pg_restore took 5 s and db.Open including migration 00061 took 335 ms. The BM25 indexes were present and the tsvector columns were removed.
- At the time of the 2026-11-11 CortexIQ production dump, production contained 2.944 facts and 728 episodes, with a size of 128 MB, goose version 60, and bge-m3 with dimension 1024.
- The speed gain of BM25 on the small CortexIQ production corpus is still theoretical.
- Access to the CortexIQ production VPS was read-only (backup list, scp of the dump). The dump and the container were deleted after the work was done.
- Open items for CortexIQ: production is still on PG16 and has not been upgraded. The release job for cortexiq-postgres and arm64 has never been run. Bo must remove the ssh and scp allow rules and the old gh-release-create rule from .claude/settings.local.json, which is tracked in git and must not be committed.

**B variant** (numbers kept 17/21, invented [], gate would reject 0)

- On 2026-11-11, CortexIQ BM25 verification on the production dump showed CI green on commit 3774ea9. The daily prod dump (47 MB, checksum OK) contained 2.944 facts, 728 episodes, 128 MB, goose version 60, and bge-m3 with dimension 1024.
- When the CortexIQ production dump was restored into a fresh PG17 container built with deploy/postgres-image, pg_restore took 5 s and db.Open including migration 00061 took 335 ms. The bm25 indexes were present and the tsvector columns were gone.
- On the CortexIQ production dump, BM25 won in 3 of 15 inspected queries: IDF ranked rare tokens such as 8445 and bge-m3 at the top, whereas ts_rank_cd returned generic words. No labelled evaluation was run; the stated next step is cortexiq eval recall. Speed gain on this small corpus is still theoretical.
- CortexIQ BM25 verification on the VPS used read-only access (backup list and scp of the dump), and the dump and container were deleted after the run.
- Open items for CortexIQ after the BM25 verification: the production database is still on PG16 and has not been upgraded, and the release job for cortexiq-postgres and arm64 has never been run.
- Bo must remove the ssh and scp allow rules and the old gh release create rule from .claude/settings.local.json in CortexIQ; this file is tracked in git and must not be committed.

## Episode 759

> De productiebug supported_by is lokaal opgelost: de background consolidator selecteerde hypotheses zonder supported_by voor pgx named scanning, en positional hypothesis/counter scans misten het veld. Drie bestanden zijn aangepast, walkthrough bijgewerkt, go test ./internal/brain en go test ./... zijn groen. Niet gedeployed; aparte expliciete goedkeuring vereist.

**A production** (numbers kept 0/0, invented [], gate would reject 0)

- The CortexIQ production bug concerning supported_by was resolved locally. The background consolidator selected hypotheses without supported_by for pgx named scanning, and the positional hypothesis/counter scans did not include the field.
- The CortexIQ supported_by bug fix modified three files and updated the walkthrough.
- After the CortexIQ supported_by bug fix, go test ./internal/brain and go test ./... were passing.
- The CortexIQ supported_by bug fix has not been deployed, and a separate explicit approval is required for deployment.

**B variant** (numbers kept 0/0, invented [], gate would reject 0)

- In CortexIQ, a production bug was resolved locally: the background consolidator selected hypotheses without supported_by for pgx named scanning, and the positional hypothesis/counter scans missed the supported_by field.
- The CortexIQ supported_by bug fix modified three files and updated the walkthrough.
- After the CortexIQ supported_by bug fix, go test ./internal/brain and go test ./... were passing.
- The CortexIQ supported_by bug fix has not been deployed, and a separate explicit approval is required for deployment.

## Episode 864

> CortexIQ migratie-race bij opstarten gerepareerd en gepusht (2026-11-11): internal/db/db.go draait de hele schema-opzet (goose.Up, dimensie-ALTER, HNSW-indexen) nu in setupSchema onder withSchemaLock, een sessie-advisory lock (pg_advisory_lock, sleutel 994294737458 = 'cortexiq' in base 36) op een eigen verbinding, wachttijd begrensd op 5 minuten, bij annuleren wordt de sessie gesloten zodat er geen lock achterblijft; Open sluit de pool nu bij elke fout (lekte bij goose-fout). Regressietests internal/db/schemalock_integration_test.go (6 gelijktijdige Open's op een lege database, wederzijdse uitsluiting, annuleerbare wacht); mutatiecheck: zonder lock falen 5 van 6 starts met dezelfde 42P07-fout als in prod. Volledige suite groen op verse PG17-db: 21 pakketten, 153 integratietests, 0 skip. NOG NIET UITGEROLD: productie draait v0.1.74 zonder dit slot; het zit in de volgende release. Open: Bo moet de ssh-allow-regels uit .claude/settings.local.json halen (de uitrol is klaar) en de Jina-sleutel roteren; compose op de VPS wijst nog naar de lokale image cortexiq-postgres:17-bm25 (ghcr-image ...-postgres:0.1.74 bestaat).

**A production** (numbers kept 10/12, invented [], gate would reject 0)

- CortexIQ's internal/db/db.go runs the full schema setup (goose.Up, dimension ALTER, HNSW indexes) in setupSchema under withSchemaLock, which uses a session advisory lock (pg_advisory_lock, key 994294737458 = 'cortexiq' in base 36) on its own connection with the wait bounded to 5 minutes; when the wait is cancelled, the session is closed so no lock remains behind. This fixed a migration race at startup.
- CortexIQ's Open function in internal/db/db.go now closes the connection pool on every error; previously the pool leaked when goose failed.
- CortexIQ's regression tests in internal/db/schemalock_integration_test.go cover 6 concurrent Opens on an empty database, mutual exclusion, and a cancellable wait; in the mutation check, without the lock 5 of 6 starts failed with the same 42P07 error seen in production.
- The full CortexIQ test suite was green on a fresh PG17 database, with 21 packages, 153 integration tests and 0 skipped.
- As of 2026-11-11, CortexIQ production was running v0.1.74 without the schema advisory lock fix, which was not yet rolled out and was scheduled for the next release.
- CortexIQ has open items: Bo must remove the ssh-allow rules from .claude/settings.local.json (the rollout is complete) and rotate the Jina key; the compose file on the VPS still points to the local image cortexiq-postgres:17-bm25, while the ghcr image ...-postgres:0.1.74 exists.

**B variant** (numbers kept 9/12, invented [], gate would reject 0)

- In CortexIQ, internal/db/db.go runs the whole schema setup (goose.Up, dimension ALTER, HNSW indexes) in setupSchema under withSchemaLock, using a session advisory lock (pg_advisory_lock, key 994294737458 = 'cortexiq' in base 36) on its own connection. The wait is capped at 5 minutes, and when the wait is cancelled the session is closed so no lock is left behind. This repairs a migration race at CortexIQ startup.
- In CortexIQ, Open now closes the connection pool on every error; previously the pool leaked when goose failed.
- CortexIQ has regression tests in internal/db/schemalock_integration_test.go covering 6 concurrent Opens on an empty database, mutual exclusion, and a cancellable wait. A mutation check showed that without the lock 5 of 6 starts fail with the same 42P07 error seen in production.
- The full CortexIQ test suite passed on a fresh PG17 database with 21 packages, 153 integration tests, and 0 skipped.
- The CortexIQ schema lock is not yet rolled out: production runs v0.1.74 without this lock, and the fix is included in the next release.
- Open CortexIQ items: Bo must remove the ssh-allow rules from .claude/settings.local.json (the rollout is done) and rotate the Jina key. On the VPS, compose still points to the local image cortexiq-postgres:17-bm25, while the ghcr image ...-postgres:0.1.74 exists.

## Episode 169

> CortexIQ prod (strato-vps, /opt/cortexiq) is op 2026-10-15 uitgerold naar commit 6377b4c: POST /api/v1/remember is live (401 zonder token, 201 met token) en de embedder wordt bij start op de achtergrond warm geladen (~1,5 s, logregel msg="embedder warm"); warme recall meet ~5 ms in plaats van de oude koude start van ~1,8 s. Goose-versie bleef 27.

**A production** (numbers kept 9/9, invented [1.5 1.8], gate would reject 0)

- CortexIQ prod (strato-vps, /opt/cortexiq) was deployed to commit 6377b4c on 2026-10-15.
- After the 2026-10-15 CortexIQ prod deployment, POST /api/v1/remember was live and returned 401 without a token and 201 with a token.
- After the 2026-10-15 CortexIQ prod deployment, the embedder was loaded in the background at startup, taking about 1.5 s and logging msg="embedder warm".
- After the 2026-10-15 CortexIQ prod deployment, warm recall measured about 5 ms, compared with the earlier cold start of about 1.8 s.
- Goose version remained 27 during the 2026-10-15 CortexIQ prod deployment.

**B variant** (numbers kept 9/9, invented [1.5 1.8], gate would reject 0)

- On 2026-10-15 CortexIQ prod (strato-vps, /opt/cortexiq) was deployed to commit 6377b4c.
- After the CortexIQ prod deployment at commit 6377b4c, the POST /api/v1/remember endpoint was live, returning 401 without a token and 201 with a token.
- In CortexIQ prod at commit 6377b4c, the embedder was loaded in the background at startup, taking about 1.5 s, and logged the line msg="embedder warm".
- In CortexIQ prod at commit 6377b4c, warm recall measured about 5 ms, compared with the previous cold start of about 1.8 s.
- The Goose version used by CortexIQ prod remained 27 after the deployment to commit 6377b4c.

## Episode 697

> CortexIQ: RRF-sweep gedraaid op de productie-embedder (bge-m3, hybride, Jina-reranker; 60 memories, 36 vragen, k=10) via docker compose run met een override naar een wegwerpdatabase cortexiq_eval (productie niet geraakt, daarna verwijderd). Uitkomst overall: rrf-k 20 hit@1 0.75 MRR 0.850; rrf-k 60 hit@1 0.78 MRR 0.868; rrf-k 100 identiek aan 60. Verschil is één à twee vragen van 36, dus ruis. Besluit: CORTEXIQ_RRF_K blijft 60. Alle varianten missen dezelfde acht vragen op ongeveer dezelfde plaats, dus een betere recall zit in embedder/reranker, niet in de fusieconstante. Recept voor een volgende keer: op de server in /opt/cortexiq een override met CORTEXIQ_POSTGRES_DSN naar een extra database, dan docker compose -f docker-compose.prod.yml -f override run --rm --no-deps -T -v /opt/cortexiq/eval:/eval:ro cortexiq eval recall --rrf-k ... --corpus /eval/recall_corpus.jsonl --queries /eval/recall_queries.jsonl. Les: gebruik bij .env-greps nooit een patroon dat KEY-variabelen raakt (RERANK matchte CORTEXIQ_RERANKER_API_KEY en de Jina-sleutel kwam in het gesprek; Bo is aangeraden hem te roteren).

**A production** (numbers kept 11/11, invented [], gate would reject 0)

- CortexIQ's RRF sweep ran on the production embedder bge-m3 in hybrid mode with the Jina reranker, using 60 memories, 36 questions and k=10. It ran via docker compose run with an override pointing to a throwaway database named cortexiq_eval; production was not touched and the database was deleted afterwards.
- In the CortexIQ RRF sweep, rrf-k 20 gave hit@1 0.75 and MRR 0.850, rrf-k 60 gave hit@1 0.78 and MRR 0.868, and rrf-k 100 gave the same results as rrf-k 60. The difference was one or two questions out of 36, which the Events describe as noise.
- After the CortexIQ RRF sweep, the decision was that CORTEXIQ_RRF_K remains 60.
- In the CortexIQ RRF sweep, all rrf-k variants missed the same eight questions at about the same position, so better recall lies in the embedder/reranker rather than in the RRF fusion constant.
- The recipe for a future CortexIQ RRF recall evaluation on the server: in /opt/cortexiq, create an override setting CORTEXIQ_POSTGRES_DSN to an extra database, then run docker compose -f docker-compose.prod.yml -f override run --rm --no-deps -T -v /opt/cortexiq/eval:/eval:ro cortexiq eval recall --rrf-k ... --corpus /eval/recall_corpus.jsonl --queries /eval/recall_queries.jsonl.
- When grepping the CortexIQ .env file, a pattern matching KEY variables must be avoided: the pattern RERANK matched CORTEXIQ_RERANKER_API_KEY, and the Jina key appeared in the conversation. Bo was advised to rotate that key.

**B variant** (numbers kept 11/11, invented [], gate would reject 0)

- A CortexIQ RRF sweep was run on the production embedder (bge-m3, hybrid, Jina reranker) with 60 memories, 36 questions and k=10, via docker compose run with an override pointing to a throwaway database named cortexiq_eval. Production was not touched and the throwaway database was deleted afterwards.
- In the CortexIQ RRF sweep, rrf-k 20 gave hit@1 0.75 and MRR 0.850, rrf-k 60 gave hit@1 0.78 and MRR 0.868, and rrf-k 100 gave the same results as rrf-k 60. The difference was one or two questions out of 36, which was treated as noise.
- After the CortexIQ RRF sweep, the decision was that CORTEXIQ_RRF_K stays at 60. All variants missed the same eight questions at about the same positions, so better recall was attributed to the embedder/reranker rather than the fusion constant.
- To repeat the CortexIQ recall sweep, on the server in /opt/cortexiq an override sets CORTEXIQ_POSTGRES_DSN to an extra database, and the eval is run with docker compose -f docker-compose.prod.yml -f override run --rm --no-deps -T -v /opt/cortexiq/eval:/eval:ro cortexiq eval recall --rrf-k ... --corpus /eval/recall_corpus.jsonl --queries /eval/recall_queries.jsonl.
- When grepping the CortexIQ .env file, a pattern matching KEY variables should not be used. The pattern RERANK matched CORTEXIQ_RERANKER_API_KEY and exposed the Jina API key in the conversation, and Bo was advised to rotate that key.

## Episode 888

> CortexIQ: v0.1.80 (Timeline-vergelijking tussen twee data, commit 6f725cd, CI groen) is door Claude gepubliceerd en de Release-workflow is groen (2026-11-13). De uitrol naar productie is NIET uitgevoerd: de auto-mode classifier blokkeerde het ssh-commando voor de deploy. Productie draait vermoedelijk nog v0.1.79 (niet geverifieerd). Bo moet de deploy toestaan of zelf draaien. Let op: vaste toestemming van Bo gold voor het publiceren van releases; uitrol via ssh valt buiten wat de classifier toestaat zonder allow-regel in .claude/settings.local.json.

**A production** (numbers kept 4/4, invented [], gate would reject 0)

- CortexIQ release v0.1.80 (Timeline-vergelijking tussen twee data, commit 6f725cd) was published by Claude, with CI green and the Release workflow green on 2026-11-13.
- The CortexIQ production deployment of v0.1.80 was not performed because the auto-mode classifier blocked the ssh command for the deploy.
- CortexIQ production presumably still runs v0.1.79; this was not verified.
- Bo must either allow the CortexIQ production deploy or run the deploy himself.
- Bo gave standing permission for publishing CortexIQ releases; deploying to production via ssh falls outside what the auto-mode classifier allows without an allow rule in .claude/settings.local.json.

**B variant** (numbers kept 4/4, invented [], gate would reject 0)

- CortexIQ release v0.1.80 (Timeline-vergelijking tussen twee data, commit 6f725cd) was published by Claude, with CI green and the Release workflow green on 2026-11-13.
- The CortexIQ v0.1.80 rollout to production was not executed because the auto-mode classifier blocked the ssh command for the deploy.
- At the time of observation, CortexIQ production was presumably still running v0.1.79, which was not verified.
- For the CortexIQ production deploy, Bo must either permit the deploy or run it himself.
- Bo's standing permission for CortexIQ covers publishing releases, but an ssh rollout falls outside what the classifier allows without an allow rule in .claude/settings.local.json.

## Episode 412

> CortexIQ-productie (strato-vps, /opt/cortexiq) draait sinds 2026-10-27 v0.1.6 (commit c107f8c, image sha256:61d7ed372332). Deployprocedure: GitHub-release publiceren (release-workflow bouwt binaries en image), CORTEXIQ_IMAGE_TAG in /opt/cortexiq/.env bumpen, daarna docker compose -f docker-compose.prod.yml pull en up -d. De UI is een aparte service (cortexiq-ui) op dezelfde image; UI luistert op 127.0.0.1:18101, API op 18100, beide eisen een token.

**A production** (numbers kept 6/6, invented [], gate would reject 0)

- CortexIQ production (strato-vps, /opt/cortexiq) was running v0.1.6 (commit c107f8c, image sha256:61d7ed372332) since 2026-10-27.
- The CortexIQ production deployment procedure was: publish a GitHub release (the release workflow builds the binaries and image), bump CORTEXIQ_IMAGE_TAG in /opt/cortexiq/.env, then run docker compose -f docker-compose.prod.yml pull and up -d.
- In CortexIQ production, the UI is a separate service (cortexiq-ui) running on the same image as the API, listening on 127.0.0.1:18101, while the API listens on port 18100; both require a token.

**B variant** (numbers kept 6/6, invented [], gate would reject 0)

- CortexIQ production (strato-vps, /opt/cortexiq) was running v0.1.6 (commit c107f8c, image sha256:61d7ed372332) as of 2026-10-27.
- CortexIQ production is deployed by publishing a GitHub release (the release workflow builds the binaries and image), bumping CORTEXIQ_IMAGE_TAG in /opt/cortexiq/.env, and then running docker compose -f docker-compose.prod.yml pull and up -d.
- CortexIQ's UI runs as a separate service named cortexiq-ui on the same image as the API; the UI listens on 127.0.0.1:18101, the API listens on 18100, and both require a token.

## Episode 886

> CortexIQ werkwijze (2026-11-13): Bo geeft vaste toestemming dat Claude zelf GitHub-releases publiceert (gh release create <versie> --target main) zodra CI op main groen is; Bo hoeft het niet meer zelf te doen. Daarbij altijd versienummer en releasenotities melden in het antwoord. Uitrol naar productie volgt de vaste procedure (back-up .env, pull terwijl het draait, verified dump, tag bumpen, healthz/readyz/restarts/logs controleren). Eerder deed Bo het publiceren zelf vanaf v0.1.74; die gewoonte is nu vervangen.

**A production** (numbers kept 1/2, invented [], gate would reject 0)

- Bo gave Claude standing permission to publish CortexIQ GitHub releases with gh release create <versie> --target main once CI on main is green, so Bo no longer needs to publish them himself.
- When Claude publishes a CortexIQ GitHub release, it must always state the version number and release notes in its answer.
- CortexIQ production rollout follows a fixed procedure: back up .env, pull while the service is running, make a verified dump, bump the tag, and check healthz, readyz, restarts and logs.
- Bo published CortexIQ GitHub releases himself starting from v0.1.74; this habit has been replaced by Claude publishing the releases.

**B variant** (numbers kept 1/2, invented [], gate would reject 0)

- Bo gave Claude standing permission to publish CortexIQ GitHub releases itself with `gh release create <versie> --target main` as soon as CI on main is green, so Bo no longer has to do this himself.
- When Claude publishes a CortexIQ GitHub release, it must always report the version number and release notes in its answer.
- The CortexIQ production rollout follows a fixed procedure: back up .env, pull while the service is running, make a verified dump, bump the tag, and check healthz, readyz, restarts and logs.
- Before the change, Bo published CortexIQ GitHub releases himself starting from v0.1.74, and this habit has since been replaced by Claude publishing releases.

## Episode 670

> CortexIQ: v0.1.20 (e56a03b) is op 2026-11-05 gedeployed naar strato-vps; v0.1.19 is wel gebouwd maar nooit uitgerold, productie ging direct van 0.1.18 naar 0.1.20. Bevat migraties 00044 (judged), 00045 (origin/origin_ref) en 00046 (strength), de rebuild-CLI en CORTEXIQ_RRF_K. Volgorde: geverifieerde dump backups/cortexiq-20261105T002405Z.dump, release, .env gebackupt als .env.bak-pre0.1.20, tag-bump en up -d. Gecontroleerd: version v0.1.20, goose 46, containers Up, geen panic of migratiefout, 2330 facts allemaal zonder origin (oude facts, bewust niet teruggevuld). Een read-only rebuild-rapport van /projects/cortexiq in productie: 114 episodes, 476 facts, 6 facts op ingetrokken bronnen (gat C). CORTEXIQ_DECAY_SPLIT staat NIET aan en docker-compose.prod.yml op de server geeft de variabele nog niet door. Open voor Bo: de ssh- en gh-release-allow-regels uit de projectsettings halen; beslissen over DECAY_SPLIT; zelf de RRF-sweep draaien (cortexiq eval recall --rrf-k 20,60,100).

**A production** (numbers kept 17/17, invented [], gate would reject 0)

- CortexIQ v0.1.20 (commit e56a03b) was deployed to strato-vps on 2026-11-05. v0.1.19 was built but never rolled out, so production went directly from 0.1.18 to 0.1.20. The release includes migrations 00044 (judged), 00045 (origin/origin_ref) and 00046 (strength), the rebuild CLI, and CORTEXIQ_RRF_K.
- The CortexIQ v0.1.20 deployment ran in this order: a verified dump to backups/cortexiq-20261105T002405Z.dump, the release, a backup of .env as .env.bak-pre0.1.20, the tag bump, and up -d.
- After the CortexIQ v0.1.20 deployment, the checks showed version v0.1.20, goose version 46, containers Up, and no panic or migration error. All 2330 facts had no origin; these are old facts that were deliberately not backfilled.
- A read-only rebuild report of CortexIQ in production at /projects/cortexiq showed 114 episodes, 476 facts, and 6 facts on withdrawn sources (gap C).
- At the time of the CortexIQ v0.1.20 deployment, CORTEXIQ_DECAY_SPLIT was not enabled, and docker-compose.prod.yml on the server did not yet pass the variable through.
- Open items for Bo after the CortexIQ v0.1.20 deployment: remove the ssh and gh-release allow rules from the project settings, decide on CORTEXIQ_DECAY_SPLIT, and run the RRF sweep himself with cortexiq eval recall --rrf-k 20,60,100.

**B variant** (numbers kept 17/17, invented [], gate would reject 0)

- CortexIQ v0.1.20 (commit e56a03b) was deployed to strato-vps on 2026-11-05. v0.1.19 was built but never rolled out, so production went directly from v0.1.18 to v0.1.20.
- CortexIQ v0.1.20 includes migrations 00044 (judged), 00045 (origin/origin_ref) and 00046 (strength), the rebuild CLI, and the CORTEXIQ_RRF_K configuration.
- The CortexIQ v0.1.20 deployment ran in this order: a verified dump to backups/cortexiq-20261105T002405Z.dump, the release, a backup of .env as .env.bak-pre0.1.20, the tag bump, and then up -d.
- After the CortexIQ v0.1.20 deployment, the version was v0.1.20, goose was at 46, the containers were Up, and there was no panic or migration error. All 2330 existing facts had no origin; these are old facts that were deliberately not backfilled.
- A read-only rebuild report for CortexIQ in production at /projects/cortexiq showed 114 episodes, 476 facts, and 6 facts on withdrawn sources (gap C).
- At the time of the CortexIQ v0.1.20 deployment, CORTEXIQ_DECAY_SPLIT was not enabled and docker-compose.prod.yml on the server did not yet pass the variable through. Open items for Bo were: remove the ssh and gh-release allow rules from the project settings, decide on DECAY_SPLIT, and run the RRF sweep (cortexiq eval recall --rrf-k 20,60,100) himself.

## Episode 924

> CortexIQ besluit (2026-11-13, Bo): Jina (jina-reranker-v3.5) blijft de reranker in productie; geen eigen reranker op de VPS. Reden: lokaal (llama.cpp, bge-reranker-v2-m3) is ongeveer 2,9 s trager per recall (mogelijk 3-5 s op de VPS, gedeeld met andere workloads) en iets slechter (MRR 0,80 tegen 0,85; zie id 923). Niets gewijzigd in productie. Het risico dat Jina wegvalt (saldo, 429-limiet van 100.000 tokens per minuut, 404) wordt afgedekt door de metric recall_rerank_requests_total, de logregel per minuut, RERANK_CANDIDATES=30 en de graaf-routing als vangnet (gewogen is dan beter dan uit). Niet gedaan en niet nodig tenzij het pijn doet: fallback-keten Jina dan lokaal (codewijziging), meten met 10 kandidaten, meten op de VPS zelf.

**A production** (numbers kept 12/15, invented [2.9 0.80 0.85], gate would reject 0)

- On 2026-11-13, Bo decided that Jina (jina-reranker-v3.5) remains the reranker in CortexIQ production, and that no separate reranker is set up on the VPS. Nothing in production was changed.
- In the CortexIQ reranker comparison dated 2026-11-13, the local reranker (llama.cpp, bge-reranker-v2-m3) was about 2.9 s slower per recall than Jina, possibly 3-5 s on the VPS where it would share resources with other workloads, and slightly worse with MRR 0.80 versus 0.85 for Jina.
- The risk that the Jina reranker in CortexIQ fails (balance, 429 limit of 100,000 tokens per minute, or 404) is covered by the metric recall_rerank_requests_total, the per-minute log line, RERANK_CANDIDATES=30, and graph routing as a safety net, where weighted routing is preferred over routing off.
- For CortexIQ, the fallback chain Jina then local (requiring a code change), measuring with 10 candidates, and measuring on the VPS itself were not done and are not needed unless the current setup causes problems.

**B variant** (numbers kept 12/15, invented [2.9 0.80 0.85], gate would reject 0)

- In CortexIQ, Jina (jina-reranker-v3.5) remains the reranker in production and no own reranker is run on the VPS, as decided by Bo on 2026-11-13. The reason given is that the local alternative (llama.cpp with bge-reranker-v2-m3) was about 2.9 s slower per recall (possibly 3-5 s on the VPS, shared with other workloads) and slightly worse (MRR 0.80 versus 0.85). Nothing was changed in production.
- CortexIQ covers the risk of Jina dropping out (insufficient balance, the 429 limit of 100,000 tokens per minute, or a 404) with the metric recall_rerank_requests_total, the per-minute log line, RERANK_CANDIDATES=30, and graph routing as a safety net, where weighted routing is considered better than routing off.
- For CortexIQ's reranker, the following options are not done and not needed unless the Jina risk causes problems: a fallback chain from Jina to local (a code change), measuring with 10 candidates, and measuring on the VPS itself.

## Episode 664

> CortexIQ: v0.1.18 (afgewezen-waarde-tombstone, migratie 00043, Reflect-tab #7) is op 2026-11-05 gedeployed naar strato-vps. Volgorde: geverifieerde dump (backups/cortexiq-20261104T232239Z.dump), release gepubliceerd door Bo (de auto-mode classifier weigerde gh release create van mij), .env gebackupt als .env.bak-pre0.1.18, tag-bump en up -d. Gecontroleerd: version v0.1.18 (6c89dd3), goose 43, facts_refused in de logs. Productie had 0 retracties, dus de backfill deed niets. Het Gemma-parsefoutje bij causal links in /projects/chronicle is het bekende lijstprobleem, niet nieuw. Praktisch: SSH naar strato-vps werkt via een allow-regel in de projectsettings; die hoort na de deploy weg.

**A production** (numbers kept 8/8, invented [], gate would reject 0)

- CortexIQ v0.1.18 (afgewezen-waarde-tombstone, migratie 00043, Reflect-tab #7) was deployed to strato-vps on 2026-11-05.
- After the CortexIQ v0.1.18 deployment, the checks showed version v0.1.18 (6c89dd3), goose migration 43, and facts_refused in the logs.
- Before the CortexIQ v0.1.18 deployment, a verified dump was made at backups/cortexiq-20261104T232239Z.dump and the .env was backed up as .env.bak-pre0.1.18.
- At the CortexIQ v0.1.18 deployment, production had 0 retractions, so the backfill did nothing.
- The Gemma parse error for causal links in /projects/chronicle in CortexIQ is the known list problem and is not new.
- SSH access to strato-vps for CortexIQ works through an allow rule in the project settings, which should be removed after the deployment.

**B variant** (numbers kept 8/8, invented [], gate would reject 0)

- CortexIQ v0.1.18 (containing afgewezen-waarde-tombstone, migration 00043, and Reflect-tab #7) was deployed to strato-vps on 2026-11-05.
- Before the CortexIQ v0.1.18 deployment, a verified database dump was made at backups/cortexiq-20261104T232239Z.dump and the .env file was backed up as .env.bak-pre0.1.18.
- The CortexIQ v0.1.18 release was published by Bo.
- After the CortexIQ v0.1.18 deployment on strato-vps, the version was verified as v0.1.18 (6c89dd3), the goose migration version as 43, and facts_refused appeared in the logs.
- Production had 0 retractions at the time of the CortexIQ v0.1.18 deployment, so the backfill made no changes.
- The Gemma parse error for causal links in /projects/chronicle is the known list problem and was not new.

---

episodes 21 | A: 101 facts, numbers kept 150/171, invented 7 | B: 105 facts, numbers kept 152/171, invented 8, would be rejected by the production gate 2
