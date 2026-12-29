# Fact fidelity: anthropic/claude-haiku-5-5

A = production prompt and gate. B = same prompt, no gate. Read the facts against the episode: subject and object right? detail kept? anything added?

## Episode 989

> Spike 16-11-2026: CortexIQ 0.1.88 (strato-vps, REST 127.0.0.1:18101) vergeleken met Hindsight 0.9.2 (contabo, 8888) als vervanger van Hindsight in Gaia. Beslissend verschil: CortexIQ filtert op occurred_at met from/to (half-open) en herkent Nederlandse datumzinnen over REST, terwijl Hindsight temporal_window alleen rankt (een venster van 1 dag gaf 54 hits over vijf dagen) en memories/list geen datumfilter heeft. Scoping moet met namespaces (array in REST); de enkelvoudige namespace is alleen een ranking-zetje. remember bewaart content, namespace, tags, occurred_at, external_key, external_refs en importance, maar gooit vrije metadata weg; external_key maakt de write idempotent (unchanged:true, andere inhoud geweigerd tenzij supersedes), dus gaia:kairos:<episode_id> is de spiegel-sleutel. DELETE /api/v1/episodes/:id purge hard en cascadeert naar afgeleide facts; facts en namespaces zijn niet los te verwijderen via REST (404/405). Consolidatie reageert binnen twee minuten maar levert even dunne facts als Hindsight. Op twintig Nederlandse vragen: CortexIQ mediaan 1.061 ms met ruwe episodes bovenaan, Hindsight 1.372 ms met een door emotionele gaia-herinneringen verzadigde top. Rapport: docs/spike-cortexiq.md (commits 85dd48e en f329e24). Volgorde blijft: MemoryStore-poort, terugkijk-route op CortexIQ, gaia-logos rebuilden, bojan/gaia importeren, Hindsight uit.

**A production** (numbers kept 12/13, invented [], gate would reject 0)

- In de spike van 16-11-2026 is CortexIQ 0.1.88 (draaiend op strato-vps, REST op 127.0.0.1:18101) vergeleken met Hindsight 0.9.2 (op contabo, poort 8888) als mogelijke vervanger van Hindsight in Gaia. Het beslissende verschil is de datumfiltering: CortexIQ filtert op occurred_at met from/to (half-open) en herkent Nederlandse datumzinnen via REST, terwijl Hindsight met temporal_window alleen rankt (een venster van 1 dag gaf 54 hits over vijf dagen) en memories/list geen datumfilter kent.
- CortexIQ scopet via namespaces die in REST als array worden meegegeven, omdat een enkelvoudige namespace bij Hindsight alleen een ranking-zetje was. De remember-operatie bewaart content, namespace, tags, occurred_at, external_key, external_refs en importance, maar gooit vrije metadata weg. Door external_key is de write idempotent (unchanged:true; andere inhoud wordt geweigerd tenzij supersedes wordt meegegeven), waardoor gaia:kairos:<episode_id> als spiegel-sleutel gebruikt kan worden.
- Via DELETE /api/v1/episodes/:id past CortexIQ een harde purge toe die doorcascadeert naar de afgeleide facts. Facts en namespaces zijn in CortexIQ niet afzonderlijk te verwijderen via REST, de aanroep geeft dan 404 of 405.
- De consolidatie van CortexIQ reageert binnen twee minuten, maar levert even dunne facts op als Hindsight.
- Bij twintig Nederlandse vragen had CortexIQ een mediane responstijd van 1.061 ms, met ruwe episodes bovenaan, terwijl Hindsight 1.372 ms had met een bovenaan door emotionele gaia-herinneringen verzadigde top.
- Het rapport van de CortexIQ-spike staat in docs/spike-cortexiq.md en is vastgelegd in de commits 85dd48e en f329e24. De vastgestelde volgorde van vervolgstappen is: MemoryStore-poort, terugkijk-route op CortexIQ, gaia-logos rebuilden, bojan/gaia importeren en daarna Hindsight uitschakelen.

**B variant** (numbers kept 13/13, invented [], gate would reject 2)

- In de spike van 16-11-2026 is CortexIQ 0.1.88 (strato-vps, REST 127.0.0.1:18101) vergeleken met Hindsight 0.9.2 (contabo, poort 8888) als vervanger van Hindsight in Gaia. Het beslissende verschil is dat CortexIQ filtert op occurred_at met from/to (half-open) en Nederlandse datumzinnen via REST herkent, terwijl Hindsight temporal_window alleen rankt (een venster van 1 dag gaf 54 hits over vijf dagen) en memories/list geen datumfilter heeft.
- CortexIQ scoping verloopt via namespaces als array in REST; een enkelvoudige namespace geeft alleen een ranking-voordeel en is geen harde scope.
- CortexIQ remember bewaart content, namespace, tags, occurred_at, external_key, external_refs en importance, maar gooit vrije metadata weg. Doordat external_key de write idempotent maakt (unchanged:true, andere inhoud geweigerd tenzij supersedes), is gaia:kairos:<episode_id> de spiegel-sleutel.
- DELETE /api/v1/episodes/:id in CortexIQ purget hard en cascadeert naar afgeleide facts; facts en namespaces zijn in CortexIQ niet los te verwijderen via REST (404/405). Consolidatie in CortexIQ reageert binnen twee minuten maar levert even dunne facts op als Hindsight.
- In de benchmark op twintig Nederlandse vragen had CortexIQ een mediaan van 1.061 ms met ruwe episodes bovenaan, tegenover 1.372 ms voor Hindsight met een top die verzadigd was door emotionele gaia-herinneringen.
- Het rapport van de CortexIQ-spike staat in docs/spike-cortexiq.md en is vastgelegd in de commits 85dd48e en f329e24.

## Episode 1082

> Migratieplan Hindsight→CortexIQ in Gaia-Cloud vastgesteld op 18-11-2026 (plansessie): volgorde zoals de spike van 16-11 bepaalde (MemoryStore-poort → terugkijk-route → gaia-logos rebuild → bojan/gaia import → Hindsight uit). Twee beslissingen van Bo, beide 'meten gaat voor bouwen': (1) CortexIQ-fase 1 (quota recall over namespaces) wordt pas gebouwd nadat een fixture op de live strato-instance aantoonbaar maakt dat één luide namespace de rest verdringt — geen bewijs, geen bouw; (2) hosting van CortexIQ voor Gaia (strato via Tailscale vs eigen instance op contabo) wordt pas gekozen na een latency-meting contabo→strato, uit te voeren nadat de REST aan de tailnet-kant is gebonden (nu 127.0.0.1:18101). Fase 6 (agent_identity) voorlopig geschrapt: namespace + tag dekt de epistemic mark. Fase 0-huiskeeping: episode 980 (Mindstack, Vite-migratie) opnieuw aanleveren; oude hindsight-backups van 03-05 dienen alleen als formaat-referentie bij de verse export in fase 4.

**A production** (numbers kept 9/10, invented [0-huishouding], gate would reject 0)

- Het migratieplan van Hindsight naar CortexIQ in Gaia-Cloud is op 18-11-2026 vastgesteld, met de volgorde die de spike van 16-11 bepaalde.
- CortexIQ fase 1 (quota recall over namespaces) wordt pas gebouwd nadat een fixture op de live strato-instance aantoonbaar maakt dat één luide namespace de overige namespaces verdringt; zonder dit bewijs wordt er niet gebouwd.
- De keuze tussen hosting van CortexIQ voor Gaia op strato via Tailscale en een eigen instance op contabo wordt pas gemaakt na een latency-meting contabo→strato, die pas uitgevoerd kan worden nadat de REST-interface aan de tailnet-kant is gebonden (nu 127.0.0.1:18101).
- CortexIQ fase 6 (agent_identity) is voorlopig geschrapt, omdat namespace en tag de epistemic mark al dekken.
- Episode 980 van Mindstack over de Vite-migratie moet in de fase 0-huishouding opnieuw worden aangeleverd.
- De oude hindsight-backups van 03-05 dienen alleen als formaatreferentie bij de verse export in fase 4 van de Hindsight→CortexIQ migratie.

**B variant** (numbers kept 9/10, invented [], gate would reject 1)

- Het migratieplan Hindsight→CortexIQ in Gaia-Cloud is op 18-11-2026 vastgesteld in een plansessie, met de volgorde MemoryStore-poort → terugkijk-route → gaia-logos rebuild → bojan/gaia import → Hindsight uit, zoals de spike van 16-11 bepaalde.
- Bo besliste dat CortexIQ fase 1 (quota recall over namespaces) pas gebouwd wordt nadat een fixture op de live strato-instance aantoonbaar maakt dat één luide namespace de rest verdringt; geen bewijs, geen bouw.
- De hostingkeuze voor CortexIQ voor Gaia (strato via Tailscale versus eigen instance op contabo) wordt pas gemaakt na een latency-meting contabo→strato, uit te voeren nadat de REST aan de tailnet-kant is gebonden; de REST staat nu op 127.0.0.1:18101.
- CortexIQ fase 6 (agent_identity) is voorlopig geschrapt omdat namespace + tag de epistemic mark al dekt.
- In fase 0 (huishouding) van het Gaia Hindsight→CortexIQ-migratieplan moet episode 980 van Mindstack (Vite-migratie) opnieuw aangeleverd worden.
- De oude hindsight-backups van 03-05 dienen in het Gaia-migratieplan alleen als formaat-referentie bij de verse export in fase 4.

## Episode 558

> Gap-analyse CortexIQ vs Hindsight voor Gaia-Cloud (2026-11): Gaia-Cloud hangt via src/hindsightClient.js aan Hindsight voor: (1) banks + cross-bank recall met per-bank quota (scores niet op één schaal), (2) willekeurige tags per memory-item die in recall-output terugkomen (gaia:* tags, memoryKindOf), (3) versiegelde invalidatie/superseding sync vanuit cognitionSync met reconcile, (4) provenance sources:['foundation:<id>'] voor Dual Recall, (5) async fire-and-forget retain, (6) agent_identity-enforcing. CortexIQ heeft inmiddels wél reflect, mental models, reranker, graph-arm, temporal recall en MMR — die eerdere gaten zijn gedicht.

**A production** (numbers kept 4/7, invented [], gate would reject 0)

- Gaia-Cloud hangt via src/hindsightClient.js aan Hindsight voor banks en cross-bank recall met per-bank quota, waarbij de scores niet op één schaal liggen.
- Gaia-Cloud gebruikt via src/hindsightClient.js willekeurige tags per memory-item in Hindsight, zoals gaia:* tags en memoryKindOf, die terugkomen in de recall-output.
- Gaia-Cloud gebruikt via src/hindsightClient.js een versiegelde invalidatie/superseding sync vanuit cognitionSync met reconcile naar Hindsight.
- Gaia-Cloud gebruikt via src/hindsightClient.js provenance sources:['foundation:<id>'] in Hindsight voor Dual Recall.
- Gaia-Cloud gebruikt via src/hindsightClient.js async fire-and-forget retain in Hindsight en Hindsight handhaaft agent_identity.
- CortexIQ heeft inmiddels reflect, mental models, reranker, graph-arm, temporal recall en MMR, waardoor de eerdere gaten ten opzichte van Hindsight in de gap-analyse van 2026-11 zijn gedicht.

**B variant** (numbers kept 4/7, invented [], gate would reject 1)

- Gaia-Cloud hangt via src/hindsightClient.js aan Hindsight voor banks en cross-bank recall met per-bank quota; de scores zijn niet op één schaal.
- Gaia-Cloud gebruikt via src/hindsightClient.js willekeurige tags per memory-item in Hindsight, die in de recall-output terugkomen, waaronder de gaia:* tags en memoryKindOf.
- Gaia-Cloud heeft een versiegelde invalidatie/superseding sync vanuit cognitionSync naar Hindsight, met reconcile.
- Gaia-Cloud gebruikt provenance sources:['foundation:<id>'] in Hindsight voor Dual Recall.
- Gaia-Cloud's Hindsight-integratie gebruikt async fire-and-forget retain, en Hindsight is agent_identity-enforcing.
- In de gap-analyse van 2026-11 had CortexIQ reflect, mental models, reranker, graph-arm, temporal recall en MMR al toegevoegd, waardoor de eerdere gaten zijn gedicht.

## Episode 36

> Beslissing 2026-10-08 (akkoord Bo): de provenance-prefix voor afgeleide records in Gaia-Cloud gaat van 'chronicle:' naar 'foundation:'. Canonieke id-vorm: 'foundation:<uuid>' met de kale ingest_object uuid (wat Foundation /api/ingest-logs/:id verwacht), niet Foundation's episode-vorm 'ingest:<uuid>'. Reden: 'chronicle:' is legacy (Foundation, niet Chronicle, is de rauwe laag) en is een routing key, geen label. Wordt in één migratie gedaan die ook de strip-bug in kairosRoutes.js fixt en de drie sources-kolommen (hypotheses/patterns/kairos_episodes) plus Hindsight-metadata backfillt; reconcile() wordt uitgebreid met Kairos-episodes. Plan: C:\Users\bojan\.opencode\plan\chronicle-prefix-provenance-plan.md.

**A production** (numbers kept 1/1, invented [], gate would reject 0)

- In Gaia-Cloud, the provenance prefix for derived records changes from 'chronicle:' to 'foundation:', because 'chronicle:' is legacy (Foundation, not Chronicle, is the raw layer) and is a routing key rather than a label. This decision was agreed by Bo on 2026-10-08.
- The canonical id for derived records in Gaia-Cloud is 'foundation:<uuid>' using the bare ingest_object uuid, which is what Foundation's /api/ingest-logs/:id endpoint expects, rather than Foundation's episode form 'ingest:<uuid>'.
- The change to the 'foundation:' provenance prefix in Gaia-Cloud is carried out in one migration that also fixes the strip-bug in kairosRoutes.js, backfills the three sources columns (hypotheses, patterns, kairos_episodes) plus Hindsight metadata, and extends reconcile() with Kairos episodes.
- The plan for the Gaia-Cloud provenance prefix change from 'chronicle:' to 'foundation:' is stored at C:\Users\bojan\.opencode\plan\chronicle-prefix-provenance-plan.md.

**B variant** (numbers kept 1/1, invented [], gate would reject 1)

- Op 2026-10-08 is besloten (akkoord Bo) dat de provenance-prefix voor afgeleide records in Gaia-Cloud van 'chronicle:' naar 'foundation:' gaat, omdat 'chronicle:' legacy is (Foundation, niet Chronicle, is de rauwe laag) en een routing key is, geen label.
- De canonieke id-vorm voor afgeleide records in Gaia-Cloud is 'foundation:<uuid>' met de kale ingest_object uuid, wat Foundation /api/ingest-logs/:id verwacht, en niet Foundation's episode-vorm 'ingest:<uuid>'.
- De wijziging van de provenance-prefix in Gaia-Cloud wordt in één migratie uitgevoerd, die ook de drie sources-kolommen (hypotheses/patterns/kairos_episodes) en Hindsight-metadata backfillt.
- De strip-bug in kairosRoutes.js wordt gefixt in dezelfde migratie als de provenance-prefixwijziging in Gaia-Cloud.
- De functie reconcile() in Gaia-Cloud wordt uitgebreid met Kairos-episodes als onderdeel van de provenance-prefixmigratie.
- Het plan voor de chronicle-prefix provenance-migratie in Gaia-Cloud staat in C:\Users\bojan\.opencode\plan\chronicle-prefix-provenance-plan.md.

## Episode 37

> Gaia-Cloud: de chronicle:->foundation: provenance-normalisatie is op 2026-10-08 geïmplementeerd (nieuwe seam src/foundationRef.js, synthesizer+kairosRoutes erop, cognitionSync.reconcile() pusht nu ook Kairos-episodes, migratie 010_normalize_sources_prefix.sql). Tests groen: gaia-api 1244/1244, cognition 49/49. Nog open: migratie toepassen op de VPS (npm run migrate in services/cognition) en daarna npm run reconcile:hindsight -- --apply --clear om de Hindsight-metadata te verversen.

**A production** (numbers kept 2/4, invented [], gate would reject 0)

- De chronicle:->foundation provenance-normalisatie in Gaia-Cloud is op 2026-10-08 geïmplementeerd: er is een nieuwe seam src/foundationRef.js, synthesizer en kairosRoutes gebruiken deze, cognitionSync.reconcile() pusht nu ook Kairos-episodes, en migratie 010_normalize_sources_prefix.sql is toegevoegd.
- Na de chronicle:->foundation provenance-normalisatie in Gaia-Cloud waren de tests groen: gaia-api 1244 van 1244 en cognition 49 van 49.
- De migratie 010_normalize_sources_prefix.sql van Gaia-Cloud moet nog op de VPS worden toegepast via npm run migrate in services/cognition.
- Na het toepassen van de migratie 010_normalize_sources_prefix.sql moet in Gaia-Cloud npm run reconcile:hindsight -- --apply --clear worden uitgevoerd om de Hindsight-metadata te verversen; dit stond nog open.

**B variant** (numbers kept 4/4, invented [], gate would reject 0)

- De chronicle:->foundation provenance-normalisatie in Gaia-Cloud is op 2026-10-08 geïmplementeerd: er is een nieuwe seam src/foundationRef.js, synthesizer en kairosRoutes gebruiken deze seam, en cognitionSync.reconcile() pusht nu ook Kairos-episodes.
- De provenance-normalisatie in Gaia-Cloud omvat de migratie 010_normalize_sources_prefix.sql, die nog niet op de VPS is toegepast.
- Na de chronicle:->foundation provenance-normalisatie in Gaia-Cloud waren de tests groen: gaia-api 1244/1244 en cognition 49/49.
- Voor de Gaia-Cloud provenance-normalisatie staan nog twee stappen open: de migratie toepassen op de VPS met npm run migrate in services/cognition, en daarna npm run reconcile:hindsight -- --apply --clear uitvoeren om de Hindsight-metadata te verversen.

## Episode 38

> Reconcile dry-run Gaia-Cloud 2026-10-08: Hindsight actief gaia:hypothesis=2, gaia:pattern=0, gaia:kairos_episode=0; Cognition hypotheses=4, patterns=0, kairos=0. De foundation:-prefix-backfill bleek een no-op: de oude 'chronicle:'-prefix werd alleen door de Kairos-synthesizer geproduceerd en er zijn geen Kairos-episodes (GAIA_KAIROS_ENABLED staat uit), dus --apply --clear is overgeslagen (zou enkel versie-churn geven). De 4-vs-2 kan deels survey-artefact zijn: open_question/relationship/mental_model dragen andere tags en tellen niet als gaia:hypothesis.

**A production** (numbers kept 4/5, invented [], gate would reject 0)

- Bij de reconcile dry-run van Gaia-Cloud op 2026-10-08 waren de Hindsight-tellingen gaia:hypothesis=2, gaia:pattern=0 en gaia:kairos_episode=0.
- Bij de reconcile dry-run van Gaia-Cloud op 2026-10-08 waren de Cognition-tellingen hypotheses=4, patterns=0 en kairos=0.
- De foundation:-prefix-backfill in Gaia-Cloud was een no-op, omdat de oude 'chronicle:'-prefix alleen door de Kairos-synthesizer werd geproduceerd en er geen Kairos-episodes waren (GAIA_KAIROS_ENABLED stond uit); daarom is --apply --clear overgeslagen, omdat dit alleen versie-churn zou geven.
- Het verschil tussen de 4 Cognition-hypothesen en de 2 Hindsight gaia:hypothesis-tellingen kan deels een survey-artefact zijn, omdat open_question-, relationship- en mental_model-items andere tags dragen en niet als gaia:hypothesis tellen.

**B variant** (numbers kept 4/5, invented [], gate would reject 0)

- In de reconcile dry-run van Gaia-Cloud op 2026-10-08 telde Hindsight actief gaia:hypothesis=2, gaia:pattern=0 en gaia:kairos_episode=0, terwijl Cognition hypotheses=4, patterns=0 en kairos=0 telde.
- De foundation:-prefix-backfill in Gaia-Cloud bleek op 2026-10-08 een no-op, omdat de oude 'chronicle:'-prefix alleen door de Kairos-synthesizer werd geproduceerd en er geen Kairos-episodes waren (GAIA_KAIROS_ENABLED stond op dat moment uit); daarom is --apply --clear overgeslagen, omdat dit alleen versie-churn zou geven.
- Het verschil tussen 4 Cognition-hypotheses en 2 Hindsight gaia:hypothesis-items in Gaia-Cloud op 2026-10-08 kan deels een survey-artefact zijn, omdat open_question-, relationship- en mental_model-items andere tags dragen en niet als gaia:hypothesis tellen.

## Episode 81

> Gaia-Cloud aanvulling (commit 3f645dd, 2026-10-12): een op het verleden gerichte beurt raadpleegt nu zowel Hindsight als het transcript. recallRelevantContext (memory.js) kreeg een `pastReference`-optie die de recall-gate opent; turn.js geeft die door zodra de gesprekszoek-signalen (exactHistory/pastLookup/rememberedKnowledge) vuren. Reden: Bo's punt 'ze kijkt ook in Hindsight' — de twee gates (memoryPolicy.shouldRecall en de gesprekszoek-signalen) waren onafhankelijk, dus sommige lookup-formuleringen openden alleen het transcript. Let op: Hindsight draait sowieso al elke beurt via de mentale modellen (fetchMentalModelContext), ongeacht de gate. gaia-api 1433/1433 groen (+2).

**A production** (numbers kept 3/4, invented [], gate would reject 0)

- Commit 3f645dd (2026-10-12) in Gaia-Cloud zorgt ervoor dat een op het verleden gerichte beurt in Gaia zowel Hindsight als het gesprekstranscript raadpleegt, omdat Bo erop wees dat de assistent ook in Hindsight zoekt.
- De functie recallRelevantContext in memory.js van Gaia kreeg in commit 3f645dd een pastReference-optie die de recall-gate opent.
- turn.js in Gaia geeft de pastReference-optie door zodra de gesprekszoek-signalen exactHistory, pastLookup of rememberedKnowledge afgaan.
- In Gaia wordt Hindsight al bij elke beurt geraadpleegd via de mentale modellen (fetchMentalModelContext), ongeacht de recall-gate.
- Na commit 3f645dd waren 1433 van 1433 tests van gaia-api groen, twee meer dan voorheen.

**B variant** (numbers kept 3/4, invented [], gate would reject 0)

- In Gaia-Cloud commit 3f645dd (2026-10-12), a past-oriented turn now consults both Hindsight and the transcript. This was done because of Bo's point that the assistant also looks in Hindsight, since the two gates (memoryPolicy.shouldRecall and the conversation-search signals) were independent, so some lookup phrasings only opened the transcript.
- In Gaia-Cloud, recallRelevantContext in memory.js received a pastReference option that opens the recall gate.
- In Gaia-Cloud, turn.js passes the pastReference option to recallRelevantContext whenever the conversation-search signals exactHistory, pastLookup or rememberedKnowledge fire.
- The gaia-api test suite passed 1433 of 1433 tests after commit 3f645dd, an increase of 2 tests.

## Episode 86

> Gaia-Cloud (2026-10-12, commit 8e26794, gedeployed): (1) recall-staart gemeten uit Hindsight's Prometheus-histogram (hindsight_http_duration_seconds, recall-endpoint): 27 recalls, mean 894ms, p50 ~1s, p90/p95 ~2,5s, p99 ~5s; 1 call (3,7%) boven 4s, 0 boven 8s. Kleine, niet-representatieve steekproef (grotendeels test-calls), buckets grof. (2) Observability: elke gefaalde Hindsight-call logt nu een content-loze regel {kind:'hindsight.call_failed', bank, op, reason:'timeout'|'unreachable', timeoutMs, ms} en throwt door — via een request()-wrapper rond fetchImpl in src/hindsightClient.js (alle 14 call-sites). Reden: memory.js slikte Hindsight-fouten stil in (best-effort -> []), dus missende context was onzichtbaar. Test test/hindsightCallLog.test.js (+3), gaia-api 1436/1436. Het is puur een logregel, geen gedragsverandering; verschijnt in de gaia-api containerlog.

**A production** (numbers kept 18/18, invented [], gate would reject 0)

- Gaia-Cloud (commit 8e26794, 2026-10-12) measured recall latency of the Hindsight recall-endpoint from Hindsight's Prometheus histogram hindsight_http_duration_seconds: 27 recalls with mean 894ms, p50 ~1s, p90/p95 ~2,5s, p99 ~5s, and 1 call (3,7%) above 4s and 0 above 8s. This was a small, non-representative sample (largely test calls) with coarse buckets.
- Gaia-Cloud commit 8e26794 added a request() wrapper around fetchImpl in src/hindsightClient.js covering all 14 Hindsight call-sites, so every failed Hindsight call logs a content-free line {kind:'hindsight.call_failed', bank, op, reason:'timeout'|'unreachable', timeoutMs, ms} and rethrows. This was added because memory.js silently swallowed Hindsight errors (best-effort returning []), which made missing context invisible. It is purely a log line with no behavior change and appears in the gaia-api container log.
- Gaia-Cloud commit 8e26794 added the test file test/hindsightCallLog.test.js with 3 tests for the Hindsight failed-call logging, and the gaia-api suite passed 1436/1436.

**B variant** (numbers kept 17/18, invented [], gate would reject 0)

- Gaia-Cloud commit 8e26794 measured recall latency on 2026-10-12 from Hindsight's Prometheus histogram hindsight_http_duration_seconds for the recall endpoint: 27 recalls with mean 894ms, p50 ~1s, p90/p95 ~2,5s, p99 ~5s, and 1 call (3,7%) above 4s and 0 above 8s. The sample was small and not representative (largely test calls) and the buckets were coarse.
- Gaia-Cloud commit 8e26794 makes every failed Hindsight call log a content-free line {kind:'hindsight.call_failed', bank, op, reason:'timeout'|'unreachable', timeoutMs, ms} and rethrow the error. This is done by a request() wrapper around fetchImpl in src/hindsightClient.js, covering all 14 call-sites. It was added because memory.js silently swallowed Hindsight errors (best-effort, returning []), which made missing context invisible. It is a log line only with no behavior change and appears in the gaia-api container log.
- The test file test/hindsightCallLog.test.js added 3 tests for Gaia-Cloud commit 8e26794's Hindsight call logging, and the gaia-api suite passed 1436 of 1436 tests.
- Gaia-Cloud commit 8e26794 was deployed on 2026-10-12.

## Episode 560

> Beslissing: LongMemEval-harnas is uitgeschreven als docs/design-longmemeval.md in cortexiq (commit eb37c41, gepusht naar main 2026-11-02). Belangrijkste bevinding: internal/benchmark bestaat al en is eerlijk (ingest als episodes, antwoorden via reflect, beide judges) — het gat is de officiële dataset + fairness-protocol + publicatie. Kernregels: judge is een ander/sterker model dan het antwoordmodel, abstention krijgt een speciale judge-regel, geen benchmark-specifieke tuning, alleen de S-variant draaien flattert consolidatie (dus ook de M/day-variant), Hindsight-cijfers worden gequoteerd met bron als hun meting.

**A production** (numbers kept 2/2, invented [], gate would reject 0)

- The CortexIQ LongMemEval harness design document is docs/design-longmemeval.md in the cortexiq repository, committed as eb37c41 and pushed to main on 2026-11-02.
- CortexIQ's internal/benchmark already exists and is honest (it ingests as episodes, answers via reflect, and uses both judges); the gaps are the official LongMemEval dataset, a fairness protocol and publication.
- The CortexIQ LongMemEval benchmark rules state that the judge must be a different and stronger model than the answering model, that abstention receives a special judge rule, and that no benchmark-specific tuning is allowed.
- CortexIQ's LongMemEval plan states that running only the S-variant destabilizes consolidation, which is why the M/day variant is also run.
- In the CortexIQ LongMemEval design, Hindsight figures are quoted with their source given as their measurement.

**B variant** (numbers kept 2/2, invented [], gate would reject 3)

- De LongMemEval-harnas van CortexIQ is uitgeschreven als docs/design-longmemeval.md in de cortexiq-repository, in commit eb37c41, gepusht naar main op 2026-11-02.
- Het CortexIQ-package internal/benchmark bestaat al en is eerlijk: het ingest data als episodes, genereert antwoorden via reflect en gebruikt beide judges.
- Het gat in de CortexIQ LongMemEval-benchmark is de officiële dataset, het fairness-protocol en de publicatie.
- In de CortexIQ LongMemEval-benchmark is de judge een ander en sterker model dan het antwoordmodel, en krijgt abstention een speciale judge-regel.
- De CortexIQ LongMemEval-benchmark kent geen benchmark-specifieke tuning, en alleen de S-variant draaien laat consolidatie flatteren, waardoor ook de M/day-variant gedraaid wordt.
- In de CortexIQ LongMemEval-benchmark worden de Hindsight-cijfers gequoteerd met de bron als hun meting.

## Episode 364

> Gaia Cloud now retains eligible Hindsight turns as a Hermes-style JSON array of role-labelled User and Assistant messages. Existing memoryworthiness/triviality gates, asynchronous fire-and-forget behavior, and identity/provenance metadata remain; no historical Hindsight data is rewritten. Deployed as commit bddbad5 on 2026-10-23.

**A production** (numbers kept 2/2, invented [], gate would reject 0)

- Gaia Cloud now retains eligible Hindsight turns as a Hermes-style JSON array of role-labelled User and Assistant messages.
- Gaia Cloud's existing memoryworthiness/triviality gates, asynchronous fire-and-forget behavior, and identity/provenance metadata remain in place for Hindsight turns.
- No historical Hindsight data is rewritten by the Gaia Cloud change that retains eligible Hindsight turns as a Hermes-style JSON array.
- Commit bddbad5, which changes Gaia Cloud Hindsight to retain eligible turns as a Hermes-style JSON array of role-labelled User and Assistant messages, was deployed on 2026-10-23.

**B variant** (numbers kept 2/2, invented [], gate would reject 1)

- Gaia Cloud now retains eligible Hindsight turns as a Hermes-style JSON array of role-labelled User and Assistant messages.
- In Gaia Cloud Hindsight, the existing memoryworthiness/triviality gates, asynchronous fire-and-forget behavior, and identity/provenance metadata remain in place after the change to the retained turn format.
- The change to the Gaia Cloud Hindsight retained turn format does not rewrite any historical Hindsight data.
- The Gaia Cloud Hindsight retention change was deployed as commit bddbad5 on 2026-10-23.

## Episode 859

> CortexIQ BM25-repetitie op de productiedump (2026-11-11): CI op 3774ea9 groen. Dagelijkse prod-dump (47 MB, checksum OK; prod = 2.944 facts, 728 episodes, 128 MB, goose 60, bge-m3/dim 1024) in verse PG17-container met deploy/postgres-image: pg_restore 5 s, db.Open inclusief migratie 00061 335 ms, bm25-indexen aanwezig, tsvector-kolommen weg. Kwaliteit: BM25 wint bij inspectie van 3 van 15 queries (IDF: zeldzame tokens als 8445 en bge-m3 komen bovenaan, ts_rank_cd gaf generieke woorden); geen gelabelde eval gedraaid, vervolgstap is cortexiq eval recall. Snelheidswinst is op dit kleine corpus nog theoretisch. VPS-toegang was read-only (backuplijst, scp van dump); dump en container na afloop verwijderd. OPEN: prod nog op PG16 en niet geüpgraded; release-job voor cortexiq-postgres en arm64 nooit gedraaid; Bo moet de ssh- en scp-allow-regels en de oude gh-release-create-regel uit .claude/settings.local.json halen (bestand is in git gevolgd, niet committen). Commit van de docs: zie git log.

**A production** (numbers kept 20/21, invented [25-test], gate would reject 0)

- Op 2026-11-11 was de CortexIQ-CI op commit 3774ea9 groen, en de dagelijkse productiedump (47 MB, checksum OK; prod = 2.944 facts, 728 episodes, 128 MB, goose 60, bge-m3/dim 1024) werd in een verse PG17-container met deploy/postgres-image hersteld via pg_restore in 5 s, waarbij db.Open inclusief migratie 00061 335 ms duurde, de bm25-indexen aanwezig waren en de tsvector-kolommen verdwenen waren.
- Bij de inspectie van de CortexIQ-zoekkwaliteit op de productiedump won BM25 in 3 van 15 queries; zeldzame tokens zoals 8445 en bge-m3 kwamen met IDF bovenaan, terwijl ts_rank_cd generieke woorden opleverde. Er is nog geen gelabelde eval gedraaid; de volgende stap is cortexiq eval recall.
- De snelheidswinst van BM25 in CortexIQ is op het huidige kleine corpus van de productiedump nog theoretisch.
- De VPS-toegang voor de CortexIQ BM25-test was read-only (backuplijst bekeken, dump via scp gekopieerd); de dump en de PG17-container zijn na afloop verwijderd.
- De CortexIQ-productiedatabase draait nog op PG16 en is niet geüpgraded; de release-job voor cortexiq-postgres en arm64 is nooit gedraaid.
- Bo moet de ssh- en scp-allow-regels en de oude gh-release-create-regel uit .claude/settings.local.json van CortexIQ halen; dit bestand is in git gevolgd en mag niet gecommit worden.

**B variant** (numbers kept 17/21, invented [], gate would reject 0)

- CortexIQ's CI was green on commit 3774ea9 for the BM25 repetition on the production dump (2026-11-11).
- The daily CortexIQ production dump, observed in the BM25 repetition on 2026-11-11, was 47 MB with checksum OK and contained 2.944 facts, 728 episodes, 128 MB, goose version 60 and bge-m3 with dimension 1024.
- The CortexIQ production dump was restored into a fresh PG17 container built with deploy/postgres-image: pg_restore took 5 s, db.Open including migration 00061 took 335 ms, the bm25 indexes were present and the tsvector columns were gone. VPS access was read-only (backup list and scp of the dump), and the dump and container were removed afterwards.
- In inspection of 15 CortexIQ queries on the production dump, BM25 won 3 of them: IDF made rare tokens such as 8445 and bge-m3 rank at the top, while ts_rank_cd returned generic words. No labelled eval was run, the speed gain is still theoretical on this small corpus, and the next step is cortexiq eval recall.
- The CortexIQ production database was still on PG16 and had not been upgraded, and the release job for cortexiq-postgres and arm64 had never been run.
- Bo must remove the ssh and scp allow rules and the old gh release create rule from .claude/settings.local.json in CortexIQ; this file is tracked in git and must not be committed.

## Episode 759

> De productiebug supported_by is lokaal opgelost: de background consolidator selecteerde hypotheses zonder supported_by voor pgx named scanning, en positional hypothesis/counter scans misten het veld. Drie bestanden zijn aangepast, walkthrough bijgewerkt, go test ./internal/brain en go test ./... zijn groen. Niet gedeployed; aparte expliciete goedkeuring vereist.

**A production** (numbers kept 0/0, invented [], gate would reject 0)

- De productiebug rond supported_by in CortexIQ is lokaal opgelost: de background consolidator selecteerde hypotheses zonder supported_by voor pgx named scanning, en de positional hypothesis/counter scans misten het veld.
- Voor de lokale oplossing van de supported_by-bug in CortexIQ zijn drie bestanden aangepast, is de walkthrough bijgewerkt, en zijn go test ./internal/brain en go test ./... groen.
- De supported_by-bugfix van CortexIQ is niet gedeployd; daarvoor is aparte expliciete goedkeuring vereist.

**B variant** (numbers kept 0/0, invented [], gate would reject 0)

- De CortexIQ-productiebug rond supported_by is lokaal opgelost. De background consolidator selecteerde hypotheses zonder supported_by voor pgx named scanning, en de positional hypothesis/counter scans misten het veld.
- Voor de CortexIQ-fix van de supported_by-productiebug zijn drie bestanden aangepast en is de walkthrough bijgewerkt.
- Na de CortexIQ-fix van de supported_by-productiebug zijn go test ./internal/brain en go test ./... groen.
- De CortexIQ-fix van de supported_by-productiebug is niet gedeployed; daarvoor is aparte expliciete goedkeuring vereist.

## Episode 864

> CortexIQ migratie-race bij opstarten gerepareerd en gepusht (2026-11-11): internal/db/db.go draait de hele schema-opzet (goose.Up, dimensie-ALTER, HNSW-indexen) nu in setupSchema onder withSchemaLock, een sessie-advisory lock (pg_advisory_lock, sleutel 994294737458 = 'cortexiq' in base 36) op een eigen verbinding, wachttijd begrensd op 5 minuten, bij annuleren wordt de sessie gesloten zodat er geen lock achterblijft; Open sluit de pool nu bij elke fout (lekte bij goose-fout). Regressietests internal/db/schemalock_integration_test.go (6 gelijktijdige Open's op een lege database, wederzijdse uitsluiting, annuleerbare wacht); mutatiecheck: zonder lock falen 5 van 6 starts met dezelfde 42P07-fout als in prod. Volledige suite groen op verse PG17-db: 21 pakketten, 153 integratietests, 0 skip. NOG NIET UITGEROLD: productie draait v0.1.74 zonder dit slot; het zit in de volgende release. Open: Bo moet de ssh-allow-regels uit .claude/settings.local.json halen (de uitrol is klaar) en de Jina-sleutel roteren; compose op de VPS wijst nog naar de lokale image cortexiq-postgres:17-bm25 (ghcr-image ...-postgres:0.1.74 bestaat).

**A production** (numbers kept 10/12, invented [17-database], gate would reject 0)

- CortexIQ voert in internal/db/db.go de hele schema-opzet (goose.Up, dimensie-ALTER, HNSW-indexen) uit in setupSchema onder withSchemaLock, een sessie-advisory lock (pg_advisory_lock, sleutel 994294737458 = 'cortexiq' in base 36) op een eigen verbinding, met een wachttijd van maximaal 5 minuten; bij annulering wordt de sessie gesloten zodat er geen lock achterblijft. Dit repareerde een migratie-race bij het opstarten.
- CortexIQ's Open sluit de pool nu bij elke fout; voorheen lekte de pool bij een goose-fout.
- De regressietests in internal/db/schemalock_integration_test.go van CortexIQ testen 6 gelijktijdige Open's op een lege database, wederzijdse uitsluiting en een annuleerbare wacht; in de mutatiecheck faalden zonder lock 5 van 6 starts met dezelfde 42P07-fout als in productie.
- De volledige CortexIQ-testsuite was groen op een verse PG17-database: 21 pakketten, 153 integratietests, 0 skips.
- De CortexIQ-schemalock-fix is nog niet uitgerold: productie draait v0.1.74 zonder dit slot, en de fix zit in de volgende release.
- Voor CortexIQ staan open: Bo moet de ssh-allow-regels uit .claude/settings.local.json halen (de uitrol is klaar) en de Jina-sleutel roteren; de compose op de VPS wijst nog naar de lokale image cortexiq-postgres:17-bm25, terwijl de ghcr-image ...-postgres:0.1.74 bestaat.

**B variant** (numbers kept 9/12, invented [17-database], gate would reject 0)

- In CortexIQ draait internal/db/db.go de hele schema-opzet (goose.Up, dimensie-ALTER en HNSW-indexen) in setupSchema onder withSchemaLock, met een sessie-advisory lock (pg_advisory_lock, sleutel 994294737458 = 'cortexiq' in base 36) op een eigen verbinding en een wachttijd van maximaal 5 minuten; bij annuleren wordt de sessie gesloten zodat er geen lock achterblijft. Dit repareerde de migratie-race bij opstarten.
- In CortexIQ sluit de Open-functie de pool nu bij elke fout, omdat de pool lekte bij een goose-fout.
- De regressietests in internal/db/schemalock_integration_test.go van CortexIQ dekken 6 gelijktijdige Open's op een lege database, wederzijdse uitsluiting en een annuleerbare wacht. Bij een mutatiecheck zonder lock faalden 5 van de 6 starts met dezelfde 42P07-fout als in productie.
- De volledige CortexIQ-suite was groen op een verse PG17-database, met 21 pakketten, 153 integratietests en 0 overgeslagen tests.
- De schema-lock fix is nog niet uitgerold: productie van CortexIQ draait v0.1.74 zonder dit slot, en de fix zit in de volgende release.
- Bo moet de ssh-allow-regels uit .claude/settings.local.json van CortexIQ halen, omdat de uitrol klaar is, en de Jina-sleutel roteren.

## Episode 169

> CortexIQ prod (strato-vps, /opt/cortexiq) is op 2026-10-15 uitgerold naar commit 6377b4c: POST /api/v1/remember is live (401 zonder token, 201 met token) en de embedder wordt bij start op de achtergrond warm geladen (~1,5 s, logregel msg="embedder warm"); warme recall meet ~5 ms in plaats van de oude koude start van ~1,8 s. Goose-versie bleef 27.

**A production** (numbers kept 9/9, invented [], gate would reject 0)

- Op 2026-10-15 is CortexIQ prod op strato-vps in /opt/cortexiq uitgerold naar commit 6377b4c.
- Het CortexIQ-endpoint POST /api/v1/remember is live en antwoordt met 401 zonder token en met 201 wanneer een token wordt meegestuurd.
- De CortexIQ-embedder wordt bij het opstarten op de achtergrond warm geladen, wat ongeveer 1,5 seconde duurt; dit is zichtbaar in de logregel msg="embedder warm".
- Na de uitrol van CortexIQ meet warme recall ongeveer 5 ms, tegenover de eerdere koude start van ongeveer 1,8 s.
- De Goose-versie bleef 27 bij de uitrol van CortexIQ naar commit 6377b4c op 2026-10-15.

**B variant** (numbers kept 9/9, invented [], gate would reject 0)

- CortexIQ prod (strato-vps, /opt/cortexiq) werd op 2026-10-15 uitgerold naar commit 6377b4c.
- Na de uitrol naar commit 6377b4c van CortexIQ prod was de endpoint POST /api/v1/remember live: hij gaf 401 zonder token en 201 met token.
- Na de uitrol naar commit 6377b4c werd de CortexIQ-embedder bij start op de achtergrond warm geladen, in ongeveer 1,5 s, met logregel msg="embedder warm".
- Na de uitrol naar commit 6377b4c mat CortexIQ een warme recall van ongeveer 5 ms, tegenover de oude koude start van ongeveer 1,8 s.
- Bij de uitrol van CortexIQ prod naar commit 6377b4c bleef de Goose-versie 27.

## Episode 697

> CortexIQ: RRF-sweep gedraaid op de productie-embedder (bge-m3, hybride, Jina-reranker; 60 memories, 36 vragen, k=10) via docker compose run met een override naar een wegwerpdatabase cortexiq_eval (productie niet geraakt, daarna verwijderd). Uitkomst overall: rrf-k 20 hit@1 0.75 MRR 0.850; rrf-k 60 hit@1 0.78 MRR 0.868; rrf-k 100 identiek aan 60. Verschil is één à twee vragen van 36, dus ruis. Besluit: CORTEXIQ_RRF_K blijft 60. Alle varianten missen dezelfde acht vragen op ongeveer dezelfde plaats, dus een betere recall zit in embedder/reranker, niet in de fusieconstante. Recept voor een volgende keer: op de server in /opt/cortexiq een override met CORTEXIQ_POSTGRES_DSN naar een extra database, dan docker compose -f docker-compose.prod.yml -f override run --rm --no-deps -T -v /opt/cortexiq/eval:/eval:ro cortexiq eval recall --rrf-k ... --corpus /eval/recall_corpus.jsonl --queries /eval/recall_queries.jsonl. Les: gebruik bij .env-greps nooit een patroon dat KEY-variabelen raakt (RERANK matchte CORTEXIQ_RERANKER_API_KEY en de Jina-sleutel kwam in het gesprek; Bo is aangeraden hem te roteren).

**A production** (numbers kept 7/11, invented [], gate would reject 0)

- Voor de CortexIQ RRF-sweep werd de productie-embedder gebruikt (bge-m3, hybride zoekopdracht, Jina-reranker) met 60 memories, 36 vragen en k=10. De sweep draaide via docker compose run met een override naar de wegwerpdatabase cortexiq_eval, zodat de productiedatabase niet werd geraakt; daarna is cortexiq_eval verwijderd.
- In de CortexIQ RRF-sweep gaf rrf-k 20 hit@1 0,75 en MRR 0,850, rrf-k 60 hit@1 0,78 en MRR 0,868, en rrf-k 100 hetzelfde resultaat als rrf-k 60. Het verschil tussen de varianten bedraagt één à twee vragen van 36 en wordt daarom als ruis gezien.
- Na de CortexIQ RRF-sweep is besloten CORTEXIQ_RRF_K op 60 te houden. Alle varianten missen dezelfde acht vragen op ongeveer dezelfde positie, dus een betere recall moet worden gezocht in de embedder of reranker en niet in de fusieconstante.
- Het recept om de CortexIQ RRF-sweep op de server opnieuw te draaien: in /opt/cortexiq een override-bestand met CORTEXIQ_POSTGRES_DSN naar een extra database zetten, en daarna de eval recall-opdracht uitvoeren via docker compose met docker-compose.prod.yml en de override, met het corpus en de vragen uit /opt/cortexiq/eval.
- Bij het doorzoeken van het CortexIQ .env-bestand mag geen patroon worden gebruikt dat KEY-variabelen raakt. Het patroon RERANK matchte CORTEXIQ_RERANKER_API_KEY, waardoor de Jina-sleutel in het gesprek terechtkwam; Bo is aangeraden die sleutel te roteren.

**B variant** (numbers kept 11/11, invented [], gate would reject 1)

- Voor CortexIQ is een RRF-sweep gedraaid op de productie-embedder (bge-m3, hybride, Jina-reranker) met 60 memories, 36 vragen en k=10. De sweep liep via docker compose run met een override naar een wegwerpdatabase cortexiq_eval, zodat de productiedatabase niet is geraakt; die wegwerpdatabase is daarna verwijderd.
- In de CortexIQ RRF-sweep gaven rrf-k 20 een hit@1 van 0.75 en MRR 0.850, rrf-k 60 een hit@1 van 0.78 en MRR 0.868, en rrf-k 100 dezelfde resultaten als rrf-k 60. Het verschil bedraagt één of twee van de 36 vragen en wordt als ruis beschouwd.
- CORTEXIQ_RRF_K blijft ingesteld op 60 in CortexIQ na de RRF-sweep. Alle varianten missen dezelfde acht vragen op ongeveer dezelfde plaats, dus een betere recall moet worden gezocht in de embedder of reranker en niet in de fusieconstante.
- Het recept voor een volgende RRF-sweep van CortexIQ op de server in /opt/cortexiq: een override met CORTEXIQ_POSTGRES_DSN naar een extra database, en daarna het commando docker compose -f docker-compose.prod.yml -f override run --rm --no-deps -T -v /opt/cortexiq/eval:/eval:ro cortexiq eval recall met --rrf-k, --corpus /eval/recall_corpus.jsonl en --queries /eval/recall_queries.jsonl.
- Bij het doorzoeken van het .env-bestand van CortexIQ matchte het patroon RERANK de variabele CORTEXIQ_RERANKER_API_KEY, waardoor de Jina-sleutel in het gesprek terechtkwam. Daarom mag bij .env-greps nooit een patroon worden gebruikt dat KEY-variabelen raakt, en is Bo aangeraden die sleutel te roteren.

## Episode 888

> CortexIQ: v0.1.80 (Timeline-vergelijking tussen twee data, commit 6f725cd, CI groen) is door Claude gepubliceerd en de Release-workflow is groen (2026-11-13). De uitrol naar productie is NIET uitgevoerd: de auto-mode classifier blokkeerde het ssh-commando voor de deploy. Productie draait vermoedelijk nog v0.1.79 (niet geverifieerd). Bo moet de deploy toestaan of zelf draaien. Let op: vaste toestemming van Bo gold voor het publiceren van releases; uitrol via ssh valt buiten wat de classifier toestaat zonder allow-regel in .claude/settings.local.json.

**A production** (numbers kept 4/4, invented [], gate would reject 0)

- CortexIQ v0.1.80, met de Timeline-vergelijking tussen twee data (commit 6f725cd, CI groen), is door Claude gepubliceerd op 2026-11-13 en de Release-workflow is groen.
- De uitrol van CortexIQ v0.1.80 naar productie is niet uitgevoerd, omdat de auto-mode classifier het ssh-commando voor de deploy blokkeerde.
- CortexIQ productie draait vermoedelijk nog v0.1.79; dit is niet geverifieerd.
- Voor de uitrol van CortexIQ naar productie moet Bo de deploy toestaan of zelf uitvoeren.
- Bo heeft vaste toestemming gegeven voor het publiceren van CortexIQ-releases, maar uitrol via ssh valt buiten wat de classifier toestaat zonder allow-regel in .claude/settings.local.json.

**B variant** (numbers kept 4/4, invented [], gate would reject 0)

- CortexIQ versie v0.1.80 (Timeline-vergelijking tussen twee data, commit 6f725cd, CI groen) is door Claude gepubliceerd en de Release-workflow was groen op 2026-11-13.
- De uitrol van CortexIQ v0.1.80 naar productie is niet uitgevoerd, omdat de auto-mode classifier het ssh-commando voor de deploy blokkeerde.
- CortexIQ productie draaide vermoedelijk nog v0.1.79 op het moment van de Events; dit is niet geverifieerd.
- Voor de productie-uitrol van CortexIQ v0.1.80 moet Bo de deploy toestaan of zelf uitvoeren.
- Bo gaf vaste toestemming voor het publiceren van CortexIQ-releases, maar uitrol via ssh valt buiten wat de auto-mode classifier toestaat zonder allow-regel in .claude/settings.local.json.

## Episode 412

> CortexIQ-productie (strato-vps, /opt/cortexiq) draait sinds 2026-10-27 v0.1.6 (commit c107f8c, image sha256:61d7ed372332). Deployprocedure: GitHub-release publiceren (release-workflow bouwt binaries en image), CORTEXIQ_IMAGE_TAG in /opt/cortexiq/.env bumpen, daarna docker compose -f docker-compose.prod.yml pull en up -d. De UI is een aparte service (cortexiq-ui) op dezelfde image; UI luistert op 127.0.0.1:18101, API op 18100, beide eisen een token.

**A production** (numbers kept 6/6, invented [], gate would reject 0)

- CortexIQ-productie, draaiend op strato-vps in /opt/cortexiq, draaide sinds 2026-10-27 versie v0.1.6 (commit c107f8c, image sha256:61d7ed372332).
- De deployprocedure van CortexIQ bestaat uit: een GitHub-release publiceren (de release-workflow bouwt de binaries en de image), de variabele CORTEXIQ_IMAGE_TAG in /opt/cortexiq/.env bumpen, en daarna docker compose -f docker-compose.prod.yml pull en up -d uitvoeren.
- De CortexIQ UI (service cortexiq-ui) luistert op 127.0.0.1:18101 en draait als aparte service op dezelfde image als de CortexIQ API.
- De CortexIQ API luistert op poort 18100.
- Zowel de CortexIQ UI als de CortexIQ API vereisen een token.

**B variant** (numbers kept 6/6, invented [], gate would reject 0)

- CortexIQ-productie (strato-vps, /opt/cortexiq) draaide sinds 2026-10-27 versie v0.1.6 van CortexIQ, met commit c107f8c en image sha256:61d7ed372332.
- De deployprocedure voor CortexIQ-productie bestaat uit: een GitHub-release publiceren (de release-workflow bouwt de binaries en de image), de waarde van CORTEXIQ_IMAGE_TAG in /opt/cortexiq/.env ophogen, en daarna docker compose -f docker-compose.prod.yml pull en docker compose -f docker-compose.prod.yml up -d uitvoeren.
- De CortexIQ UI draait als aparte service cortexiq-ui op dezelfde image als de CortexIQ API en luistert op 127.0.0.1:18101.
- De CortexIQ API luistert op poort 18100 en vereist een token.
- De CortexIQ UI (cortexiq-ui) vereist een token.

## Episode 886

> CortexIQ werkwijze (2026-11-13): Bo geeft vaste toestemming dat Claude zelf GitHub-releases publiceert (gh release create <versie> --target main) zodra CI op main groen is; Bo hoeft het niet meer zelf te doen. Daarbij altijd versienummer en releasenotities melden in het antwoord. Uitrol naar productie volgt de vaste procedure (back-up .env, pull terwijl het draait, verified dump, tag bumpen, healthz/readyz/restarts/logs controleren). Eerder deed Bo het publiceren zelf vanaf v0.1.74; die gewoonte is nu vervangen.

**A production** (numbers kept 1/2, invented [], gate would reject 0)

- Bo heeft vaste toestemming gegeven dat Claude zelf CortexIQ GitHub-releases publiceert met gh release create <versie> --target main zodra CI op main groen is, zodat Bo dit niet meer zelf hoeft te doen.
- Wanneer Claude een CortexIQ GitHub-release publiceert, meldt Claude altijd het versienummer en de releasenotities in het antwoord.
- Uitrol van CortexIQ naar productie volgt de vaste procedure: back-up van .env, pull terwijl het draait, verified dump, tag bumpen, en controle van healthz/readyz/restarts/logs.
- Tot de nieuwe werkwijze publiceerde Bo CortexIQ GitHub-releases zelf vanaf v0.1.74; deze gewoonte is vervangen door de regeling dat Claude de releases publiceert.

**B variant** (numbers kept 1/2, invented [], gate would reject 0)

- Bo geeft Claude vaste toestemming om CortexIQ GitHub-releases zelf te publiceren met het commando `gh release create <versie> --target main`, zodra CI op main groen is, zodat Bo dit niet meer zelf hoeft te doen.
- Bij het publiceren van een CortexIQ-release moet Claude altijd het versienummer en de releasenotities in het antwoord melden.
- Uitrol van CortexIQ naar productie volgt de vaste procedure: eerst een back-up van .env maken, pull uitvoeren terwijl het draait, een verified dump maken, de tag bumpen, en daarna healthz, readyz, restarts en logs controleren.
- Vanaf v0.1.74 publiceerde Bo CortexIQ-releases zelf; deze gewoonte is vervangen door de regeling dat Claude releases publiceert.

## Episode 670

> CortexIQ: v0.1.20 (e56a03b) is op 2026-11-05 gedeployed naar strato-vps; v0.1.19 is wel gebouwd maar nooit uitgerold, productie ging direct van 0.1.18 naar 0.1.20. Bevat migraties 00044 (judged), 00045 (origin/origin_ref) en 00046 (strength), de rebuild-CLI en CORTEXIQ_RRF_K. Volgorde: geverifieerde dump backups/cortexiq-20261105T002405Z.dump, release, .env gebackupt als .env.bak-pre0.1.20, tag-bump en up -d. Gecontroleerd: version v0.1.20, goose 46, containers Up, geen panic of migratiefout, 2330 facts allemaal zonder origin (oude facts, bewust niet teruggevuld). Een read-only rebuild-rapport van /projects/cortexiq in productie: 114 episodes, 476 facts, 6 facts op ingetrokken bronnen (gat C). CORTEXIQ_DECAY_SPLIT staat NIET aan en docker-compose.prod.yml op de server geeft de variabele nog niet door. Open voor Bo: de ssh- en gh-release-allow-regels uit de projectsettings halen; beslissen over DECAY_SPLIT; zelf de RRF-sweep draaien (cortexiq eval recall --rrf-k 20,60,100).

**A production** (numbers kept 17/17, invented [0.1.20-deployment 0.1.20-deployment], gate would reject 0)

- CortexIQ-release v0.1.20 (commit e56a03b) werd op 2026-11-05 naar strato-vps uitgerold; v0.1.19 was gebouwd maar nooit uitgerold, zodat productie direct van 0.1.18 naar 0.1.20 ging. Deze release bevat migraties 00044 (judged), 00045 (origin/origin_ref) en 00046 (strength), de rebuild-CLI en de variabele CORTEXIQ_RRF_K.
- De CortexIQ v0.1.20-deployment verliep in deze volgorde: eerst een geverifieerde databasedump naar backups/cortexiq-20261105T002405Z.dump, daarna de release, een back-up van .env als .env.bak-pre0.1.20, vervolgens de tag-bump en tot slot docker compose up -d.
- Na de CortexIQ v0.1.20-deployment in productie stond de versie op v0.1.20, de goose-migratieversie op 46 en stonden de containers Up, zonder panic of migratiefout. Van de 2330 bestaande facts had geen origin; deze oude facts zijn bewust niet teruggevuld.
- Een read-only rebuild-rapport van /projects/cortexiq in productie van CortexIQ toonde 114 episodes en 476 facts, waarvan 6 facts op ingetrokken bronnen (gat C).
- De omgevingsvariabele CORTEXIQ_DECAY_SPLIT van CortexIQ stond op de productieserver niet aan, en docker-compose.prod.yml gaf de variabele daar nog niet door.
- Voor Bo stonden bij CortexIQ nog drie open punten: de ssh- en gh-release-allow-regels uit de projectsettings halen, beslissen over CORTEXIQ_DECAY_SPLIT, en zelf de RRF-sweep draaien met cortexiq eval recall --rrf-k 20,60,100.

**B variant** (numbers kept 17/17, invented [0.1.20-uitrol], gate would reject 0)

- CortexIQ v0.1.20 (commit e56a03b) werd op 2026-11-05 gedeployd naar strato-vps. v0.1.19 was wel gebouwd maar nooit uitgerold, waardoor productie direct van 0.1.18 naar 0.1.20 ging. Deze release bevat migraties 00044 (judged), 00045 (origin/origin_ref) en 00046 (strength), de rebuild-CLI en de variabele CORTEXIQ_RRF_K.
- De CortexIQ v0.1.20-uitrol verliep in deze volgorde: eerst een geverifieerde dump naar backups/cortexiq-20261105T002405Z.dump, dan de release, daarna een backup van .env als .env.bak-pre0.1.20, vervolgens de tag-bump en tot slot up -d.
- Na de uitrol van CortexIQ v0.1.20 in productie was de versie v0.1.20, de goose-migratieversie 46, waren de containers Up en was er geen panic of migratiefout. Van de 2330 facts had geen origin; deze oude facts zijn bewust niet teruggevuld.
- Een read-only rebuild-rapport van /projects/cortexiq in productie van CortexIQ toonde 114 episodes, 476 facts en 6 facts op ingetrokken bronnen (gat C).
- Op het moment van de uitrol van CortexIQ v0.1.20 stond CORTEXIQ_DECAY_SPLIT niet aan, en het bestand docker-compose.prod.yml op de server gaf de variabele nog niet door.
- Openstaande taken voor Bo bij CortexIQ: de ssh- en gh-release-allow-regels uit de projectsettings halen, beslissen over CORTEXIQ_DECAY_SPLIT en zelf de RRF-sweep draaien met cortexiq eval recall --rrf-k 20,60,100.

## Episode 924

> CortexIQ besluit (2026-11-13, Bo): Jina (jina-reranker-v3.5) blijft de reranker in productie; geen eigen reranker op de VPS. Reden: lokaal (llama.cpp, bge-reranker-v2-m3) is ongeveer 2,9 s trager per recall (mogelijk 3-5 s op de VPS, gedeeld met andere workloads) en iets slechter (MRR 0,80 tegen 0,85; zie id 923). Niets gewijzigd in productie. Het risico dat Jina wegvalt (saldo, 429-limiet van 100.000 tokens per minuut, 404) wordt afgedekt door de metric recall_rerank_requests_total, de logregel per minuut, RERANK_CANDIDATES=30 en de graaf-routing als vangnet (gewogen is dan beter dan uit). Niet gedaan en niet nodig tenzij het pijn doet: fallback-keten Jina dan lokaal (codewijziging), meten met 10 kandidaten, meten op de VPS zelf.

**A production** (numbers kept 14/15, invented [13-11-2026], gate would reject 0)

- CortexIQ blijft op 13-11-2026 met jina-reranker-v3.5 als reranker in productie; er komt geen eigen reranker op de VPS. Niets is in productie gewijzigd.
- Bij CortexIQ was de lokale reranker llama.cpp met bge-reranker-v2-m3 ongeveer 2,9 s trager per recall en iets slechter (MRR 0,80 tegen 0,85, zie id 923), wat de reden was om Jina te houden. Op de VPS werd mogelijk 3-5 s verwacht, gedeeld met andere workloads.
- Het risico dat Jina wegvalt (saldo, 429-limiet van 100.000 tokens per minuut, 404) wordt bij CortexIQ afgedekt door de metric recall_rerank_requests_total, de logregel per minuut, RERANK_CANDIDATES=30 en de graaf-routing als vangnet, waarbij gewogen beter is dan uit.
- Bij CortexIQ zijn de fallback-keten Jina dan lokaal (codewijziging), meten met 10 kandidaten en meten op de VPS zelf niet gedaan en niet nodig, tenzij het pijn doet.

**B variant** (numbers kept 15/15, invented [], gate would reject 0)

- CortexIQ houdt Jina (jina-reranker-v3.5) als reranker in productie en bouwt geen eigen reranker op de VPS, besloten op 2026-11-13 door Bo. Reden: de lokale optie (llama.cpp, bge-reranker-v2-m3) was ongeveer 2,9 s trager per recall (mogelijk 3-5 s op de VPS, gedeeld met andere workloads) en iets slechter (MRR 0,80 tegen 0,85, zie id 923). Er is niets gewijzigd in productie.
- CortexIQ dekt het risico dat Jina wegvalt (saldo, 429-limiet van 100.000 tokens per minuut, 404) af met de metric recall_rerank_requests_total, de logregel per minuut, RERANK_CANDIDATES=30 en de graaf-routing als vangnet, waarbij gewogen routing dan beter is dan uit.
- Voor CortexIQ is genoteerd dat er niets van de volgende opties is gedaan en dat ze niet nodig zijn tenzij het pijn doet: een fallback-keten Jina dan lokaal (codewijziging), meten met 10 kandidaten, en meten op de VPS zelf.

## Episode 664

> CortexIQ: v0.1.18 (afgewezen-waarde-tombstone, migratie 00043, Reflect-tab #7) is op 2026-11-05 gedeployed naar strato-vps. Volgorde: geverifieerde dump (backups/cortexiq-20261104T232239Z.dump), release gepubliceerd door Bo (de auto-mode classifier weigerde gh release create van mij), .env gebackupt als .env.bak-pre0.1.18, tag-bump en up -d. Gecontroleerd: version v0.1.18 (6c89dd3), goose 43, facts_refused in de logs. Productie had 0 retracties, dus de backfill deed niets. Het Gemma-parsefoutje bij causal links in /projects/chronicle is het bekende lijstprobleem, niet nieuw. Praktisch: SSH naar strato-vps werkt via een allow-regel in de projectsettings; die hoort na de deploy weg.

**A production** (numbers kept 8/8, invented [0.1.18-uitrol 0.1.18-uitrol], gate would reject 0)

- Op 2026-11-05 is CortexIQ versie v0.1.18 naar de strato-vps-server uitgerold; deze release bevat de afgewezen-waarde-tombstone, migratie 00043 en Reflect-tab #7.
- Bij de CortexIQ v0.1.18-uitrol op strato-vps werd eerst een geverifieerde database-dump gemaakt (backups/cortexiq-20261104T232239Z.dump), daarna werd de release gepubliceerd door Bo omdat de auto-mode classifier de door de assistent gestarte gh release create weigerde, vervolgens werd .env gebackupt als .env.bak-pre0.1.18, en daarna volgden de tag-bump en up -d.
- Na de uitrol van CortexIQ v0.1.18 op strato-vps werd gecontroleerd dat de versie v0.1.18 met commit 6c89dd3 draait, dat migratie goose 43 is toegepast en dat facts_refused in de logs voorkomt.
- De productiedatabase van CortexIQ had bij de v0.1.18-uitrol 0 retracties, dus de backfill voerde geen wijzigingen uit.
- Het Gemma-parsefoutje bij causal links in /projects/chronicle is het bekende lijstprobleem en is niet nieuw ontstaan.
- SSH-toegang naar strato-vps voor het CortexIQ-project werkt via een allow-regel in de projectsettings, en die regel moet na de deploy weer verwijderd worden.

**B variant** (numbers kept 8/8, invented [0.1.18-release 0.1.18-deploy 0.1.18-deploy], gate would reject 1)

- CortexIQ v0.1.18 (afgewezen-waarde-tombstone, migratie 00043, Reflect-tab #7) is op 2026-11-05 gedeployed naar strato-vps; gecontroleerd zijn versie v0.1.18 (commit 6c89dd3), goose 43 en facts_refused in de logs.
- De CortexIQ v0.1.18-release is gepubliceerd door Bo, omdat de auto-mode classifier het commando gh release create weigerde.
- Vóór de deploy van CortexIQ v0.1.18 is een geverifieerde dump gemaakt in backups/cortexiq-20261104T232239Z.dump, en het .env-bestand is gebackupt als .env.bak-pre0.1.18.
- Productie van CortexIQ had 0 retracties bij de v0.1.18-deploy, dus de backfill heeft niets gedaan.
- Het Gemma-parsefoutje bij causal links in /projects/chronicle (CortexIQ) is het bekende lijstprobleem en niet nieuw.
- SSH naar strato-vps werkt via een allow-regel in de CortexIQ-projectsettings; die allow-regel hoort na de v0.1.18-deploy weggehaald te worden.

---

episodes 21 | A: 102 facts, numbers kept 153/171, invented 8 | B: 104 facts, numbers kept 156/171, invented 5, would be rejected by the production gate 11
