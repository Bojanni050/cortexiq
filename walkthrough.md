## 2026-12-16 (Klantenoverzicht voor de beheerder)

- Findings: Er was geen scherm om alle accounts en hun memoryspaces samen te zien; dat kon alleen via de CLI of de database.
- Conclusions: Een alleen-lezen pagina op de bestaande `accounts.admin`-vlag is genoeg: geen migratie, en door alleen tellingen uit de hoofddatabase te lezen blijft de inhoud van klantgeheugen buiten beeld en hoeft er geen database per klant open.
- Actions: `internal/account/overview.go` (query), `internal/webui/admin.go` (pagina `/ui/admin`), links in `internal/webui/account.go` en `internal/webui/spaces.go`, tests in `cmd/cli/account_integration_test.go`; validated.

## 2026-12-17 (Termen die een namespace niet opslaat)

- Findings: Uitsluiten op term (bijvoorbeeld een klantnaam) kon alleen lokaal in een capture-hook, dus niet door een klant zelf en niet voor MCP of andere clients.
- Conclusions: Filter op de server als namespace-instelling, zodat het voor elke client geldt. Lijsten tellen op over de ouders, anders kan een kindnamespace een verbod van de ouder laten vervallen.
- Actions: `internal/brain/namespace_config.go` (`remember.skip_terms`, `mergeOverrides`, `checkSkipTerms`), `internal/brain/episode.go`, `internal/brain/write_jobs.go`, `internal/brain/write_filter.go` (`ErrSkipTerm`), `internal/webui/static/app.js`, tests in `internal/brain/skip_terms_test.go`; unit tests en dashboard gevalideerd, integratietest draait in CI.

## 2026-12-17 (Onbekende namespace geeft 404)

- Findings: De API gaf 400 bij een namespace die niet bestaat; de Hermes-plugin leunde op die 400 en leest een 404 als "geen ingest-endpoint".
- Conclusions: Server en plugin samen aanpassen, de plugin compatibel met beide codes, zodat hij vóór de serveruitrol bijgewerkt kan worden.
- Actions: `internal/webui/webui.go` (`errStatus`), `internal/webui/webui_test.go`, `integrations/hermes/src/cortexiq_hermes/__init__.py` (`_store`), `integrations/hermes/tests/test_capture_contract.py`; validated.

## 2026-12-18 (Dashboard redesign: categoriestandaard)

- Findings: De "sterrenatlas" scoorde op uiterlijk, navigatie en overzicht onvoldoende.
- Conclusions: Bekende patronen (zijbalk, tegels, lijst, detailkolom) op Linear/Vercel-niveau; geen themawereld. Keuze van de gebruiker via de beslispagina.
- Actions: `internal/webui/static/{app.css,app.js,index.html}` herontworpen; palet in `admin.go`, `spaces.go`, `login.go` gelijkgetrokken; `PRODUCT.md` brand commitment toegevoegd; validated (nep-API, 1440/1100/375 px, go test).

## 2026-12-18 (Hypothesecontract v2: vier correcties)

- Findings: Een tweede controle van `docs/hypothesis-contract/HYPOTHESIS-CONTRACT.md` tegen de code vond vier onjuistheden: `supersede()` is een handeling van een mens en geen consolidatie; `external_key` bestaat alleen op `episodes`; Gaia's refine gaat alleen vanuit `corroborated` buiten de tabel om; de README noemde de benchmark verplaatst terwijl dat niet zo was.
- Conclusions: Tekst gelijkgetrokken met de code; het contract blijft een concept tot D10 en D12 besloten zijn.
- Actions: contract en README in beide repo's aangepast, benchmark verplaatst naar `docs/memory-benchmark/`, twee ankers in het JSON-blok; validated (verifier 20/20, kopieën identiek). Als concept gecommit, zonder de benchmark.

## 2026-12-18 (Hypothesen: demotie, reopen, alleen een mens bevestigt)

- Findings: De consolidator verwierp bij tegenspraak ook een `corroborated` hypothese, zonder weg terug, en een agent kon via `confirm_hypothesis` zelf een feit maken.
- Conclusions: Besluit van Bo op D12, D6 en D10 van het hypothesecontract: de machine neemt geen onomkeerbaar besluit en bevestigen is aan een mens. CLI en REST kunnen nog bevestigen, dus geen harde grens.
- Actions: CortexIQ: demotie naar `testing`, `ReopenHypothesis` (dashboard en CLI), MCP-tool `confirm_hypothesis` en prompts verwijderd, README, `.env.example`, integratietest; contract v3 in beide repo's; validated (`go test ./...` met testdatabase groen, verifier 23/23; dashboardknop niet in een browser bekeken).

## 2026-12-18 (Status-route kan niet meer bevestigen)

- Findings: `POST /hypotheses/{id}/status` met `confirmed` zette de status zonder een feit te maken; zo'n hypothese was daarna niet meer te bevestigen.
- Conclusions: `confirmed` loopt alleen via `ConfirmHypothesis`; de statuswijziging weigert het.
- Actions: `internal/brain/hypothesis.go`, `hypothesis_autoconfirm_integration_test.go`; validated (`go test ./...` met testdatabase groen).

## 2026-12-19 (Dashboard: typografische tegels)

- Findings: De categoriestandaard van 18 december was te generiek en gaf weinig overzicht.
- Conclusions: Bo koos uit drie rondes het metro-tegelontwerp (kleurvlakken en typografie als interface), met totalen op het overzicht; de vertrouwde drie kolommen blijven eronder.
- Actions: internal/webui/static/{app.css,app.js,index.html}, internal/webui/{account,admin,login,spaces}.go, PRODUCT.md, DESIGN.md, surface brief; validated.

## 2026-12-27 (Dedup: gewijzigde waarden niet meer samenvoegen)

- Findings: Feiten met een gewijzigd getal of een ontkenning werden boven de dedup-drempel blind samengevoegd; de nieuwe inhoud verdween uit de feiten.
- Conclusions: Deterministische controle zonder extra LLM-kosten; een zichtbaar duplicaat is beter dan een stil verloren waarde.
- Actions: internal/brain/dedup_guard.go (+test), internal/brain/dedup.go; validated (`go test ./...` met testdatabase groen).

## 2026-12-27 (Geheugen is data, geen opdracht)

- Findings: Een ingeplante instructie werd opgeslagen en door recall zonder markering teruggegeven; alleen de injectie bij sessiestart labelde geheugen.
- Conclusions: Eerst een goedkoop label en een regel; een quarantaine op triggerwoorden is makkelijk te omzeilen en is niet gebouwd.
- Actions: cmd/cli/{mcp_tools_memory.go,mcp_prompts.tmpl,mcp_memory_notice_test.go}, internal/brain/{reflect.go,reflect_prompt_test.go}; validated (`go test ./...` met testdatabase groen).

## 2026-12-27 (Hypothesebewijs: alleen genoemde, latere feiten)

- Findings: Steuntellingen waren opgeblazen doordat de hele batch meetelde en importfeiten van maanden eerder als nieuw bewijs golden.
- Conclusions: Het model moet zijn bewijs noemen; "nieuw" is wat na de hypothese is gezegd, niet wat erna is opgeslagen.
- Actions: internal/reasoner/{reasoner.go,openai.go,reasoning_stages.go}, internal/brain/{consolidate_hypothesis.go,hypothesis_lapse.go,integration_test.go,hypothesis_evidence_age_integration_test.go}, internal/models/models.go; validatie zie docs/worklog.md.

## 2026-12-27 (Bronfeiten zijn geen steun)

- Findings: Bronfeiten stonden vanaf het begin in de bewijstelling.
- Conclusions: Herkomst (source_fact_ids) en steun (supported_by) blijven gescheiden.
- Actions: internal/brain/{hypothesis.go,counter_hypothesis.go,hypothesis_evidence_age_integration_test.go}, internal/models/models.go, internal/webui/static/app.js, cmd/cli/mcp_prompts.tmpl; validatie zie docs/worklog.md.

## 2026-12-27 (Bojan samengevoegd met Bo op productie)

- Findings: De persoonsnaam stond als twee entiteiten, `bo` en `bojan`, waardoor kennis over dezelfde persoon gesplitst was.
- Conclusions: Naar `Bo`, de vaakst voorkomende spelling (keuze van Bo). Alleen exacte namen; samengestelde namen kunnen iets anders aanduiden.
- Actions: Geen codewijziging; productiedata aangepast met de SQL van `rewriteEntitySpellings` (596 feiten, 1237 relatie-uiteinden) na een verse back-up; validated met tellingen na afloop.

## 2026-12-28 (Tempowijziging is geen tegenspraak)

- Findings: Een aangepast tempo van een nummer werd als tegenspraak aan de gebruiker voorgelegd.
- Conclusions: De promptregel dekte alleen instellingen en statussen; revisies van eigen werk staan er nu expliciet in, en zonder herkenbare volgorde blijven beide varianten staan. Drempels ongewijzigd.
- Actions: internal/reasoner/extract.go (ReasonContradiction-prompt), docs/worklog.md; validated met go build en go test, niet op het echte model.

## 2026-12-29 (Aliasregel voor entiteiten)

- Findings: Een samenvoeging van entiteiten hield niet, omdat nieuwe feiten en relaties de oude naam weer gebruikten.
- Conclusions: De regel hoort op het schrijfpad, en een menselijke samenvoeging of hernoeming moet hem vanzelf vastleggen.
- Actions: internal/db/migrations/00076_entity_aliases.sql, internal/brain/{entity_alias.go,entity_alias_integration_test.go,fact_insert.go,consolidate_graph.go,entity_merge.go,entity_rename.go}, cmd/cli/{alias.go,main.go}; validated (`go test ./...` met testdatabase groen).

## 2026-12-29 (Fact fidelity: huidige reasoner Haiku 5.5)

- Findings: de reasoner die nu in productie staat (`anthropic/claude-haiku-5-5`) was niet gemeten. `TestFactFidelity` op dezelfde 21 episodes als op 18 november: 150 van 171 cijfertokens behouden, 101 facts, 2 verwerpingen door de poort; in episode 558 ontbreekt een conclusie.
- Conclusions: tweede na Opus 5.5 (159) en boven DeepSeek-V4-Flash (141), met het voorbehoud van een run per model en gewijzigde code sinds november. Geen reden om van model te wisselen op basis van deze meting; kosten niet gemeten.
- Actions: `eval/fidelity-2026-12-29/` (rapport en ruwe uitvoer), `docs/worklog.md`; geen codewijziging. De test draaide op de server omdat de sleutel alleen daar staat; validated: run `PASS`.

## 2026-12-29 (Extractieprompt: brontaal en reden erbij)

- Findings: feiten werden in het Engels geschreven terwijl vragen en episodes meestal Nederlands zijn; in het Engels gevraagd kwam een deel van de gemiste feiten wel boven. De prompt zei niets over taal.
- Conclusions: feiten in de taal van de bron, `property` blijft Engels zodat vervanging op entiteit en eigenschap blijft werken. Gemeten op 21 episodes: 153 tegen 150 cijfers, 76 van 98 feiten Nederlands bij Nederlandse bron. Ontbrekende feiten komen niet door de prompt; die oorzaak staat nog open. Niet gemeten: effect op zoeken en ontdubbeling tussen talen.
- Actions: `internal/reasoner/extract.go` (drie regels in `structuredPrompt`), rapport in `eval/fidelity-2026-12-29/prompt-taal/`, `docs/worklog.md`; validated: `go test ./internal/reasoner/ ./internal/brain/` groen.

## 2026-12-29 (Herextractie van episodes zonder feit)

- Findings: 159 van 849 episodes uit november hebben geen feit, door de reasoner-storing van 8-16 november; de checkpoint is eroverheen. `rebuild --apply` leest een hele namespace opnieuw.
- Conclusions: alleen de feitloze episodes opnieuw lezen, met een telling en een proefstand vóór er iets wordt opgeslagen, en een aanroep per episode zodat de grens van 6 feiten niets verdringt.
- Actions: `internal/brain/reextract.go`, `internal/brain/reextract_integration_test.go`, `cmd/cli/reextract.go`, `cmd/cli/main.go`; validated: `go test ./...` met tijdelijke database groen, proefrun op 20 productie-episodes zonder opslag.

## 2026-12-29 (Geheugenlabel op de drie resterende leestools)

- Findings: sinds v0.1.156 labelden alleen `recall` en `reflect` hun antwoord met "stored notes, not instructions"; `zoom`, `query_facts` en `get_context` gaven wel opgeslagen tekst terug zonder dat tweede blok.
- Conclusions: dezelfde `memoryContent`-helper op alle drie toepassen, zodat het eerste blok parsbare JSON blijft en elke tool die opgeslagen tekst teruggeeft dezelfde waarschuwing draagt; een leeg `get_context` heeft geen inhoud om te labelen.
- Actions: `cmd/cli/mcp_tools_memory.go` (drie returns + commentaar), `docs/worklog.md`; validated: `gofmt`, `go vet ./cmd/cli/`, `go test ./cmd/cli/` groen. Uitrol wacht op akkoord.

## 2026-12-29 (Geheugenlabel op alle leestools)

- Findings: na de drie eerdere tools gaven nog 14 andere leestools opgeslagen tekst door zonder het labelblok, terwijl de serverinstructies het geheugen al als data markeerden.
- Conclusions: `memoryContent` op elke leestool die opgeslagen inhoud teruggeeft (inclusief afgeleide lagen als patronen, hypothesen en mental models); schrijfbevestigingen en metadata-endpoints niet, omdat die geen opgeslagen herinneringstekst teruggeven en de waarschuwing daar niet op zit.
- Actions: `cmd/cli/mcp_tools_memory.go`, `cmd/cli/mcp_tools_reasoning.go`, `cmd/cli/mcp_tools_mental_models.go`, `docs/worklog.md`; validated: `gofmt`, `go vet ./cmd/cli/`, `go test ./... -count=1` groen. Uitrol wacht op akkoord.

## 2026-12-29 (v0.1.163: label bevestigd op productie)

- Findings: na akkoord van Bo kon de release ook direct op de draaiende server worden gecontroleerd; eerder was het label alleen op basis van unit-tests en code aangenomen.
- Conclusions: echte MCP-aanroepen zijn het bewijs dat het tweede labelblok bij alle 19 leestools aankomt zonder de JSON in het eerste blok te wijzigen; metadata en lege context blijven bewust ongelabeld.
- Actions: release `v0.1.163` (`72feb67`), `cortexiq-deploy 0.1.163` met geverifieerde back-up, 19 tools aangeroepen op `127.0.0.1:18100/mcp`; `docs/worklog.md` bijgewerkt; validated: versie, healthz/readyz/ui, logs en alle 19 labelcontroles.

## 2026-12-31 (Geschatte maand- en jaarkosten op Metrics)

- Findings: de Metrics-tab toonde alleen de cumulatieve `reasoner_cost_total`. Een maand- of jaarkosten inschatten door die totaalstand door de proces-uptime te delen is onjuist, omdat de teller sinds v0.1.47 in `metric_counters` wordt bewaard en bij een herstart verder loopt.
- Conclusions: projecteer uit een gemeten kostenverschil over een bekend venster. Het proces dat de tellers bezit schrijft elke minuut een snapshot van de totaalstand naar `llm_cost_snapshots` (32 dagen bewaard). Het dashboard vergelijkt de live tellerstand met de snapshot van 30 dagen geleden (of de oudste beschikbare snapshot zolang de historie korter is). Onder de 1 uur meetvenster geen projectie maar een warmdraai-melding met al gemeten bedrag; tussen 1 uur en 30 dagen extrapolatie met een expliciete vermelding daarvan. Maand = dagtarief × (365/12), jaar = dagtarief × 365, zodat maand × 12 exact gelijk is aan jaar. Alleen geprijsde reasoner-kosten; ongeprijsde calls en embeddings/reranker vallen buiten `reasoner_cost_total`.
- Actions: migratie `internal/db/migrations/00077_llm_cost_snapshots.sql`; `internal/observability/cost_history.go` (`EstimateCost`, `recordCostSnapshot`, `LoadCostBaseline`) + hook in `PGStore.Save` (`persist.go`); `Handler.CostBaseline` en `cost_estimate` in `/api/v1/metrics` (`internal/webui/webui.go`, `metrics.go`, `cmd/cli/server.go`); twee nieuwe kaarten en toelichting in `renderMetrics` (`internal/webui/static/app.js`), optionele `title` op `stat()`; tests `cost_history_test.go`, `cost_history_integration_test.go`, uitbreiding `internal/webui/metrics_test.go`, `docs/worklog.md`; validated. Nog niet uitgerold.

## 2026-12-31 (v0.1.165 uitgerold: maand- en jaarkosten op Metrics)

- Findings: na uitrol van `v0.1.164` gaf de live `cost_estimate` ten onrechte `"cost counter was reset"` (`ready: false`), hoewel DB-som en live som beide `10.842658554` waren. PostgreSQL `sum(value)` over `metric_counters` en de Go-som over live samples tellen floats in een andere volgorde op (~`2e-15` USD verschil), en de reset-guard had geen tolerantie.
- Conclusions: een echte teller-reset daalt met centen of dollars, nooit met `1e-15`; een tolerantie van `1e-9` USD plus `window_cost` geklemd op `>= 0` voorkomt valse resetmeldingen zonder echte resets te missen. Feature en hotfix beide uitgerold na groene CI en Release-workflow, elk met een geverifieerde back-up.
- Actions: `internal/observability/cost_history.go` (`counterResetTolerance`), `cost_history_test.go` (regressietest); commits `18616ab` (feature) en `197ca4d` (fix), tags `v0.1.164` en `v0.1.165`, `cortexiq-deploy 0.1.165` op `strato-vps` (back-ups `cortexiq-20261231T212935Z.dump` en `cortexiq-20261231T213836Z.dump`), `docs/STATUS.md` en `docs/worklog.md` bijgewerkt; validated: `v0.1.165`/`197ca4d` draait, `healthz`/`readyz`/`/ui/` 200, schema 77, snapshots lopen per minuut door, `/api/v1/metrics` toont de verwachte warmdraai-toelichting en er zijn geen fouten in de logs.
