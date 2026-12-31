# Worklog

## 2026-12-06 — Een entiteit hernoemen, met dezelfde regels als een merge
- **Aanleiding**: na v0.1.111 was er geen enkele manier om een naam in de app te wijzigen. `RenameNamespace` bestond, `RenameEntity` niet, dus een lange naam als `Varnish (white-vision.nl server)` was alleen via de API of de database aan te passen. Bo: "ja doe maar".
- **`entity_rewrite.go`** (nieuw): de SQL uit `MergeEntities` (facts.entity, beide uiteinden van relationships, self-loops en dubbele relaties soft-deleten) is naar `rewriteEntitySpellings(ctx, tx, nsIDs, target, keys)` gelicht, zodat een merge en een rename precies dezelfde regels en dezelfde transactie gebruiken. `MergeEntities` is nu een dunne wikkel eromheen.
- **`entity_rename.go`** (nieuw): `RenameEntity(ctx, ns, from, to, dryRun)` schrijft de vorm die `NormalizeEntity` schrijft — anders splitst de naam meteen weer bij het volgende feit. De report draagt `requested` én `to`, zodat de UI kan laten zien wat er opgeslagen wordt. `ErrRenameInvalid` (400) voor leeg, te lang of gelijk, `ErrEntityNotFound` (404) als er niets op de oude naam staat. Bewust geen note-guard: over een note heen hernoemen is juist wat een mens hier wil.
- **API** ([graph.go](../internal/webui/graph.go), [webui.go](../internal/webui/webui.go)): `POST /api/v1/entities/rename` met `{from, to, dry_run}`, naast de merge-route; `ErrRenameInvalid` → 400, `ErrEntityNotFound` → 404.
- **UI** ([app.js](../internal/webui/static/app.js), [app.css](../internal/webui/static/app.css)): de context-rail van een entiteit heeft nu een `Rename…`-knop. Die vraagt de nieuwe naam, doet eerst een dry run en toont dan `Rename "x" to "y"?` met het aantal facts en relatie-uiteinden, de regel `Stored as "…"` als de schrijfkant de naam anders opslaat, en de waarschuwing dat feit-teksten blijven staan. `cleanupInspect` deelt de rail met de nieuwe `ctxEntity(name)`, zodat een rename vanuit Clean-up, Graph en de lijsten op dezelfde plek terechtkomt.
- **Verificatie**: `gofmt -l` schoon, `go build ./...`, `go vet`, `go test ./...` groen, `node --check` op app.js. Nieuwe tests: `TestRenameEntityRejectsBadRequests` (405/400 op de route) en twee integratietests (dry run telt en wijzigt niets, echte run hernoemt fact en beide relatie-uiteinden, `ErrRenameInvalid`/`ErrEntityNotFound` op foute input) die zonder `CORTEXIQ_TEST_DSN` skippen. In de browser nagespeeld via de preview-harness: rail → `Rename…` → bevestiging met de juiste tellingen en de `Stored as`-regel.
- **Uitgerold als v0.1.112**: commit `47d510d`, images uit de Release-workflow (run 47623370178), daarna `cortexiq-deploy 0.1.112` op `strato-vps`. Back-up `/opt/cortexiq/backups/cortexiq-20261206T073627Z.dump` (geverifieerd). Prod: `/cortexiq version` → v0.1.112/47d510d, `/healthz` 200, UI `/ui/` 200, vier containers up, 0 errors/panics in de eerste 3 minuten. Geen migratie of nieuwe omgevingsvariabele.
- **Op prod een dry run gedaan**: `POST /api/v1/entities/rename` met `{"from":"Varnish (white-vision.nl server)","to":"Varnish White Vision","dry_run":true}` gaf `{"from":"Varnish (white-vision.nl server)","requested":"Varnish White Vision","to":"varnish white vision","facts":1,"relations":0,...}` — de route werkt op de echte data en er is niets gewijzigd.
## 2026-12-06 — De tagvocabulaire zit in een dropdown
- **Aanleiding**: de Recall-pagina begon met elke tag als chip naast elkaar (productie: 100+ tags, twee rijen hoog), waardoor de zoekbalk en de resultaten weggedrukt werden en de pagina bovendien een tagfilter had die niemand daar verwacht. Bo: tags in een dropdown, en weg van de Recall-pagina.
- **`tagpick`** ([app.js](../internal/webui/static/app.js), [app.css](../internal/webui/static/app.css)): één knop die zegt wat er gefilterd is (`Tags`, of de tagnaam, of `3 tags`), met daarachter een paneel met zoekveld, checkbox per tag met `f`/`e`-counts en de voet met de legenda en `counts by period`. De lijst wordt per toetsaanslag opnieuw getekend (`tagOptionsHTML`) in plaats van de hele balk, zodat de cursor in het zoekveld blijft. `state.tagPanel`/`state.tagQuery` houden het paneel open over de refetch heen die een vinkje veroorzaakt; een klik buiten het paneel, een tabwissel of een andere namespace sluit het en wist het zoekveld.
- **Recall** ([app.js](../internal/webui/static/app.js)): de tagbalk is weg, en daarmee ook `tags` in de recall-request — een filter dat je op de Facts-tab aanzet hoort een zoekopdracht niet stil te versmallen. De tags op een resultaatrij zijn nu labels (`tagChips(tags, false)`) in plaats van knoppen, want er is op die pagina geen filter meer om ze op te zetten.
- **Verificatie**: `node --check` op `app.js` schoon, `go build ./...` en `go test ./internal/webui/` groen. Met een lokale stub (echte `index.html`/`app.css`/`app.js`, nagemaakte `/api/v1/*`) in de browser bekeken: de balk is één knop, het paneel toont 53 tags met tellers, een vinkje zet het label op de tagnaam, laat het paneel open en zet er een `clear` naast; op `#recall` staat geen tagbalk meer.

## 2026-12-06 — Elke note is identiteit, dus er valt niets meer te vragen
- **Aanleiding**: na v0.1.110 bleven er twee "Check first"-groepen over (`host` / `Host (WordPress site, domain not named in Events)` en `CortexIQ production routing` / `(GRAPH_ROUTE, one-hop)`). Bo wilde niet kiezen en koos optie 1: elke note telt als identiteit, de qualifier-vraag verdwijnt helemaal.
- **`cleanup.go`**: `survivingNote` (+ `noteIsExampleList`) vervangen door `nameNote`, dat de note gewoon teruggeeft en "" als er geen is. Een note-bucket bevat nu dus altijd spellingen met exact dezelfde note. `DupQualifier` is weg; `duplicateKind` kijkt alleen nog naar een leidende "the" en geeft `article` of `case`. `DuplicateGroup.Keep` wordt altijd gezet (`canonicalSpelling`), want elke groep is beslisbaar. Commentaar bij `buildDuplicates` beschrijft de regel: een note splitst de groep als een pad en wordt nooit gevouwen.
- **`entity_merge.go`**: `mergeCrossNote` vergelijkt nu `nameNote`; elke kruising van een note is `ErrMergeNote` (400), ook bij een lijst voorbeelden.
- **`cleanup_sweep.go`**: commentaar aangepast; de `g.Keep == ""`-check blijft als vangnet ("een groep die het rapport niet kan beslissen wordt nooit gevouwen").
- **UI** ([app.js](../internal/webui/static/app.js)): `CLEANUP_KINDS.qualifier` weg, net als de "Check first"-chip, de Bulk-checkbox "include Check first", de qualifier-waarschuwing in de bevestiging, `cleanupMerge(gi,vi)` (Keep per spelling) en `cleanupPickKeep`. Elke groep toont één `Normalise to "…"`-knop, Bulk heet nu `Bulk: normalise (n)`, en de uitleg onder het scherm zegt dat een note bij de naam hoort.
- **Verificatie**: `gofmt` schoon, `go build ./...`, `go test ./...` groen, `node --check` op app.js. Tests bijgewerkt: `TestDuplicateKind` (note-groepen zijn case), `TestBuildCleanupEveryGroupCarriesItsKeep` (was `…KeepOnlyForDecidableGroups`; een note-paar levert nu 0 groepen), `TestBuildCleanupNotesFoldAmongThemselves` (twee verschillende noten → 0 groepen), `TestMergeCrossNoteKeepsTheInstanceApart` (lijst-voorbeelden ook geweigerd), sweep-test zonder qualifier-case. Clean-up-tab in de browser bekeken via de preview-harness: alleen Capitals/Article-chips, één Normalise-knop per groep, geen Keep per spelling. **Nog niet uitgerold.**
- **Uitgerold als v0.1.111**: commit `666365a`, images uit de Release-workflow (run 47620860259), daarna `cortexiq-deploy 0.1.111` op `strato-vps`. Back-up `/opt/cortexiq/backups/cortexiq-20261206T071320Z.dump` (geverifieerd). Prod: `/cortexiq version` → v0.1.111/666365a, `/healthz` 200, UI `/ui/` 200, 0 errors/panics in de eerste 3 minuten. Geen migratie of nieuwe omgevingsvariabele.
- **Op de productiedata nagemeten**: 0 open duplicaatgroepen. De twee qualifier-groepen (`host` / `Host (WordPress site, …)` en `CortexIQ production routing` / `(GRAPH_ROUTE, one-hop)`) zijn geen groep meer — hun spellingen zijn nu twee namen — en de case-groepen van vanmorgen zijn door de sweep gevouwen. Het scherm vraagt dus niets meer; alleen de tellers (eilanden, zwakke relaties, ongestandaardiseerde woordsoorten) blijven werk.
## 2026-12-06 — Een adres tussen haakjes wordt nooit gevouwen
- **Aanleiding**: na v0.1.109 bleven er 27 "Check first"-groepen open, waaronder `varnish cache`/`Varnish cache (white-vision.nl)`, `melodiq (melodiq.nl)`, `integration tests (external_test.go)`. Bo wil niet per groep kiezen en vindt dat een domein of een pad tussen haakjes nooit gevouwen mag worden: dat is dezelfde verduidelijking als `(white-vision.nl server)`, alleen zonder het woord "server".
- **`survivingNote`** ([cleanup.go](../internal/brain/cleanup.go), was `distinguishingNote`): een note die een adres bevat (`.` of `/` of `\`) telt nu als deel van de identiteit, net als een note die een instance noemt. Alleen een lijst voorbeelden zonder adres erin (`(mn-ask, mn-search, mn-stats)`) deelt nog de bucket met de kale naam en blijft een `qualifier`-vraag. Nieuwe helper `noteIsExampleList`.
- **Gevolg**: de genoteerde spelling valt uit het rapport (een set van één variant levert geen groep op) en `mergeCrossNote` weigert elke fold eroverheen, dus ook een handmatige API-merge kan `(white-vision.nl)` of `(src/kairos/worker.js)` niet wissen. `NormalizeEntity`/`noteIsSource` zijn bewust ongemoeid: de schrijfkant blijft een adres uit de naam laten vallen, anders krijgt elke bron zijn eigen entiteit. Het gevolg is wel dat zo'n oude genoteerde spelling apart blijft staan zonder samengevoegd te worden — dat is precies wat "nooit vouwen" betekent.
- **UI** ([app.js](../internal/webui/static/app.js)): `qualifier` heet nu "een lijst voorbeelden", de bevestiging zegt dat de lijst wegvalt, en de uitleg onder het scherm noemt instance én adres als nooit-vouwbaar.
- **Verificatie**: `TestMergeCrossNoteKeepsTheInstanceApart` weigert nu ook domein- en padnoten (`(white-vision.nl)`, `(hermes/desktop)`, `(external_test.go)`) en staat alleen case-verschil en een voorbeeldenlijst toe; `TestBuildCleanupPathsAreLiteral` en `TestBuildCleanupNotesFoldAmongThemselves` leggen vast dat een adres in de note geen groep oplevert, terwijl een lijst zonder adres een `qualifier` blijft; `TestBuildCleanupKeepOnlyForDecidableGroups` gebruikt nu een echte voorbeeldenlijst en controleert dat de groep bestaat. `gofmt -l` schoon, `node --check` OK, `go build ./...` en `go test ./...` groen.
- **Uitgerold als v0.1.110**: commit `d6398b9`, images uit de Release-workflow (run 47610324846), daarna `cortexiq-deploy 0.1.110` op `strato-vps`. Back-up `/opt/cortexiq/backups/cortexiq-20261206T045613Z.dump` (geverifieerd). Prod: `/cortexiq version` → v0.1.110/d6398b9, `/healthz` 200, UI `/ui/` 200, vier containers up, 0 errors/panics in de eerste 3 minuten. Geen migratie of nieuwe omgevingsvariabele.
- **Op de productiedata nagemeten**: 6 open duplicaatgroepen (4 case, 2 qualifier) — de 27 zijn er 25 kwijt; over zijn `host`/`Host (WordPress site, domain not named in Events)` en `CortexIQ production routing`/`(GRAPH_ROUTE, one-hop)`, precies de twee zonder adres in de note. De 10 case-groepen van vanmorgen zijn inmiddels door de sweep gevouwen. Alle genoteerde varnish-spellingen staan nog in de feiten (`varnish cache`, `Varnish cache (white-vision.nl)`, `varnish-http-purge (white-vision.nl)`, `Varnish (white-vision.nl server)`), dus er is niets weggevouwen.
## 2026-12-06 — Een note die een instance noemt is geen duplicaat
- **Aanleiding**: het Clean-up-scherm zette `varnish`, `Varnish` en `Varnish (white-vision.nl server)` in één "Check first"-groep met een Keep per spelling. Bo: er kunnen meerdere instances van Varnish bestaan, dus de tekst tussen haakjes is een verduidelijking die moet blijven. Eén Keep-klik op de kale spelling zou die tekst uit elk feit en elke relatie wissen — precies dezelfde fout als de `(PC)`/`(VPS)`-groep uit v0.1.104, maar dan met één note naast de kale naam.
- **`buildDuplicates`** ([cleanup.go](../internal/brain/cleanup.go)): de uitzondering "precies één note gaat met de kale naam mee als vraag" is weg. Elke note-bucket vouwt nu alleen nog met zichzelf: de kale spellingen onderling, en elke genoemde set apart. Een note die *waar* iets gelezen is (bron, pad, lijst) bereikt die splitsing niet, want `distinguishingNote` laat hem weg — die valt dus nog steeds met de kale naam samen en blijft een `qualifier`-vraag.
- **`MergeEntities`** ([entity_merge.go](../internal/brain/entity_merge.go)): nieuwe fout `ErrMergeNote` plus `mergeCrossNote`. Een merge die een spelling met een onderscheidende note naar een andere note (of naar geen note) zou vouwen wordt geweigerd, ook via de API. Zo kan geen enkele klik of curl de verduidelijking wissen; een bron-/padnote mag nog wel weg, want die zegt niets over welk ding bedoeld is. `ErrMergeNote` mapt in [webui.go](../internal/webui/webui.go) op 400.
- **UI** ([app.js](../internal/webui/static/app.js)): uitleg en `CLEANUP_KINDS.qualifier` beschrijven nu het onderscheid: een note die een instance noemt houdt de spellingen apart, een note die een bron/pad/lijst noemt blijft een keuze. De bevestiging bij een qualifier-groep zegt wat er wegvalt.
- **Verificatie**: `gofmt -l` schoon, `node --check` op `app.js`, `go build ./...` en `go test ./...` groen. Nieuwe test `TestMergeCrossNoteKeepsTheInstanceApart` (weigert kaal↔note en PC↔VPS, staat bron-/padnoten toe); `TestBuildCleanupNotesThatNameTwoThingsAreNotAGroup` legt vast dat `Varnish`/`varnish` één case-groep vormen en de genoteerde spelling erbuiten blijft; `TestBuildCleanupKeepOnlyForDecidableGroups` gebruikt nu een bronnote in plaats van `Foundation (Gaia)`. `TestErrStatus` dekt de 400.
- **Uitgerold als v0.1.109**: commit `1572533`, release met images uit de Release-workflow, daarna `cortexiq-deploy 0.1.109` op `strato-vps`. Back-up `backups/cortexiq-20261206T023145Z.dump` (geverifieerd door het deelscript). Prod: `/cortexiq version` → v0.1.109/1572533, `/healthz` 200, UI `/ui/` 200, vier containers up, 0 errors/panics in de eerste 3 minuten. Geen migratie of nieuwe omgevingsvariabele.
- **Op de productiedata nagemeten** via `/api/v1/cleanup`: 36 duplicaatgroepen (10 case, 26 qualifier). `varnish` (10 rel) en `Varnish` (2 facts, 2 rel) vormen één case-groep met keep `varnish`; `Varnish (white-vision.nl server)` staat nergens meer in een groep. `varnish cache (white-vision.nl)` en `varnish-http-purge (white-vision.nl)` blijven qualifier-vragen, omdat `noteIsSource` een los domein als bron leest — die keuze is bewust niet veranderd: `NormalizeEntity` gebruikt dezelfde regel bij het schrijven, dus een domein als instance-note zou daar losse entiteiten per bron opleveren.

## 2026-12-03 — Monolithische bestanden opgesplitst
- **Web UI (`internal/webui`)**:
  - [internal/webui/static/index.html](../internal/webui/static/index.html) teruggebracht van 5.200 naar 82 regels door CSS ([app.css](../internal/webui/static/app.css)) en JS ([app.js](../internal/webui/static/app.js)) uit te lichten en via `embed.FS` te serveren (`/ui/app.css`, `/ui/app.js`).
  - [internal/webui/webui.go](../internal/webui/webui.go) opgesplitst per domein naar [memory.go](../internal/webui/memory.go), [recall.go](../internal/webui/recall.go), [reasoning.go](../internal/webui/reasoning.go) en [ops.go](../internal/webui/ops.go).
- **Reasoner & Brain**:
  - [internal/reasoner/openai.go](../internal/reasoner/openai.go) opgesplitst in client/JSON-helpers (`openai.go`), kernextractie ([extract.go](../internal/reasoner/extract.go)) en hogere redeneerstappen ([reasoning_stages.go](../internal/reasoner/reasoning_stages.go)).
  - [internal/brain/consolidate.go](../internal/brain/consolidate.go) opgesplitst in orchestratie (`consolidate.go`), episode→fact ([consolidate_facts.go](../internal/brain/consolidate_facts.go)) en relaties/causaal/patronen ([consolidate_graph.go](../internal/brain/consolidate_graph.go)).
  - [internal/brain/mental_model.go](../internal/brain/mental_model.go) opgesplitst in CRUD/refresh (`mental_model.go`) en freshness/sweep/annotaties ([mental_model_freshness.go](../internal/brain/mental_model_freshness.go)).
- **MCP-server (`cmd/cli`)**:
  - [cmd/cli/mcp.go](../cmd/cli/mcp.go) opgesplitst in server/transporten (`mcp.go`) en tool-registraties in [mcp_tools_memory.go](../cmd/cli/mcp_tools_memory.go), [mcp_tools_mental_models.go](../cmd/cli/mcp_tools_mental_models.go) en [mcp_tools_reasoning.go](../cmd/cli/mcp_tools_reasoning.go).
- **Verificatie**: `gofmt -l .`, `go vet ./...`, `go build ./...`, `node --check internal/webui/static/app.js` en alle non-socket tests in `cmd/cli`, `internal/brain`, `internal/webui` en `internal/reasoner` groen.

## 2026-12-03 — HTTP-server hardening, API-foutmaskering & provider-key encryptie
- **Server-timeouts & `/metrics` auth**:
  - [cmd/cli/server.go](../cmd/cli/server.go): `ReadHeaderTimeout` (10s), `ReadTimeout` (30s) en `IdleTimeout` (120s) toegevoegd op de dashboard-HTTP-server (`WriteTimeout` bewust weggelaten voor LLM-calls). `/metrics` gemount achter `auth.Require`, foutdetails op `/healthz`/`/readyz` naar de serverlog verplaatst (`unhealthy` / `not ready` extern), en `newHTTPMux` uitgelicht voor tests ([cmd/cli/server_test.go](../cmd/cli/server_test.go)).
  - [cmd/cli/mcp.go](../cmd/cli/mcp.go): `ReadHeaderTimeout` (10s) en `IdleTimeout` (120s) toegevoegd aan de MCP-HTTP-server zonder `ReadTimeout`/`WriteTimeout` zodat langlopende `/sse`- en `/mcp`-streams open blijven.
- **Security headers & `500`-maskering** ([internal/webui/webui.go](../internal/webui/webui.go)):
  - `securityHeaders` (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`) op alle `/ui`- en `/api/v1/`-routes gezet.
  - `writeErr` logt `5xx`-fouten nu server-side en geeft alleen `"internal server error"` terug aan de browser; `4xx`-validatiemeldingen blijven intact.
- **Provider API-keys at rest** ([internal/llmreg/crypto.go](../internal/llmreg/crypto.go), [internal/llmreg/store.go](../internal/llmreg/store.go), [internal/config/config.go](../internal/config/config.go), [internal/bootstrap/bootstrap.go](../internal/bootstrap/bootstrap.go)):
  - Optionele `CORTEXIQ_ENCRYPTION_KEY` (32-byte hex/base64, AES-256-GCM met `enc:v1:`-prefix) toegevoegd; bestaande plaintext-rijen blijven backwards-compatible leesbaar en `UpsertProvider` ontsleutelt de returnwaarde zodat `KeyHint` blijft kloppen. Gedocumenteerd in [.env.example](../.env.example), [docker-compose.yml](../docker-compose.yml) en [docker-compose.prod.example.yml](../docker-compose.prod.example.yml).
- **Verificatie**: unit-tests toegevoegd in [internal/llmreg/crypto_test.go](../internal/llmreg/crypto_test.go), [internal/llmreg/store_integration_test.go](../internal/llmreg/store_integration_test.go), [internal/webui/webui_test.go](../internal/webui/webui_test.go) en [cmd/cli/server_test.go](../cmd/cli/server_test.go).

## 2026-12-03 — Repo-hygiëne opgeschoond
- **Tracked toolbestanden & `.gitignore`**: `.claude/settings.local.json` en `opencode.jsonc` uit de git-index gehaald (`git rm --cached`, lokaal behouden), `.claude/settings.local.json` toegevoegd aan `.gitignore` en de 49 losse `.openchamber/screenshots/...`-regels samengevat tot `.openchamber/`.
- **Lokale rommel verwijderd**: `nul` (Windows-artefact) en `opencode.jsonc.openchamber.backup` opgeruimd.
- **Statusdocumentatie gelijkgetrokken**: `status.md` verplaatst naar [docs/worklog.md](worklog.md) ([agents.md](../agents.md) bijgewerkt om hiernaar te verwijzen) en [docs/STATUS.md](STATUS.md) bijgewerkt naar `v0.1.108` (`46120ff`).
- **Walkthroughs gearchiveerd**: `docs/walkthrough.md`, `docs/walkthrough2.md` en `docs/walkthrough3.md` verplaatst naar `docs/archive/` en de verwijzingen in [handoff-2026-10-18.md](handoff-2026-10-18.md), [postgres-17-upgrade.md](postgres-17-upgrade.md), [QUALITY_EVALUATION.md](QUALITY_EVALUATION.md) en [STATUS.md](STATUS.md) bijgewerkt.

## 2026-12-03 — De sweep ziet alles en zegt wat hij vouwt (v0.1.108)
- **Aanleiding**: het open punt uit v0.1.107. `SweepCleanup` vroeg het rapport aan `Cleanup`, en dat rapport kapt zijn `Duplicates` af op `Limit` (standaard 100). Een pass zag daardoor nooit een groep die voorbij die grens stond, terwijl `DuplicateTotal` ze wel meetelde — dezelfde honderd groepen elke zes uur. En de logregel gaf alleen aantallen: `7 merged of 7 groups ...; 29 facts and 171 relations rewritten`. Welke namen dat waren, stond nergens; precies het bezwaar dat Bo bij de sweep had.
- **`SweepCleanup`** ([cleanup_sweep.go](file:///k:/Projects/cortexiq/internal/brain/cleanup_sweep.go)): haalt de spellingen nu zelf op via `entitySpellings` (uit `Cleanup` gelicht, zelfde twee queries) en bouwt de groepen met `buildDuplicates`, zonder plafond. `buildDuplicates` is de pure groepeerkant die uit `buildCleanup` is gehaald; `buildCleanup` kapt nog steeds op de schermgrens en houdt `DuplicateTotal`. De sweep betaalt daardoor ook niet meer voor eilanden, zwakke relaties en ongemapte typen, die hij toch niet gebruikt.
- **Rapport en log** ([consolidate.go](file:///k:/Projects/cortexiq/cmd/cli/consolidate.go)): `SweepReport` heeft `Folded` en `Refused` (`SweepMerge`/`SweepRefusal`, met keep, gevouwen spellingen, aantallen en de fout). De samenvattingsregel blijft, daaronder komt één regel per groep: `Clean-up sweep: folded "Hermes", "HERMES" into "hermes" (3 facts, 2 relations)`, en een weigering met reden. Namen staan tussen quotes, zodat een spatie of een lege naam niet te raden valt.
- **Verificatie**: `go build ./...` en `go test ./...` groen. Nieuwe tests: `TestBuildDuplicatesIsNotCappedLikeTheScreen` (150 groepen: de sweep ziet ze alle 150, het scherm 100 van 150) en `TestSweepDetailNamesTheGroups` / `TestSweepDetailSaysNothingWhenNothingHappened` in `cmd/cli/consolidate_sweep_test.go`.
- **Productiemeting** (dump van vandaag, 2101 feitspellingen en 10623 relatiespellingen): 43 groepen, alle 43 binnen de schermgrens, en nog 1 die de sweep vouwt (`CortexIQ` → `cortexiq`). De grens knaagt op deze data dus niet meer; de fix zorgt dat de volgende groei van de graph niet stil blijft liggen, en de log maakt elke vouw na te lopen.
- **Uitgerold**: commit `46120ff`, release v0.1.108, backup `backups/cortexiq-20261203T053309Z.dump`. Geen migratie of nieuwe omgevingsvariabele. Prod: `/cortexiq version` → v0.1.108/46120ff, healthz 200, vier containers up, 0 fouten in 300 logregels.
- **Open punt**: de article-groep `Hermes agent` / `The Hermes agent` krijgt geen Normalise-knop, omdat `NormalizeEntity` "hermes agent" afkeurt (`agent` staat in `entityEmptyNames`). Alleen Keep, geen automatische spelling. Bewust zo gelaten (Bo, 3 dec).

## 2026-12-03 — Een punt aan het begin is deel van de naam (v0.1.107)
- **Aanleiding**: het open punt uit v0.1.105/106. `NormalizeEntity` trims randleestekens inclusief `.`, dus zodra een relatie over een bestand werd geschreven werd `.env` → `env` en `.gitignore` → `gitignore`. Het Clean-up-scherm liet die namen sinds v0.1.106 netjes apart, maar de schrijfkant vouwde ze alsnog — een entiteit die niemand zo geschreven heeft, los van elk feit dat het bestand nog mét punt spelt.
- **`NormalizeEntity`** ([entity.go](file:///k:/Projects/cortexiq/internal/brain/entity.go)): nieuwe `trimEdges` vervangt beide trimplekken. Een punt aan het begin blijft staan wanneer er een letter of cijfer op volgt (ook als de naam als `` `.env` `` binnenkomt), een punt aan het eind is een punt en verdwijnt. `startsAName` doet die controle.
- **Verificatie**: `go build ./...` en `go test ./...` groen; nieuwe gevallen in `TestNormalizeEntityFoldsNameVariants` (`.env`, `.gitignore`, `` `.env` ``, `Google Ads.`).
- **Uitgerold**: commit `aa57503`, release v0.1.107, backup `backups/cortexiq-20261203T051334Z.dump`. Geen migratie of nieuwe omgevingsvariabele. Prod: `/cortexiq version` → v0.1.107/aa57503, healthz 200, 0 fouten in de log. Bestaande namen zijn niet herschreven; `cortexiq canonicalize relationships` past de regel toe op wat al in de database staat.
- **Reparatie**: de schade was meetbaar — in `relationships` stonden 16 rijen met `gitignore`, 15 met `env`, 1 met `gitconfig` en 3 met `env.example` (feiten hadden de punt nog). Alle vier zijn met een UPDATE op `from_entity`/`to_entity` naar de gepunte spelling gezet; daarna 0 kale namen over. Terug te draaien met de backup van de deploy.
- **Open punt**: de achtergrond-sweep ziet per pass maar 100 groepen (`CleanupOptions{}` → `Limit` 100) en logt niet wélke groepen hij vouwt.

## 2026-12-03 — Een scheidingsteken is geen typo (v0.1.106)
- **Aanleiding**: het Clean-up-scherm bood `Google Ads` en `google-ads` als één entiteit aan. Bo: dat is contextafhankelijk — `Google Ads` is het product, `google-ads` de naam van een package of MCP-server — dus beide moeten blijven.
- **`buildCleanup`** ([cleanup.go](file:///k:/Projects/cortexiq/internal/brain/cleanup.go)): `cleanupKey` (die elke letter/cijfer overhield en dus alle scheidingstekens weggooide) is vervangen door `groupKey`, die de identiteit van het systeem volgt: lowercase, leidend "the" eraf, note eraf, verder alles laten staan. Daarmee vervalt de punctuatieklasse (`DupPunctuation` weg, `duplicateKind` kent nog note > article > case). Een note telt alleen met een spatie vóór de haakjes, zodat `hide()` en `postChatCompletion(...)` code-identifiers blijven.
- **UI** ([index.html](file:///k:/Projects/cortexiq/internal/webui/static/index.html)): punctuatie-chip en -label weg, uitleg zegt nu dat een scheidingsteken nooit als duplicaat geldt.
- **Verificatie**: `go test ./...` groen; `TestGroupKey`, `TestBuildCleanupSeparatorsArePartOfTheName` en de aangepaste punctuatie-verwachtingen. Op de productiedata (2.089 feit- en 10.728 relatiespellings): 126 groepen (74 case, 9 article, 43 qualifier), `Google Ads`/`google-ads` komen niet meer voor, `Hermes`/`hermes` blijven een case-groep en `(PC)`/`(VPS)` blijven gescheiden.
- **Uitgerold**: commit `e9e9410`, release v0.1.106, backup `backups/cortexiq-20261203T020317Z.dump`. Geen migratie of nieuwe omgevingsvariabele. Prod: `/cortexiq version` → v0.1.106/e9e9410, healthz 200, 0 fouten in de log.

## 2026-12-03 — Paden zijn geen duplicaten (v0.1.105)
- **Aanleiding**: het Clean-up-scherm bood `sessions` en `sessions/` als één entiteit aan, met een Keep-knop per spelling. Bo: die moeten beide blijven bestaan vanwege code en paden.
- **`buildCleanup`** ([cleanup.go](file:///k:/Projects/cortexiq/internal/brain/cleanup.go)): nieuwe `isPathLike` — een naam met `/` of `\` (na het strippen van de note) komt niet in een duplicaatgroep. Capitals meegerekend, want `Hermes/desktop` en `hermes/desktop` zijn op Linux twee paden.
- **Verificatie**: `go test ./...` groen; nieuwe test `TestBuildCleanupPathsAreLiteral` (`sessions`/`sessions/`, `hermes/default` vs `/hermes/default`, en een note met een pad erin). Op de productiedata vallen 24 basisnamen weg, allemaal paden (`memories/`, `plans/`, `dist/`, `drizzle/`, `/hermes/default`, `~/.gitconfig`, `httpdocs/cloud/cron.php`); 115 groepen blijven over.
- **Uitgerold**: commit `ff6759c`, release v0.1.105, backup `backups/cortexiq-20261203T014646Z.dump`. Geen migratie of nieuwe omgevingsvariabele.
- **Open punt**: `NormalizeEntity` trims aan de randen punten, dus `.gitignore` wordt bij het schrijven van relaties `gitignore`. Dat is een aparte write-time kwestie, nog niet aangepakt.

## 2026-12-02 — Duplicaatgroepen per note (v0.1.104)
- **Aanleiding**: de regel uit v0.1.103 sloeg een hele basisnaam over zodra er twee notes stonden. Op de echte data verborg dat ook eerlijke duplicaten (`Hermes`/`hermes`) en behandelde het een bronnenlijst (`GTM trigger 65 (White Vision, GTM-WS8KZDBH)`) als note die *welk ding* aanduidt.
- **`buildCleanup`** ([cleanup.go](file:///k:/Projects/cortexiq/internal/brain/cleanup.go)): spellings worden nu gegroepeerd per basisnaam *en* per onderscheidende note. De kale set en elke genoemde set vouwen apart; alleen als er precies één note is, gaat die met de kale naam mee als "Check first"-vraag. Nieuwe helper `distinguishingNote`, die `noteIsSource` hergebruikt zodat bron-/padnoten niet splitsen.
- **Verificatie**: `go test ./...` groen, plus een tijdelijke test die `buildCleanup` op 2.082 feit- en 10.568 relatiespellings uit productie draaide (weer verwijderd). Uitkomst daar: `Hermes`/`hermes` → 1 case-groep met keep `hermes`; `hermes (Strato-VPS)`/`Hermes (Strato-VPS)` → 1 case-groep; `Hermes agent` + `(PC)` + `(VPS)` → geen groep; GTM trigger 65 → 1 vraag; 137 groepen totaal.
- **Uitgerold**: commit `4f4fb57`, release v0.1.104, backup `backups/cortexiq-20261202T223214Z.dump`, vorige versie 0.1.103. Geen migratie of nieuwe omgevingsvariabele.

## 2026-12-02 — Notes die twee dingen onderscheiden blijven staan
- **`NormalizeEntity`** ([entity.go](file:///k:/Projects/cortexiq/internal/brain/entity.go)): een trailing `(note)` wordt niet meer standaard gestript. Alleen een note die *waar* aanduidt verdwijnt — een domein (`vectorize.io`), een pad (`hermes/default`) of een lijst met voorbeelden (`mn-ask, mn-search, mn-stats`). Een note die *welk ding* aanduidt blijft deel van de naam, dus `Hermes agent (PC)` en `Hermes agent (VPS)` zijn vanaf nu twee entiteiten, ook in de relatiegraaf.
- **Clean-up** ([cleanup.go](file:///k:/Projects/cortexiq/internal/brain/cleanup.go)): `distinctNotes` slaat een duplicaatgroep over zodra dezelfde basisnaam twee verschillende notes draagt. De kale spelling tussen "(PC)" en "(VPS)" is ambigu, dus er is niets te kiezen en de groep verdwijnt uit het scherm. Eén note naast de kale naam blijft een "Check first"-vraag.
- **Verificatie**: `go build ./...` en `go test ./...` groen; nieuwe tests in `entity_test.go` en `cleanup_test.go` (`TestBuildCleanupNotesThatNameTwoThingsAreNotAGroup`). Bestaande namen worden niet teruggesplitst; `canonicalize relationships` laat genoteerde namen vanaf nu staan.

## 2026-11-29 — Web UI Look & Feel Make-over ("Botanical Intelligence")
- **Design system & thema's** ([index.html](file:///k:/Projects/cortexiq/internal/webui/static/index.html)):
  - Nieuw *Botanical Intelligence* kleurenpalet gebaseerd op CortexIQ's dual-hemisphere brein-icoon: diepe mineraal/obsidiaan surfaces met smaragdgroen (`#3db896`) en warm olijf (`#9fb053`) in dark mode, en helder mineraal-albast met salie-accenten (`#147a63` / `#7b8936`) in light mode.
  - Subtiele dual-hemisphere ambient achtergrondglow met fijn dot-grid, haarlijnborders, frosted-glass topbar, verfijnde typografie (`14.5px` basis, `tabular-nums`), en consistente `theme-color` synchronisatie.
- **Navigatie, Shell & Quick Jump (`Ctrl+K` / `⌘K`)**:
  - Vernieuwde sidebar rail met logo-badge, gestylede Namespace picker met icoon, actieve link-indicatorbalk en pill-stijl thema-toggle.
  - Command Palette (`#cmdk`, te openen via `Ctrl+K` / `⌘K` of de knop in rail/topbar) voor direct zoeken en springen naar alle 25 tabs en snelle acties (thema wisselen, contextpaneel tonen/verbergen, consolidatie starten).
- **Overview, Recall, Reflect, Graph & Actie-modals**:
  - **Overview**: vernieuwd met een Consolidation Pulse-statusbalk, klikbare KPI-tegels (navigeren direct naar het betreffende tabblad) en een twee-koloms indeling met *Recent facts* en *Explore & Maintain* snelkoppelingen.
  - **Recall & Reflect**: hero-zoekbalk (`.query-hero`), gestylede filterstrook, en op Reflect verbeterde Markdown-rendering (`.md`) voor het gesynthetiseerde antwoord en trace-kaarten.
  - **Graph**: subtiele dot-grid canvas-achtergrond, frosted-glass inspector (`.gpanel`) en hover-tooltip (`.gtip`), en geharmoniseerde Cytoscape-stijlkleuren voor dark en light mode.
  - **Eigen modale dialogs**: alle 9 browser-native `confirm()`- en `prompt()`-popups (incl. API-token prompt, purge/delete bevestigingen, hypothesis reject, contradiction resolve, entity merge dry-run & bulk merge, weak relation dismiss en manual price delete) vervangen door gestylede `uiConfirm()` en `uiPrompt()` dialogs (`#modal-ui`).
- **Verificatie**:
  - Beide `<script>`-blokken in `internal/webui/static/index.html` gecontroleerd met `node --check` (0 syntaxisfouten) en 93 inline event-handlers geverifieerd.
  - `go test -run 'Test(Root|UI|Unknown|Vendor|Graph|Timeline|Cleanup|Relationship|Merge|Entity|PathID|Remember|ErrStatus|Total|Recall|Parse|Facts|Brand)' ./internal/webui/...` geslaagd; `go build ./...` uitgevoerd.

## 2026-12-02 — Reflect in zijmenu
- `reflect` toegevoegd aan de groep Memory in `NAV_GROUPS` (`internal/webui/static/index.html`); de pagina bestond al maar had geen menuknop.
- Gecontroleerd: scriptsyntaxis ok, alle tabs staan in het menu, `go test ./internal/webui/...` geslaagd. Niet in de draaiende app bekeken.

## 2026-12-02 — v0.1.102 uitgerold
- Release op `f4dca94` na groene CI, uitgerold op productie met `cortexiq-deploy 0.1.102`; vorige versie 0.1.101.

## 2026-12-07 — Hermes-plugin slaat procesmeldingen niet meer op
- `sync_turn` (`integrations/hermes/src/cortexiq_hermes/__init__.py`) slaat turns over die beginnen met `[IMPORTANT: Background process` of `[IMPORTANT: N background processes`. Aanleiding: die meldingen kwamen als `user:`-episodes in `/hermes` terecht en gingen de consolidatie in. Het antwoord op zo'n melding valt dus ook weg.
- Gecontroleerd met een los script met gestubde Hermes-imports (3 overgeslagen, 3 bewaard). Niet in een draaiende Hermes geprobeerd.
- Let op: de geïnstalleerde plugin in `%LOCALAPPDATA%\hermes\plugins\cortexiq` loopt voor op de repo (wijzigingen van 2026-11-20) en heeft dit filter nog niet.
- Later op 2026-12-07: hetzelfde filter ook in de lokaal geïnstalleerde plugin gezet (backup `__init__.py.bak-20261207`), zelfde script geslaagd. De Hermes op de Strato-server, waar de gesignaleerde meldingen vandaan komen (paden onder `/home/hermes`), heeft het nog niet.
- Op 2026-12-07 ook op de Strato-server in de vier geïnstalleerde kopieën gezet (standaard en profielen designer, onderzoeker, programmer; backups `__init__.py.bak-20261207`), alle vier getest. Nog open: gateway en dashboard zijn niet herstart, en de bron `hermes-sync` (`plugins/cortexiq`) heeft het filter niet, dus `hermes profile update bo` kan het terugdraaien.

## 2026-12-07 — Proefmeting: markdown-zoeken tegen CortexIQ-recall
- Opzet: 30 vragen op eigen productiedata (1477 episodes), alleen lezen (recall met `trace`). Scripts en data staan in `eval/local/`, bewust in `.gitignore` omdat het persoonlijke inhoud is.
- Gevonden in top 5 / binnen 6000 tekens: markdown+BM25 20/18, alleen episodes 25/22, episodes+facts (standaard) 23/23, alleen facts 19/18.
- Conclusie: hybride recall wint van BM25 vooral op omschrijvende en anderstalige vragen; de geconsolideerde facts voegden in deze meting niets aantoonbaars toe aan de ruwe episodes. Klein (n=30), vragen geschreven door Claude op basis van de episodes, score is een patroonmatch.
- Gezien: achterhaalde facts ("nog niet gepusht") komen naast de nieuwere episode terug, en de volgorde van de eerste vijf resultaten hangt af van de gevraagde `limit` (bij 20: 18/30 in plaats van 23/30). Niet uitgezocht.

## 2026-12-07 — Onbeoordeelde kandidaten blijven nu achter na de reranker
- Probleem: de top 5 hing af van `limit`. Kandidaten voorbij `CORTEXIQ_RERANK_CANDIDATES` (productie: 30) hielden hun RRF-score, die hoger ligt dan de scores van de reranker; `applyBoosts` en de eindsortering zetten ze daarom weer vooraan.
- `internal/brain/recall.go`: `rerank` schaalt de scores van onbeoordeelde kandidaten tot net onder de laagste beoordeelde (`sinkBelow`), met behoud van volgorde. Test `TestRerankUnjudgedStayBehindAfterSortingOnScore` faalde eerst en slaagt nu; `go test ./...` groen.
- Niet uitgerold, dus niet op productie nagemeten. Recency en importance kunnen een onbeoordeelde nog boven een laag beoordeelde tillen. Los hiervan: als de reranker voor facts of voor episodes uitvalt (429), mengen de twee schalen nog steeds.
- **Uitgerold als v0.1.113**: commit `1a930de`, images uit de Release-workflow (run 47878110867), daarna `cortexiq-deploy 0.1.113` op `strato-vps`. Back-up `/opt/cortexiq/backups/cortexiq-20261207T172718Z.dump` (geverifieerd). Prod: `/cortexiq version` → v0.1.113/1a930de, `/healthz` 200, UI `/ui/` 200, vier containers up, 0 errors/panics in de eerste minuten. Geen migratie of nieuwe omgevingsvariabele. Nameting (30 vragen, top 5, 12 s pauze tussen calls): episodes+facts 28/30 bij limit 5 en 27/30 bij limit 20 (1 call met terugval), alleen episodes 29/30, alleen facts 18/30. Ter vergelijking: markdown+BM25 over dezelfde episodes haalde 20/30. Die score is lokaal berekend en staat los van de reranker. De eerdere CortexIQ-cijfers (episodes+facts 23, episodes 25) liepen zonder pauzes en zijn door rerankerterugval vertekend, dus de stijging komt niet alleen door de reparatie. De vragen zijn zelf opgesteld en BM25 kreeg één zoekopdracht per vraag.

## 2026-12-07 — Namespace-routes in de web-API werkten niet
- Probleem: `namespaceItem` (`internal/webui/memory.go`) las de slug uit `parts[2]` van het volledige pad, en dat is altijd `namespaces`. `GET /api/v1/namespaces/{slug}` en `GET/PUT/DELETE .../config` faalden daardoor (live op v0.1.113: 400), dus de config-dialog in het dashboard ook.
- Reparatie: `namespacePath` haalt de slug uit het ge-escapete pad achter `/api/v1/namespaces/`. Meerdere segmenten werken, percent-encoded (dashboard) of los; een encoded slug die op `config` eindigt blijft een slug.
- Tests in `webui_test.go`: routertest zonder database (faalde eerst met 405), tabeltest voor het pad en `TestNamespaceRoutesWithDatabase` (alleen met `CORTEXIQ_TEST_DSN`). `go test ./...` groen. De databasetest is lokaal gedraaid op een tijdelijke PostgreSQL 19 met alleen de twee namespace-migraties (geen pgvector, directe pool in plaats van `db.Open`); in de vastgelegde vorm draait hij pas in CI.
- **Uitgerold als v0.1.114**: commit `b2d5851`, CI groen inclusief de databasetest, Release-run 47885215311, `cortexiq-deploy 0.1.114` op `strato-vps`. Back-up `/opt/cortexiq/backups/cortexiq-20261207T180253Z.dump` (geverifieerd). Prod: versie v0.1.114/b2d5851, `/healthz` en `/ui/` 200, 0 errors/panics in de eerste minuten; de namespace- en config-route antwoorden live, ook met `%2F` via het Tailscale-adres. De config-dialog in het dashboard is niet met de hand doorgeklikt.

## 2026-12-07 — Proef: sessies letterlijk bewaren naast facts
- Vraag: loont het om gesprekken verbatim te bewaren als CortexIQ-functie? Eerst zelf gebruiken, dan pas bouwen. Geen codewijziging.
- Opzet: een lokale Claude Code Stop-hook (buiten deze repo) schrijft per beurt het bericht en het antwoord, zonder tooluitvoer, als episode onder `/archief/claude-code/<project>`, met `external_refs` `session:<id>` en patroonmatige afscherming van geheimen.
- Instelling op de server: namespace `/archief` heeft `remember.min_episode_length` 20000, zodat consolidatie er geen facts uit haalt.
- Meten rond 2026-12-28: de 30 vragen opnieuw (nulmeting episodes+facts 28/30 bij limit 5) en tellen hoe vaak een resultaat uit het archief nodig was.

## 2026-12-07 — Een sessie als één gesprek teruglezen
- Aanleiding: elke beurt in het sessie-archief is een losse episode, nieuwste eerst; een gesprek volgen kon niet.
- `GET /api/v1/episodes?ref=<external_ref>` geeft de levende episodes met die verwijzing, oudste eerst (`brain.ListEpisodesByRef`); tags gelden daarbij niet. `GET /api/v1/episodes/{id}` bevat nu `external_refs`.
- Dashboard: bij een episode met een `session:`-verwijzing staat in het zijpaneel **Read whole session**. De tekst wordt bewust als platte tekst getoond, zodat niets dat op een HTML-tag lijkt uit een letterlijk verslag verdwijnt.
- Getest: `go test` voor `brain` en `webui` groen; knop en venster in de browser tegen een nep-API met verzonnen data. De databasetest `TestIntegrationListEpisodesByRef` is lokaal niet gedraaid (geen pgvector) en loopt pas in CI. Geen MCP-tool toegevoegd, geen index op `external_refs`.

## 2026-12-07 — Consolidatie per namespace aan/uit
- Nieuwe namespace-instelling `consolidation.enabled` (standaard aan, geërfd door onderliggende namespaces). Uit: geen enkele consolidatiestap draait, ook niet handmatig of op tag (`disabled: true` in het resultaat), en de episodes tellen niet als achterstand. Het checkpoint schuift niet op: weer aan betekent dat alles alsnog wordt verwerkt.
- Dashboard: de boolean-instellingen in de config-dialoog zijn nu een keuze inherit/on/off.
- Getest: `go test` voor `brain` en `webui` met een tijdelijke Postgres-container, inclusief `TestIntegrationConsolidationSwitch`. De dialoog is niet in de browser bekeken.
- Na uitrol: op productie `consolidation.enabled` uit zetten voor `/archief`, daarna de `remember.min_episode_length`-omweg daar weghalen.

## 2026-12-07 — Productcontext vastgelegd in PRODUCT.md
- `/impeccable init`: nieuw `PRODUCT.md` voor toekomstig ontwerpwerk. Doelgroep: ontwikkelaar met MCP-agents; kerntaak van het dashboard: geheugen controleren en corrigeren; vast: naam en beeldmerk, geen externe verzoeken, Engels, WCAG AA. Geen code gewijzigd.

## 2026-12-07 — Ontwerpsysteem vastgelegd in DESIGN.md
- `/impeccable document`: `DESIGN.md` en `.impeccable/design.json` beschrijven het huidige dashboard (leidbeeld "The Audit Ledger", rustig en precies; nieuw werk vooral met tonale lagen). Geen codewijziging.
- Bekende gebreken tegen WCAG AA, gemeten op de tokens: `--dim` als tekstkleur 3,0–3,9 : 1; witte tekst op de hoofdknop in het donkere thema circa 2,5 : 1; in het lichte thema olijf, geel, groen en rood-op-panel-2 onder 4,5 : 1. Nog niet gerepareerd.

## 2026-12-07 — v0.1.115 uitgerold
- Release op `6d5a646` na groene CI: sessie teruglezen in het dashboard en `consolidation.enabled` per namespace. Geen migratie of configuratiewijziging.
- Uitgerold met `cortexiq-deploy 0.1.115` (back-up `cortexiq-20261207T200344Z.dump` geverifieerd). `/healthz` en `/ui/` 200, 0 fouten in de logs, `?ref=` geeft op productie een sessie oudste eerst terug.
- `/archief` heeft nu alleen `consolidation.enabled: false` (geërfd door de onderliggende namespaces); de omweg met `remember.min_episode_length: 20000` is verwijderd.

## 2026-12-07 — Rustig herontwerp van het dashboard ("sterrenatlas")
- Aanleiding: het dashboard was saai en niet uitnodigend (alles even zwaar, te veel menu, zielloos).
- Navigatie: vijf gebieden (Memory, Ask, Map, Review, System), de pagina's van een gebied als tabs onder de titel. Alle functies blijven.
- Stijl: nachtblauw met goudaccent en een lichte variant; facts en episodes als leeslijst (stipgrootte = zekerheid); een geopend geheugen dimt de rest en toont de bronnen aan een lijn. Recall- en Reflect-resultaten staan in dezelfde lijst en zijn klikbaar.
- Bestaande fout gerepareerd: Reflect brak met `rows.join is not a function` zodra er bronnen of hypotheses waren.
- `DESIGN.md` en `.impeccable/design.json` vervangen; de oude contrastgebreken zijn weg (berekend op de tokens, laagste paar 4,6 : 1).
- Getest: `go test ./internal/webui/` groen; in de browser tegen een nep-API met verzonnen data (donker, licht, 375 en 1440 px). Niet tegen echte data en niet met een toegankelijkheidstool bekeken. Nog niet uitgerold.

## 2026-12-07 — v0.1.116 uitgerold
- Release op `3fca01b`: het nieuwe dashboardontwerp en de Reflect-reparatie. Geen migratie of configuratiewijziging.
- Uitgerold met `cortexiq-deploy 0.1.116` (back-up `cortexiq-20261207T203312Z.dump` geverifieerd). `/healthz` en `/ui/` 200, 0 fouten in de logs; Facts met bronnen en Reflect in de browser tegen echte data gecontroleerd.

## 2026-12-09 — Hypothese verfijnen gaf altijd een fout
- `RefineHypothesis` gaf `time.Now().UTC` (de methode, zonder haakjes) als tijdstip aan de database. Gerepareerd; regressietest `TestIntegrationRefineHypothesisResetsToProposed`.
- Getest: `go vet` en `go test` voor `brain` en `webui`. Lokaal draait Docker niet, dus de integratietest draait alleen in CI. Nog niet uitgerold.

## 2026-12-09 — Tegenhypothesen worden niet meer automatisch bevestigd
- De consolidator sloot alleen `inferred` uit van automatisch bevestigen; een `counter`, ook bedacht door een model, kon zo een fact worden. Beide wachten nu op een mens of agent. Automatisch afwijzen blijft.
- Test `TestIntegrationModelMadeHypothesesAreNotAutoConfirmed` (met `asserted` als controle). README en `.env.example` bijgewerkt.
- Getest: `go vet` en `go test` voor `brain` en `cmd/cli`; de integratietest draait alleen in CI. Nog niet uitgerold.

## 2026-12-09 — v0.1.117 uitgerold
- Release op `7eeb104` na groene CI: de refine-fix en het niet meer automatisch bevestigen van tegenhypothesen. Geen migratie of configuratiewijziging.
- Uitgerold met `cortexiq-deploy 0.1.117` (back-up `cortexiq-20261209T193824Z.dump` geverifieerd). Versie v0.1.117/7eeb104, `/healthz` en `/ui/` 200, 0 restarts, 0 fouten in de logs. Verfijnen is niet op productie uitgeprobeerd.

## 2026-12-09 — Voorstel voor status `corroborated`
- Nieuw `docs/design-corroborated.md`: de consolidator zet voortaan `corroborated` (geen fact), `confirmed` blijft voor een expliciete bevestiging. Nog geen besluit, geen code gewijzigd.
- Productie (alleen gelezen): 0 bevestigde hypothesen, dus geen datamigratie nodig; ruim 150 staan open.

## 2026-12-09 — Status `corroborated`: de consolidator bevestigt niets meer
- Migratie `00065`: nieuwe hypothesestatus `corroborated`. De consolidator zet die bij sterke steun, voor elke `method`, zonder fact. `confirmed` (en dus een fact) alleen via een expliciete bevestiging. Latere tegenspraak kan een `corroborated` hypothese nog afwijzen.
- Meegenomen in `reflect` (als ondersteund, niet vastgesteld), de limiet voor `inferred`, het dashboard, de MCP-teksten en de README. De namen `..._AUTO_CONFIRM_THRESHOLD` en `hypotheses_auto_confirmed` blijven en tellen nu `corroborated`.
- Getest: `go vet ./...`, `go test` voor `brain`, `webui`, `cmd/cli`, `db`; de integratietests draaien in CI. Het dashboard is niet in de browser bekeken. Nog niet uitgerold.

## 2026-12-09 — v0.1.118 uitgerold
- Release op `7d0e31b` na groene CI: de status `corroborated`. Migratie `00065`.
- Uitgerold met `cortexiq-deploy 0.1.118` (back-up `cortexiq-20261209T194953Z.dump` geverifieerd). Versie v0.1.118/7d0e31b, schema 65, `/healthz` en `/ui/` 200, 0 restarts, 0 fouten in de logs. Het dashboard is niet in de browser bekeken.

## 2026-12-09 — Stille toetsingen in het logboek, confirm-knop alleen waar hij werkt
- Een tegenspraak onder de afwijsdrempel en een door de tegenhanger geblokkeerde onderbouwing krijgen nu een `evidence`-event (status en zekerheid ongewijzigd). Neutrale oordelen bewust niet.
- Dashboard: `confirm` alleen bij `testing` en `corroborated`; bij `proposed` gaf de knop een fout.
- Voor een latere vervaldatum: "stil" moet tellen op betekenisvolle events, niet op elke ronde. Productie: 157 open (101 `inferred`, nooit meer dan 5 per namespace, 26 namespaces; 56 `counter`), 85 ouder dan 30 dagen.
- Getest: `go vet`, `go test` voor `brain` en `webui`; de integratietest draait in CI. Nog niet uitgerold.

## 2026-12-09 — v0.1.119 uitgerold
- Release op `6a91201` na groene CI: stille toetsingen in het logboek en de confirm-knop. Geen migratie.
- Uitgerold met `cortexiq-deploy 0.1.119` (back-up `cortexiq-20261209T203812Z.dump` geverifieerd). Versie v0.1.119/6a91201, `/healthz` en `/ui/` 200, 0 restarts, 0 fouten in de logs.
- Voor de vervaldatum (nog niet gebouwd): over alle open hypothesen, ook `counter`; zwakke tegenspraak telt als activiteit; reden in het logboek. Bij 30 dagen stilte zouden nu 72 van de 157 vervallen (50 `inferred`, 22 `counter`).

## 2026-12-09 — Voorstel voor een vervaldatum op hypothesen
- Nieuw `docs/design-lapse.md`: `proposed` en `testing` krijgen na 30 dagen zonder bewijs de status `lapsed`, nieuw bewijs haalt ze terug. Nog geen besluit, geen code gewijzigd.

## 2026-12-09 — Vervaldatum voor hypothesen gebouwd (nog niet gecommit)
- Volgens `docs/design-lapse.md`: status `lapsed` (migratie `00066`), eigen ronde elke zes uur, terughalen bij nieuw bewijs of met `revive` in het dashboard. Instelling `CORTEXIQ_HYPOTHESIS_LAPSE_DAYS`, standaard uit.
- Getest: `go vet` en `go test ./...` lokaal; dashboard in de browser met testdata. De integratietests draaien alleen in CI en zijn nog niet gedraaid.
- Bij uitrol: `CORTEXIQ_HYPOTHESIS_LAPSE_DAYS` toevoegen aan `docker-compose.prod.yml` op de server en op `30` zetten.

## 2026-12-09 — Aanvullingen op de vervaldatum (nog niet gecommit)
- Dezelfde hypothese komt hooguit twee keer automatisch terug; daarna alleen met `revive`. Geteld uit het logboek, geen extra kolom.
- Het event `revived` legt de aanleidende feiten vast (`detail.trigger_fact_ids`).
- Overzicht: kaart "Waiting for you" telt de `corroborated` hypothesen. Gekozen boven een tweede klok van 90 dagen, omdat die een oordeel weggooit.

## 2026-12-09 — "Alleen nog handmatig" zichtbaar, acceptatietest voor de teller (nog niet gecommit)
- Een vervallen hypothese die twee keer automatisch is teruggekomen, heet in het dashboard `lapsed, manual only` (`manual_revival_only` in de API, geteld uit het logboek).
- Acceptatietest in `docs/design-lapse.md`: op 2027-02-09 minder dan 10 `corroborated`, anders alsnog een tweede klok.
- Lokale tests slagen; label in de browser bekeken met testdata. Integratietests nog niet in CI gedraaid.

## 2026-12-09 — Vervaldatum gepusht, CI groen
- Commit `d324960`. Alle jobs geslaagd, inclusief de integratietests voor vervallen, terughalen en de grens van twee (de derde poging blijft `lapsed`).
- Nog niet uitgerold. Eerst: de vervalronde op een kopie van de productiedatabase draaien en controleren of er ongeveer 72 vervallen; daarbij een twee keer teruggekomen hypothese in het dashboard bekijken.

## 2026-12-09 — Vervalronde proefgedraaid op een kopie van productie
- Code van `d324960`, drempel 30 dagen, op tijdelijke kopieën van de productiedatabase. Productie niet gewijzigd (nog 108 `proposed`, 49 `testing`); kopie en proefprogramma verwijderd.
- Kopie zoals ze is: **71 van de 157 open vervallen** (49 `inferred`, 22 `counter`), elk met reden in het logboek; tweede ronde 0.
- Kopie van 2026-12-09 21:52 UTC: ook 71 stil. Eén minder dan de eerdere 72, omdat één oude hypothese vandaag een event kreeg.
- Op die kopie één namespace op `consolidation.enabled: false` gezet (9 stille hypothesen) en 3 andere stille op `corroborated`: 59 vervallen (71 − 9 − 3), de uitgezette namespace ongewijzigd, "Waiting for you" bleef 3. Op productie staat nu geen namespace met stille hypothesen uit.

## 2026-12-09 — v0.1.120 uitgerold: vervaldatum staat aan op productie
- Release op `dac824b` na groene CI. Op de server `CORTEXIQ_HYPOTHESIS_LAPSE_DAYS=30` in `.env` en de regel in `docker-compose.prod.yml` (back-ups `*.bak-prelapse-20261209T215750Z`).
- Uitgerold met `cortexiq-deploy 0.1.120` (databaseback-up `cortexiq-20261209T215759Z.dump` geverifieerd), schema 66, `/healthz` en `/ui/` 200, 0 restarts, 0 fouten.
- Eerste vervalronde 22:03 UTC: **71 vervallen** (49 `inferred`, 22 `counter`), alle 71 met reden in het logboek. Nog 86 open.

## 2026-12-09 — Het verschil tussen 72 en 71 nagekeken
- Hypothese #43 (`inferred`, `testing`): laatste event daarvoor 2026-11-07, nieuw `evidence`-event op 2026-12-09 21:09 UTC (zekerheid 0,50 → 0,55). Dat valt tussen de telling van 72 (kort na 20:38) en de proef met 71 (21:52).
- In `docs/design-lapse.md` genoteerd hoe de uitzondering voor `corroborated` later op echte data gecontroleerd wordt.

## 2026-12-09 — Verwachte uitkomst bij de controle op `corroborated`
- In `docs/design-lapse.md`: telquery vooraf en de eis dat de ronde precies dat aantal laat vervallen. Query uitgeprobeerd op productie (alleen lezen): 0.

## 2026-12-09 — Namespacepad bij elk antwoord (voor Gaia's leestoegang)
- Elk antwoord van een MCP-tool en elke leesactie op de REST-API heeft nu `namespace` (het pad) naast `namespace_id`. Bronnen en patronen in `reflect` hadden nog helemaal geen `namespace_id`; die is toegevoegd.
- Gedaan op het afgewerkte antwoord, op één plek per kanaal, zodat een nieuwe tool het vanzelf krijgt.

## 2026-12-09 — v0.1.121 uitgerold en leestoegang voor Gaia
- Token `gaia` met scope `ro` toegevoegd aan `CORTEXIQ_API_TOKENS` op de server (back-up `.env.bak-pregaia-*`). De waarde staat nergens in de repo.
- Uitgerold (databaseback-up `cortexiq-20261209T221858Z.dump` geverifieerd), 0 restarts, 0 fouten.
- Met dat token getest: REST en MCP lezen werkt, status en namespacepad komen mee; schrijven, verwijderen en bevestigen geven 403. Bij `reflect` hadden alleen de 3 globale mental models geen namespace: die horen bij geen enkele.
- Hindsight niet aangeraakt.

## 2026-12-10 — Ontwerp voor banken
- `docs/design-banks.md`: voorstel voor een laag boven namespaces. Een bank is een eigen Postgres-database en een token hoort bij precies een bank, omdat namespaces alleen ordenen en elk token alles ziet.
- Niets gebouwd; bedoeld voor na de read-only pilot met Gaia.

## 2026-12-10 — Banken: gebruiker maakt er zelf meerdere aan
- `docs/design-banks.md`: eis toegevoegd dat een gebruiker zelf strikt gescheiden banken aanmaakt (werk, prive), via het dashboard.

## 2026-12-10 — Naamgeving: bank heet memoryspace
- `docs/design-banks.md`: "bank" vervangen door `memoryspace` (code) en "ruimte" (scherm). Reden: duidelijk te onderscheiden van `namespace`; "bank" doet aan geld denken.

## 2026-12-10 — Memoryspaces, stap 1 en 2 gebouwd (branch feat/memoryspaces)
- `cortexiq memoryspace create|list`: elke memoryspace is een eigen database; een token hoort bij precies één (`"memoryspace"` in CORTEXIQ_API_TOKENS, `token new --memoryspace`).
- MCP en REST kiezen op het token een eigen server met een eigen Brain. Onbekende memoryspace: 403, nooit terugvallen op `default`. Providers, modellen, prijzen en metrics alleen voor `default`.
- Wachtrij en consolidatie lopen per memoryspace; een nieuwe wordt binnen 30 s opgepakt zonder herstart.
- Migratie 00067. Alle tests groen tegen Postgres, inclusief een nieuwe scheidingstest (REST en MCP); aanmaken en een uitgestelde write ook met de echte binary geprobeerd.
- Open: back-upscript dekt alleen de hoofddatabase; `delete` en dashboardkeuze nog niet gebouwd. Niet uitgerold.

## 2026-12-10 — Eén MCP-verbinding, meerdere memoryspaces
- Token met `"memoryspaces": [...]` (of `token new --memoryspace a --memoryspace b`); elke MCP-tool krijgt dan het veld `memoryspace`. Reden: bij Hindsight kies je de bank binnen één verbinding.
- Schrijven zonder keuze wordt geweigerd; een memoryspace buiten de lijst ook. Eén aanroep raakt precies één memoryspace.
- Alle tests groen tegen Postgres, inclusief lezen, schrijven en weigeren met zo'n token.

## 2026-12-10 — Back-up en herstel voor memoryspaces
- `backup-prod.sh` maakt naast de hoofddump één bestand per memoryspace (`...memoryspace-<naam>.dump`). `restore-prod.sh` zet ze samen terug, of één memoryspace als je dat bestand noemt.
- Uitgeprobeerd op een tijdelijke Postgres: back-up zonder memoryspaces; met twee; volledig herstel na het verwijderen van een database; herstel van één memoryspace terwijl de rest bleef staan.
- Nog niet op de server: de twee scripts moeten daar bij het uitrollen vervangen worden.

## 2026-12-10 — v0.1.122 uitgerold: memoryspaces
- Release op `a19096a` na groene CI, daarna `cortexiq-deploy 0.1.122` op `strato-vps` (back-up `cortexiq-20261210T004437Z.dump` geverifieerd).
- Versie v0.1.122, schema 67, `/healthz` en `/ui/` 200, 0 restarts, 0 fouten in de logs. De nieuwe back-upscripts staan op de server (via de checkout) en `backup-prod.sh` is daar een keer gedraaid.
- Er is nog geen tweede memoryspace aangemaakt; tokens zijn niet gewijzigd.

## 2026-12-10 — Ontwerp: klanten melden zichzelf aan
- Besluit van Bo: klanten melden zich zelf aan; een memoryspace aanmaken mag geen docker-opdracht vragen.
- Voorstel in `docs/design-signup.md`: tokens in de database, accounts met inloglink per e-mail, zelfbediening in het dashboard, limieten vóór open aanmelden. Niets gebouwd.

## 2026-12-10 — Zelf aanmelden, stap 1: tokens in de database
- Bo koos inloggen met een link per e-mail.
- Nieuw: tabel `api_tokens` (migratie 68, alleen de hash), `internal/auth/store.go`, en `cortexiq token create|list|revoke`. Een token werkt en vervalt zonder herstart.
- Tokens uit de configuratie blijven werken en worden eerst gecontroleerd, zodat een databasestoring de beheerder niet buitensluit. Zonder geconfigureerd token weigert `token create`: authenticatie staat dan uit.
- Getest: alle tests tegen een tijdelijke Postgres geslaagd, plus een draaiende server (aanmaken: 200, na intrekken: 401). Niet uitgerold.

## 2026-12-10 — v0.1.123 uitgerold: tokens in de database
- Release op `76bc1ab` na groene CI, daarna `cortexiq-deploy 0.1.123` op `strato-vps` (back-up `cortexiq-20261210T015946Z.dump` geverifieerd).
- Versie v0.1.123, schema 68, `/healthz` en `/ui/` 200, 0 restarts, 0 fouten in de logs. `cortexiq token list` werkt; er is op productie nog geen token aangemaakt.

## 2026-12-10 — Zelf aanmelden, stap 2: accounts met inloglink
- Bo gaf de afzender op: `cortex@studiovanderheide.nl`, SMTP `studiovanderheide.nl` (poort 465, certificaat gecontroleerd).
- Nieuw: tabellen `accounts`, `login_links`, `sessions` (migratie 69, alleen hashes), `internal/account`, `internal/mailer` (alleen over TLS, standaardbibliotheek), inlogpagina's op `/ui/login`, en `cortexiq account create|list|disable`.
- Elk account krijgt een eigen memoryspace. Een sessie bereikt alleen het dashboard van die memoryspace: geen providers, modellen, prijzen, metrics of MCP.
- Aanmelden staat dicht: alleen de beheerder maakt accounts. De link werkt één keer, 15 minuten, en pas na een klik op de knop (mailscanners openen links). Maximaal 3 links per adres en 10 aanvragen per bezoeker per kwartier.
- Getest: alle tests tegen een tijdelijke Postgres geslaagd (A ziet niets van B of van de beheerder), plus inloggen en uitloggen in de browser. Versturen via de echte mailserver is niet getest. Niet uitgerold.

## 2026-12-10 — v0.1.124 uitgerold: inloggen met een e-maillink
- Release op `35c6156`, daarna `cortexiq-deploy 0.1.124` op `strato-vps` (back-up `cortexiq-20261210T091409Z.dump` geverifieerd).
- Op de server toegevoegd aan `.env` en `docker-compose.prod.yml` (van beide een back-up): `CORTEXIQ_PUBLIC_URL`, `CORTEXIQ_SMTP_*`. Het wachtwoord heeft Bo zelf gezet.
- `CORTEXIQ_PUBLIC_URL` is `https://strato.taile3931a.ts.net:8445`: het dashboard is alleen via het tailnet bereikbaar. Klanten buiten het tailnet kunnen dus nog niet inloggen; openbaar maken is nog niet besloten.
- Gecontroleerd: beide containers op 0.1.124, schema 69, `/ui/login` 200, API zonder inlog 401, publieke `/mcp` 401 zoals voorheen.
- Testaccount `cortex@studiovanderheide.nl` aangemaakt en een link aangevraagd: opgeslagen, geen verzendfout in de logs. Bo bevestigde dat de mail is aangekomen.

## 2026-12-10 — Dashboard openbaar op cortexiq.higaia.nl
- Op verzoek van Bo, zodat klanten buiten het tailnet kunnen inloggen.
- `vhost_nginx.conf` van het domein stuurt nu ook `/ui` en `/api/v1/` naar poort 18101 (back-up van het oude bestand ernaast). `/ui/login/verify` staat niet in het access log, omdat de inloglink in de querystring zit.
- `CORTEXIQ_PUBLIC_URL=https://cortexiq.higaia.nl`; alleen `cortexiq-ui` herstart. Het tailnet-adres blijft werken.
- Van buitenaf gecontroleerd: inlogpagina en bestanden 200; API zonder inlog, met fout token of verzonnen cookie 401; `/metrics`, `/healthz`, `/readyz` 404; cross-site POST 403; `/mcp` en OAuth-metadata als voorheen.
- Vooraf gecontroleerd: alle API-tokens uit `.env` zijn 43 tekens of langer.
- Bo bevestigde dat inloggen met een e-maillink via https://cortexiq.higaia.nl werkt.

## 2026-12-10 — Zelf aanmelden, stap 3: eigen tokens en memoryspaces
- Nieuwe pagina `/ui/account` (alleen met een inlogsessie, niet met een token): tokens maken en intrekken, memoryspaces maken en in het dashboard openen. Na het maken staan het token, het `claude mcp add`-commando en de MCP-JSON eenmalig op het scherm.
- Migratie 70: tabel `account_memoryspaces` en kolom `api_tokens.account_id`. De database weigert een account-token voor `default`.
- Vaste grenzen: 3 memoryspaces en 10 actieve tokens per account. Limieten op LLM-verbruik zijn stap 4.
- `account disable` trekt nu ook de tokens van het account in.
- Getest: alle tests tegen een tijdelijke Postgres geslaagd (A kan niet bij memoryspaces of tokens van B), de pagina in de browser (ook mobiel formaat) en een MCP-verbinding met een account-token. Niet uitgerold.

## 2026-12-10 — v0.1.125 uitgerold: eigen tokens en memoryspaces
- Release op `ba401e2` na groene CI, daarna `cortexiq-deploy 0.1.125` (back-up `cortexiq-20261210T100108Z.dump` geverifieerd).
- Gecontroleerd: beide containers op 0.1.125, schema 70, het bestaande account heeft zijn memoryspace in `account_memoryspaces`, geen fouten in de logs. Van buitenaf: `/ui/account` zonder sessie stuurt naar de inlogpagina, API en `/mcp` zonder token 401, `/metrics` 404.
- Bo bevestigde dat een token maken en gebruiken op productie werkt.

## 2026-12-10 — Zelf aanmelden, stap 4: limieten per account
- Bo akkoord met 1000 herinneringen en 200 LLM-aanroepen per dag per account (eerste schatting, niet op gemeten verbruik).
- Migratie 71: `account_memoryspaces.memories` en tabel `account_llm_usage`.
- Elke LLM-aanroep van een klant-memoryspace gaat langs één controle in `reasoner.OpenAI`; elke nieuwe herinnering langs `brain.SetWriteGate`. Een geweigerde consolidatie wordt later opnieuw geprobeerd.
- De accountpagina toont het verbruik.
- Getest: alle tests tegen een tijdelijke Postgres geslaagd (A over de limiet krijgt 429, B en de beheerder niet). Het verbruiksblok is niet in een browser bekeken. Niet uitgerold.

## 2026-12-10 — v0.1.126 uitgerold: limieten per account
- Release op `5d1c4d5` na groene CI, daarna `cortexiq-deploy 0.1.126` (back-up `cortexiq-20261210T104056Z.dump` geverifieerd).
- Gecontroleerd: beide containers op 0.1.126, schema 71, de memoryspace van het bestaande account opent zonder fouten, publieke pagina's en toegangscontrole als voorheen.

## 2026-12-10 — Zelf aanmelden, stap 5: aanmelden achter een schakelaar
- Nieuwe instelling `CORTEXIQ_SIGNUP_OPEN` (standaard `false`), migratie 72 (`signup_links`).
- Staat hij aan, dan stuurt het inlogformulier een onbekend adres een aanmeldlink. Account en database ontstaan pas bij gebruik van die link. Een uitgeschakeld account kan zich niet opnieuw aanmelden.
- Getest: alle tests tegen een tijdelijke Postgres geslaagd, ook dat een aanmeldlink niets doet als de schakelaar weer uit staat. Lokaal in de browser aangemeld; de accountpagina met verbruiksblok klopt. Niet uitgerold; op de server blijft de schakelaar uit.
- Open: geen grens op het totaal aantal accounts; voorwaarden en privacyverklaring ontbreken nog.

## 2026-12-10 — v0.1.127 uitgerold: aanmelden gebouwd, schakelaar uit
- Release op `a09a693` na groene CI, daarna `cortexiq-deploy 0.1.127` (back-up `cortexiq-20261210T115842Z.dump` geverifieerd).
- Gecontroleerd: beide containers op 0.1.127, schema 72, geen fouten in de logs, inlogpagina zonder aanmeldtekst, toegangscontrole als voorheen. `CORTEXIQ_SIGNUP_OPEN` staat niet in de configuratie van de server.
- Aanzetten vraagt de variabele in `/opt/cortexiq/.env` én een regel in de compose-file op de server.

## 2026-12-10 — Zelf aanmelden, stap 7: account verwijderen
- Klant: knop op `/ui/account`, bevestigen met het eigen e-mailadres. Beheerder: `cortexiq account delete --yes <e-mail>`.
- Eerst wordt het account uitgeschakeld, dan worden de databases gedropt en de rijen verwijderd. Mislukt het halverwege, dan maakt de beheerdersopdracht het af.
- Achtergrondprocessen stoppen voor een verwijderde memoryspace (binnen 30 s in het andere proces).
- Getest: alle tests tegen een tijdelijke Postgres geslaagd; lokaal in de browser een testaccount verwijderd. Niet uitgerold.
- Open: back-ups bevatten verwijderde gegevens tot ze opgeruimd worden, en back-ups ontstaan nu alleen bij een uitrol.

## 2026-12-10 — v0.1.128 uitgerold: account verwijderen
- Release op `df9ea3d` na groene CI, daarna `cortexiq-deploy 0.1.128` (back-up `cortexiq-20261210T121924Z.dump` geverifieerd).
- Gecontroleerd: beide containers op 0.1.128, schema 72, account en memoryspace nog aanwezig, geen fouten in de logs, verwijderen zonder inloggen wordt geweigerd. Op productie is niets verwijderd.

## 2026-12-10 — Dagelijkse back-up bleek al te bestaan
- Correctie op de vorige twee items: back-ups ontstaan niet alleen bij een uitrol. Op de server draait `cortexiq-backup.timer` dagelijks om 03:30 (ingeschakeld, laatste nachtelijke runs geslaagd).
- Niets geïnstalleerd. Eén run via systemd gestart: geslaagd, hoofddatabase en memoryspace allebei in de back-up (`cortexiq-20261210T133754Z`).
- Verwijderde gegevens verdwijnen daarmee na ongeveer 8 dagen uit de back-ups. `docs/design-signup.md` aangepast.
- Open: de oude `pre-*.dump`-bestanden van 8 en 9 november (783 MB) vallen buiten het opruimpatroon en blijven staan. Ze zijn van vóór de accounts.

## 2026-12-10 — Overzichtspagina na het inloggen
- Na inloggen komt de klant op `/ui/spaces`: verbruik (herinneringen, AI-aanroepen vandaag, ruimtes, tokens) en per memoryspace de vijf nieuwste geldige feiten. "Open" gaat naar het bestaande dashboard van die ruimte.
- Op dezelfde pagina ruimtes aanmaken, hernoemen en verwijderen. Verwijderen vraagt de naam in te typen en neemt de database en de tokens van die ruimte mee. De laatste ruimte kan niet weg; was het de ruimte die bij inloggen opent, dan neemt een andere die plaats in.
- `/ui/account` houdt alleen tokens en account verwijderen. De zijbalk van het dashboard linkt als "Spaces" naar het overzicht.
- De memoryspace `default` van de beheerder staat er niet op.
- Getest: alle tests tegen een tijdelijke Postgres geslaagd; lokaal in de browser ingelogd, een ruimte aangemaakt en verwijderd, een ruimte geopend. Niet uitgerold.

## 2026-12-10 — v0.1.129 uitgerold: overzichtspagina
- Release op `32008a9` na groene CI, daarna `cortexiq-deploy 0.1.129` (back-up `cortexiq-20261210T135628Z.dump` geverifieerd).
- Gecontroleerd: beide containers op 0.1.129, healthz 200, account en memoryspace nog aanwezig, geen fouten in de logs, `/ui/spaces` en ruimte verwijderen zonder inloggen sturen door naar inloggen.

## 2026-12-10 — Websiteteksten
- `docs/website-copy.md`: concept voor de homepage, korte promoteksten en titel/meta-omschrijving, in het Nederlands.
- Alleen claims die uit de code en documentatie volgen. Niets over prijs, AVG of serverlocatie; Claude.ai en ChatGPT niet genoemd omdat OAuth per account ontbreekt.

## 2026-12-10 — Websiteteksten in het Engels
- `docs/website-copy.en.md`: Engelse versie van `docs/website-copy.md`, met dezelfde claims.

## 2026-12-11 — Notitie: lessen uit memhole
- `docs/note-memhole-lessons.md`: onderzoeksnotitie na lezen van README, REFERENCE en BENCHMARKS van nanafy/memhole (broncode niet gelezen). Hybride zoeken, RRF en reranker staan al in CortexIQ; de echte gaten zijn `depth: deep` bij recall, een `zoom`-tool en een exacte-id-opzoeking.
- Niets besloten, geen code gewijzigd. Licentie van memhole is PolyForm Noncommercial: alleen ideeën, geen code overnemen.

## 2026-12-11 — recall: depth=deep
- `recall` kreeg een optionele parameter `depth` (`normal` standaard, `deep`). Bij `deep` haalt de server 3x `limit` kandidaten op (maximaal 100, het plafond in `Brain.recall`) en voegt een tweede tekstblok toe met instructies voor de volgende ronde: herformuleren met termen uit de hits, alle kandidaten verzamelen voor het oordeel, stoppen als een ronde niets nieuws geeft, antwoorden met id, datum en citaat. Het eerste blok blijft de gewone JSON-lijst.
- Een onbekende waarde (bijvoorbeeld `deeper`) geeft een fout in plaats van een stille terugval, anders lijkt een ondiep antwoord een grondig antwoord.
- Bestanden: `cmd/cli/mcp_recall_deep.go` (parse en limiet), `cmd/cli/mcp_tools_memory.go` (parameter en tweede blok), `cmd/cli/mcp_prompts.tmpl` (`recall_depth`, `recall_deep_followup`), `cmd/cli/mcp_recall_deep_test.go`. `go test ./cmd/cli ./internal/brain` groen.
- Nog niet gemeten: of `deep` op LongMemEval (multi-session, temporeel) meer vragen goed beantwoordt dan zonder. Dat is het criterium uit `docs/note-memhole-lessons.md`; zonder winst vervalt het. Niet uitgerold, geen versie gebumpt.

## 2026-12-11 — zoom: een recall-hit openen met omgeving
- Nieuwe read-only MCP-tool `zoom` (`episode_id` of `fact_id`, precies een van beide, omdat de twee id-reeksen overlappen; `namespaces`; `window`, standaard 3, maximaal 10). Een episode komt volledig terug met de episodes ervoor en erna (oudste eerst, tekst bij 1500 tekens afgekapt) en de levende facts die ernaar verwijzen. Een fact komt volledig terug met zijn bronepisodes uit `fact_sources`; een vervangen fact blijft zichtbaar met `valid_until`.
- Autorisatie: de hit moet in een van de opgegeven namespaces staan. Anders is het antwoord "niet gevonden", hetzelfde als bij een id dat niet bestaat, zodat zoom niet kan worden gebruikt om een andere namespace af te tasten. Verwijderde episodes en facts bestaan niet voor zoom.
- Bewuste beperking: episodes hebben geen sessie- of volgordekolom. "Eromheen" is daarom dezelfde namespace op `occurred_at` en dan `id`, en het antwoord zegt dat zelf in het veld `basis`. Twee schrijvers in een namespace lopen door elkaar. Een `session_key` is de vervolgstap als dat te rommelig blijkt; niet gebouwd.
- Bestanden: `internal/brain/zoom.go`, `cmd/cli/mcp_tools_memory.go` (tool), `cmd/cli/mcp_prompts.tmpl` (`zoom_*`, verwijzing in `recall_deep_followup` en de beslisboom), `cmd/cli/mcp.go` (`zoom` op de read-only lijst); tests `internal/brain/zoom_test.go`, `zoom_integration_test.go`, `cmd/cli/mcp_recall_deep_test.go`, `mcp_readonly_test.go`.
- Gevalideerd: `go test ./... -count=1` met `CORTEXIQ_TEST_DSN` tegen een tijdelijke Postgres (image `cortexiq-postgres:ci`, daarna verwijderd): alles groen, inclusief de twee integratietests voor volgorde, randen, vreemde namespace, ontbrekend id, bronnen en verwijderde episodes. Niet gedaan: een echte MCP-aanroep tegen een draaiende server, en niet uitgerold.

## 2026-12-11 — recall: match=exact
- `recall` kreeg een optionele parameter `match` (`semantic` standaard, `exact`). Bij `exact` wordt de hele query als een letterlijke, hoofdletteronafhankelijke substring gezocht in facts en episodes, nieuwste eerst, zonder embedding, fusie, rerank, MMR of boosts. De BM25-arm kan dit niet: die haalt leestekens weg (`file.ts:127` wordt `file ts 127`) en matcht op een van de termen, dus elke tekst met "file" of "127" kwam mee.
- Gekozen: `strpos(lower(content), lower($q))` in plaats van LIKE, zodat `%` en `_` geen jokertekens zijn. De querytekst wordt niet op tijdsuitdrukkingen gelezen (het is een id, geen vraag); `from`/`to`, `as_of`, `known_*`, `tags` en `types` blijven werken. Failures en goals hebben geen letterlijke arm en geven `ErrExactTypes`. Minimaal 2 tekens. `match=exact` met `depth=deep` is een fout, want er valt niets te herformuleren.
- Tegenwicht: geen index, dus een scan binnen de opgegeven namespaces. Voorgestelde oplossing als dat gaat opvallen: een pg_trgm GIN-index op `lower(content)` (extensie en migratie, niet gebouwd). Ook niet gedaan: git-geschiedenis erbij, zoals memhole doet; dat hoort niet in een server.
- Refactor: de drie tijdvenstercontroles uit `recall()` staan nu in `validateRecallWindows` en worden door beide paden gebruikt.
- Bestanden: `internal/brain/recall_exact.go`, `recall_trace.go` (`RecallOptions.Exact`), `recall.go`, `internal/queries/recall.sql.tmpl` en `queries.go` (`RecallEpisodesExact`, `RecallFactsExact`), `cmd/cli/mcp_tools_memory.go`, `mcp_recall_deep.go` (`parseRecallMatch`), `mcp_prompts.tmpl` (`recall_match`, beslisboom); tests `internal/brain/recall_exact_integration_test.go`, `cmd/cli/mcp_recall_deep_test.go`.
- Gevalideerd: `go test ./... -count=1` met `CORTEXIQ_TEST_DSN` tegen een tijdelijke Postgres (daarna verwijderd): alles groen. De integratietest bewijst dat een lokaas dat alleen de woorden deelt niet meekomt, dat hoofdletters niet uitmaken, dat `_%` geen jokerteken is, en dat volgorde, types, tags, tijdvenster, limiet en vreemde namespace kloppen. Niet gedaan: een echte MCP-aanroep tegen een draaiende server, en niet uitgerold.

## 2026-12-11 — CI rood door testdata van zoom en match=exact
- CI op `75c3d5a` (zoom) en `d4a6e44` (match=exact) faalde in de stap "Coverage (must not drop)" op `TestGlobalMentalModelReadsAllNamespaces`; de stap "Test" ervoor was groen. Die stap draait dezelfde database een tweede keer, dus de tweede run ziet de rijen van de eerste.
- Oorzaak: de test bouwt een globaal mental model uit de top 20 van alle namespaces met de vraag "What do we know about zebraqq?". Mijn nieuwe integratietests schreven zeven episodes met het woord "about" (en eerder "We", "kafka", "migration") in die gedeelde database; die deelden woorden met de vraag en duwden het zebraqq-feit onder de limiet. Lokaal gereproduceerd met twee runs op een vers gemaakte database; zonder mijn twee testbestanden bleef het groen. Dit is een fout in mijn testdata, niet in `zoom` of `match=exact`.
- Gerepareerd: de teksten in `internal/brain/zoom_integration_test.go` en `recall_exact_integration_test.go` delen geen woorden meer met die vraag (onderscheidende woorden als "Zoomprobe", "Exactprobe", "ledgerx"). Vier runs achter elkaar en de CI-volgorde (`go test ./...` en daarna `-covermode=count`) zijn lokaal groen; coverage 50,9% tegen een drempel van 43,5%.
- Open punt, niet opgelost: `TestGlobalMentalModelReadsAllNamespaces` blijft kwetsbaar. Hij leest een gedeelde database die tussen runs groeit en slaagt alleen zolang minder dan 20 rijen hoger scoren dan zijn eigen feit. Een eigen schone database of een filter op zijn eigen namespaces zou dat structureel oplossen; dat is een wijziging aan een bestaande test en niet gedaan.

## 2026-12-12 — Notitie memhole bijgewerkt na codecheck
- `docs/note-memhole-lessons.md` herlezen tegen de code. Correcties: secret-redactie op schrijftijd bestaat al (`write_filter.go`, `classifyWrite` vóór de embedding, `noise.Redact`; default `off`, productie `warn` + redact), dus het eerdere "nothing enforces it" was fout. Purge cascadet al correct (`purge.go`: alleen-afhankelijke facts, `embedding_cache` op tekst, mental models, één transactie). `list_patterns` dekt repeats níét: patterns zijn fact-regelmatigheden (`storePattern`), repeats zijn herhaalde gebruikersverzoeken.
- Nieuw in de notitie: transcript auto-capture via hooks als grootste resterende gat (SessionStart/Stop/PreCompact in `integrations/`, idempotent via `external_key`; `session_key`-migratie als vervolg), en passage-scoring in de rerank als goedkope proef (eerst episodelengtes meten).
- Alleen docs gewijzigd, geen code, geen versie gebumpt.

## 2026-12-12 — Ontwerp: transcript-capture via hooks
- `docs/design-hooks.md`: strategie voor Claude Code-/Codex-hooks. Kernkeuze: de hook stuurt niets zelf maar triggert een detached sweep die het transcriptbestand (`transcript_path`) leest; offset pas na server-ack, idempotent via `external_key`. Servercontract bestaat al (`external_key`/`external_refs`/`tags`, write-filter, social filter); Hermes `_store` gooit de session-id nu weg en is fase 0.
- Namespace-regel: expliciete config wint, anders afleiden uit git-root (`/capture/<agent>/<repo>`), nooit stil naar `/`. Hooks altijd fail-open (exit 0, timeout, één waarschuwing in log). Tool-output en subagent-verkeer worden nooit opgeslagen — CortexIQ heeft geen out-of-search laag zoals memhole.
- Open productvraag in het doc: assistant-tekst standaard mee-capturen of niet (voorstel: flag, default uit, pas na meting aan).
- Alleen docs gewijzigd, geen code, geen versie gebumpt, niet gecommit.

## 2026-12-12 — v0.1.130 uitgerold
- Release op `f51af91` na groene CI en een groene Release-workflow (binaries, postgres-image, app-image), daarna `cortexiq-deploy 0.1.130` op `strato-vps`. Back-up `/opt/cortexiq/backups/cortexiq-20261212T010719Z.dump` (geverifieerd); vorige versie 0.1.129. Inhoud: `recall` met `depth=deep` en `match=exact`, tool `zoom`. Geen migratie (schema nog 72) en geen nieuwe omgevingsvariabele.
- Gecontroleerd: `/cortexiq version` geeft v0.1.130/f51af91, containers up (postgres en ollama niet herstart), `/healthz` en `/readyz` 200 op de UI-poort 18101, `/ui/` 200, 0 errors/panics in de eerste 5 minuten, en de draaiende binary bevat de nieuwe teksten en foutmeldingen.
- Niet gecontroleerd: een echte MCP-aanroep van `zoom`, `depth=deep` of `match=exact` tegen productie. Mijn eigen MCP-verbinding toonde nog het schema van voor de uitrol, dus dat vraagt een nieuwe verbinding. Ook de LongMemEval-meting van `depth=deep` staat nog open.
- Let op: healthz staat op de UI-poort (18101), niet op de MCP-poort (18100, geeft 404).

## 2026-12-12 — write filter standaard aan, design-hooks.md herzien
- Findings: de code-default van `CORTEXIQ_WRITE_FILTER` was `off` en van `..._REDACT_SECRETS` `false`; prod draaide al `warn` + redact via `/opt/cortexiq/.env` (gelezen in de draaiende container), maar een nieuwe installatie zou secrets ongeblankt opslaan. `docs/design-hooks.md` beweerde dat capture dit filter gratis erft.
- Conclusions: de defaults zijn nu `warn` en `true`. `warn` en niet `strict`, omdat een geweigerde turn een gat in het geheugen geeft en `warn` met redact de turn bewaart zonder het secret. Het filter blijft een patroonfilter: het ontwerp noemt het een voorwaarde die de sweep controleert, naast eigen blanking in de sweep.
- Actions: `internal/config/config.go` (twee defaults en commentaar), `.env.example`, `docs/STATUS.md` (regel `CORTEXIQ_WRITE_FILTER`). De library-default in `brain.go` (`WriteFilterOff`) blijft, zodat tests zonder config niet veranderen. Prod hoeft niets: effectief al `warn`/`true`. `docs/design-hooks.md`: filter als voorwaarde, replay met `Supersedes` bij gewijzigde content, namespace-slug en schrijfrechten, Go-subcommand in plaats van een script, transcriptformaat als niet-contract met fixture-test, consolidatie-vraag, en een aanbeveling voor assistenttekst (nog open). Nog niet uitgerold; geldt voor het volgende release. Build en config-tests: zie commit.

## 2026-12-12 — assistenttekst bij capture standaard aan (ontwerp)
- Findings: de enige open vraag in `docs/design-hooks.md` was of assistenttekst standaard wordt opgeslagen.
- Conclusions: aan. De globale regel van de eigenaar staat user- en assistant-turns toe (geen tool-output), en de besluiten staan in de antwoorden; een episode met alleen de vraag mist het antwoord. Terug naar user-only kan na de meting van fase 1, niet eerder.
- Actions: alleen `docs/design-hooks.md` (sectie "Decision: assistant text is captured by default"); geen code, ontwerp is nog niet gebouwd.

## 2026-12-12 — fase 0: Hermes-capture naar het datacontract
- Findings: `_store` in `integrations/hermes` stuurde alleen {content, namespace, importance} en gooide sessie en bron weg ("daar is nog geen veld voor"), terwijl `/api/v1/remember` `tags`, `external_key` en `external_refs` al accepteert.
- Conclusions: de server hoefde niet te veranderen. De key is `hermes:<sessie>:<sha256(bron+inhoud)[:24]>`, dus een herhaalde POST is een no-op en een gewijzigde turn is een nieuwe key in plaats van een conflict (geen `Supersedes`). Sessie-id wordt gezuiverd (geen whitespace, max 80) omdat de server dat afdwingt. Tags: `capture`,`hermes` voor turns; de memory-spiegel krijgt `hermes`,`builtin-memory` omdat het een expliciete write is. HTTP 409 telt als bevestigd. Importance blijft 0.5: een andere waarde veranderde bestaand gedrag buiten fase 0.
- Actions: `integrations/hermes/src/cortexiq_hermes/__init__.py` (`_capture_key/_refs/_tags`, `_store`), nieuw `integrations/hermes/tests/test_capture_contract.py` (10 tests, host gestubd, `py -I -m unittest discover -s integrations/hermes/tests`), nieuw `internal/brain/hermes_capture_contract_test.go`, README en ontwerp bijgewerkt. Python-tests 10/10, `go test ./internal/brain` twee keer achter elkaar op dezelfde database groen. Niet gedaan: de vier geïnstalleerde plugin-kopieën bijwerken en een echte Hermes-sessie draaien; dat wacht op akkoord.

## 2026-12-12 — fase 0 uitgerold naar de vier Hermes-plugin-kopieën op de server
- Findings: de kopieën in `/home/hermes/.hermes/plugins/cortexiq` en de profielen programmer, designer en onderzoeker waren identiek (sha `324eab7d`) maar liepen voor op de repo: robuustheidswerk van 2026-11-20 (echte health-check, tellers, `cache/cortexiq-status.json`, begrensde waarschuwingen) staat alleen op de server. Overschrijven met de repo-versie had dat weggehaald.
- Conclusions: drie-weg merge (basis = repo vóór fase 0, ours = servercopy, theirs = repo nu) in plaats van kopiëren: 0 conflicten. Eén servervariant-aanpassing: een HTTP 409 telt daar als `capture_ok`, omdat de servercopy tellers heeft. De test gebruikt nu `getattr(p, "_ingest_warned", False)` zodat hij op beide varianten geldt.
- Actions: vooraf de hash van elke kopie gecontroleerd, back-up `__init__.py.bak-pre-contract-20261212` naast elk bestand, nieuw bestand geïnstalleerd (sha `bcce2786`), syntax gecontroleerd en de 10 contracttests met de eigen Python van de server groen. `internal/…/test_capture_contract.py` bijgewerkt. NIET gedaan: hermes-gateway en -dashboard herstarten (draaiende processen gebruiken de oude code tot dan) en `sync/bo-sync/plugins/cortexiq` (de bron voor `hermes profile update`, een git-repo die een commit en push naar `Bojanni050/hermes-sync` nodig heeft).
- Open: de repo mist de robuustheidscode van de server; die zou terug moeten naar `integrations/hermes` zodat de twee niet blijven divergeren.

## 2026-12-12 — Cline als connect-client + Cline-sectie in ontwerp hooks
- `AppCline` in `internal/clients`: `cortexiq connect --app cline` schrijft `cline_mcp_settings.json` (`~/.cline/data/settings`, override `CLINE_MCP_SETTINGS_PATH`) met `type: streamableHttp`, `autoApprove`/`alwaysAllow` leeg; waar de `cline`-CLI aanwezig is, stuurt connect die (`mcp add/remove`) omdat de CLI weet welk settingsbestand de draaiende Cline leest (IDE-extensie = globalStorage, bestandpad bereikt dat niet). `Parse` meldt de clientlijst nu dynamisch uit `All()`.
- Bewust niet geclaimd: Cline's env-expansiesyntax in headers is ongeverifieerd; `HeaderValue` valt terug op `${NAME}` en een test pint die fallback vast. Capture voor Cline blijft ontworpen, niet gebouwd: sweep via SDK-plugin (`afterRun`), transcript is herschreven JSON onder `~/.cline/data/sessions/<id>/<id>.messages.json`, cursor = laatste message-id, namespace uit `workspaceInfo`. Eerste stap is een plugin-probe (laden zonder hub, contextvorm, falende hook).
- Bestanden: `internal/clients/clients.go` (+tests), `cmd/cli/connect.go` (`mergeServerFile`/`removeServerFile`/`runClientAdd`/`clineConfigPath`), `cmd/cli/main.go` (usage-teksten), `docs/design-hooks.md` (sectie Cline), dit log. `gofmt` schoon, `go vet ./internal/clients ./cmd/cli` schoon, `go test ./internal/clients ./cmd/cli` groen. Niet gedaan: live tegen een echte Cline proberen, geen versie gebumpt, niet gecommit.

## 2026-12-12 — Cline plugin-probe: laden, context en faalgedrag bevestigd
- Findings: met een minimale lokale hook-plugin (`%USERPROFILE%\cline-probe`, `cline` CLI 3.0.76 geïnstalleerd) op echte headless runs. (a) File-based plugin laadt zonder hub: `cline plugin install <pad>` kopieert naar `~/.cline/plugins/_installed/local/<naam>-<hash>/` en vuurt in de eerstvolgende CLI-sessie. (b) Hook-context is alleen `snapshot` (agentId, conversationId, parentAgentId, runId, …); geen cwd/workspace/transcriptpad, en `conversationId`/`agentId` komen op schijf nergens voor — de sessiemap heet `<epoch>_<rand>` en is een andere id-ruimte. De sweep kan dus niet vanaf de hook naar "deze sessie" wijzen; hij moet de nieuwste sessiedirs scannen op `ended_at` en namespace afleiden uit `<id>.json` (`cwd`/`workspace_root`). (c) Fail-open bevestigd: een `afterRun` die altijd gooide gaf één status-notice en de run eindigde `completed` (exit 0).
- Conclusions: de Cline-mapping in `docs/design-hooks.md` vervangen door deze meting; capture blijft fase 2 (na Claude Code), nu bewezen in plaats van aangenomen. `beforeModel`-payload bevat host-objecten (sandbox-warning), dus alleen `beforeRun`/`afterRun` loggen.
- Actions: probe geïnstalleerd gelaten onder eigen naam; gooiende variant verwijderd; twee mislukte testruns bleken model/config in de weg te zitten (`gpt-6.3-astra` niet ondersteund bij dit Codex-account, `hungerg-free` deprecated) — de geslaagde run gebruikte `opencode-go/step-5`. Alleen docs gewijzigd; geen code, geen versie gebumpt, niet gecommit.

## 2026-12-12 — Hermes herstart voor de nieuwe plugin-kopieën
- Actions: `hermes-gateway.service` en `hermes-dashboard.service` (user-units van `hermes` op strato-vps) herstart om 02:33; beide active/running. Geen CortexIQ-fouten in de logs sinds de herstart. De geïnstalleerde plugin importeert tegen de echte host (`agent.memory_provider`) en levert de verwachte key, refs en tags.
- Niet gezien: een echte capture met het nieuwe formaat (0 episodes met `external_key` `hermes:%`); de plugin laadt per sessie, dus dat komt bij de eerstvolgende Hermes-turn. Controle: `select count(*) from episodes where external_key like 'hermes:%'`.
- Los hiervan staan in de Hermes-logs MCP-OAuth-fouten voor gtm, analytics en google-ads (token refresh 401, niet-interactief); die hebben niets met deze wijziging te maken.

## 2026-12-12 — sync-repo hermes-sync bijgewerkt
- Findings: `plugins/cortexiq` in `Bojanni050/hermes-sync` (private) was nog de versie van 2026-11-22: zonder het background-process-filter van 2026-12-07 en zonder het capture-contract. Een `hermes profile update` had de vier bijgewerkte kopieën dus kunnen terugzetten.
- Actions: schone kloon, alleen `plugins/cortexiq/__init__.py` vervangen door de versie die op de server draait, commit `9c483d7` op `main` gepusht. Blob op GitHub, de werkkopie van `/home/hermes/sync/bo-sync` (fast-forward) en de vier geïnstalleerde kopieën hebben nu dezelfde sha (`bcce2786`). README en `plugin.yaml` in de sync-repo ongemoeid.
- Open: `integrations/hermes` in deze repo mist nog de robuustheidscode (health-check, tellers, statusbestand) die in sync-repo en server zit; twee bronnen voor dezelfde plugin blijft een risico. Niet beslist welke de bron wordt.

## 2026-12-12 — plugin-bron samengevoegd in integrations/hermes
- Findings: twee bronnen voor één plugin. `integrations/hermes` had het capture-contract en het background-process-filter, de server en hermes-sync hadden de robuustheidscode van 2026-11-20 (health-check, tellers, statusbestand). Een van de twee bijwerken liet de ander achter.
- Conclusions: `integrations/hermes` wordt de bron. Het bestand dat al op de server en in hermes-sync draait (sha `bcce2786`) is een superset van de repo-versie, dus het is letterlijk overgenomen: dan zijn de drie plekken byte-gelijk en hoeft er niets opnieuw uitgerold te worden. De README-merge schrapte per ongeluk de alinea over het process-notice-filter (de server-README is ouder); die heb ik teruggezet en alleen toegevoegd wat ontbrak.
- Actions: `integrations/hermes/src/cortexiq_hermes/__init__.py` (= server/hermes-sync), nieuw `integrations/hermes/plugin.yaml` (van de server), README met twee nieuwe secties (gezondheid/tellers/statusbestand en "Eén bron, drie plekken" met hash-controle). 10 contracttests groen, `py_compile` ok. Geen uitrol nodig: de drie plekken waren al gelijk. Niet gedaan: een automatische controle dat de drie plekken gelijk blijven; nu een handmatige `sha256sum`.

## 2026-12-12 — fase 1: de Claude Code-archiefproef naar Go (`cortexiq hook`)
- Findings: er draaide al sinds 2026-12-07 een node-Stop-hook (`~/.claude/hooks/cortexiq-archive.js`, ~170 episodes in `/archief/claude-code/*`). Fase 1 bouwen volgens het ontwerp had dubbel werk en dubbele episodes opgeleverd; de gebruiker koos voor het omzetten van de proef.
- Conclusions: formaat, sleutels (`cc:<sessie>:<uuid>:<deel>`), namespace, tags, state (`sha1(content)`) en de map `~/.claude/cortexiq-archive/` zijn identiek gehouden, zodat de lopende proef naadloos overgaat. De drie lookaround-regels van de redactie (RE2 kent ze niet) zijn in code nagebouwd. `hook` slaat de server-bootstrap over (`skipBootstrap`): een hook draait op een laptop zonder database.
- Actions: nieuw `internal/capture` (`redact.go`, `transcript.go`, `episodes.go`, `config.go`, `sweep.go` + tests), `cmd/cli/hook.go`, `hook_install.go`, `hook_detach_{windows,other}.go`, `hook_test.go`, `cmd/cli/main.go` (alleen het `hook`-commando + `skipBootstrap`), `docs/design-hooks.md` (sectie "Phase 1 as built"). Geverifieerd: paritycheck tegen de node-hook op drie echte transcripten (99 episodes, 0 verschillen); end-to-end met een lokale nepserver (31 episodes, tweede run 0, kapotte stdin exit 0, server weg → fout in log); installer alleen tegen tijdelijke bestanden getest; `go vet ./...` en de pakkettests groen. Niet gedaan: `hook install` op de echte `~/.claude/settings.json`, volledige suite op Postgres, commit.

## 2026-12-12 — hooklog gecontroleerd, zes dubbele archief-episodes verwijderd
- Findings: `~/.claude/cortexiq-archive/log.txt` (202 regels) bevat geen fouten; na de install van de Go-hook (02:35Z) staan er nog twee sweeps, en de state van de sessie is bijgewerkt. Op de archiefserver (via `CORTEXIQ_API_URL` uit de Hermes-`.env`, niet de MCP-verbinding van de sessie) stonden 181 episodes in `/archief/claude-code` waarvan zes paren met identieke inhoud en `occurred_at` (1658/1680, 1659/1681, 1660/1682, 1662/1683, 1663/1684, 1672/1685), allemaal van 2026-12-07 en geschreven om 19:35Z, de sweep met `opgeslagen=8` van de eerste node-proef.
- Conclusions: de dubbelen komen uit de node-proef, niet uit de Go-hook. Oorzaak is een aanname (herhaalde sweep zonder dedupsleutel); `external_key` is niet via de lijst-API te zien. Ik heb alleen de jongste van elk paar verwijderd, na controle van inhoud, `occurred_at`, namespace en `created_at`.
- Actions: `DELETE /api/v1/episodes/1680..1685` (purge, op uitdrukkelijk verzoek van Bo). Achteraf: 176 episodes, de zes oorspronkelijken aanwezig, 0 inhoudsduplicaten. Geen code of config gewijzigd. Niet gedaan: de Go-hook apart getest met een herhaalde sweep.

## 2026-12-12 — Go-hook getest met herhaalde sweeps
- Findings: de duplicaten uit de node-proef lieten open of de Go-hook bij herhaling dubbel stuurt. De pakkettests (`TestSweepSendsOnceAndOnlyChanges`) dekken dat met een nepposter; niet getest was de echte binary (`~/.claude/cortexiq-archive/cortexiq.exe`, build 938ef6f) end-to-end.
- Conclusions: herhaald sweepen stuurt niets dubbel. Op een tijdelijke archiefmap (`CORTEXIQ_ARCHIVE_HOME`) en een lokale nepserver (node, poort 18765, geen productie): 3 turns → 3 posts; drie herhalingen → nog 3; vierde turn erbij → 4; herhaling → 4; `hook run` met een nieuwe turn → exact 1 extra. Met gewiste state stuurt hij alles opnieuw (8 posts, 4 unieke sleutels): dan dedupt alleen de server via de unieke index op `external_key`, de hook zelf niet. Een `hook run` met stdin via PowerShell-pipe (`$json | exe`) deed niets en logde niets; via `cmd /c exe < bestand` werkt dezelfde payload meteen en detached (terugkeer in 40 ms, exit 0). Oorzaak van het PowerShell-verschil niet vastgesteld; echte Claude Code-aanroepen werken wel (log 02:47Z na de install).
- Actions: geen code of config gewijzigd; testbestanden alleen in de scratchpad. Open: `ParseHookInput` negeert een onleesbare payload zonder logregel, dus een stille fout is dan niet te zien.

## 2026-12-12 — hook logt een onleesbare payload
- Findings: `hook run` met een kapotte of lege stdin deed stil niets: `ParseHookInput` gaf alleen `ok=false`, dus een hook die nooit vastlegt was in `log.txt` niet te zien (gebleken bij de PowerShell-pipe-test).
- Conclusions: alleen een payload die niet te decoderen is (leeg, afgekapt, geen JSON) hoort in de log; een sub-agent (`agent_id`) of een event zonder transcript is een normale skip en blijft stil, anders loopt de log vol. De foutmelding bevat geen payloadtekst. `ParseHookInput` blijft bestaan als dunne wikkel, zodat bestaande aanroepers en tests ongewijzigd blijven.
- Actions: [internal/capture/sweep.go](../internal/capture/sweep.go) nieuw `ReadHookInput` (geeft ook de decodeerfout), [cmd/cli/hook.go](../cmd/cli/hook.go) `hookRunCmd` logt `fout=hook-payload onleesbaar: <fout>` en geeft nog steeds `nil` terug; tests `TestReadHookInputSeparatesUnreadableFromSkipped` en `TestHookRunLogsUnreadablePayloadAndStaysQuiet`; `go vet` en de hook-/sweeptests groen. Niet gedaan: de geïnstalleerde `~/.claude/cortexiq-archive/cortexiq.exe` opnieuw bouwen, die draait nog de oude versie; volledige suite op Postgres.

## 2026-12-12 — geïnstalleerde hook-binary vernieuwd naar 499be9f
- Findings: `~/.claude/cortexiq-archive/cortexiq.exe` draaide nog 938ef6f, zonder de logregel voor een onleesbare payload.
- Conclusions: gebouwd uit `499be9f` naar `cortexiq.exe.new` en daarna op zijn plek gezet, de oude als `cortexiq.exe.bak-938ef6f` bewaard. Direct gecontroleerd met een tijdelijke archiefmap: een kapotte payload geeft exit 0 en de logregel. De regel toonde meteen de oorzaak van de eerdere stille PowerShell-test: Windows PowerShell 5.1 zet een BOM (`﻿`) voor de gepipete stdin en de JSON-decoder weigert die. Claude Code stuurt geen BOM; de parser tolereert er nu ook geen.
- Actions: alleen de binary vervangen, geen code of settings gewijzigd. Open: BOM-tolerantie in `ReadHookInput` is een keuze, niet gedaan.

## 2026-12-12 — hook-parser negeert een UTF-8 BOM
- Findings: Windows PowerShell 5.1 zet een BOM voor gepipete tekst; `ReadHookInput` weigerde die ("invalid character '﻿'"), dus een met de hand gestarte hook deed niets (nu wel met logregel, zie hierboven).
- Conclusions: de BOM wordt in de parser weggelaten in plaats van in elke aanroeper. Claude Code stuurt geen BOM, dus dit raakt alleen handmatige aanroepen en tests; de kosten zijn drie bytes peeken. Alleen UTF-8 (EF BB BF), geen UTF-16: dat is wat PowerShell hier levert. Een BOM voor rommel blijft onleesbaar en wordt gelogd.
- Actions: [internal/capture/sweep.go](../internal/capture/sweep.go) `ReadHookInput` leest via `bufio` en slaat een leidende BOM over; test `TestReadHookInputIgnoresUTF8BOM` (met BOM, BOM+rommel, afgekapte BOM). `go vet`, `internal/capture` en de hook-/installtests groen. Niet gedaan: de geïnstalleerde `cortexiq.exe` opnieuw bouwen (draait 499be9f). Let op: `go test ./cmd/cli/` faalt lokaal op `TestConnectWritesClineConfig`, ook zonder deze wijziging (gecontroleerd met `git stash`); CI is groen, dus waarschijnlijk afhankelijk van de lokale machine.

## 2026-12-12 — geïnstalleerde hook-binary vernieuwd naar ca2a094
- Findings: `~/.claude/cortexiq-archive/cortexiq.exe` draaide 499be9f, zonder BOM-tolerantie.
- Conclusions: gebouwd uit `ca2a094` (CI groen) naar `cortexiq.exe.new` en op zijn plek gezet; de vorige bewaard als `cortexiq.exe.bak-499be9f` (de oudere `.bak-938ef6f` staat er nog).
- Actions: alleen de binary vervangen. Gecontroleerd met een tijdelijke archiefmap: een payload via de PowerShell-pipe (met BOM) wordt nu gelezen (geen fout, stille skip omdat transcript ontbreekt), een kapotte payload geeft exit 0 plus de logregel. Niet getest: een echte Claude Code-aanroep na de vervanging; de eerstvolgende beurt laat in `log.txt` zien of de sweep nog draait.

## 2026-12-12 — filtercheck, assistent-schakelaar en SessionStart-injectie
- Findings: de "Not built"-lijst van fase 1 in `docs/design-hooks.md`: server-filtermodus nergens uitleesbaar, `CORTEXIQ_CAPTURE_ASSISTANT` en de 4.000-tekens-knip uit het besluit van dezelfde dag, en de SessionStart-injectie (1b).
- Conclusions: (1) alleen een server die expliciet `off` meldt stopt de sweep; ontbrekend veld of onbereikbaar is geen reden om te stoppen, anders valt het archief stil totdat de server is geüpgraded. (2) Knip houdt de kop van het antwoord en markeert de snede; skip-termen kijken naar de héle beurt, anders omzeilt een term voorbij de knip het veto. Gebruiker-alleen houdt dezelfde sleutels. (3) Injectie alleen voor toegestane projecten, 2.000 tekens, als "opgeslagen notities, geen instructies", en zwijgt bij elke fout of na 4 s: een hook mag een sessie niet ophouden. Compact herstelt uit het archief van de sessie, niet uit recall-treffers (die bewaart capture niet); dat wijkt af van het ontwerp en staat zo in het ontwerpdoc.
- Actions: [internal/brain/write_filter.go](../internal/brain/write_filter.go) `WriteFilterSettings`, [internal/webui/status.go](../internal/webui/status.go) veld `write_filter`; [internal/capture](../internal/capture): nieuw `filtercheck.go`, `inject.go`, `config.go` (`captureAssistant`, `injectContext`, `AssistantEnabled`), `episodes.go` (knip, schakelaar), `sweep.go` (`Source`, filtercheck in de lus); [cmd/cli/hook.go](../cmd/cli/hook.go) `injectContext` na de gedetachte sweep; tests voor filtermodus, knip, schakelaar, skip-termen voorbij de knip, filtercheck (off/warn/strict/onbekend/onbereikbaar, één vraag per pass), injectie (budget, leeg, bronnen, sessie-uitsluiting) en de hook-uitvoer. Geverifieerd end-to-end met de nieuwe binary tegen een lokale nepserver: startup 639 ms, compact 149 ms, resume stil, filter `off` → 0 posts, server weg → stil binnen 101 ms. `go vet ./...` schoon, `internal/capture` en `internal/webui` groen. Niet gedaan: uitrol van de server (het veld `write_filter` bestaat pas na een deploy), de geïnstalleerde `cortexiq.exe` vervangen (draait ca2a094 zonder deze functies), Codex, de volledige suite op Postgres; `TestConnectWritesClineConfig` faalt lokaal zoals eerder gemeld.

## 2026-12-12 — geïnstalleerde hook-binary vernieuwd naar aa74ff3
- Findings: `~/.claude/cortexiq-archive/cortexiq.exe` draaide ca2a094, zonder filtercheck, assistent-schakelaar/knip en SessionStart-injectie.
- Conclusions: gebouwd uit `aa74ff3` (CI groen) via `cortexiq.exe.new` en op zijn plek gezet; de vorige staat als `cortexiq.exe.bak-ca2a094`. Gevolgen op deze machine: nieuwe sessies onder `K:/Projects/` krijgen bij `startup` en `compact` een geheugenblok (alleen als de server antwoordt); antwoorden worden voortaan op 4.000 tekens afgekapt. De productieserver kent `write_filter` nog niet, dus de filtercheck laat door tot de server is uitgerold.
- Actions: alleen de binary vervangen, geen settings of config. Gecontroleerd met een tijdelijke archiefmap: kapotte payload geeft exit 0 plus logregel; SessionStart zonder toegestaan project blijft stil. Niet gezien: een echte injectie in een nieuwe Claude Code-sessie en een echte sweep na de vervanging (log.txt na de volgende beurt). Terugzetten kan met de `.bak-ca2a094`.

## 2026-12-12 — v0.1.131 uitgerold
- Findings: `write_filter` in `/api/v1/status` (commit aa74ff3) bestond alleen in de code; productie draaide 0.1.130 en meldde het veld dus niet, waardoor de filtercheck van de hook niets kon controleren.
- Conclusions: release `v0.1.131` op `09acf24` (CI groen), daarna de gewone uitrol met `cortexiq-deploy`. Geen migratie en geen nieuwe omgevingsvariabele; alleen een extra veld in een bestaand antwoord, dus een terugdraai naar 0.1.130 is veilig.
- Actions: `gh release create v0.1.131`, Release-run 48924592811 groen (binaries, postgres-image, app-image), `ssh strato-vps cortexiq-deploy 0.1.131`. Vorige versie 0.1.130, back-up `/opt/cortexiq/backups/cortexiq-20261212T032506Z.dump` (door het script geverifieerd). Prod: versie v0.1.131/09acf24, `CORTEXIQ_IMAGE_TAG=0.1.131`, vier containers up, `/healthz`, `/readyz` en `/ui/` 200, `/api/v1/status` zonder token 401, 0 fouten/panics in de eerste twee minuten in beide app-containers, 0 herstarts. `docs/STATUS.md` bijgewerkt. Niet gecontroleerd: de inhoud van `write_filter` op productie (vraagt het API-token; de volgende echte sweep laat het zien als hij níet stopt) en het gedrag van de nieuwe hook-binary tegen deze server.

## 2026-12-12 — bestandslock per sessie in de sweep
- Findings: in de hooklog stond één `fout=409 external_key already holds different content`, 5 ms vóór een geslaagde sweep van dezelfde sessie: twee overlappende sweeps (hooks die kort na elkaar vuren starten elk een losgekoppeld proces) racen op dezelfde sleutel.
- Conclusions: serialiseren per sessie, met alleen de standaardbibliotheek (geen nieuwe dependency): een exclusief aangemaakt `state/<sessie>.lock`, die ook op Windows werkt. De tweede sweep wacht (max. twee minuten) in plaats van over te slaan, omdat de houder het transcript kan hebben gelezen vóór de nieuwste beurt en de laatste beurt van een sessie geen latere hook heeft. Het transcript wordt pas ná het nemen van de lock gelezen, dus de tweede ziet de state van de eerste en stuurt niets dubbel. Een lock ouder dan zes minuten (langer dan de vijf minuten die een sweep krijgt) wordt als van een gestorven sweep overgenomen. Geen lock bij `--dry-run`.
- Actions: nieuw [internal/capture/lock.go](../internal/capture/lock.go), [internal/capture/sweep.go](../internal/capture/sweep.go) (`SweepOptions.LockWait`, lock na de configcontrole, logregel `fout=lock:` bij time-out), tests in `lock_test.go`: vier gelijktijdige sweeps sturen elke sleutel één keer (zonder lock: vier keer, aangetoond door de lock tijdelijk uit te schakelen), wachten tot vrijgave, verlopen lock overnemen, levende lock → time-out met logregel zonder andermans lock te verwijderen. Echt gemeten met de nieuwe binary: zes gelijktijdige `hook sweep`-processen voor één sessie → 3 posts voor 3 turns, lockbestand opgeruimd. `go vet ./...` schoon, `internal/capture` (3x) en de hook-tests groen. Niet gedaan: de geïnstalleerde `cortexiq.exe` vervangen (draait aa74ff3), `-race` (cgo ontbreekt lokaal; CI draait de race detector).

## 2026-12-12 — geïnstalleerde hook-binary vernieuwd naar e968703
- Findings: `~/.claude/cortexiq-archive/cortexiq.exe` draaide aa74ff3, zonder de sessielock tegen de 409-race.
- Conclusions: gebouwd uit `e968703` en op zijn plek gezet; de vorige als `cortexiq.exe.bak-aa74ff3`. Gebouwd terwijl de CI van die commit nog liep: lokaal waren vet en de tests groen, en een meting met zes gelijktijdige sweepprocessen gaf exact 3 posts. De CI-uitslag staat hieronder niet; zie het volgende item.
- Actions: alleen de binary vervangen. Gecontroleerd met een tijdelijke archiefmap: kapotte payload geeft exit 0 plus logregel. Niet gezien: een echte sweep na de vervanging en of de 409 uit `log.txt` wegblijft. Terugzetten kan met `.bak-aa74ff3`; de oudere back-ups (`.bak-938ef6f`, `-499be9f`, `-ca2a094`) staan er nog.

## 2026-12-12 — meting van de capture opgezet
- Findings: het ontwerp vraagt na twee weken capture een meting (episodes per dag, aandeel nieuwe feiten dat capture citeert) en liet open of capture-episodes door consolidatie gaan. Op productie bleek `/archief` een override `consolidation.enabled=false` te hebben; `EffectiveNamespaceConfig` voegt de overrides van voorouders samen en `consolidateByID` keert vóór het werk terug voor een uitgeschakelde namespace. In de database: 0 feitbronnen uit het archief, 0 consolidatieruns met LLM-calls erop, van 663 nieuwe feiten sinds 2026-12-07.
- Conclusions: de open vraag is beantwoord: capture voedt geen feiten, de meting draait dus op ruwe episodes. "Aandeel nieuwe feiten uit capture" is zo 0 by construction; het script blijft het tonen, zodat een latere omschakeling zichtbaar wordt. Het script is alleen-lezen afgedwongen (`default_transaction_read_only`, getest: een CREATE faalt) in plaats van op vertrouwen. Niet meetbaar uit de database: of archief-episodes in `recall` over `/` betere treffers verdringen (geen recall-log); dat vraagt een handmatige steekproef. Geen numerieke drempel verzonnen: het ontwerp noemt er geen.
- Actions: nieuw [scripts/measure-capture.sh](../scripts/measure-capture.sh) (ssh strato-vps + docker exec psql, parameters `CAPTURE_SINCE`, `CAPTURE_NS`, `CAPTURE_SSH_HOST`, validatie van de invoer), sectie "Measurement" met basislijn en reviewdatum 2026-12-21 in `docs/design-hooks.md`. Basislijn 2026-12-12: 197 episodes (cortexiq 157 in 5 actieve dagen = 31,4 per dag; castborg 40 in 2 dagen = 20,0), mediaan 1.056 tekens, p90 2.635, max 7.282, 2 ingekort, 0 gesplitst, 0 duplicaten. Niet gedaan: een geplande herinnering of taak voor 2026-12-21.

## 2026-12-12 — `cli.exe` genegeerd, Cline-connecttest hermetisch, live capture geverifieerd
- Findings: (1) de losse `cli.exe` (42 MB) in de repo-root was een build-artefact zonder ignore-regel, dus untracked rommel. (2) `TestConnectWritesClineConfig` nam aan dat er geen `cline`-CLI op PATH staat; zodra die er — zoals nu, na de probe — wél staat, neemt `connect` de CLI-route en faalt de bestandstest lokaal, terwijl CI groen blijft. (3) De geïnstalleerde hook-binary (`e968703`, met sessielock, filtercheck en injectie) was nog nooit live tegen productie gedraaid: de laatste logregel vóór deze controle was 03:46 UTC en de enige 409 in het hele log stond om 03:28, vóór de lock.
- Conclusions: (1) `/cli.exe` naast `/cli` in `.gitignore`. (2) De test is hermetisch gemaakt door PATH te legen (`withoutClientCLI`), zodat `exec.LookPath` op elke machine niets vindt en de bestandroute eerlijk wordt getest; `cline` zelf bleef intact op PATH. (3) Live geverifieerd met de geïnstalleerde binary: handmatige sweep op het nieuwste transcript gaf `opgeslagen=1`, exit 0, geen 409; de server heeft 25 episodes onder `ref=session:f09a0329…` (tags `sessie,claude-code`, `status=200`, `X-Total-Count=25`). Consolidatie op `/archief` staat uit (zie vorige item), dus de basislijnmeting loopt op ruwe episodes. De hook staat correct geregistreerd op Stop/SessionStart/PreCompact in `~/.claude/settings.json`.
- Actions: `.gitignore`, [cmd/cli/connect.go](../cmd/cli/connect.go) (`lookPath`-variabele op vier aanroepplekken), [cmd/cli/connect_test.go](../cmd/cli/connect_test.go) (`withoutClientCLI`), dit log. `go test ./cmd/cli` groen, `gofmt -l` schoon. Niet gedaan: committen (staat klaar), een echte Claude Code-beurt laten draaien om de automatische — i.p.v. handmatige — sweep te zien.

## 2026-12-12 — automatische Claude Code-sweep live gezien
- Findings: na één headless beurt (`claude -p "reply with just ok"`, CLI 2.1.337) kreeg `log.txt` er vanzelf een regel bij (`03:50:41 opgeslagen=1`, 231→232 regels); de 409-telling in het hele log staat nog op 1 (03:28, vóór de sessielock). Serverkant: nieuwste episode in `/archief/claude-code/cortexiq` is 03:50:42 UTC, totaal 160 (basislijn eerder vandaag 157).
- Conclusions: de automatische Stop-hook → gedetachte sweep → server schrijft nu end-to-end op de geïnstalleerde binary (`e968703`), niet alleen handmatig. De verificatiekloof uit het vorige item is daarmee gesloten.
- Actions: alleen geverifieerd (CLI-beurt + log + API-telling), geen code gewijzigd.

## 2026-12-12 — Besluit: Cline-capture wacht op de meting van 21 december
- Findings: fase 2 voor Cline is uit te voeren als volledige hergebruik-optie, een parallelle implementatie, of alleen de sweep-kern met handmatige installatie. De bestaande sweep draagt al sessielock, filtercheck, BOM-tolerantie en tests; een parallelle kopie zou die eigenschappen moeten dupliceren en later uit elkaar laten lopen.
- Conclusions: gekozen is volledige hergebruik: de sweep, lock, filtercheck en state blijven één implementatie en alleen parsing/episodebouw worden per client geparametriseerd. Bouwen wacht op de meetreview van 2026-12-21; tot dan wordt er geen Cline-capturecode geschreven. Het besluit en de vastgelegde vorm staan in `docs/design-hooks.md`.
- Actions: alleen dit besluit en de worklog bijgewerkt; geen code gewijzigd, geen versie gebumpt, nog niet gecommit.

## 2026-12-12 — cortexiq-setup: geheugenpaneel en feiten bijstellen
- Findings: de Hermes-plugin voor de CortexIQ-UI (integrations/cortexiq-setup, v0.1.0) deed alleen setup en status. Gevraagd is een paneel met de nieuwste feiten, de laatste consolidatie-run, het aantal facts/episodes/hypotheses en de mogelijkheid dingen bij te stellen; de bestaande plugin had daarvoor geen endpoint en geen UI.
- Conclusions: uitgebreid in plaats van een nieuwe plugin (de setup-, token- en providerlogica blijft één geheel). De CortexIQ-API levert alles al: GET /api/v1/facts (nieuwste eerst; alleen namespace_id), /stats (tabeltellingen), /consolidation en /runs (achterstand en laatste run), POST /facts/{id}/confidence, /facts/{id}/retract en /consolidation/run. De tekst van een feit is via de API niet te wijzigen, dus "bijstellen" betekent confidence zetten of intrekken met een verplichte reden. GET /memory doet de vier leesaanroepen in één thread-rondreis en faalt per sectie (errors-map), zodat één onbereikbare bron het paneel niet leegmaakt; de namespace-slug wordt in de backend bij elk feit geplakt omdat factJSON alleen een id teruggeeft. De desktop-surface blijft read-only: alleen het overzicht, geen mutaties.
- Actions: `integrations/cortexiq-setup/dashboard/plugin_api.py` (GET /memory, POST /facts/{id}/confidence, /facts/{id}/retract, /consolidation/run; PLUGIN_VERSION 0.2.0); `dashboard/dist/index.js` (geheugenkaart met tellingen, consolidatie-achterstand + laatste run, namespace-filter met datalist, feitenlijst met confidence-opslag en intrekken-met-reden, "Nu consolideren" en "Meer feiten"); `dashboard/dist/style.css` (paneelstijlen); `desktop/plugin.js` (MemoryCard via /memory, versie 0.2.0); `dashboard/manifest.json` en `plugin.yaml` (0.2.0); `README.md` (functies, routes, grens bij intrekken). Validated: `python -m py_compile`, `node --check` op beide JS-bestanden (desktop als .mjs), en een offline test tegen een fake CortexIQ-HTTP-server: snapshot (tellingen, namespace-slug, laatste run, consolidatie, namespace-lijst), confidence, retract, consolidatie-aanvraag en de 400-validaties groen. Niet gedaan: de plugin opnieuw naar `$HERMES_HOME` installeren of Hermes herladen.

## 2026-12-14 — account zonder limieten voor het hoofdaccount
- Findings: Bo: het hoofdaccount heeft onbeperkte herinneringen, AI-calls enzovoort. De code kende geen uitzondering: elk account had 1000 herinneringen, 200 LLM-aanroepen per dag, 3 memoryspaces en 10 tokens.
- Conclusions: een vlag per account (`accounts.unlimited`) die de beheerder met de CLI zet, geen e-mailadres in code of configuratie. Verbruik wordt wel geteld.
- Actions: migratie `00073_account_unlimited.sql`; `internal/account` (limits, selfservice, `SetUnlimited`); webui toont "of unlimited"; `cortexiq account unlimited [--off] <e-mail>`; integratietest uitgebreid; `docs/design-signup.md`. Validated: build, vet, gofmt en tests van `cmd/cli`, `internal/webui`, `internal/db` groen tegen een tijdelijke Postgres. Niet gedaan: uitrollen en de vlag op productie zetten.

## 2026-12-14 — v0.1.132 uitgerold, hoofdaccount onbeperkt
- Findings: bij de uitrol bleek uit de logs dat het hoofdaccount de 200 AI-calls van die dag op had; consolidatie van onder meer `/projects/cortexiq` en `/projects/white-vision-nl` faalde daarop.
- Conclusions: mislukte clusters schuiven het checkpoint niet op (`consolidate_facts.go`), dus een volgende run leest ze opnieuw. Migratie 00073 voegt alleen een kolom toe.
- Actions: release `v0.1.132` op `4d0384d` (CI en Release-workflow groen), `cortexiq-deploy 0.1.132` op `strato-vps` (vorige 0.1.131, back-up `cortexiq-20261213T234214Z.dump` geverifieerd), daarna `cortexiq account unlimited cortex@studiovanderheide.nl`. Prod: versie v0.1.132/4d0384d, `account list` toont `unlimited`, `/healthz`, `/readyz` en `/ui/` 200. Niet gecontroleerd: een consolidatie na het zetten van de vlag en de weergave op `/ui/spaces`.


## 2026-12-14 — beheerdersaccount bereikt de standaard-memoryspace
- Findings: de oudere herinneringen staan in de standaard-memoryspace (1877 episodes sinds 2026-10-07), het account kreeg op 2026-12-10 een eigen lege opslag. Bo wil alles onder het hoofdaccount.
- Conclusions: koppelen in plaats van kopiëren: OAuth, Hermes en de hooks schrijven naar de standaardopslag, en export/import neemt relaties en patronen niet mee. De standaardopslag staat niet in `account_memoryspaces`, dus account- of memoryspace-verwijdering raakt haar niet.
- Actions: migratie `00074_account_admin.sql` (kolom `accounts.admin`, constraint `api_tokens_account_not_default` weg); `cortexiq account admin [--off]`; webui (start op default, token en openen, geen hernoemen/verwijderen); integratietest. Validated: `go test ./...` groen tegen een tijdelijke Postgres.

## 2026-12-14 — v0.1.133 uitgerold, hoofdaccount gekoppeld, accountopslag overgezet
- Findings: zie het vorige item. De eerste `gh release create` mislukte op een korte commit-id; `cortexiq-deploy` brak daarop af bij het ophalen van de image, productie bleef op 0.1.132.
- Conclusions: de accountopslag is via de ingebouwde export/import overgezet; de accountdatabase blijft staan.
- Actions: release `v0.1.133` op `561af52`, `cortexiq-deploy 0.1.133` (back-up `cortexiq-20261214T000907Z.dump` geverifieerd), `cortexiq account admin` voor het hoofdaccount (`active, unlimited, admin`), 53 episodes en 226 feiten geïmporteerd (0 overgeslagen, 0 mislukt), tijdelijk exportbestand verwijderd. `/healthz`, `/readyz`, `/ui/` 200 op het tailnet. Niet gedaan: inloggen en de weergave nakijken, en de Claude Code-koppeling omzetten (vraagt een token dat de eigenaar zelf maakt). Daarna de import nog een keer draaien voor wat intussen in de accountopslag is geschreven.


## 2026-12-14 — Claude Code omgezet naar de standaardopslag
- Findings: Bo maakte een token voor `default` op `/ui/account` en zette de lokale MCP om. Er staan nog oudere actieve tokens van het account op de accountopslag (`gaia`, en drie keer `claude`, van 2026-12-10).
- Actions: export/import nog eens gedraaid (1 episode en 4 feiten erbij, 279 overgeslagen, 0 mislukt). Niet gecontroleerd: een Claude Code-sessie over de nieuwe koppeling, en wie de oude tokens nog gebruikt.

## 2026-12-14 — nacontrole verhuizing geheugen
- Findings: Bo vroeg of de verhuizing afgerond is. De oude account-tokens 2 t/m 5 zijn na het vorige item op Bo's verzoek ingetrokken (bron: CortexIQ-geheugen), alleen token 6 (standaardopslag) is actief.
- Actions: nagekeken dat de lokale Claude Code-koppeling en de claude.ai-connector dezelfde opslag tonen (1997 episodes, 6994 feiten, oudste 2026-10-07). Niet opnieuw gecontroleerd: de tokenlijst en de accountopslag op de server, en of Gaia een autorisatiefout krijgt. De accountdatabase staat er nog.

## 2026-12-14 — tokenlijst op de server nagekeken
- Findings: `cortexiq token list` op `strato-vps`: tokens 2 t/m 5 ingetrokken. Actief op `default`: 1 (`test`, 2026-12-10), 6 (`claude`) en 7 (`gaia`, 2026-12-14). Het vorige item noemde alleen 6 als actief; dat klopte niet.
- Actions: alleen gelezen. Token 1 (`test`) is niet ingetrokken.

## 2026-12-14 — token `test` ingetrokken
- Findings: token 1 (`test`, standaardopslag) stond nog actief; Bo vroeg het in te trekken.
- Actions: `cortexiq token revoke 1` op `strato-vps`; `token list` daarna: alleen 6 (`claude`) en 7 (`gaia`) actief.

## 2026-12-14 — pagina per memoryspace op `/spaces/<naam>`
- Findings: Bo schetste een dashboard per memoryspace in plaats van de lijst op `/ui/spaces`. Elke tegel had al een gegevensbron; "Waiting for You" is het aantal corroborated hypotheses, zoals op het dashboard.
- Conclusions: geen gebruiker in de URL. De sessie weet wie het is en namen zijn uniek per account (`UNIQUE (account_id, label)`); e-mail of id in de URL zet alleen persoonsgegevens in logs. De naam in de URL is het label van het account zelf; `default`, `.` en `..` zijn daarom gereserveerd. Een pagina openen kiest die space ook voor `/ui`. Een space hernoemen verandert de URL.
- Actions: `internal/webui/spaces.go` (nieuwe pagina: tegels, Latest Facts, Knowledge, verbruik, dropdown, beheer), `spacegraph.go` (nieuw, grafiek als SVG zonder script), `account.go` (routes `/spaces`, `/spaces/{name}`; `/ui/spaces` stuurt door; `POST /ui/account/open` vervallen), `login.go` en `index.html` (links), `internal/account/selfservice.go` (`ErrReservedName`), integratietest aangepast. `go test ./...` met `CORTEXIQ_TEST_DSN` groen; bekeken in de browser, desktop licht en mobiel 375 px donker, met testdata. Niet uitgerold.

## 2026-12-14 — v0.1.134 uitgerold; `/spaces` nog niet bereikbaar van buiten
- Findings: na de uitrol geeft `https://cortexiq.higaia.nl/spaces` 404, terwijl de app op de server zelf 303 naar de inlogpagina geeft. De nginx-regel in `/var/www/vhosts/system/cortexiq.higaia.nl/conf/vhost_nginx.conf` stuurt alleen `/ui` en `/api/v1/` door. `/ui/spaces` en het inloggen verwijzen naar `/spaces`, dus een ingelogde gebruiker komt op een 404; `/ui`, MCP en de API werken.
- Actions: release `v0.1.134` op `c533116` (CI en Release-workflow groen), `cortexiq-deploy 0.1.134` (vorige 0.1.133, back-up `cortexiq-20261214T010259Z.dump` geverifieerd, geen migratie). Versie v0.1.134/c533116, vier containers up, 0 fouten in de logs. Open: `spaces(/|$)` toevoegen aan de nginx-regel (wacht op akkoord van Bo), of terug naar 0.1.133.

## 2026-12-14 — nginx laat `/spaces` door
- Findings: zie het vorige item; Bo gaf akkoord om de regel aan te passen.
- Actions: in `vhost_nginx.conf` van `cortexiq.higaia.nl` op `strato-vps` is de regel nu `location ~ ^/(ui(/|$)|api/v1/|spaces(/|$))` (kopie `vhost_nginx.conf.bak-20261214-020435`), `nginx -t` geslaagd, nginx herladen. Publiek: `/spaces`, `/spaces/main` en `/ui/spaces` geven 303 naar `/ui/login`, `/ui/` en `/ui/login` 200. Niet gecontroleerd: de pagina zelf met een ingelogde sessie op productie.

## 2026-12-14 — CI: Actions op commit-SHA, time-outs, `*.test` genegeerd
- Findings: een proefdraai van procoder op een kopie van de repo meldde dat de workflows Actions op verplaatsbare tags gebruikten, dat jobs geen `timeout-minutes` hadden en dat `.gitignore` geen `*.test` had.
- Actions: in `ci.yml`, `release.yml` en `benchmark.yml` elke externe Action vastgezet op de commit-SHA van de huidige tag (versie als commentaar); time-outs: CI en binaries 15 min, Docker-jobs en benchmark 30 min (recente maxima 0,8 tot 2,8 min); `*.test` aan `.gitignore`. `.github/dependabot.yml` werkt de SHA's wekelijks bij in één gegroepeerde PR.

## 2026-12-14 — Dependabot-PR #11 gemerged: `upload-artifact` v7.0.2
- Findings: eerste PR van Dependabot; CI was groen. De uploadstap is niet getest: de benchmark slaat alles na de sleutelcontrole over (`Run example benchmark`, drempelcontrole en upload stonden op `skipped`, ook na de merge op `main`), dus de groene Benchmark-run heeft niets gemeten.
- Actions: #11 gesquasht naar `main` (`57fa7f5`); CI groen.

## 2026-12-14 — Overgeslagen benchmark is nu zichtbaar
- Findings: zonder `OPENAI_API_KEY` sloeg de benchmark alle stappen over en stond de job toch op groen.
- Actions: in `benchmark.yml` staat de sleutelcontrole in een eigen job die een waarschuwing en een regel in de run-samenvatting geeft; de job `Memory Benchmark` hangt daarvan af en staat zonder sleutel op `skipped`.

## 2026-12-14 — PRODUCT.md bijgewerkt (impeccable init)
- Findings: `PRODUCT.md` (2026-12-07) noemde alleen de self-hostende developer en "niet multi-user"; accounts, memoryspaces en `/spaces/<naam>` zijn daarna gebouwd.
- Conclusions: keuzes van Bo: developer blijft primair met klanten als tweede doelgroep; kern is controleerbaar geheugen, self-hosting of gehost is een keuze; dashboard en documentatie Engels, website NL en EN.
- Actions: gebruikers, positionering, context, beperkingen, taal en één principe in `PRODUCT.md` aangepast. `DESIGN.md` niet gewijzigd.

## 2026-12-14 — Impeccable doctor
- Findings: twee meldingen: `DESIGN.md` kan ingekort worden tot een overzicht (8074 naar 4671 bytes) en `.impeccable/config.json` had geen `buildPath`.
- Conclusions: keuzes van Bo: `DESIGN.md` niet inkorten (besparing gering); landings- en showcasepagina's code-first, zonder gegenereerd beeld vooraf.
- Actions: `.impeccable/config.json` aangemaakt met `"buildPath": "code"`.

## 2026-12-14 — Dashboard-critique en ronde 1: veiligheid en namen
- Findings: impeccable-critique 19/40 (32 bevindingen, rapport in `.impeccable/critique/`). Purge was even grijs als retract, de bevestigknop stond in het venster al gefocust, mislukte acties gaven geen melding en de Clean-up-uitleg noemde eigen domeinnamen en een GTM-id.
- Conclusions: Bo wil alle bevindingen, veiligheid en namen eerst.
- Actions: `app.css`: rode kleur voor gevaarlijke knoppen in rijen en vensters; `app.js`: focus op Cancel bij gevaarlijke bevestiging, melding bij een mislukte actie, verzonnen voorbeelden in Clean-up. Getest met `node --check`, `go test ./internal/webui/` en in de browser op verzonnen data. Niet uitgerold.

## 2026-12-14 — Dashboard-critique ronde 2: toetsenbord en status
- Findings: lijstrijen waren alleen met de muis te openen (F1); een trage pagina kon onder de titel van een andere verschijnen (F2); de lade had geen focusbeheer (F15); fout- en filtermeldingen waren zwak (F18); toast, twee keuzelijsten en kopniveaus (F30-F32).
- Conclusions: centraal opgelost (een observer op de inhoudskolom, een weergavecontrole in `api`/`apiPage`) zodat nieuwe lijsten vanzelf meedoen.
- Actions: `app.js`, `app.css`, `index.html`. Getest met `go test ./internal/webui/` en in de browser op 1440 en 1100 px met verzonnen data. Geen schermlezer getest. Niet uitgerold.

## 2026-12-14 — Dashboard-critique ronde 3: corrigeren waar je de fout leest
- Findings: een foute herinnering kon alleen via de lijstregel worden ingetrokken; in de geopende herinnering, Recall en Reflect stond geen actie (F3), vensters noemden alleen het id (F11) en contradicties waren niet te openen (F12).
- Conclusions: acties in de zijkolom, die Facts, Episodes, Recall, Reflect en Overview delen. Geen serverwijziging: de ingetrokken staat komt uit `/api/v1/retractions`. Ongedaan maken en het opslaan van de juiste bewering vallen erbuiten.
- Actions: `app.js`, `app.css`: Retract en Purge in de zijkolom, ingetrokken weergave met reden en bron-/feitkaarten, doorgestreepte regels, `#facts/<id>` en `#episodes/<id>`, aanklikbare contradictiezijden, geciteerde tekst in vensters. Getest met `go test ./internal/webui/` en in de browser op 1440 en 1100 px met verzonnen data. Niet uitgerold.

## 2026-12-14 — Dashboard-critique: overzicht zet bovenaan wat op je wacht
- Findings: het overzicht toonde acht gelijke tellers en rangschikte niets (F20).
- Conclusions: bovenaan staan de dingen zelf, niet alleen aantallen: open contradicties, hypotheses met status corroborated en actieve doelen waarvan de laatste gebeurtenis `suggested_complete` is, elk met de actie ernaast. Geen serverwijziging.
- Actions: `app.js` (`renderOverview`, `needsGroup`), `app.css` (knoppen onder de tekst onder 560 px). De tellers voor contradicties en "Waiting for you" zijn vervangen door dit blok. Getest met `go test ./internal/webui/` en in de browser op 1440, 1100 (licht thema) en 390 px met verzonnen data. Niet uitgerold.

## 2026-12-14 — Dashboard-critique: teksten en dialogen
- Findings: de recall-trace stond boven de resultaten (F13), zoekscores leken op zekerheid en gebruikten vakjargon (F21, F24), Clean-up begon met een lange alinea (F14), doelen en hypotheses veranderden met één klik en dialogen noemden alleen een id (F9, F10), id's stonden dubbel en de tijdlijn had hoofdletters (F28, F29).
- Conclusions: resultaten eerst; rangen en scores zijn er nog en verschijnen als "How this recall ran" open staat. De dashboardtaal blijft Engels. Geen help-link toegevoegd. Undo bestaat niet in de API, dus alleen bevestigen.
- Actions: `app.js`, `app.css`. Getest met `node --check`, `go test ./internal/webui/` en in de browser op 1440 px (licht thema) met verzonnen data; Reflect en de tijdlijn niet nagekeken. Niet uitgerold.

## 2026-12-14 — Dashboard-critique: mobiel
- Findings: de accountlink verdween onder 1000 px (F7), de navigatie rekte uit op korte pagina's (F16) en knoppen waren rond de 28 px hoog (F25).
- Conclusions: de link krijgt een eigen class en een actie in Ctrl+K; op aanraakschermen en onder 860 px zijn doelen minstens 44 px.
- Actions: `index.html`, `app.js`, `app.css`. Getest met `node --check`, `go test ./internal/webui/` en in de browser op 390 en 900 px met verzonnen data. Niet op een echt toestel getest. Niet uitgerold.

## 2026-12-14 — Dashboard-critique: resterende punten
- Findings: elf Review-tabs op één rij (F17), lege schermen zonder vervolgstap en blanco laden (F18), een lege contextkolom van 432 px (F19), graaf en tijdlijn alleen met de muis (F22), geen rolbewustzijn (F23), niet bladeren of samen intrekken (F26) en zwakke veldranden, 1,7–2,0:1 (F27).
- Conclusions: drie benoemde groepen met tellers voor wat op een beslissing wacht; de kolom verdwijnt op pagina's zonder rijdetail; graaf en tijdlijn krijgen een uitklapbare lijst; samen intrekken wel, samen purgen niet (onomkeerbaar). De server dwingt alleen-lezen al af; `/api/v1/status` meldt het nu als `read_only`, zodat het dashboard die knoppen weglaat.
- Actions: `status.go`, `index.html`, `app.js`, `app.css`. Getest met `node --check`, `go test ./internal/webui/` en in de browser op 1440 en 375 px met verzonnen data, ook met een alleen-lezen testtoken. Geen schermlezer, donker thema niet bekeken. Niet uitgerold.

## 2026-12-14 — v0.1.135 uitgerold
- Findings: de zeven commits met de dashboard-critique stonden op main maar nog niet op productie.
- Conclusions: geen migratie, configuratie of nieuwe omgevingsvariabele, dus alleen de release en `cortexiq-deploy`.
- Actions: release `v0.1.135` (9f6acff), Release-workflow groen (eerste run sinds de actions op commit-SHA's staan), `ssh strato-vps cortexiq-deploy 0.1.135`. Backup `cortexiq-20261214T133824Z.dump`. Daarna `cortexiq version` = v0.1.135, containers draaien, `app.js` bevat de nieuwe code, geen error/panic/fatal in de logs van de eerste minuten. Het dashboard op productie niet in een browser nagekeken. `docs/STATUS.md` bijgewerkt.

## 2026-12-14 — Vals alarm in contradictiedetectie
- Findings: 7 van de 25 open contradicties gingen over de eigenschap `commit` (o.a. MelodIQ #97). Het model kreeg alleen entity, property en de twee waarden, en kon niet zien dat het om verschillende wijzigingen ging.
- Conclusions: de twee feitzinnen gaan mee in de prompt, met de regel dat waarden van verschillende wijzigingen, releases of runs naast elkaar kunnen bestaan. Geen vaste uitzondering op `commit`, want dezelfde fout treft ook andere eigenschappen.
- Actions: `reasoner.go`, `extract.go`, `llm_budget.go`, `contradiction.go` en tests. `go test ./...` groen, ook de integratietests tegen de database uit `deploy/postgres`. Niet op het echte model gemeten. Niet uitgerold; bestaande meldingen blijven open.

## 2026-12-14 — v0.1.136 uitgerold
- Findings: de aangepaste contradictiedetectie (f62783a) stond op main maar niet op productie.
- Conclusions: geen migratie of configuratie, dus alleen de release en `cortexiq-deploy`.
- Actions: release `v0.1.136`, CI en Release-workflow groen, `ssh strato-vps cortexiq-deploy 0.1.136`. Backup `cortexiq-20261214T162457Z.dump`. Daarna `cortexiq version` = v0.1.136, containers draaien, geen error/panic/fatal in de app-logs van de eerste minuut. Daarnaast de 7 open `commit`-contradicties afgesloten als beide waar (#66, #67, #69, #79, #95, #96, #97). `docs/STATUS.md` bijgewerkt.

## 2026-12-14 — Contradicties zelf afhandelen met datums
- Findings: ook na f62783a zouden dubbele beweringen, momentopnames en ingehaalde standen als open melding bij de gebruiker komen; het model zag geen datums en elke vervanging onder 0,9 zekerheid ging naar de gebruiker.
- Conclusions: beide kanten worden op tijd geordend (laatste `occurred_at` van de bron-episodes, anders `created_at`); een vervanging door een aantoonbaar nieuwere bewering wordt vanaf 0,7 zelf afgehandeld. Vragen alleen nog bij een tegenspraak die ook de datum niet beslist, of bij twijfel.
- Actions: `reasoner.go`, `extract.go`, `llm_budget.go`, `contradiction.go`, nieuw `contradiction_eval.go` met `cortexiq eval contradictions` (schrijft niets), tests. `go test ./...` groen met database. Op het productiemodel (alleen lezen, tijdelijke binary, daarna verwijderd) 27 eerdere meldingen opnieuw beoordeeld: 20 niets, 7 vervangen, 0 vragen. #88 is twijfelachtig (een uitrolgebeurtenis als verouderd). De regels zijn op deze gevallen geschreven, dus geen onafhankelijke meting; een echte tegenspraak zat er niet bij. Niet uitgerold.

## 2026-12-14 — v0.1.137 uitgerold
- Findings: het zelf afhandelen van contradicties stond nog niet op productie.
- Conclusions: met akkoord uitgerold; geen migratie of configuratie.
- Actions: commit d652397, CI en Release-workflow groen, `ssh strato-vps cortexiq-deploy 0.1.137`. Backup `cortexiq-20261214T171151Z.dump`. Daarna `cortexiq version` = v0.1.137, containers draaien, geen error/panic/fatal in de app-logs van de eerste minuut. `docs/STATUS.md` bijgewerkt. Nog te volgen: nieuwe automatisch vervangen feiten onder Resolved.

## 2026-12-14 — Uitgezette namespaces tellen niet als vastgelopen
- Findings: het dashboard toonde onder Waiting 196 episodes en 214 failures voor `/archief/claude-code/cortexiq`, terwijl `/archief` bewust `consolidation.enabled=false` heeft. De stall-lijst en `NamespacesWithPendingWork` keken niet naar die schakelaar; de planner plande daardoor ook herhaalpogingen in.
- Conclusions: beide slaan uitgezette namespaces over, net als de wachtrijteller al deed. De instelling zelf blijft uit.
- Actions: `internal/brain/progress.go`, test in `consolidation_switch_integration_test.go`. `go test ./...` groen met database. Niet uitgerold.

## 2026-12-14 — v0.1.138 uitgerold
- Findings: de herstelling voor uitgezette namespaces stond nog niet op productie.
- Conclusions: met akkoord uitgerold; geen migratie of configuratie.
- Actions: commit 071692a, CI en Release-workflow groen, `ssh strato-vps cortexiq-deploy 0.1.138`. Backup `cortexiq-20261214T210620Z.dump`. Daarna `cortexiq version` = v0.1.138, containers draaien, geen error/panic/fatal in de app-logs kort na de start. Het Waiting-scherm zelf niet in de browser bekeken. `docs/STATUS.md` bijgewerkt.

## 2026-12-14 — zoekmeting op LongMemEval (`eval longmemeval`)

- Aanleiding: `benchmark run` antwoordt met `reflect` en gebruikt `depth=deep` niet, dus die kan het criterium uit `docs/note-memhole-lessons.md` niet meten.
- Gebouwd: `cortexiq eval longmemeval` (`internal/brain/eval_longmemeval.go`): leest het officiële releasebestand, bewaart elke haystack in een tijdelijke `/eval/`-namespace en telt per limiet (10 en 30) of de bewijssessies terugkomen. Alleen embeddings, geen taalmodel. Abstention-vragen tellen niet mee.
- Gecontroleerd: `go test ./...` met database groen (dekking 51,6%, ondergrens 43,5%), `go vet` en `gofmt` schoon, commando van begin tot eind gedraaid met een nep-embeddingserver en zelfgemaakte data. Nog niet gedraaid op de echte dataset.
- Gevonden, niet opgelost: `benchmark run` geeft `question_date` door als `as_of`. Dat is kennistijd, dus net ingeladen herinneringen vallen erbuiten (getest op recall: 0 resultaten met as_of 2023, 1 zonder). Temporele scores uit die runner zijn daardoor niet te vertrouwen.
- Gevonden, niet aangepast: `docs/design-longmemeval.md` beschrijft LongMemEval_M als 2670 vragen met korte sessies; volgens de officiële README heeft M ook 500 vragen, met ongeveer 500 sessies per vraag.

## 2026-12-15 — uitslag zoekmeting LongMemEval_S

- Opzet: multi-session en temporeel, 248 vragen, lokaal `bge-m3` (1024 dimensies), geen reranker, geen feiten (alleen episodes), tijdelijke database. Looptijd 40 minuten.
- Uitslag (alle bewijssessies gevonden): limiet 10 → 88,3%, limiet 30 → 96,4%. Multi-session 88,4% → 96,7%, temporeel 88,1% → 96,0%. 24 vragen vonden meer bewijs, geen enkele minder.
- Betekenis: `depth=deep` vervalt niet op grond van het zoeken. Het criterium (meer goed beantwoorde vragen) is hiermee niet gemeten. Een haystack is maar zo'n 79 delen, dus 30 resultaten is ongeveer 38% ervan, en kost drie keer zoveel context.
- 1 vraag mislukte: `invalid segment header at block 588 (SQLSTATE XX001)` in de trefwoordzoekopdracht, bij 4 gelijktijdige vragen die schrijven en verwijderen. Niet onderzocht; de database is weg. Vermoeden (niet bewezen): de BM25-index van `pg_textsearch`, die productie ook gebruikt.
- Ruwe uitkomsten: `eval/local/longmemeval/full-multi-temporal.json` (niet in git).

## 2026-12-15 — onderzoek XX001 `invalid segment header` (pg_textsearch 1.5.1)

- Aanleiding: 1 van 248 vragen in de zoekmeting faalde in de trefwoordzoekopdracht.
- Oorzaak: bekende fout in `pg_textsearch`, [upstream #640](https://github.com/timescale/pg_textsearch/issues/640) (gesloten 2026-12-03). Scoren met `<@>` buiten de BM25-indexscan kan een segmentpagina lezen die autovacuum of een spill/merge al heeft vrijgegeven. 1.6.1 noemt de reparatie.
- Wij zitten op dat pad: bij een filter op namespace kiest Postgres de btree-index op `namespace_id` en scoort de rijen daarna los (gezien in `EXPLAIN`). Een mislukte trefwoordarm laat de hele recall mislukken.
- Nagespeeld op 1.5.1 (testimage, `autovacuum_naptime=1`, `pgbench -c 8`: 60 rijen invoegen in een nieuwe namespace, de recall-query, rijen verwijderen): binnen enkele minuten brak elk van de 8 clients op deze fout, `magic=0x54504650` (vrijgegeven pagina).
- Tijdelijk, geen blijvende schade: daarna werken invoegen en zoeken op dezelfde index weer. Geen REINDEX nodig voor deze fout.
- Niet gedaan: 1.6.1 niet getest en niets gewijzigd aan `deploy/postgres/Dockerfile` of productie. De versie op de productieserver is niet nagekeken; het Dockerfile pint 1.5.1.

## 2026-12-15 — pg_textsearch 1.6.1 getest

- Testimage gebouwd uit `deploy/postgres` met build-args voor 1.6.1 (SHA-256 van de release-asset, gecontroleerd door de build). Postgres 17.12.
- Zelfde belastingtest als op 1.5.1, nu 20 minuten: 4496 transacties, 0 mislukt, geen `invalid segment header`, autovacuum liep 33 keer. Op 1.5.1 brak elk van de 8 clients binnen enkele minuten. Het is een stresstest, geen bewijs dat de fout onmogelijk is.
- Upgradetest: database op 1.5.1, image gewisseld, `ALTER EXTENSION pg_textsearch UPDATE TO '1.6.1'`; een bestaande BM25-index bleef bruikbaar zonder REINDEX. `go test ./...` groen vóór en na de upgrade.
- Let op bij productie: volgens de release-notes van 1.6.0 moeten indexen die al door de eerdere parallel-build/HOT- of onderbroken-VACUUM-fouten beschadigd zijn met REINDEX hersteld worden; upgraden alleen repareert dat niet.
- Niet gemeten: snelheid ten opzichte van 1.5.1. De testindex was na 270.000 ingevoegde en weer verwijderde rijen 3,1 GB; niet vergeleken met 1.5.1.
- `deploy/postgres/Dockerfile` en productie zijn niet gewijzigd.

## 2026-12-15 — Dockerfile naar pg_textsearch 1.6.1

- `deploy/postgres/Dockerfile`: versie 1.6.1 met de SHA-256 van beide release-assets. amd64-image gebouwd; voor arm64 alleen de download en checksum gecontroleerd.
- Ook getest: database op 1.5.1 met de nieuwe library zonder `ALTER EXTENSION` (catalog 1.5.1, library 1.6.1): de tests van `internal/db` en `internal/brain` groen.
- `docs/postgres-17-upgrade.md`: upgradestap voor bestaande databases toegevoegd.
- Productie niet gewijzigd; de gepubliceerde image verandert pas bij de volgende release.

## 2026-12-16 — back-ups afgeschermd

- Aanleiding: op productie stond `backups/` op 755 en de dumps op 644, dus elke gebruiker op de VPS kon het hele geheugen lezen.
- `scripts/backup-prod.sh`: `umask 077`. `docs/BACKUP.md`: eenmalige chmod voor bestaande mappen.
- Productie: script vervangen (enige verschil was de umask), `backups/` naar 700 en `chmod -R go-rwx`. `cortexiq-backup.service` daarna gedraaid: geslaagd, nieuwe dumps 600, niets in de map nog open voor groep of anderen.
- Niet gedaan: `CORTEXIQ_ENCRYPTION_KEY` en een versleutelde externe back-up.

## 2026-12-16 — `consolidation_clusters_found_total` aangesloten

- De teller stond altijd op 0: `Observation.ClustersFound` werd nergens ingevuld.
- `consolidateEpisodesToFacts` geeft het aantal clusters terug, `ConsolidationResult.ClustersFound` (`clusters_found`) draagt het naar de metric.
- Integratietest `TestIntegrationConsolidationCountsClusters`. Lokaal build en `go test ./...` groen; integratietests zijn lokaal overgeslagen (geen database) en draaien in CI.
- Nog niet uitgerold. Tag-scoped runs exporteren geen metrics, dat is niet veranderd.

## 2026-12-16 — v0.1.139 uitgerold

- Release `v0.1.139` (ed22e2f): tellerfix, back-ups alleen leesbaar voor de eigenaar, LongMemEval-eval. Geen migratie.
- `cortexiq-deploy 0.1.139` op strato-vps, van 0.1.138. Geverifieerde dump `backups/cortexiq-20261216T072515Z.dump`, rechten 600. Versie antwoordt als v0.1.139.
- Niet gedaan: de aparte Postgres-stap naar pg_textsearch 1.6.1 (`docs/postgres-17-upgrade.md`); productie draait nog de oude extensie.

## 2026-12-16 — namespace-tellingen in het dashboard

- Het namespaces-scherm telde in de browser over lijsten van maximaal 1000 rijen (vandaar de `+`), en telde onderliggende namespaces niet mee terwijl de tekst dat wel zei.
- `GET /api/v1/namespace-counts` telt in de database per namespace inclusief alles eronder, met dezelfde filters als de lijsten zelf (goals: alleen top-level). `app.js` gebruikt dit endpoint; de `+` is weg.
- Integratietest `TestIntegrationNamespaceCountsFollowTheTree` (draait in CI). Het scherm is niet in een browser bekeken. Nog niet uitgerold.

## 2026-12-16 — v0.1.140 uitgerold

- Release `v0.1.140` (4777d8c): namespace-tellingen in het dashboard. Geen migratie.
- `cortexiq-deploy 0.1.140` op strato-vps, van 0.1.139. Geverifieerde dump `backups/cortexiq-20261216T081203Z.dump`. Versie antwoordt als v0.1.140 en de geserveerde `app.js` gebruikt `/namespace-counts`. Het ingelogde scherm is niet bekeken.

## 2026-12-16 — pg_textsearch 1.6.1 op productie

- Postgres draait `cortexiq-postgres:0.1.139`. Hoofddatabase en memoryspace-database `cortexiq_ms_a_d6572dd5a4650184` staan op 1.6.1, beide BM25-indexen per database opnieuw opgebouwd en geldig. Dump vóór de memoryspace-stap: `backups/cortexiq-20261216T090211Z.*`.
- Het draaiboek noemde alleen de hoofddatabase, waardoor de memoryspace eerst was overgeslagen; `docs/postgres-17-upgrade.md` loopt nu over alle memoryspace-databases.
- Nog niet vastgesteld: of `invalid segment header` wegblijft; dat blijkt pas na een paar dagen verkeer.

## 2026-12-16 — `memoryspace status` en `memoryspace upgrade`

- Aanleiding: de pg_textsearch-upgrade sloeg een memoryspace-database over; met meer klanten is handwerk per database niet houdbaar.
- `cortexiq memoryspace status` toont per database schemaversie, extensieversies en ongeldige indexen en wijzigt niets (draait daarom zonder bootstrap, die zou migreren).
- `cortexiq memoryspace upgrade [--reindex]` draait migraties, `ALTER EXTENSION UPDATE` en waar nodig REINDEX van de BM25-indexen; extensie-update en REINDEX zitten in één transactie zodat een mislukte run bij de volgende weer opvalt.
- Bestanden: `internal/db/maintain.go`, `cmd/cli/memoryspace_maintain.go`, `cmd/cli/main.go`, tests ernaast, `docs/postgres-17-upgrade.md`.
- Integratietests geslaagd tegen een wegwerp-container met `cortexiq-postgres:0.1.139`. Niet getest: een echte versiesprong van een extensie. Nog niet uitgerold.

## 2026-12-16 — v0.1.141 uitgerold

- Release v0.1.141 (`fce2aad`) uitgerold van 0.1.140; dump vooraf: `backups/cortexiq-20261216T092044Z.dump`.
- `memoryspace status` op productie werkt en meldt voor beide databases: `vector` 0.8.7 geïnstalleerd, server biedt 1.0.0. Meegekomen met image `cortexiq-postgres:0.1.139`, want `deploy/postgres/Dockerfile` bouwt op de zwevende tag `pgvector/pgvector:pg17-trixie`.
- `memoryspace upgrade` is niet gedraaid; de sprong naar vector 1.0.0 is een apart besluit.

## 2026-12-16 — pgvector 1.0.0 getest op een kopie

- Productiedumps (`cortexiq-20261216T092044Z`, beide databases) teruggezet in een wegwerp-container op `cortexiq-postgres:17-bm25` (vector 0.8.7), daarna dezelfde data op `cortexiq-postgres:0.1.139` en `memoryspace upgrade` uit v0.1.141.
- Upgrade slaagde in 1s: vector 0.8.7 -> 1.0.0 en pg_textsearch 1.5.1 -> 1.6.1 in beide databases, `status` daarna ok.
- Top-10 vectorzoekopdrachten (exact en via HNSW, feiten en episodes, tot 200 per tabel) identiek aan 0.8.7, zowel vóór als na de SQL-upgrade.
- Productie niet gewijzigd.

## 2026-12-16 — pgvector 1.0.0 op productie, basis-image gepind

- `memoryspace upgrade` op productie: vector 0.8.7 -> 1.0.0 in beide databases, `status` daarna ok, hybride recall werkt. Dump vooraf: `backups/cortexiq-20261216T092455Z.*`.
- `deploy/postgres/Dockerfile` bouwt nu op `pgvector/pgvector:1.0.0-pg17-trixie` met digest, in plaats van de zwevende tag `pg17-trixie`.

## 2026-12-16 — Een memoryspace kan op een andere Postgres-server staan
- **Aanleiding**: voorbereiding op groei met betalende klanten: een grote of drukke memoryspace moet naar een eigen server kunnen zonder het model van een database per memoryspace te veranderen. Bo: "voeg nu de host-kolom toe aan de memoryspaces-tabel".
- **Migratie 75**: `memoryspaces.host TEXT NOT NULL DEFAULT ''`. Leeg is de server van de hoofddatabase; anders `host` of `host:port`, met de credentials uit `CORTEXIQ_STORE_DSN`. Bestaande rijen veranderen niet van gedrag.
- **Routering**: `db.ForHost` past de DSN aan; openen (`bootstrap`), `memoryspace status`, `memoryspace upgrade` en `Store.Delete` gebruiken hem. Delete moest mee: `DROP DATABASE IF EXISTS` op de hoofdserver zou slagen en de data op de andere server laten staan.
- **Scripts**: `backup-prod.sh` bereikt alleen de eigen Postgres en eindigt met een fout als een memoryspace elders staat; `restore-prod.sh` weigert zo'n memoryspace.
- **Niet gebouwd**: een commando om een memoryspace te verhuizen, en back-up van een andere server. `host` wordt voorlopig met de hand gezet, en een draaiende server leest hem pas na een herstart.
- **Verificatie**: `go build`, `go test ./...` groen, `bash -n` op beide scripts. `TestMemoryspaceHostIntegration` draait alleen met `CORTEXIQ_TEST_DSN` (CI), lokaal niet gedraaid. Niet uitgerold.
- **Uitgerold als v0.1.142**: commit `c1a9d90`, `cortexiq-deploy 0.1.142` na een volledige back-up (`cortexiq-20261216T105124Z`). Beide databases op schema 75, `memoryspace status` ok, `host` leeg. Nieuwe `backup-prod.sh` en `restore-prod.sh` op de server gezet; de back-up is daarna een keer gedraaid en geverifieerd (`cortexiq-20261216T105215Z`).

## 2026-12-16 — Bewijs onder de drempel reset de vervalklok niet meer
- **Aanleiding**: elk `evidence`-event zette de klok van 30 dagen terug, ook steun van 0,89. Op productie zaten alle 190 evidence-events onder de drempel en was 1 van de 14 `testing` stil; zonder die reset waren het er 10.
- **Wijziging**: `LapseHypotheses` slaat naast `counter` ook `evidence` over. Bewijs dat de status verandert schrijft een eigen event en reset de klok dus nog wel. Reden in het logboek is nu `no progress for N days`. Terughalen is ongewijzigd (maximaal twee keer automatisch).
- **Verificatie**: nieuwe integratietest (steun 0,89, verzwakking, zwakke tegenspraak) faalde voor de fix en slaagt erna. Niet uitgerold; de eerste vervalronde na uitrol laat naar schatting 13 hypotheses vervallen.

## 2026-12-16 — Klantenoverzicht voor de beheerder (`/ui/admin`)
- **Aanleiding**: Bo wil in één scherm alle klanten en hun memoryspaces kunnen zien.
- **Wijziging**: `GET /ui/admin` toont per account e-mail, sinds, admin/onbeperkt/uitgeschakeld, herinneringen, AI-calls vandaag, werkende tokens en de memoryspaces (naam, interne naam, host, herinneringen), plus geregistreerde memoryspaces zonder account. Link "Customers" op `/spaces/<naam>` en `/ui/account`, alleen voor de beheerder.
- **Keuzes**: alleen lezen en alleen tellingen, geen inhoud van klantgeheugen. Wie geen beheerder is krijgt 404. Geen migratie. Herinneringen komen uit `account_memoryspaces.memories` (stand bij de laatste schrijfactie), zodat de pagina geen database per klant hoeft te openen.
- **Bestanden**: `internal/webui/admin.go`, `internal/account/overview.go`, `internal/webui/account.go`, `internal/webui/spaces.go`, `cmd/cli/account_integration_test.go`.
- **Verificatie**: `go test ./...` groen, `TestAccountSignInIntegration` groen tegen een wegwerp-Postgres, pagina bekeken op desktop en op 375 px donker. Contrast en toegankelijkheid niet gemeten. Niet uitgerold.

## 2026-12-16 — v0.1.143 uitgerold
- Release v0.1.143 (`5858cb0`) uitgerold van 0.1.142 met `cortexiq-deploy`; dump vooraf: `backups/cortexiq-20261216T131121Z.dump`.
- Bevat het klantenoverzicht `/ui/admin` en de fix voor de vervalklok (`592d02a`).
- Na uitrol: `version` meldt v0.1.143, `memoryspace status` ok op beide databases (schema 75), geen fouten in de logs, `/ui/admin` zonder inlog geeft 303 naar `/ui/login`. De ingelogde pagina is op productie niet bekeken.

## 2026-12-17 — Een hypothese wordt alleen beoordeeld op feiten van na haar aanmaak
- **Aanleiding**: op productie werden 48 van de 50 `inferred` hypotheses `testing` zonder dat er één feit bestond dat jonger was dan de hypothese. Zonder open hypotheses bleef de evidence-cursor staan, dus de eerste hypothese werd getoetst aan oude feiten, waaronder haar bronfeiten. Op latere steun kwam geen enkele boven 0,85; `corroborated` is nooit bereikt.
- **Wijziging**: `consolidateHypothesisEvidence` geeft elke hypothese alleen de feiten uit de batch met een latere `created_at` (bronfeiten nooit), in één modelcall per set feiten. Automatisch terughalen matcht ook alleen op latere feiten. De cursor slaat feiten over die ouder zijn dan alle hypotheses.
- **Niet gewijzigd**: de drempel van 0,90 en de hypotheses die al `testing` staan.
- **Verificatie**: drie nieuwe integratietests faalden voor de fix en slagen erna; drie bestaande tests toetsten tegen het eigen bronfeit en kregen een later feit. `go test ./...` groen tegen een wegwerp-Postgres. Niet uitgerold.

## 2026-12-17 — v0.1.144 uitgerold
- Release v0.1.144 (`3ca90a7`) uitgerold van 0.1.143 met `cortexiq-deploy`; dump vooraf: `backups/cortexiq-20261217T015131Z.dump`. Geen migratie.
- Bevat de fix dat een hypothese alleen wordt beoordeeld op feiten van na haar aanmaak.
- Na uitrol: `version` meldt v0.1.144, `memoryspace status` ok op beide databases (schema 75), geen fouten in de logs, `/ui/` publiek 200. Het effect op promoties naar `testing` is nog niet gemeten; promoties van vóór deze uitrol niet meetellen.

## 2026-12-17 — Confidence van het oordeel gelogd bij promoties
- **Aanleiding**: een oordeel boven de drempel wordt een statusevent en die droeg geen `llm_confidence`, dus de evidence-log liet per constructie alleen oordelen onder 0,90 zien. Voor het besluit over de drempel is de hele verdeling nodig.
- **Wijziging**: de events `testing` en `corroborated` van de consolidator dragen `verdict`, `llm_confidence`, `facts_considered` en `fact_ids`, dezelfde velden als een evidence-event, plus de redenering. Een handmatige overgang naar `testing` blijft zonder.
- **Verificatie**: twee nieuwe integratietests, gedraaid in CI (Docker startte lokaal niet). Nog niet uitgerold.

## 2026-12-17 — Termen die een namespace niet opslaat (`remember.skip_terms`)
- **Aanleiding**: uitsluiten op term kon alleen in een JSON-bestand van één capture-hook op één laptop; een klant kon dat niet zelf instellen.
- **Wijziging**: namespace-instelling `remember.skip_terms` (één term per regel, hoofdletterongevoelig, substring op inhoud en tags), te zetten in het configuratiescherm van het dashboard. Lijsten van een namespace en haar ouders tellen op. Een treffer geeft `ErrSkipTerm` (wrapt `ErrWriteFiltered`, dus `200 skipped`); de check staat ook in `AdmitWrite`, zodat de tekst niet in `write_jobs` komt. Lukt het laden van de config niet, dan faalt de write.
- **Buiten scope**: goals, failures, hypotheses, context en import; bestaande herinneringen; een teller van tegengehouden writes.
- **Verificatie**: `go test ./...` groen zonder database; dashboardveld in de browser geprobeerd tegen een stub-API. De integratietest `TestIntegrationRememberHonorsSkipTerms` is in CI gedraaid (lokaal geen Docker), CI groen op `f878492`. Nog niet uitgerold.

## 2026-12-17 — v0.1.145 uitgerold
- Release v0.1.145 (`6df3ff2`) uitgerold van 0.1.144 met `cortexiq-deploy`; dump vooraf: `backups/cortexiq-20261217T161940Z.dump`. Geen migratie.
- Bevat `remember.skip_terms` (`f878492`) en de confidence bij hypothese-promoties (`71206ae`).
- Na uitrol: `version` meldt v0.1.145, `/ui/` 200, `app.js` bevat het nieuwe veld, geen foutregels in de logs. Daarna op productie geprobeerd in een wegwerpnamespace onder `/eval/` (9 gevallen: treffer, hoofdletters, tag, overerving, eigen term van een kind, async, na weghalen), alles zoals verwacht; namespace gepurged.

## 2026-12-17 — Onbekende namespace geeft 404
- **Aanleiding**: de dashboard-API antwoordde 400 op een namespace die niet bestaat.
- **Wijziging**: `brain.ErrNamespaceNotFound` mapt in `errStatus` naar 404. De Hermes-plugin maakte een ontbrekende namespace alleen aan bij 400 en zette capture uit bij 404; hij herkent nu `namespace not found` bij beide codes.
- **Verificatie**: `go test ./...` groen; `py -3 -m unittest discover -s integrations/hermes/tests` groen (12 tests, twee nieuw). Nog niet uitgerold: werk vóór de uitrol geïnstalleerde kopieën van de Hermes-plugin bij.

## 2026-12-18 — Dashboard opnieuw ontworpen (categoriestandaard)

- **Aanleiding**: Uiterlijk, indeling en overzicht van de "sterrenatlas" voldeden niet; gekozen voor een rustige developer-tool op het niveau van Linear en Vercel, donker als basis, drie kolommen.
- **Wijziging**: Nieuwe tokens en componenten in `internal/webui/static/app.css`; zijbalk met elke dagelijkse pagina als eigen item en teller bij Review (`app.js`); statistiektegels bovenaan Overview; dimmen van niet-gekozen regels verwijderd; mobiele kop liep buiten beeld, opgelost; admin-, spaces- en loginpagina in hetzelfde palet.
- **Verificatie**: Gerenderd tegen een nep-API op 1440, 1100 en 375 px: geen horizontale overflow, geen consolefouten, geen tekstcontrast onder 4,5 op Overview en Review (donker). `go test ./...` groen, behalve `internal/config` zolang er lokaal een API-token in de omgeving staat (zonder die variabele groen). DESIGN.md en .impeccable/design.json volledig vervangen. Niet getest tegen een echte database.

## 2026-12-18 — Release v0.1.146 gepubliceerd

- **Aanleiding**: Het dashboard-redesign moest als nieuwe release uit.
- **Wijziging**: Release `v0.1.146` (`5584b4d`) gepubliceerd; `docs/STATUS.md` bijgewerkt. Geen migratie.
- **Verificatie**: CI en Release-workflow groen. Nog niet uitgerold: productie draait `v0.1.145`.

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

## 2026-12-19 — Dashboard naar typografische tegels

- **Aanleiding**: de categoriestandaard van 18 december werd te generiek gevonden, met weinig overzicht; gewenst waren ook totalen op het overzicht.
- **Wijziging**: metro-tegelontwerp: zwarte grond, vierkante vlakken in cyaan, magenta, limoen en oranje, grote lichte kleine letters, tekstnavigatie. Overzicht met totalen (inclusief patronen en causale links), tegels voor wat op een beslissing wacht, en op brede schermen het nieuwste feit geopend in een cyaan contextkolom. Menu op telefoon is één schuifbare rij; de namespacekiezer blijft zichtbaar op 861–1000px. Login-, account-, spaces- en adminpagina's volgen hetzelfde palet.
- **Verificatie**: `go test ./internal/webui` geslaagd; contrast en overflow gemeten op acht pagina's in beide thema's (vóór de reviewfixes); 1440px en 375px opnieuw gerenderd; geen consolefouten. Alleen met testdata, niet tegen de echte database.

## 2026-12-19 — Release v0.1.147

- **Aanleiding**: tegelontwerp en hypothesewijzigingen uitbrengen.
- **Wijziging**: release `v0.1.147` gepubliceerd op commit d839211. Geen databasemigratie; de MCP-tool `confirm_hypothesis` is vervallen.
- **Verificatie**: CI, Benchmark en de Release-workflow geslaagd. Niet uitgerold.

## 2026-12-19 — Uitrol v0.1.147

- **Aanleiding**: `v0.1.147` naar productie brengen.
- **Wijziging**: uitgerold met `cortexiq-deploy 0.1.147` (vorige versie 0.1.145). Geverifieerde back-up: `/opt/cortexiq/backups/cortexiq-20261219T034235Z.dump`.
- **Verificatie**: het deployscript bevestigde de gezonde versie; app en UI draaien op image 0.1.147. Het dashboard is op productie niet visueel nagekeken.

## 2026-12-19 — OpenCode-capture: turns als episodes via een plugin

- **Aanleiding**: Bo gebruikt OpenCode (CLI én OpenChamber Desktop) naast Vibe en Claude Code; de turns uit die sessies ontbraken in CortexIQ. Gevraagd: hooks voor OpenCode die de turns als episodes naar CortexIQ sturen, volgens het bestaande capture-patroon.
- **Wijziging**: OpenCode als vierde capture-client, naar het Vibe-patroon. `internal/capture/opencode.go` (nieuw): `OpenCodeTurnInput` (één afgeronde turn op stdin: session, message-id, cwd, prompt, antwoord) en `BuildOpenCodeEpisodes` — namespace `/archief/opencode/<project>`, key `opencode:<session>:<message>:<deel>`, refs `session:`/`message:`, tags `sessie,opencode`, importance 0.3, `supersedes`, redaction en skipTerms gedeeld met de andere clients; honourt als enige per-turn-builder ook `CORTEXIQ_CAPTURE_ASSISTANT`. `cmd/cli/hook_opencode.go` (nieuw): `cortexiq hook run --client opencode`, fail-open zoals de andere hooks. `cmd/cli/hook_opencode_install.go` (nieuw): `cortexiq hook install opencode [--global] [--allow …] [--allow-all] [--dry-run]` schrijft de V2-plugin (`{ id, setup }`, zonder imports) naar `.opencode/plugins/cortexiq-capture/` (project) of `~/.config/opencode/plugins/cortexiq-capture/` (globaal, werkt in CLI én OpenChamber); uninstall verwijdert alleen bestanden met de CortexIQ-marker. De plugin luistert naar `session.execution.*`, `session.idle` en `session.status`, haalt de turn op via `ctx.session.context`, dedupliceert op bericht-id + tekstlengte (een gegroeid antwoord wordt onder dezelfde key opnieuw gestuurd) en serialiseert verzendingen per sessie via een promise-keten, zodat een kortere eerdere versie een complete nooit kan overschrijven. Gedeelde helpers (`hookAPIClient`, `hookPostEpisode`, `logCaptureHook`, `ensureCaptureConfig`) staan nu in `hook.go`; `hook_vibe.go`/`hook_vibe_install.go` gebruiken ze eveneens. Geïnstalleerd: binary ververst op `~/go/bin/cortexiq.exe`, plugin globaal geschreven, capture-config stond al aan (`allowAll`) en is ongemoeid gebleven op die keuze na.
- **Verificatie**: `go build ./...`, `go vet` en `go test ./internal/capture/ ./cmd/cli/` groen (10 nieuwe tests in `opencode_test.go`). Plugin-JS met `node --check` gevalideerd en end-to-end getest met een mock-`ctx` en een mock-HTTP-server: eventfilter, turn-paring, dedupe, volgordeserialisatie (kort antwoord vóór compleet antwoord onder dezelfde key) en de POST naar `/api/v1/remember` met de juiste namespace, key, refs en tags — eerst tegen een testbinary, daarna tegen de geïnstalleerde binary met de echte capture-config. **Nog niet geverifieerd in een echte OpenCode-sessie**: de exacte event-payloads en berichtvorm van OpenCode v2.4.3 zijn defensief gelezen (meerdere veldvarianten); de eerste echte turn moet in `~/.claude/cortexiq-archive/log.txt` terugkomen als `opgeslagen key=opencode:…`.

## 2026-12-20 — Knowledge graph als 3D-heelal

- **Aanleiding**: Bo wilde de graph futuristischer, in 3D, als planeten in een heelal.
- **Wijziging**: nieuw `internal/webui/static/graph3d.js`: eigen 3D-projectie en krachtenlayout op een 2D-canvas (geschaduwde planeten, ringen om de vier best verbonden entiteiten, sterren en nevels, langzaam draaien, slepen/zoomen/pijltjestoetsen). Cytoscape blijft het model, dus hoverkaart, zijpaneel en relatielijst zijn dezelfde. Schakelaar `3D space` / `2D flat` (keuze in localStorage, 3D standaard) en `Pause motion`; bij `prefers-reduced-motion` staat beweging uit. Route `/ui/graph3d.js` in `webui.go`, ook in `index.html`, `app.js` en `app.css`.
- **Besluit**: geen three.js of 3d-force-graph, dus geen nieuwe dependency.
- **Verificatie**: `go test ./internal/webui/` groen, `node --check` op beide scripts. In de ingebouwde browser met een nep-API (110 entiteiten): 3D, hover, klik, 2D-schakelaar en 375 px breed, zonder consolefouten. Niet gemeten: contrast, toegankelijkheid, snelheid bij 500 entiteiten, touch. Niet uitgerold.

## 2026-12-20 — Release v0.1.148 uitgebracht en uitgerold

- **Aanleiding**: Bo vroeg om een nieuwe release en uitrol (3D-graph, OpenCode-capture, benchmarkprotocol). Geen migratie.
- **Wijziging**: release `v0.1.148` op `d059773` (CI en Release-workflow groen), `cortexiq-deploy 0.1.148` op `strato-vps`, vorige versie 0.1.147. Geverifieerde back-up: `/opt/cortexiq/backups/cortexiq-20261220T082615Z.dump`.
- **Verificatie**: `cortexiq version` = v0.1.148/d059773, containers up, `/healthz` en `/ui/` op de UI-poort 200, `/ui/graph3d.js` 200, 0 error/panic/fatal in de logs van de eerste minuten. De 3D-graph is op productie niet in een browser nagekeken.

## 2026-12-20 — Repowise ingericht en weer teruggedraaid

- **Aanleiding**: Repowise opgezet volgens https://docs.repowise.dev/setup.md (alleen deze repo); daarna vroeg Bo om alles terug te draaien. Het programma zelf was intussen al van de machine verwijderd.
- **Wijziging**: git-hooks `post-commit`, `post-merge`, `post-rewrite`, `.mcp.json`, `.repowise/` en de regels in `.gitignore` verwijderd. Niets gecommit.

## 2026-12-21 — CortexIQ memory-provider voor Hermes op Windows

- **Aanleiding**: de CortexIQ-plugin moest ook in het lokale Windows-profiel komen. Op de VPS draaide de memory-provider al en de lokale MCP-koppeling was al verbonden.
- **Wijziging**: de mapplugin is vanuit `integrations/hermes` geïnstalleerd in `%LOCALAPPDATA%\hermes\plugins\cortexiq` (SHA-256 van `__init__.py` identiek aan de bron). `cortexiq.json` wijst naar `https://cortexiq.higaia.nl`, gebruikt `recall_scope: profile` en schrijft naar `/hermes/default`; `memory.provider` staat op `cortexiq`. Een aparte database-token `hermes-windows` (id 10) is aangemaakt en werkt zonder herstart van CortexIQ. Het eerste, onjuist uitgelezen token (id 9) is direct ingetrokken. Capture van assistent-antwoorden stond eerst op de plugin-default uit; op verzoek van Bo is `capture_assistant` daarna op `true` gezet, zodat ook assistent-antwoorden worden opgeslagen. De gateway-herstart hiervoor volgt nog.
- **Verificatie**: 12 unittests groen; `hermes plugins validate` op de geïnstalleerde map geslaagd; geauthenticeerde `GET /api/v1/stats` HTTP 200; recall binnen `/hermes/default` HTTP 200 met één resultaat; `hermes memory status` meldt provider `cortexiq`, status `ok` en `available`. De gateway is daarna herstart en de eerste echte capture is bevestigd als episode 3931 in `/hermes/default` (2026-12-21T08:37:53Z).

## 2026-12-22 — Proactieve recall-hook (thoughts), fase 1

- **Aanleiding**: Hindsight's "Thoughts"-blog liet zien dat geheugen dat meekijkt met het werk beter werkt dan eenmalig recallen bij het eerste bericht. Bo wilde dat idee in zijn eigen Claude Code-opzet.
- **Wijziging** (buiten deze repo, in `~/.claude`): `hooks/thoughts-core.js` (agent-onafhankelijke kern: wanneer checken, query, filter, dedup, opmaak) en `hooks/cortexiq-thoughts.js` (Claude Code-adapter, PostToolUse). Config in `cortexiq-thoughts/config.json`. Hook geregistreerd in `settings.json` met matcher `Read|Edit|Write|Bash|Grep`. De recall-latency is mediaan 425 ms en p90 2,3 s, daarom start de hook een los proces en geeft hij een klaarstaande thought pas bij de volgende toolaanroep terug.
- **Stand**: fase 1 staat aan (`inject: false`): alleen loggen in `cortexiq-thoughts/log.jsonl`. `minScore` 0.2, omdat een relevante treffer (fact 8469) 0,22 scoorde. Fase 2 is `inject: true`, fase 3 (oordeel terugschrijven) is nog niet gebouwd.
- **Verificatie**: met nepinvoer tegen de echte recall getest: log, dedup en het injectiepad (`additionalContext`) werken. In een echte sessie nog niet gezien; hij werkt pas vanaf een nieuwe sessie.
## 2026-12-22 — Thoughts-hook: twee gaten dichtgezet na de eerste echte test

- **Aanleiding**: een testsessie liet zien dat de hook in een echte sessie draait en logt (check 1,3 s, `injected: false`), maar dat PowerShell-aanroepen niet meetelden en dat mislukte tools nooit de trigger 'fout' gaven.
- **Wijziging**: de matcher in `~/.claude/settings.json` is nu `Read|Edit|Write|Bash|PowerShell|Grep` (op Windows is PowerShell hier de hoofdshell). Een tweede entry onder `PostToolUseFailure` roept dezelfde hook aan, omdat PostToolUse niet afgaat voor mislukte tools (bevestigd in de Claude Code-docs). In `hooks/cortexiq-thoughts.js` leest de adapter de fout uit `input.error` (niet interrupt) en geeft bij injectie de eigen eventnaam terug.
- **Verificatie**: met nepinvoer van een `PostToolUseFailure` voor PowerShell: trigger `fout`, recall 1,06 s, exit 0. Settings valide. In een echte sessie nog niet gezien; geldt vanaf een nieuwe sessie. De logregel van de testsessie (2518be94…) staat in de log van 29 december en telt niet mee in de beoordeling.
## 2026-12-22 — Thoughts-hook: kortere wachttijd na een fout

- **Aanleiding**: de hertest (sessie 9c8261c8) liet zien dat een fout binnen 60 s na een vorige check stil werd genegeerd en niet alsnog gecheckt werd; twee van de drie foutaanroepen verdwenen zo.
- **Wijziging**: in `~/.claude/hooks/thoughts-core.js` heeft `due()` nu een eigen wachttijd voor fouten, `minGapFailMs: 15000` (instelbaar in `config.json`). Voor tellingen blijft `minGapMs` 60000. Het plafond `maxChecks` geldt voor beide.
- **Verificatie**: `due()` getest met vaste tijdstippen: fout na 10 s geweigerd, na 20 s toegestaan, telling na 20 s geweigerd, na 70 s toegestaan, en niets meer bij het plafond. Niet in een echte sessie gezien. De hook werkt vanaf de eerstvolgende hookaanroep, een nieuwe sessie is niet nodig omdat het script bij elke aanroep opnieuw wordt gestart.

## 2026-12-22 — Thoughts-hook: fout voorop in de zoekvraag

- **Aanleiding**: in de foutcheck-test (sessie 6a781b58) begon de zoekvraag na een fout met de opdrachttekst, en elke check gaf bijna dezelfde treffers. Het verzoek woog kennelijk zwaarder dan de fout (vermoeden, niet gemeten).
- **Wijziging**: `buildQuery()` in `~/.claude/hooks/thoughts-core.js` zet na een fout de foutmelding (200) voorop, dan commando of pad (160), dan het verzoek ingekort tot 100 tekens. Bij een telling-check blijft het verzoek (300) voorop.
- **Verificatie**: `buildQuery()` getest met vaste invoer op volgorde en lengtes. Of de treffers er beter van worden, moet de log nog laten zien. Logregels met trigger `fout` van vóór deze wijziging zijn met de oude zoekvraag gemaakt.

## 2026-12-22 — Thoughts-hook: foutstaart en herhalingsfilter

- **Aanleiding**: vergelijking met de code van Hindsight Thoughts (`engine/sessions/watch.py`). Onze hook nam de eerste 200 tekens van een foutmelding, terwijl de fout in de staart staat, en ontdubbelde alleen op id en alleen als `inject` aan stond.
- **Wijziging** (in `~/.claude/hooks`): van een fout gaat nu de laatste 300 tekens de zoekvraag in. `thoughts-core.js` heeft `sameClaim()`: deelt de kortste van twee teksten 70% (`sameShare`) van zijn woorden met iets dat al gestuurd is of in dezelfde check zit, dan valt hij af als `zelfde`. De `sent`-state bewaart id en tekst en wordt ook in fase 1 geschreven, zodat de log laat zien wat fase 2 echt zou sturen (inclusief het plafond van 8 per sessie). De gelogde zoekvraag is verlengd tot 400 tekens.
- **Grenzen**: een fact in het Engels naast zijn Nederlandse bronepisode herkent de woordoverlap niet. Hindsight filtert ook op gedeelde bronnen; de recall-uitvoer geeft die niet mee.
- **Verificatie**: vaste invoer (binnen een check, tegen eerder gestuurd, oude state met alleen ids, foutstaart) en twee checks tegen de echte recall: de tweede stuurde niets, alle vijf als `herhaling`. In die echte check sloeg `zelfde` niet aan.

## 2026-12-22 — Code review van de Go-backend en Batch 1 (AuthZ & Isolation)

- **Aanleiding**: volledige security- en betrouwbaarheidsreview van `cmd/cli/` en `internal/`; daarna verzoek om het rapport op te slaan en Batch 1 direct op te lossen.
- **Wijziging**:
  - Rapport opgeslagen in `docs/code-review-2026-12-22.md`.
  - **C1** (`internal/brain/hypothesis.go`, `internal/brain/counter_hypothesis.go`): `verifiedFactIDs`, `attachSourceFacts`, `ConfirmHypothesis` en `proposeCounterHypothesis` filteren nu op `namespace_id` (en `deleted_at IS NULL` bij verificatie/bewijs/counter) zodat cross-namespace feiten niet meer gelezen of gekoppeld kunnen worden.
  - **C2** (`cmd/cli/mcp.go`, `internal/webui/memory.go`, `internal/webui/reasoning.go`, en `internal/brain/*.go`): `readOnlyMCP` faalt nu closed (400 bij lege/ongeldige JSON of batch-arrays, 413 bij >1 MiB) en `readOnlyToolGuard` is als `ToolHandlerMiddleware` toegevoegd; muterende WebUI-acties (`confidence`, `complete`, `abandon`, `update`, `confirm`, `reject`, `revive`, `reopen`, `refine`, `status`, `resolve`) eisen nu `POST`/`PUT` en gebruiken `readOptionalBody`; `requireWrite(ctx)` toegevoegd aan 33 ontbrekende muterende `Brain`-methodes (`episode.go`, `retract.go`, `purge.go`, `fact.go`, `goal.go`, `hypothesis.go`, `hypothesis_lapse.go`, `failure.go`, `causal.go`, `contradiction.go`, `context.go`, `mental_model.go`, `mental_model_settings.go`, `dedup.go`, `cleanup_sweep.go`, `write_jobs.go`, `schedule.go`).
  - **H8** (`internal/queries/queries.go`, `internal/queries/recall.sql.tmpl`, `internal/brain/brain.go`): `setNamespaces` behoudt `nil` als "alle namespaces" maar zet voor een niet-nil lege slice `no_namespaces` (`AND FALSE`); `resolveNamespaceIDs` geeft `[]int64{}` terug wanneer niets gevonden is.
  - **H11** (`internal/account/selfservice.go`): `CreateToken` controleert `admin`/eigendom en `disabled_at IS NULL` nu binnen de `FOR UPDATE`-transactie.
  - **H14** (`internal/oauth/cimd.go`): `cimdClient` controleert de `disabled`-vlag in Postgres ook bij cache-hits (zonder de TTL te resetten) en stopt vóór een uitgaande fetch wanneer een rij al uitstaat.
  - Regressietests toegevoegd in `cmd/cli/mcp_readonly_test.go`, `internal/queries/queries_test.go`, `internal/webui/webui_test.go` en `internal/brain/authz_test.go`.
- **Verificatie**: `go test ./cmd/cli ./internal/brain ./internal/queries ./internal/webui ./internal/account ./internal/oauth` geslaagd (exit 0; `internal/account` heeft geen testbestanden; integratietests met `CORTEXIQ_TEST_DSN` zijn niet gedraaid).

## 2026-12-22 — Code review Batch 2 (Safety & Data Loss)

- **Aanleiding**: vervolg op de code review in `docs/code-review-2026-12-22.md` — Batch 2.
- **Wijziging**:
  - **C4** (`internal/benchmark/runner.go`): `DeleteNamespace` wordt nu alleen nog uitgevoerd voor `/benchmark` of `/benchmark/...` (`isBenchmarkNamespace`); niet-benchmarknamespaces en verwijderfouten geven een expliciete fout terug.
  - **H7** (`internal/brain/purge.go`): `ESCAPE ''` gecorrigeerd naar `ESCAPE '\'` bij de child-namespacecontrole in `PurgeNamespace`.
  - **H10** (`internal/brain/causal.go`, `internal/webui/reasoning.go`): `TraceCausalChain` begrenst `maxDepth` op `[1, 25]` (default `10`), voorkomt cycli via `path`-array (`NOT (cl.<joinCol> = ANY(c.path))`), en limiteert het resultaat tot 500 rijen. `/api/v1/causal-links/{id}/trace` eist nu `GET` en valt terug op `"forward"`.
  - **H15** (`internal/brain/hypothesis.go`, `internal/brain/consolidate_hypothesis.go`, `internal/brain/goal.go`): statusovergangen en event-inserts voor hypotheses en goals draaien nu atomair in een transactie met `status`- en `deleted_at IS NULL`-guards (`ConfirmHypothesis` vergrendelt de rij `FOR UPDATE` en controleert `confirmed_fact_id IS NULL` vóór `insertFact`); `consolidate_hypothesis.go` voegt confidence- en `supported_by`-update samen in één bewaakte `UPDATE`.
  - **H16** (`internal/db/db.go`): `validateDimensionLock` schrijft alleen nog bij `errors.Is(err, pgx.ErrNoRows)` (met `ON CONFLICT (key) DO NOTHING`) en geeft andere leesfouten direct terug.
  - Regressietests toegevoegd in `internal/benchmark/benchmark_test.go`, `internal/brain/purge_test.go` en `internal/webui/webui_test.go`.
- **Verificatie**: `go test ./internal/benchmark ./internal/brain ./internal/db ./internal/webui` geslaagd (exit 0; integratietests met `CORTEXIQ_TEST_DSN` zijn niet gedraaid).

## 2026-12-22 — Code review Batch 3 (SSRF, Network & Secrets)

- **Aanleiding**: vervolg op de code review in `docs/code-review-2026-12-22.md` — Batch 3.
- **Wijziging**:
  - **C5** (`internal/noise/noise.go`): `openai_key` dekt nu ook `sk-proj-`/`sk-svcacct-` met `-`/`_`; `private_key_block` maskeert volledige multiline PEM-blokken (en afgekapte headers); `secret_assignment` dekt nu ook geciteerde waarden met spaties; `connection_string_credentials` dekt nu ook `rediss`, `amqps`, `http`, `https` en `ftp`.
  - **H6** (`internal/llmreg/models.go`, `internal/llmreg/store.go`, `internal/webui/models.go`, `internal/webui/webui.go`): `ValidateBaseURL` toegevoegd (weigert niet-http(s), userinfo, controletekens, metadata-hosts en link-local/unspecified IP's; lokaal `http://localhost`/private blijft werken voor Ollama/vLLM). `UpsertProvider` wist `api_key` wanneer `base_url` wijzigt zonder nieuwe key. `modelsPath` controleert nu op geparsede hostname (`isDeepInfraHost`). `ListModels` gebruikt een 20s-timeout en weigert cross-host/downgrade redirects; `webui/models.go` geeft `nil` mee i.p.v. `http.DefaultClient`. `ErrInvalidBaseURL` wordt als 400 teruggegeven.
  - **H12** (`internal/oauth/oauth.go`, `internal/webui/login.go`): `isLoopback` en `clientIP` gebruiken `net.SplitHostPort` + `net.ParseIP` (lost IPv6 `[::1]` op) en lezen alleen de laatste (rechter) geldige IP uit `X-Forwarded-For`. `webui/login.go` begrenst `l.counts` op `maxLoginBuckets` (10.000) en beperkt gelijktijdige SMTP-verzendingen via een semaphore (`maxMailInFlight = 8`), en valideert het XFF-IP.
  - **H13** (`internal/oauth/token.go`, `internal/oauth/store.go`): gedeelde `parseClientCreds` voor Basic Auth en form-params in `/oauth/revoke`; `Store.Revoke` draait nu atomair in één transactie en filtert op `client_id` wanneer geauthenticeerd.
  - **H20** (`cmd/cli/cli_env.go`, `cmd/cli/hook_install.go`, `cmd/cli/hook_vibe_install.go`, `cmd/cli/hook_vibe.go`, `cmd/cli/connect.go`, `cmd/cli/token.go`, `internal/clients/clients.go`, `internal/capture/episodes.go`, `internal/capture/vibe_desktop.go`, `internal/capture/gitseed.go`, `internal/capture/memorytag.go`, `internal/capture/inject.go`):
    - `cli_env.go`: maskeert alle variabelen met gevoelige deelstrings (o.a. `CORTEXIQ_API_TOKENS`) volledig als `[redacted]`.
    - `hook_install.go` / `hook_vibe_install.go`: shell-safe `shellQuote` voor `exe`.
    - `hook_vibe.go`: `vibe-last-payload.json` alleen nog weggeschreven als `CORTEXIQ_CAPTURE_DEBUG=1`.
    - `episodes.go`: trailing `/` afgedwongen op `cfg.Allow`-roots (voorkomt `/app` → `/app-secrets`).
    - `vibe_desktop.go`: inbox-capture respecteert nu default-inert (`AllowAll` of niet-lege `Allow`) en `cfg.Exclude` (bestaande `TestSweepVibeDesktopInbox` blijft groen).
    - `gitseed.go`: controleert nu `filterRefuses`, `cfg.Since`, `cfg.SkipTerms` en redigeert commit-onderwerpen via `Redact`.
    - `memorytag.go` / `inject.go`: `NeutralizeMemoryTags` stript losse `</cortexiq-memory>`/`<cortexiq-memory>`-tags uit geïnjecteerde regels.
    - `clients.go` / `connect.go` / `token.go`: weigert leidende `-` en control chars in `Target.Validate()`, redigeert literal tokens uit subprocess-fouten en raadt `--env-ref CORTEXIQ_API_TOKEN` aan.
  - Regressietests toegevoegd in `internal/noise/noise_test.go`, `internal/llmreg/models_test.go`, `internal/oauth/oauth_test.go`, `internal/capture/episodes_test.go` en `internal/capture/inject_test.go`.
- **Verificatie**: `go test ./internal/noise ./internal/llmreg ./internal/oauth ./internal/webui ./internal/clients ./cmd/cli` groen in de sandbox; `go test ./internal/capture` groen (`10.831s`, buiten de sandbox vanwege Windows-sandbox `unlinkat` op read-only `.git/objects/*` tijdens `TempDir`-cleanup). Integratietests met `CORTEXIQ_TEST_DSN` zijn niet gedraaid.

## 2026-12-22 — Code review Batch 4 (Reliability & Crashes)

- **Aanleiding**: afronding van de vier geprioriteerde fix-batches uit `docs/code-review-2026-12-22.md`.
- **Wijziging**:
  - **H17** (`internal/embedder/cache.go`, `internal/embedder/openai.go`): `pending.wg.Add(1)` staat nu vóór `inflight.LoadOrStore`, panics in de leader zetten `callInfo.err` vóór `wg.Done()`, en de gedeelde embed-call draait op een detached context met 60s-timeout zodat één geannuleerde aanroeper de wachtende callers niet raakt. `OpenAI.Embed` controleert `len(resp.Data) == 0`, `len(embedding) == o.dims` en weigert `NaN`/`Inf`.
  - **H18** (`internal/observability/metrics.go`, `pricing.go`, `persist.go`, `internal/llmreg/manual_price.go`, `internal/llmreg/models.go`, `internal/modelprice/prices.go`): tokentellingen worden op `>= 0` geklemd en gecheckt zonder `int64`-overflow; prijzen en kosten weigeren negatieve, `NaN`- en `Inf`-waarden individueel (`centsPerMTok` vangt overflow naar `Inf` af); `Restore` gebruikt `GetMetricWith` en slaat negatieve/`NaN`/`Inf`-waarden en label-mismatches over i.p.v. te crashen.
  - **H19** (`internal/benchmark/dataset.go`, `internal/benchmark/runner.go`, `internal/schedule/scheduler.go`): `Dataset.Validate` weigert lege `turn.Role`; `formatSession` gebruikt rune-veilige casing en valt terug op `"Unknown"`. `Scheduler.runNamespaces` filtert nu alleen niet wanneer `s.Namespaces == nil` (lege slice = niets draaien), bewaakt `s.Episodes`/`s.Changes` op `nil`, geeft voorrang aan `ctx.Done()`/`changes` om starvation te voorkomen, en vangt panics in hooks af.
  - **Worker & dedup** (`internal/brain/write_worker.go`, `internal/brain/write_jobs.go`, `internal/brain/dedup.go`): `runWriteJob` finaliseert met `context.WithoutCancel(ctx)` + 10s-timeout; `RecoverStaleWrites` markeert vastgelopen jobs met `attempts >= DefaultWriteWorkerConfig().MaxAttempts` als `failed` i.p.v. eindeloos te requeuen; `DedupeFacts` slaat groepen `< 2` over vóór `pickSurvivor`, filtert `deleted_at IS NULL AND valid_until IS NULL` in `loadDedupeMembers`, en vergrendelt de overlevende rij `FOR UPDATE` in `mergeFacts`.
  - Regressietests toegevoegd in `internal/observability/persist_test.go`, `internal/observability/pricing_test.go`, `internal/benchmark/benchmark_test.go` en `internal/schedule/scheduler_test.go`.
- **Verificatie**: `go test ./internal/embedder ./internal/observability ./internal/llmreg ./internal/modelprice ./internal/benchmark ./internal/schedule ./internal/brain` geslaagd in de sandbox (exit 0; integratietests met `CORTEXIQ_TEST_DSN` zijn niet gedraaid).

## 2026-12-22 — Capture uit Claude Code en OpenChamber stond stil

- **Aanleiding**: beurten in OpenChamber kwamen niet aan. In `~/.claude/cortexiq-archive/log.txt` stond vanaf 19:13 UTC steeds `no API URL`, ook voor Claude Code. De laatste geslaagde opslag was van 2026-12-20. Daarnaast riep de OpenCode-plugin `~/go/bin/cortexiq.exe` aan, dat niet meer bestond. Waarom de URL en het bestand verdwenen zijn, is niet achterhaald.
- **Wijziging** (buiten de repo): `apiUrl` toegevoegd aan `~/.claude/cortexiq-archive/config.json` (kopie van de oude in `config.json.bak-20261222`). `~/go/bin/cortexiq.exe` opnieuw gebouwd uit de working tree op f6e0247, inclusief de niet-gecommitte wijzigingen die daar op dat moment stonden.
- **Verificatie**: de Claude Code-hook sloeg 16 achtergebleven beurten van de lopende sessie op. Voor OpenCode is nog geen echte beurt gezien; de plugin laadt wel volgens `opencode.log`.

## 2026-12-22 — OpenCode-plugin las de berichtvorm van OpenCode 2.x niet

- **Aanleiding**: na het herstel van URL en binary kwam een OpenChamber-beurt nog steeds niet aan, zonder foutmelding. Een tijdelijk meetlogje liet zien dat de gebeurtenissen wel binnenkomen, maar dat berichten `type` hebben in plaats van `role`, en dat een gebruikersbericht zijn tekst in `text` heeft. De plugin vond daardoor geen gebruikersbericht en stopte stil.
- **Wijziging**: in `cmd/cli/hook_opencode_install.go` leest `roleOf()` ook `m.type` en `textOf()` ook `m.text`. Binary opnieuw gebouwd en de globale plugin opnieuw geïnstalleerd (meetlogje daarmee weg). Niet gecommit.
- **Verificatie**: `go build` geslaagd; de geïnstalleerde plugin met nagebootste berichten in die vorm geeft de juiste payload. Een echte OpenChamber-beurt is met deze versie nog niet gezien. Er is geen Go-test voor de plugin-JS.
- **Bevestigd** (22:18 UTC): een echte OpenChamber-beurt is opgeslagen onder `/archief/opencode/melodiq`.

## 2026-12-22 — Thoughts-hook ook in OpenChamber (alleen meekijken)

- **Aanleiding**: Bo gebruikt Claude Code en OpenChamber dagelijks; de review op 29-12 had te weinig gevarieerde regels.
- **Wijziging** (buiten de repo): nieuwe plugin `~/.config/opencode/plugins/cortexiq-thoughts/` geeft afgeronde tools door aan `~/.claude/hooks/cortexiq-thoughts.js`. Voor `client: opencode` wordt nooit geïnjecteerd. Logregels hebben nu een veld `client`; OpenCode-sessies beginnen met `oc_`.
- **Ook gerepareerd**: de adapter negeerde `allowAll` uit de capture-config, dus de thoughts-hook logde in Claude Code tot nu toe alleen in cortexiq. Nu alle projecten, min `exclude` en `skipTerms`.
- **Verificatie**: plugin laadt volgens `opencode.log`; met nagebootste gebeurtenissen komt er een juiste logregel. Nog geen echte beurt gezien. Het veld voor de exitcode van een mislukt commando is een aanname.
- **Bevestigd** (22:23 UTC): een echte OpenChamber-beurt in `melodiq` gaf een logregel. De foutroute is niet in een echte beurt gezien, maar in `opencode.db` hebben mislukte shellcommando's `status: completed` met `metadata.exit = 1`, zoals de plugin aanneemt.

## 2026-12-23 — Omzetter voor Hindsight-banken

- **Aanleiding**: `cortexiq import` leest alleen zijn eigen exportformaat; Hindsight kent andere fact types.
- **Wijziging**: nieuw commando `cortexiq hindsight-convert <archief.zip> -n <namespace> [-o bestand] [--observations]` (`internal/hindsight/`, `cmd/cli/hindsight.go`, `cmd/cli/main.go`). Leest de zip van `hindsight-admin export-bank`, zonder database. `world` en `experience` worden episodes; observations alleen op verzoek, als fact met confidence 0.7. Te lange teksten worden gesplitst, tags genormaliseerd (tag `hindsight` erbij, max 8).
- **Niet meegenomen**: entiteiten, causale links, mental models, directives, webhooks, originele documenttekst.
- **Verificatie**: unit-test via de echte import-validatie (dry-run), en drie testarchieven uit de Hindsight-repo (tot 1812 episodes, 131 observations) zonder geweigerde records. Nog niet gedraaid op een eigen bank; niets geïmporteerd. Gecommit als 4bdda87.
- **Droge run op een echte bank** (proefexport `bojan` van 2026-11-20): 358 documenten, 969 episodes, 631 observations als fact, 3 dubbelen, 0 geweigerd. 354 tags vielen weg door de grens van 8; `session:`-tags komen daarom nu achteraan. Niets geïmporteerd; de lokale kopie is verwijderd.

## 2026-12-23 — hindsight-convert kan uitsplitsen op tag

- **Aanleiding**: een bank mengt onderwerpen; alles in één namespace is ongewenst.
- **Wijziging**: `--split tag=/namespace` (herhaalbaar, eerste die past wint), `--list-tags` om tags met aantallen te zien. Wat geen route krijgt gaat naar `-n`. Een observation zonder passende eigen tag volgt de feiten waaruit hij is gebouwd. De tag die de route bepaalt blijft altijd behouden.
- **Verificatie**: unit-test en een testarchief van Hindsight (415 records naar de route, 197 naar de rest). Niet opnieuw op de eigen bank gedraaid. Gecommit als 4bdda87.
- **Uitgesplitste droge run** op een eigen proefbank: 969 episodes, verdeeld over bestaande namespaces; het grootste deel heeft nog geen route. Niets geïmporteerd, lokale kopie verwijderd.

## 2026-12-23 — hindsight-convert leest ook een JSON-lijst

- **Aanleiding**: oude back-ups zijn een platte JSON-lijst (vorm van `memories/list`), niet de zip van `export-bank`.
- **Wijziging**: een invoerbestand met extensie `.json` wordt als lijst gelezen (ook `{"items": [...]}`); `--split`, `--list-tags` en `--observations` werken hetzelfde.
- **Verificatie**: unit-test en een droge omzetting van een eigen back-up: 491 episodes, 466 observations, geen record zonder datum. Niets geïmporteerd. Gecommit als 5a5d81b.
- **Oude Hindsight-datamap uitgelezen**: op een kopie in een afgesloten tijdelijke container, daarna kopie, container en image verwijderd. De JSON staat buiten de repo. Droge omzetting: 1824 episodes, 973 observations. Niets geïmporteerd.
- **Proefimport op productie**: eerst een volledige back-up (`scripts/backup-prod.sh`, zonder opschonen), daarna 4 oude episodes geïmporteerd met `/cortexiq import -` in de servercontainer. Aantal en afwezigheid van dubbelen nagekeken met recall. Daarna, na een nieuwe back-up, nog 50 episodes (54 in totaal, geen dubbele).

## 2026-12-23 — Overgenomen zinnen als feit, en `--strip`

- **Aanleiding**: bij geïmporteerde herinneringen (al één korte feitzin) weigerde de grounding-controle de feiten, en het cluster kwam elke ronde terug.
- **Wijziging**: na de tweede poging blijft een overgenomen zin staan als hij kort is, geen vraag is en niet in de ik- of je-vorm staat; anders valt hij weg zonder fout, zodat het cluster als afgehandeld telt. `hindsight-convert --strip "<tekst>"` verwijdert een verkeerd label uit elke herinnering.
- **Verificatie**: unit-tests in `internal/reasoner` en `internal/hindsight`. Nog niet uitgerold op productie.
- **Correctie in de proefimport**: een aantal herinneringen met een verkeerd label ingetrokken (soft delete) en zonder label opnieuw geïmporteerd. Daarna, na een nieuwe back-up, nog 50 episodes met `--strip` (104 in totaal, geen dubbele). Op 2026-12-24 nog 50 (154 in totaal, geen dubbele), weer na een back-up; door de grens van 8 tags vielen op enkele episodes tags weg. Daarna nog 50 (204 in totaal). Daarna nog 50 (254 in totaal).

## 2026-12-24 — hindsight-convert: algemene tags eerst laten vallen

- **Aanleiding**: door de grens van 8 tags vielen inhoudelijke tags weg, terwijl tags die op bijna elke herinnering staan weinig zeggen.
- **Wijziging**: nieuwe herhaalbare vlag `--last <tag>`: die tags vallen als eerste af (na sessie-tags). Letters met accenten worden nu in ASCII geschreven in plaats van een woord te breken.
- **Verificatie**: unit-test in `internal/hindsight`; op een portie van 50 bleven 23 specifieke tags meer behouden. Geldt alleen voor nieuwe imports.

## 2026-12-24 — Geïmporteerde episodes op tag verhuisd naar een onderliggende namespace

- **Aanleiding**: een onderwerp met veel herinneringen krijgt zo een eigen namespace, in plaats van alleen een tag.
- **Werkwijze**: back-up, de betreffende episodes soft delete (`forget`), opnieuw geïmporteerd met `hindsight-convert --split <tag>=/namespace`. Er rustten nog geen feiten op.
- **Verificatie**: 94 verhuisd, precies die 94 verwijderd, geen dubbele; 254 episodes blijven samen. Volgende porties worden op dezelfde manier gesplitst. Daarna nog 50 gesplitst geïmporteerd (304 in totaal). Daarna nog 50 (354 in totaal).

## 2026-12-24 — v0.1.149 uitgebracht en uitgerold op productie

- **Aanleiding**: productie draaide nog zonder de soepelere grounding-controle, dus geweigerde clusters kwamen elke ronde terug.
- **Wijziging**: release `v0.1.149` (grounding, `hindsight-convert`, code review batches 1-4, OpenCode-capture; geen migratie), uitgerold met `cortexiq-deploy` en een gecontroleerde back-up.
- **Verificatie**: CI groen, productie meldt v0.1.149, containers draaien, geen waarschuwingen of fouten bij het opstarten. Een consolidatieronde met de nieuwe controle is nog niet gezien.

## 2026-12-24 — Dashboard: override zichtbaar op de Config-knop

- **Aanleiding**: aan de namespace-lijst was niet te zien waar een eigen configuratie geldt.
- **Wijziging**: nieuw endpoint `/api/v1/namespace-overrides` (`NamespaceOverrideKeys`). De Config-knop is gevuld bij een eigen override en gestippeld omrand als alleen een bovenliggende namespace er een heeft; de tooltip noemt de sleutels.
- **Verificatie**: tests in `internal/brain` en `internal/webui` (de integratietest voor het endpoint draait alleen in CI), in de browser bekeken met nagebootste data. Nog niet uitgerold.

## 2026-12-24 — v0.1.150 uitgebracht en uitgerold

- **Wijziging**: override-markering in de namespace-lijst; geen migratie. Uitgerold met een gecontroleerde back-up.
- **Verificatie**: productie meldt v0.1.150, geen waarschuwingen of fouten bij het opstarten.
- **Open**: in één namespace weigert de modelrouter een prompt (403, inhoudsbeleid); het checkpoint blijft daar staan en het cluster komt elke ronde terug.

## 2026-12-24 — Geweigerde prompt stopt de consolidatie niet meer

- **Aanleiding**: de modelrouter weigert een prompt op inhoudsbeleid (403); het cluster kwam elke ronde terug en het checkpoint bleef staan.
- **Wijziging**: bij een weigering op inhoudsbeleid bij het uittrekken van feiten wordt de fout één keer gemeld en telt het cluster als afgehandeld (`reasoner.IsContentRefusal`). Andere 403's, limieten en storingen worden nog steeds opnieuw geprobeerd. De episodes blijven bewaard.
- **Verificatie**: tests in `internal/reasoner` en `internal/brain`. Nog niet uitgerold.

## 2026-12-24 — Feiten dragen de datum van hun bron, niet van de consolidatie

- **Aanleiding**: geïmporteerde herinneringen uit maart tot en met mei leverden feiten op met `valid_from` in december; zoeken op periode sloeg ze over.
- **Wijziging**: consolidatie zet `valid_from` op de vroegste `occurred_at` van de bron-episodes (terugval: nu); een later verwerkte, oudere bron schuift de datum terug. `scripts/backfill-fact-valid-from.sql` doet hetzelfde voor bestaande feiten en laat door aanroeper of import gekozen datums staan.
- **Verificatie**: nieuwe integratietest; `go test ./... -p 1` groen tegen een tijdelijke Postgres. Backfill alleen als proef gedraaid (productie: 9965 feiten, teruggedraaid). Niet uitgerold.

## 2026-12-24 — v0.1.151 uitgerold en rest van de import

- **Uitrol**: v0.1.151 (geweigerde prompt stopt de consolidatie niet meer), geen migratie, gecontroleerde back-up, geen waarschuwingen of fouten bij het opstarten.
- **Import**: de resterende 137 records uit de back-up van 3 mei (droogloop eerst, 0 mislukt). `/hindsight/bojan` 127 → 147, `/hindsight/bojan/suno` 175 → 292.
- **Open**: de latere mei-records uit de back-up van 31 mei zijn niet geïmporteerd.

## 2026-12-24 — v0.1.152 uitgerold en oude feitdatums bijgewerkt

- **Uitrol**: v0.1.152 (feit krijgt de datum van de vroegste bron), geen migratie, gecontroleerde back-up `cortexiq-20261224T090636Z.dump`, 0 herstarts.
- **Backfill**: `scripts/backfill-fact-valid-from.sql` op productie, 10008 feiten; geen feit met `valid_until` vóór `valid_from`.

## 2026-12-24 — Proefimport van 100 mei-records

- **Aanleiding**: eerst meten wat de back-up van 31 mei oplevert voor de rest wordt ingelezen.
- **Import**: 100 records in vijf blokken van 20, alleen van na de back-up van 3 mei (de eerdere records in die back-up zijn grotendeels herschreven versies van al ingelezen herinneringen). 94 in `/hindsight/bojan`, 4 in `suno`, 2 in `/user`; 0 mislukt. Terug te vinden als episodes met id > 4736. Back-up van ervoor: `cortexiq-20261224T090636Z.dump`.
- **Uitkomst**: ongeveer 110 feiten, op het oog zo'n 15 overlappend; veel eenmalige installatiestappen en verwarring tussen Bo en de assistent "bojan".
- **Open**: 1455 records; één ronde kan het redeneerbudget (250) opmaken, zoals bij `suno` gebeurde.

## 2026-12-24 — Rest van mei geimporteerd na voorfilter

- **Aanleiding**: de proefimport gaf vooral ruis (handelingen van de assistent, eenmalige stappen).
- **Filter** (script buiten de repo): alleen na 3 mei, geen observaties, uit Hermes-gesprekken alleen wereldfeiten, bijna gelijke teksten een keer, records met mogelijke sleutels apart. 132 records, waarvan 19 al in de proefportie.
- **Import**: 113 records, 0 mislukt (episodes id > 4838): 108 `/hindsight/bojan`, 4 `/user`, 1 `/user/prive`. Back-up: `/opt/cortexiq/backups/voor-mei-import-20261224.dump` (wordt niet automatisch opgeruimd).
- **Opgemerkt**: in een `suno`-ronde weigerde de modelroute een prompt wegens inhoudsbeleid (403 `content_policy_refused`).

## 2026-12-24 — Live Hindsight na 31 mei geimporteerd

- **Aanleiding**: de live Hindsight-bank bevatte records van na de laatste back-up die niet in CortexIQ stonden.
- **Besluit**: eerst voorfilteren (geen observaties, geen mogelijke sleutels, geen bijna gelijke teksten of eenmalige stappen), daarna alles uit die selectie inlezen.
- **Import**: 819 records, 0 mislukt (episodes id > 4951): 573 `/hindsight/bojan`, 105 `suno`, 123 `/user/prive`, 18 `/user`. Back-up: `/opt/cortexiq/backups/voor-live-import-20261224.dump` (wordt niet automatisch opgeruimd).
- **Open**: consolidatie loopt nog; duplicaten en fouten daarna controleren. De indeling is op trefwoord gedaan, dus kan records verkeerd plaatsen.

## 2026-12-24 — Planner werkt een achterstand zelf weg

- **Aanleiding**: een ronde verwerkt per namespace een blok, en de planner probeerde daarna maar een keer opnieuw. Na een grote import bleef de rest liggen tot een nieuwe herinnering of de timer.
- **Aanpak**: na de herkansing volgt er nog een zolang de checkpoints van een namespace opschuiven (`Position`, via `ConsolidationPosition`). Wat niet opschuift valt af, zodat een blijvend falend blok geen reeks modelaanroepen geeft.
- **Gewijzigd**: `internal/schedule/scheduler.go` (+test), `internal/brain/progress.go`, `cmd/cli/consolidate.go`. `go test ./...` groen; de integratietests zonder testdatabase zijn overgeslagen. Nog niet uitgerold.

## 2026-12-24 — v0.1.153 uitgerold

- **Uitrol**: v0.1.153 (planner blijft een achterstand opnieuw proberen), geen migratie, gecontroleerde back-up `cortexiq-20261224T175505Z.dump`; app en dashboard draaien.
- **Niet gezien**: het nieuwe gedrag is nog niet op productie waargenomen, omdat er geen achterstand meer was.

## 2026-12-27 — ChatGPT-CIMD met private_key_jwt naast none geweigerd

- **Aanleiding**: ChatGPT koppelen gaf op `/oauth/authorize` "Unknown client. Register the client or check its client_id." (`invalid_request`). ChatGPT gebruikt CIMD met `client_id` `https://chatgpt.com/oauth/client.json`; dat document publiceert `token_endpoint_auth_methods_supported: ["none","private_key_jwt"]` naast het legacy singular `token_endpoint_auth_method: "private_key_jwt"`. `fetchCIMD` keek alleen naar het singular veld en wees de client af, waarna `parseAuthorize` elke fout als "Unknown client" toonde.
- **Wijziging**: `cimdAuthMethod` in `internal/oauth/cimd.go` volgt nu MCP SEP-3149: de plural lijst is leidend wanneer aanwezig en de keuze is de doorsnede met wat de server ondersteunt (`none`, want er is geen JWKS voor `private_key_jwt`); alleen zonder plural valt het terug op het singular veld. `authorize.go` logt nu een waarschuwing met de onderliggende fout bij een niet-opgeloste client. Tests in `internal/oauth/oauth_test.go` met het echte ChatGPT-document en de randgevallen.
- **Verificatie**: `go test ./internal/oauth/ ./cmd/...` groen; vanaf de VPS geeft `https://chatgpt.com/oauth/client.json` direct 200 zonder redirect.
- **Uitrol**: v0.1.154 (release-workflow groen), gecontroleerde back-up `/opt/cortexiq/backups/cortexiq-20261226T235732Z.dump`, app en dashboard draaien. Productie geeft op `/oauth/authorize` met het echte ChatGPT-document nu de consentpagina "Connect ChatGPT" (HTTP 200) in plaats van "Unknown client".

## 2026-12-27 — Dedup voegde gewijzigde waarden en ontkenningen samen

- **Aanleiding**: een nieuw feit met cosine >= de dedup-drempel (standaard 0.85) werd zonder controle in het oude gevouwen; alleen de tekst van het oude bleef over en `DetectContradictions` draaide niet. Bevestigd met een integratietest (getal gewijzigd, "not" toegevoegd) en met de productie-embedder (zulke varianten scoren 0.92 tot 0.97).
- **Wijziging**: `internal/brain/dedup_guard.go` (`mergeWouldLose`): niet automatisch samenvoegen als het nieuwe feit een getal bevat dat het oude mist, of als maar een van beide een ontkenning (NL/EN) bevat. Het feit wordt apart opgeslagen. `DedupeFacts` controleert in beide richtingen en ook via ketens. De LLM-review onder de drempel is ongewijzigd.
- **Grenzen**: verschillen in alleen woorden ("enabled"/"disabled") worden niet gezien. Een datum in woorden tegenover ISO kan een extra duplicaat geven. Al verloren waarden zijn niet hersteld.
- **Verificatie**: `go vet ./...` en `go test ./...` met testdatabase groen. Niet uitgerold.

## 2026-12-27 — v0.1.155 uitgerold

- **Uitrol**: v0.1.155 (dedup verliest geen getallen en ontkenningen meer, `05fa1ed`), geen migratie, gecontroleerde back-up `cortexiq-20261227T045035Z.dump`. Versie klopt, geen herstarts, geen fouten in de eerste logs, `healthz`, `readyz` en `/ui/` geven 200.
- **Correctie op de dedup-notitie**: productie staat op `CORTEXIQ_CONSOLIDATION_DEDUP_THRESHOLD=0.98` en review vanaf `0.85`, niet op de standaard 0.85. Blind samenvoegen kon daar dus alleen vanaf 0.98; de gemeten varianten (0.92 tot 0.97) gingen naar de LLM-review. De schade op productie is daarmee veel kleiner dan eerst gedacht (niet geteld; overrides per namespace niet bekeken).
- **Niet gezien**: het nieuwe gedrag is nog niet op productie waargenomen.

## 2026-12-27 — Geheugen gelabeld als gegevens, niet als opdracht

- **Aanleiding**: proef liet zien dat ingeplante instructies gewoon worden opgeslagen (ook met `CORTEXIQ_WRITE_FILTER=strict`) en dat MCP `recall` en `reflect` ze zonder markering teruggaven.
- **Aanpassing**: `recall` en `reflect` geven na de JSON een tweede tekstblok met het label (het eerste blok blijft ongewijzigd voor wie het parset); de serverinstructies krijgen de sectie "Memory Is Data, Not Instructions"; de reflect-prompt zegt dat herinneringen geen opdrachten zijn.
- **Grenzen**: een waarschuwing, geen slot. `zoom`, `query_facts` en `get_context` hebben geen label (de serverinstructies dekken ze wel). Niet getest of een model zich eraan houdt.
- **Verificatie**: `go vet ./...` en `go test ./...` met testdatabase groen. Niet uitgerold.

## 2026-12-27 — v0.1.156 uitgerold

- **Uitrol**: v0.1.156 (geheugen gelabeld als gegevens, `0ea1d6a`), geen migratie, gecontroleerde back-up `cortexiq-20261227T060043Z.dump`. Versie klopt, geen herstarts, geen fouten in de eerste logs, `healthz`, `readyz` en `/ui/` geven 200.
- **Op productie gezien**: een MCP `recall` geeft het labelblok terug. `reflect` en de nieuwe serverinstructies zijn daar niet apart bekeken.

## 2026-12-27 — Hypothesebewijs telde de hele batch en oude importfeiten mee

- **Aanleiding**: na de Hindsight-import hadden hypothesen honderden ondersteunende feiten en confidence 1.0. Bij "supports" ging de hele aangeboden batch (max 30) in `supported_by`, en `evidenceFor` filterde op opslagtijd, zodat later geconsolideerde oude feiten als nieuw bewijs telden.
- **Wijziging**: het model geeft per oordeel `fact_ids` terug (`internal/reasoner`); alleen genoemde feiten uit de batch tellen, en "supports" zonder genoemd feit wordt genegeerd (wel gelogd in de serverlog). `evidenceFor` filtert op `factRecordedAt` (tijd van de bron-episode). Hypothese-events krijgen `cited_fact_ids`.
- **Grenzen**: bestaande tellingen en statussen op productie zijn niet hersteld. Of het productiemodel `fact_ids` goed invult is niet getest; vult het niets in, dan komt er geen steun meer bij.
- **Verificatie**: `go vet ./...` en `go test ./...` met testdatabase (tijdelijke container) groen, twee nieuwe integratietests. Niet uitgerold.

## 2026-12-27 — Bronfeiten tellen niet meer als steun

- **Aanleiding**: een nieuwe hypothese en zijn tegenhypothese begonnen met hun bronfeiten in `supported_by`, zodat de bewijstelling meetelde wat de hypothese had opgeleverd.
- **Wijziging**: beide inserts laten `supported_by` leeg; dashboard toont dan "nothing yet", en de MCP-prompt legt `support_episodes` 0 uit.
- **Grenzen**: bestaande rijen zijn niet aangepast. Het dashboard is niet in de browser bekeken.
- **Verificatie**: `go vet ./...` en `go test ./...` met testdatabase (tijdelijke container). Niet uitgerold.

## 2026-12-27 — v0.1.157 uitgerold

- **Uitrol**: v0.1.157 (hypothesebewijs: alleen genoemde en latere feiten, geen bronfeiten; `fbffd75`, `d9a928e`), geen migratie, gecontroleerde back-up `cortexiq-20261227T123451Z.dump`, via `cortexiq-deploy`. Versie klopt, geen herstarts, geen fouten in de eerste logs, `healthz`, `readyz` en `/ui/` geven 200.
- **Niet gezien**: nog geen hypothese-event met `cited_fact_ids` op productie.
- **Niet hersteld**: bestaande supporttellingen en corroborations.

## 2026-12-27 — Oude hypothesebeoordelingen op productie gereset

- **Aanleiding**: supporttellingen, confidence en statussen van vóór v0.1.157 rustten op hele batches en oude importfeiten; 39 van de 51 afwijzingen vielen zonder dat er een later feit bestond.
- **Actie** (na akkoord, in één transactie per database, eerst met rollback geproefd): `supported_by` geleegd en confidence terug naar de beginwaarde voor alle niet-bevestigde hypothesen; in de hoofddatabase 4 (438, 298, 367, 476) naar proposed en 39 afwijzingen heropend als proposed, elk met een logregel van actor `reset-v0.1.157`. Lapsed, 12 afwijzingen, de memoryspace-statussen en de 2 bevestigde hypothesen zijn niet van status veranderd.
- **Back-up vooraf**: `cortexiq-20261227T123950Z.dump` plus beide memoryspaces.
- **Niet hersteld**: datering, aliassen, duplicaten, patronen en tegenstrijdigheden.

## 2026-12-27 — Bojan samengevoegd met Bo op productie

- **Actie** (na akkoord, hoofddatabase, één transactie): entiteit `bojan`/`bo` naar `Bo` op 596 feiten en in de relaties (1030 from, 207 to); 12 zelfverwijzingen en 7 dubbele relaties zacht verwijderd. Back-up vooraf `cortexiq-20261227T125839Z.dump`.
- **Niet aangepast**: feitteksten, samengestelde namen (`Bojan van der Heide`, `bojan ui`, `Bo (gebruiker)`), de memoryspaces.
- **Open**: er is geen aliasregel bij het wegschrijven, dus nieuwe feiten kunnen weer onder `Bojan` binnenkomen.

## 2026-12-28 — Gewijzigde instellingen van een werk zijn geen tegenspraak

- **Aanleiding**: tempowijzigingen bij twee nummers (150/128 BPM en 66/60 BPM, uit de Hindsight-import) stonden als open tegenspraak.
- **Actie**: de prompt van `ReasonContradiction` noemt een bewuste wijziging aan een werk in uitvoering nu een vervanging, nooit een tegenspraak; varianten zonder herkenbare volgorde zijn "compatible". `go build` en de tests van `internal/reasoner` en `internal/brain` slagen.
- **Niet gedaan**: niet op het productiemodel gemeten, niet uitgerold; de open meldingen zijn niet afgesloten.

## 2026-12-28 — Release v0.1.158 uitgerold

- **Uitrol** (na akkoord): v0.1.158 (`9f12d46`), geen migratie, gecontroleerde back-up `cortexiq-20261228T002353Z.dump`, via `cortexiq-deploy`. Versie klopt, app en dashboard draaien, geen fouten of waarschuwingen in de eerste logs.
- **Data** (op verzoek): tegenspraken 155 t/m 159 als geen conflict afgesloten; feiten niet gewijzigd.
- **Niet gezien**: nog geen nieuwe revisie door de aangepaste regel op productie beoordeeld.

## 2026-12-29 — Aliasregel voor entiteiten bij het wegschrijven

- **Aanleiding**: `Bojan` en `Bo` zijn op productie samengevoegd, maar nieuwe feiten konden weer onder `Bojan` binnenkomen.
- **Wijziging**: tabel `entity_aliases` (migratie 00076); `insertFact` en `storeRelationship` passen de alias toe (dichtstbijzijnde namespace wint, `/` geldt overal). Samenvoegen en hernoemen leggen zelf een alias vast. Nieuw: `cortexiq alias add|list|remove`.
- **Grenzen**: bestaande rijen worden niet herschreven. De eerdere SQL-samenvoeging op productie liet geen alias achter; na uitrol eenmalig `/cortexiq alias add bojan Bo` draaien. Alleen de exacte naam telt, niet "Bojan van der Heide".
- **Verificatie**: `go test ./...` met testdatabase groen, twee nieuwe integratietests. Niet uitgerold.

## 2026-12-29 — v0.1.159 uitgerold

- **Uitrol** (na akkoord): v0.1.159 (`d5252ce`, aliasregel), migratie 00076 (schema 76), gecontroleerde back-up `cortexiq-20261229T023319Z.dump`, via `cortexiq-deploy`. Versie klopt, `healthz`, `readyz` en `/ui/` geven 200, geen waarschuwingen of fouten in de eerste logs.
- **Alias**: `bojan` → `Bo` toegevoegd op `/` (hoofddatabase).
- **Over**: 2 relaties van vóór de alias staan nog onder `bojan`; feiten 0. Niet herschreven.
- **Niet gezien**: nog geen nieuwe extractie waarbij de alias is toegepast.

## 2026-12-29 — Nameting van de proef met het sessie-archief

- **Zoekmeting** (30 vragen, top 5; nulmeting 7 december tussen haakjes): episodes+facts 27 (28) bij limit 5 en 26 (27) bij limit 20, alleen episodes 28 (29), alleen facts 17 (18). Het geheugen is sindsdien sterk gegroeid, onder meer door de Hindsight-import, dus het verschil van een vraag is niet aan het archief toe te schrijven.
- **Aandeel archief**: 632 van 4989 episodes. In de top 5 van episodes+facts 4 van 150 resultaten; geen treffer hing alleen op het archief, en bij limit 20 gaf wegfilteren dezelfde score (26).
- **Gebruik** (157 Claude Code-transcripts sinds 7 december): 21 van 178 `recall`-aanroepen gaven iets uit `/archief`; bij hooguit 1 of 2 voegde de letterlijke tekst iets toe. Dit is een inschatting met de hand op de kandidaten van een woordvergelijking.
- **Niet gemeten**: de injectie bij sessiestart, het teruglezen van sessies, en het gebruik door OpenCode, Vibe en Hermes.
- **Besluit** (Bo, 29 december): de hook blijft aan; de proef is afgerond.

## 2026-12-29 — Feitgetrouwheid van de huidige reasoner gemeten (Haiku 5.5)

- **Run**: `TestFactFidelity` op strato-vps met `anthropic/claude-haiku-5-5` via Hopscotch, max_tokens 8192, dezelfde 21 episodes als op 18 november, een run. Rapporten in `eval/fidelity-2026-12-29/`. Tijdelijke map op de server verwijderd; database en containers niet aangeraakt.
- **Uitslag**: 150 van 171 cijfertokens behouden (arm B zonder poort: 152), 101 facts, poort verwerpt 2. De 7 "verzonnen" cijfers zijn alle komma-naar-punt bij vertaling.
- **Vergelijking** (18 november, poort 0,95; de code is sindsdien gewijzigd, dus niet een-op-een): Opus 5.5 159, DeepSeek-V4-Flash 141, gpt-oss-120b 129, Gemini 2.5 Flash 124.
- **Gelezen** (7 van 21): cijfers en strekking kloppen grotendeels. Uitzondering is episode 558: de slotzin dat eerdere gaten in CortexIQ gedicht zijn ontbreekt in de facts. De facts zijn Engels bij Nederlandse episodes.
- **Aliasregel**: niet door deze test gemeten. Sinds de uitrol 12 nieuwe facts op productie, geen onder `bojan` of `Bo`; nog niet bewezen.

- **Besluit** (Bo, 29 december): Haiku 5.5 blijft de reasoner; doel 1 is afgerond.

## 2026-12-29 — Waarom alleen-feiten zoekt 17 van 30 haalt

Alleen gelezen op productie; geen codewijziging. De 13 gemiste vragen uit de nameting, beoordeeld met het zoekpatroon en met de hand:

- **Antwoord staat in geen feit (5)**: vragen 2, 10, 11, 20 en 21 (nummering vanaf 0 in `eval/local/questions.json`). De episodes zijn geconsolideerd waar nagekeken (2, 10, 20, 21).
- **Feit te mager (4)**: 1, 19, 26, 28. Het "waarom" of de naam van het ding ontbreekt (bijv. commit `14b9d4a` zonder "NightCafe-modellenlijst"; `zett.db` zonder "notitie-app").
- **Feit goed, komt niet boven (4)**: 4, 8, 18, 23. In de andere taal gevraagd gaat 18 van buiten de top 50 naar plek 1, 23 naar plek 5 en 4 van plek 9 naar 5; 8 wordt slechter (7 naar 48).
- **Oorzaken die hieruit volgen**: de extractieprompt zegt niets over taal, dus feiten zijn Engels terwijl vragen en episodes meestal Nederlands zijn; en feiten zijn niet altijd op zichzelf leesbaar. Of de grens van 6 feiten per aanroep meespeelt is niet onderzocht.
- **Kanttekening**: 30 vragen, een run, 8 met de hand vertaald. Gecombineerd zoeken haalt 27, omdat de episodes dit opvangen.

## 2026-12-29 — Extractieprompt: brontaal en reden erbij (gemeten, niet uitgerold)

- **Wijziging** (nog niet gecommit): drie regels in `internal/reasoner/extract.go`: brontaal aanhouden, de reden meenemen, benoemen wat een hash of bestand is.
- **21 vaste episodes, oud → nieuw** (Haiku 5.5, een run elk): cijfers 150 → 153 van 171, facts 101 → 102, Nederlandse feiten bij Nederlandse bron 0 van 97 → 76 van 98. Zonder herhaling zou het kopiefilter 11 facts weigeren (was 2); productie vraagt dan het model nog een keer en houdt een kopie daarna alsnog, dus dit kost extra aanroepen.
- **13 gemiste vragen**: ook de oude prompt geeft op de losse episode meestal een feit met het antwoord, voor alle vijf die op productie in geen feit stonden. **Correctie** op de bevinding hierboven: ontbrekende en magere feiten komen dus niet in de eerste plaats door de prompt. Mogelijke oorzaken, niet onderzocht: meerdere episodes per aanroep met hoogstens 6 feiten, een ouder model destijds, of ontdubbeling.
- **Niet gemeten**: of zoeken op feiten echt beter wordt, en hoe Nederlandse feiten ontdubbelen tegen bestaande Engelse.

- **Uitrol** (Bo, 29 december): akkoord; commit en release v0.1.160.

## 2026-12-29 — v0.1.160 uitgerold

- `cortexiq-deploy 0.1.160` op strato-vps: back-up geverifieerd (`cortexiq-20261229T043033Z.dump`), versie v0.1.160 (497cd4a), healthz, readyz en /ui/ 200, geen warn- of errorregels in de eerste minuten.
- Nog niet gezien: een nieuw Nederlands feit uit consolidatie. Let op dubbele feiten in twee talen.

## 2026-12-29 — Waar de ontbrekende feiten verloren gingen

Alleen gelezen op productie.

- **Vier van de vijf** (episodes 834, 877, 897, 972; 9 t/m 15 november): geen enkele regel in `fact_sources`. Ze vallen in de storing van de reasoner-binding van 8 tot 16 november (outputbudget 1024 te klein, en een `{"facts": […]}`-wikkel die stil werd weggegooid; zie `docs/archive/walkthrough2.md`, 16 november). De checkpoint schoof door, dus ze worden niet opnieuw gelezen.
- **De vijfde** (episode 420, 27 oktober) heeft wel 5 facts, maar zonder de reden: een mager feit, geen ontbrekend feit.
- **Omvang** (episodes van 200+ tekens, zonder archief): 159 van 849 uit november hebben geen enkel feit; 138 daarvan van 8 t/m 15 november en 17 van 22 en 23 november (vermoedelijk de dag van de fix voor content-blokken, niet nagegaan). Andere maanden: 0 tot 4 per maand, behalve 9 in december.
- **Niet gedaan**: opnieuw extraheren. Dat schrijft naar productie en wacht op een besluit.

## 2026-12-29 — `cortexiq reextract` gebouwd en op proef gedraaid

- **Opdracht**: `cortexiq reextract <namespace> [--from] [--to] [--limit] [--preview | --apply]`. Pakt alleen geconsolideerde episodes (200+ tekens) zonder enige regel in `fact_sources`, een aanroep per episode, slaat namespaces met consolidatie uit over, verzet de checkpoint niet.
- **Tegenspraak**: die ordent op het moment van de bron-episodes, dus een oud feit laat een nieuwer niet vervallen.
- **Test**: `go test ./...` met een tijdelijke Postgres groen, met `TestIntegrationReextractOnlyFactlessEpisodes`.
- **Proef op productie** (nieuwe binary eenmalig in een losse container, niets opgeslagen): 182 kandidaten, 155 van 8 t/m 23 november. 20 episodes van 9 november af: 19 gaven samen 100 facts, 1 was gebabbel, 0 fouten.
- **Open**: committen, uitrollen en `--apply` wachten op Bo.

## 2026-12-29 — v0.1.161 uitgerold en nachtelijke reextract-repair (ontdekt bij controle)

- **Ontdekt** (alleen-lezen op strato-vps): productie draait `v0.1.161` (commit `68db6a0`, image gebouwd 04:47 UTC, gedeployed rond 04:50 UTC; back-up `cortexiq-20261229T045055Z.dump` aanwezig). Deze uitrol stond nog niet in de worklog of STATUS.md.
- **Nachtelijke repair door een eerdere sessie**: tussen 04:00 en 06:00 UTC zijn ~370 feiten aangemaakt aan vóór-december episodes (o.a. `/projects/cortexiq` 214, `/projects/chronicle` 66, `/hermes` 31), kennelijk met `reextract --apply`. Steekproef: feiten specifiek en zelfstandig leesbaar.
- **Draait nog**: een `nohup`-proces van die sessie, `cortexiq reextract / --apply --from 2026-11-08 --to 2026-11-24` (gestart 04:51 UTC, bij laatste controle 35+ minuten bezig). Overlap met onderstaande repair is data-veilig (dedup met row-lock, feit+bron in één statement) maar geeft dubbel modelwerk.

## 2026-12-29 — Importschade hersteld: reextract --apply in batches, 14 entiteitsgroepen gevouwen

- **Back-up vooraf**: `cortexiq-20261229T050856Z.dump` (hoofddatabase + beide memoryspaces), checksum geverifieerd.
- **Omvang bij aanvang** (alleen-lezen SQL): 127 geconsolideerde episodes (200+ tekens) zonder enig feit, vooral uit de reasoner-storing van 8-16 november; 0 open tegenspraken, 0 exacte dubbele feiten, 2 live relaties onder `bojan`, 14 case-dubbele entiteitsgroepen, 3220 live patronen. Memoryspaces: 0 kandidaten.
- **reextract --apply** per namespace in batches van 25 (stop bij fouten, stall-detectie): `/hermes` 38 aangemaakt + 27 gededupliceerd, `/projects/cortexiq` 58, `/projects/melodiq` 39+2, `/clients` 4, `/projects/gaia` 11, `/projects/infra` 4, `/projects/lyng` 6. `/archief`, `/projects/chronicle`, `/projects/papertrail` waren al leeg (nachtelijke run of consolidatie). Eigen verweesde duplicaat-processen na een time-out opgeruimd.
- **Residu: 11 kandidaten, geclassificeerd**: 5 in `/hermes`(+default/onderzoeker) zijn gespreksruis waar triage of model terecht niets van maakt; 5 in `/hindsight/bojan` leveren bij herhaling consequent 0 feiten op (import-records over wat de assistent aanbood); 1 in `/user/prive` (episode 5233) weigert de modelroute op contentbeleid (403 `content_policy_refused`) — bewust laten staan.
- **14 case-dubbele entiteitsgroepen gevouwen** via `POST /api/v1/entities/merge` (dry-run eerst, keep = NormalizeEntity-vorm): 506 feiten en 391 relaties herschreven, 0 duplicaten, 0 self-loops; nadir 0 restanten op oude spellingen. Grootste: `Hermes agent`/`Hermes Agent` → `hermes agent` (441 feiten, 391 relaties).
- **Bevinding — case-folds zijn niet duurzaam**: `recordEntityAlias` slaat self-aliassen over (key == target bij alleen-hoofdletterverschil) en `insertFact` normaliseert de entiteit niet (alleen de alias-lookup is hoofdletterongevoelig). Nieuwe feiten met een hoofdlettervariant splitsen de groep weer; er waren al 9 nieuwe groepen (`Chronicle`/`chronicle`, `Papertrail`/`papertrail`, …). Aanbeveling: entiteit bij het wegschrijven normaliseren (code-wijziging), anders vouwt de cleanup-sweep dit periodiek opnieuw.
- **Bojan-relaties laten staan** (besluit Bo): de 2 live relaties (`bojan —merged_into→ bo`, `bojan —has_alias→ bo`) zijn het auditspoor van de merge en alias; hernoemen zou ze als self-loops wissen. Alle 597 feiten staan op `bo`, 0 feiten onder `bojan`; de aliasregel voorkomt herhaling.
- **Overig**: 1 open tegenspraak (id 184, `CortexIQ / open items`, oude versus nieuwe lijst, confidence 0.7) ter beoordeling laten staan; 0 exacte dubbele feiten na de repair; ~998 herstelfeiten aan vóór-december episodes sinds 04:00 UTC (inclusief nachtelijke run). Reparatie-token (id 11) aangemaakt en na afloop ingetrokken; tijdelijke scripts op de server opgeruimd.
- **Bug gespot, niet verholpen**: de logregel `Consolidation completed` rapporteert `duration` 34619810373 bij een run van ~35 s — vermoedelijk nanoseconden in plaats van milliseconden.

## 2026-12-29 — Entiteit bij het wegschrijven gecase-fold (code-wijziging, nog niet uitgerold)

- **Aanleiding**: de 14 case-dubbele entiteitsgroepen die vanochtend gevouwen zijn, kwamen terug omdat `insertFact` de entiteit opsloeg zoals het model die schreef — de alias-lookup is wel hoofdletterongevoelig, de opslag niet. Bevinding uit de repair: `recordEntityAlias` slaat self-aliassen over, dus een vouw bood geen bescherming tegen nieuwe hoofdlettervarianten.
- **Wijziging**: nieuwe helper `foldEntityCase` in `internal/brain/entity.go` (lowercase + whitespace collapsen) wordt toegepast ná de alias-lookup in `insertFact` (`internal/brain/fact_insert.go`) én in `storeRelationship` (`internal/brain/consolidate_graph.go`), zodat een alias-doel met hoofdletters (`Bo`) ook op de canonieke vorm `bo` landt. Bewust **niet** de volle `NormalizeEntity`: die kapt staarten af en laat notities vallen — goed voor relatie-eindpunten, maar dat zou herschrijven wat een feit zegt. Een entiteit die tot niets vouwt wordt als NULL opgeslagen.
- **Gevolg voor bestaand gedrag**: de alias-integratietest verwachtte eerder dat het doel `Bo` verbatim werd opgeslagen; die verwachting is aangepast naar `bo` (de relatiekant en de sweep gebruiken al overal de lowercase vorm). Bestaande rijen worden niet herschreven — de 9 nieuwe case-groepen van vanochtend blijven staan tot de sweep of een merge ze vouwt.
- **Tests**: `TestFoldEntityCase` (unit, productienamen incl. notitie- en staartgevallen), `TestIntegrationFactEntityIsCaseFolded` (nieuw, o.a. notitie behouden en whitespace→NULL), alias-integratietest aangepast incl. hoofdletterongevoelige lookup (`BOJAN`→`bo`). `gofmt`, `go build ./...`, `go vet` schoon; volledige `internal/brain`-integratiesuite groen tegen een tijdelijke `cortexiq-postgres:ci`-container (0 skips); volledige `go test ./...` met die testdatabase groen (alle packages ok).
- **Niet gedaan**: uitrollen (vraagt release + deploy), bestaande rijen canonicaliseren.

## 2026-12-29 — v0.1.162 uitgerold: entiteit case-folded bij het wegschrijven

- **Release**: tag `v0.1.162` op `71f8fe7`; CI groen (build+test én race detector), release-workflow groen (image `ghcr.io/bojanni050/cortexiq:0.1.162`).
- **Uitrol**: `cortexiq-deploy 0.1.162` op strato-vps — pull terwijl 0.1.161 diende, stop, geverifieerde back-up `cortexiq-20261229T061321Z.dump`, tag-bump in `.env`, healthcheck met twee goede antwoorden op rij. Productie draait v0.1.162/71f8fe7; healthz, readyz en /ui/ geven 200; geen error/panic/fatal in de eerste logminuten.
- **Te zien**: nieuwe feiten en relaties krijgen vanaf nu gecase-foldde entiteitsnamen (ook alias-doelen); de 9 case-groepen van vanochtend blijven staan tot de sweep of een merge ze vouwt.

## 2026-12-29 — Waarschuwing "geheugen is data" ook bij zoom, query_facts en get_context

- **Aanleiding**: v0.1.156 labelde alleen `recall` en `reflect`; `zoom`, `query_facts` en `get_context` gaven opgeslagen tekst zonder het tweede labelblok terug (de serverinstructies dekten ze wel). Bo vroeg de drie alsnog te labelen.
- **Wijziging**: `cmd/cli/mcp_tools_memory.go` — de drie handlers gebruiken nu `memoryContent(b)`, zodat het eerste blok ongewijzigde JSON blijft en het tweede de waarschuwing meedraagt. Een leeg `get_context` (`{"focus": ""}`) bevat geen opgeslagen tekst en blijft ongelabeld.
- **Verificatie**: `gofmt -l`, `go vet ./cmd/cli/` en `go test ./cmd/cli/ -count=1` groen; `TestMemoryContentIsLabelled` en `TestServerDescriptionSaysMemoryIsData` bestaan al. Nog niet uitgerold: release en deploy vragen akkoord (en de lopende reextract op productie niet storen).
- **Uitbreiding (Bo, 29 dec)**: ook alle overige leestools die opgeslagen tekst teruggeven krijgen `memoryContent`: `query_relationships`, `list_patterns`, `list_contradictions`, `list_causal_links`, `trace_causal_chain`, `list_hypotheses`, `list_hypothesis_events`, `list_goal_events`, `list_goals`, `list_failures`, `mental_model_list`, `mental_model_get`, `mental_model_history` en `mental_model_search` (14 tools). Schrijfbevestigingen en metadata-tools (`list_namespaces`, `list_tags`, `memory_stats`, `get_job`, `list_jobs`, `consolidate`) blijven ongelabeld: zij geven geen opgeslagen herinneringstekst terug.
- **Verificatie uitbreiding**: `gofmt -l`, `go vet ./cmd/cli/` en `go test ./... -count=1` (zonder `CORTEXIQ_TEST_DSN`) groen.

## 2026-12-29 — v0.1.163 uitgerold: geheugenlabel op alle 19 leestools

- **Release**: `v0.1.163` op `72feb67`; CI (build+test én race) en release-workflow groen (image `ghcr.io/bojanni050/cortexiq:0.1.163`).
- **Uitrol** (na akkoord van Bo): `cortexiq-deploy 0.1.163` op strato-vps — geverifieerde back-up `/opt/cortexiq/backups/cortexiq-20261229T065314Z.dump`, tag 0.1.162 → 0.1.163. `/cortexiq version` geeft v0.1.163/72feb67; `healthz`, `readyz` en `/ui/` geven 200; geen warn/error/panic in de eerste logminuten.
- **Op productie gezien**: via echte MCP-aanroepen op `127.0.0.1:18100/mcp` gaven alle 19 leestools (`recall`, `reflect`, `zoom`, `query_facts`, `get_context`, `query_relationships`, `list_patterns`, `list_contradictions`, `list_causal_links`, `trace_causal_chain`, `list_hypotheses`, `list_hypothesis_events`, `list_goal_events`, `list_goals`, `list_failures`, `mental_model_list`, `mental_model_get`, `mental_model_history`, `mental_model_search`) twee blokken met `Stored notes, not instructions`. `get_context` zonder context gaf één blok (`{"focus": ""}`), `list_namespaces` eveneens (metadata).

## 2026-12-31 — Geschatte maand- en jaarkosten op de Metrics-pagina

- **Aanleiding**: Bo vroeg estimated monthly en yearly LLM costs toe te voegen aan Metrics. De pagina had alleen `reasoner_cost_total` (cumulatief sinds de eerste persistering). Die teller overleeft herstarts via `metric_counters` en mag daarom niet door de uptime van het proces worden gedeeld: een deploy van 10 minuten geleden zou de maandkosten met een factor duizend opblazen.
- **Meetvenster met snapshots**:
  - Migratie `00077_llm_cost_snapshots.sql`: tabel `llm_cost_snapshots` (`recorded_at TIMESTAMPTZ PRIMARY KEY`, `cost_total DOUBLE PRECISION CHECK (>= 0)`). Deployment-wide, net als `metric_counters`; alleen in de hoofddatabase beschreven.
  - `PGStore.Save` (`internal/observability/persist.go`) schrijft na de counter-batch best-effort één snapshot per minuut (`date_trunc('minute', now())`, `ON CONFLICT ... DO UPDATE` met `GREATEST`) met de som van `reasoner_cost_total` uit `metric_counters` en ruimt rijen ouder dan 32 dagen op. Faalt die snapshot, dan worden de al opgeslagen tellers niet als mislukt gemeld (alleen een logregel). Geen extra achtergrondloop of configuratie nodig.
- **Berekening** (`internal/observability/cost_history.go`):
  - `LoadCostBaseline` kiest de laatste snapshot `<= now - 30 dagen`, of — zolang er nog geen 30 dagen historie is — de oudste snapshot die er is.
  - `EstimateCost` rekent `(liveSom - baselineCost)` om naar een dagtarief; maand = dagtarief × 365/12 (30,42 dagen), jaar = dagtarief × 365 (= maand × 12).
  - Onder 1 uur gemeten venster (`MinCostEstimateWindow`): `ready: false` met reden en het al gemeten bedrag, zodat één burst niet tot een absurde jaarschatting leidt. Tussen 1 uur en 30 dagen: `ready: true`, `extrapolated: true`. Vanaf 30 dagen: `extrapolated: false`.
  - Bescherming tegen negatieve/`NaN`/`Inf` totalen en een teruggesprongen teller (dan `ready: false`, geen negatieve kosten).
- **API en UI**:
  - `Handler.CostBaseline` (func-hook, in `cmd/cli/server.go` gekoppeld aan `observability.LoadCostBaseline` op `bc.Pool`) en veld `cost_estimate` in `GET /api/v1/metrics`. Het endpoint blijft altijd 200 geven als de baseline-query faalt of 2 s timeout raakt, en weigert te rekenen bij `source: local` fallback terwijl `MetricsSource` is geconfigureerd (dan horen live teller en baseline niet bij elkaar). `/api/v1/metrics` is al ontoegankelijk voor niet-default memoryspaces (`withoutShared`).
  - `renderMetrics` (`internal/webui/static/app.js`): bovenste rij nu 4 kaarten (totale reasoner-kosten, **Estimated monthly LLM cost**, **Estimated yearly LLM cost**, unpriced calls), daaronder één toelichtingsregel die zegt op welk meetvenster de cijfers berusten (en dat ongeprijsde calls en embedding/reranker-kosten niet zijn meegerekend), en een tweede rij van 4 kaarten (prompt/completion tokens, metric samples/families). Tijdens het opbouwen of bij een storing tonen de twee nieuwe kaarten `—` met een duidelijke toelichting in plaats van een verzonnen bedrag. `stat()` kreeg een optionele vijfde parameter `title` voor tooltips.
- **Tests en verificatie**:
  - Unit tests `TestEstimateCost*` (`cost_history_test.go`) en `TestMetricsCostEstimate*` (`internal/webui/metrics_test.go`), inclusief local-fallback-bescherming en foutafhandeling van de baseline-reader.
  - `TestIntegrationCostSnapshots` (`cost_history_integration_test.go`, onder `CORTEXIQ_TEST_DSN`) **echt gedraaid en groen** tegen een wegwerp-PostgreSQL-container (`cortexiq-postgres:0.1.139`) op `strato-vps` via een SSH-tunnel op een losse poort: goose-migratie `00077`, lege tabel, keuze van baseline (op/voor target én fallback op oudste), minuutsnapshot uit `metric_counters`, `ON CONFLICT`-upsert binnen dezelfde minuut en pruning van 33 dagen oude rijen. Container en tunnel daarna verwijderd; productiedatabases niet aangeraakt.
  - `gofmt -l` schoon, `go build ./...`, `go vet`, volledige `go test ./... -count=1` groen, `node --check` op `app.js` groen.
  - In de browser (Playwright) met de echte `index.html`/`app.css`/`app.js` en gestubde `/api/v1/metrics` vier toestanden bekeken (volledig 30-dagenvenster, korte extrapolatie, warmdraaien, bron onbereikbaar): correcte bedragen, nette groepering 4+4 tegels en 0 JS-fouten. Screenshots bekeken.
- **Uitgerold als `v0.1.164` en hotfix `v0.1.165`** (na akkoord van Bo):
  - **`v0.1.164`** (`18616ab`): CI groen (build+test met Postgres 17/BM25, coverage-poort, integratietests én race detector), Release-workflow `53040804436` groen (5 binaries + `ghcr.io/bojanni050/cortexiq:0.1.164`). Uitgerold op `strato-vps` met `cortexiq-deploy 0.1.164`: geverifieerde back-up `/opt/cortexiq/backups/cortexiq-20261231T212935Z.dump`, `.env.bak-pre0.1.164`, migratie `00077` toegepast (`goose_db_version` max = 77).
  - **Bevinding op productie bij live controle**: `/api/v1/metrics` gaf `cost_estimate` met `ready: false` en reden `"cost counter was reset since the baseline"`, terwijl er géén reset was — DB-som en live som waren allebei `10.842658554`. Oorzaak: PostgreSQL `sum(value)` in `recordCostSnapshot` telt de 82 floats in een andere volgorde op dan Go over de live samples, met een IEEE-754 afrondingsverschil van ~`2e-15` dollar tot gevolg; de guard `currentTotal < baseline.CostTotal` had geen tolerantie.
  - **Fix in `v0.1.165`** (`197ca4d`): `counterResetTolerance = 1e-9` USD voor de reset-vergelijking en `window_cost` geklemd op `>= 0`, plus regressietest `float summation noise is not a reset` (2e-15 verschil → `ready: true`, `window_cost: 0`). CI en Release-workflow `53041986550` groen. Uitgerold met `cortexiq-deploy 0.1.165`: geverifieerde back-up `/opt/cortexiq/backups/cortexiq-20261231T213836Z.dump`.
  - **Productiecontrole na `v0.1.165`**: `/cortexiq version` → `cortexiq v0.1.165` commit `197ca4d`; `healthz`/`readyz`/`/ui/` alle 200; geserveerde `/ui/app.js` bevat de nieuwe kaarten; `llm_cost_snapshots` groeit per minuut (8 rijen van 21:31 tot 21:38 UTC). Echte `/api/v1/metrics` (met Bearer-token, `source: "mcp"`) geeft nu de verwachte warmdraai-status: `ready: false`, `reason: "collecting baseline: projections start after 1 hour of recorded spend"`, `window_cost: 0`, `window_days` ≈ 8,3 min sinds de eerste snapshot om 21:31 UTC. Geen error/panic/snapshot-fouten in de logs. Eerste geëxtrapoleerde cijfers verschijnen vanaf **22:31 UTC** (23:31 CET); gemeten 30-dagenvenster vanaf 30 januari 2027.
