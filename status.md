# Status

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
