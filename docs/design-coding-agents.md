# Design: Coding Agents Integratie

---
name: CortexIQ Coding Agents
description: Automatic project memory for coding agents, built on the authorization model
---

## Probleem

Hindsight heeft met `@vectorize-io/hindsight-coding-agents` laten zien wat het
verschil maakt: een coding agent die bij session start al weet welke
project-specifieke beslissingen eerder zijn genomen — de rounding rule, de retry
allowlist, de tie-break policy die in een commit message of conversatie van
maanden geleden zit. Gemeten op AMB sdebench: 50–65% minder correcties en
20–50% lagere kosten per taak.

CortexIQ heeft het fundament (MCP server, namespaces, mental models, recall/
reflect) maar mist de automatiseringslaag:

- Geen automatische git history ingestion
- Geen per-repo namespace auto-creatie
- Geen session-start hooks die relevante kennis injecteren
- Geen curated pages die de agent bij de hand neemt

Dit ontwerp vult dat gat, bouwend op het autorisatie-model uit
[`design-authz-roles.md`](design-authz-roles.md).

## Doelen

1. **Nul-configuratie na installatie.** Eenmalig `cortexiq coding-agents install`
   en elke coding agent op de machine heeft projectgeheugen.
2. **Automatische ingestion.** Git history en sessies stromen naar de juiste
   namespace zonder dat de gebruiker iets hoeft te doen.
3. **Session-start injectie.** Bij elke session start krijgt de agent een korte
   preamble met de manier ín naar het projectgeheugen.
4. **Autorisatie-first.** De agent krijgt een token met alleen de operaties die
   hij nodig heeft (`recall`, `remember`, `reflect`) — nooit `purge`.
5. **Auditable.** Elke actie is traceerbaar naar een token, een account en een
   namespace, zoals het autorisatie-model voorschrijft.

## Niet-doelen

- Geen vervanger voor Hindsight's 20+ harness-ondersteuning bij de eerste release.
  We starten met Claude Code, Cursor en opencode (de clients die `cortexiq connect`
  al ondersteunt) en breiden van daaruit uit.
- Geen real-time sync tijdens een sessie. Ingestion gebeurt bij session start en
  session end, niet per turn.
- Geen eigen decision models of rerankers. CortexIQ gebruikt de geconfigureerde
  provider.

## Architectuur

```
┌─────────────────────────────────────────────────────────────┐
│              cortexiq coding-agents (CLI subcommando)        │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐       │
│  │   Installer   │  │    Config    │  │   Bank/Ns    │       │
│  │  detecteert   │  │  beheert     │  │  resolveert  │       │
│  │  agents en    │  │  tokens en   │  │  repo →      │       │
│  │  wiret hooks  │  │  namespaces  │  │  namespace   │       │
│  └──────────────┘  └──────────────┘  └──────────────┘       │
│                                                              │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐       │
│  │ SessionStart │  │ SessionEnd   │  │  Git         │       │
│  │  hook:       │  │  hook:       │  │  ingestion:  │       │
│  │  injectie +  │  │  transcript  │  │  log →       │       │
│  │  seed        │  │  → remember  │  │  episodes    │       │
│  └──────────────┘  └──────────────┘  └──────────────┘       │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐   │
│  │                   MCP tools                           │   │
│  │  cortexiq_search  cortexiq_recall  cortexiq_reflect   │   │
│  │  cortexiq_remember  cortexiq_list_namespaces          │   │
│  └──────────────────────────────────────────────────────┘   │
├─────────────────────────────────────────────────────────────┤
│                    CortexIQ server                           │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐       │
│  │  MCP endpoint │  │    Brain     │  │  Authz       │       │
│  │  :8080/mcp    │  │  remember/   │  │  operatie-   │       │
│  │               │  │  recall/     │  │  checks      │       │
│  │               │  │  reflect     │  │  (design-    │       │
│  │               │  │              │  │  authz-roles)│       │
│  └──────────────┘  └──────────────┘  └──────────────┘       │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐   │
│  │              PostgreSQL + pgvector                    │   │
│  │  memoryspace "default"                                │   │
│  │    ├── namespace /repos/cortexiq                      │   │
│  │    │     ├── episodes (git log, sessies)              │   │
│  │    │     ├── facts (geconsolideerd)                   │   │
│  │    │     └── mental models (architectuur, conventies) │   │
│  │    ├── namespace /repos/hindsight                     │   │
│  │    └── namespace /self                                │   │
│  └──────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
```

## Componenten

### 1. Bank- / namespace-resolutie

Hindsight resolveert een repo naar een bank-id. CortexIQ resolveert een repo
naar een **namespace** binnen een memoryspace. De resolutie-volgorde:

```
1. mapPathToNamespace — absolute pad → namespace; LONGESTE prefix wint
   Bijv: "/home/user/code/cortexiq" → "/repos/cortexiq"
   Overschrijft alles, inclusief expliciete namespace.

2. Statisch — als dynamicNamespace false is of een expliciete namespace is gezet.

3. Dynamisch — namespaceTemplate (default "/repos/{gitProject}") met placeholders:
   {gitProject}  worktree-aware repo naam (alle worktrees delen dezelfde namespace)
   {project}     working-directory basename (zonder git)
   {harness}     de entry point ("claude-code", "cursor", "opencode", ...)
   {user}        $CORTEXIQ_USER_ID of "anonymous"

   Default is harness-neutraal "/repos/{gitProject}" zodat elke coding agent
   dezelfde geheugen deelt per repo — switch agents, behoud je geheugen.
```

**Worktree-awareness.** Net als Hindsight resolven linked worktrees naar de
hoofd-worktree. Een probe die faalt gooit een fout in plaats van te gokken —
een overgeslagen sessie is herstelbaar, een sessie verspreid over namespaces
is dat niet.

**Git-vereiste.** Standaard werkt geheugen alleen binnen een git repo
(`requireGitRepo: true`). Buiten een repo wordt de sessie overgeslagen, tenzij
expliciet geopt via `optInPaths`.

### 2. Git ingestion

Twee paden, gelijk aan Hindsight's aanpak:

| Pad | Wat | Kosten | Standaard |
|---|---|---|---|
| `ingestGitLog` | Laatste N commit **messages**, geaggregeerd in één episode | 1 extractie-operatie | Ja |
| `ingestGit` | Per commit: volledige message + diff | 1 extractie per commit | Nee (opt-in `--diffs`) |

De git-log episode krijgt een tag `gitlog-head:<sha>` zodat bij een volgende
sessie alleen de commits **sinds** die sha worden toegevoegd (incrementeel).

```go
// Episoden die git ingestion oplevert, in namespace /repos/<project>:
//   episode 1: "git log voor cortexiq tot abc1234"  (tags: gitlog, gitlog-head:abc1234)
//   episode 2: "git log voor cortexiq abc1234..def5678" (tags: gitlog, gitlog-head:def5678)
//   episode 3: "sessie 2026-12-17: fix authz bug"   (tags: session, harness:claude-code)
```

### 3. Session hooks

Per ondersteunde agent worden drie hooks geinstalleerd:

| Hook | Moment | Actie |
|---|---|---|
| **SessionStart** | Agent start in een directory | 1. Resolve namespace<br>2. Als koud: start achtergrond-seed van git history<br>3. Injecteer preamble met pages-roster en tool-gids |
| **SessionEnd** (Stop) | Agent stopt | Transcript van de sessie → `remember` in de repo-namespace |
| **Periodic refresh** | Tijdens lange sessies | Nieuwe git commits sinds laatste check → ingestion |

**De SessionStart preamble.** Gedragsmatig, niet instructioneel — de agent
krijgt een **ingang** en een reden om die te gebruiken, geen commando. Gebaseerd
op Hindsight's metingen: een pages-lijst maakt zoeken overbodig (0 searches),
een when-to-call gids werkt wel.

```
3 pages cover this project — architecture, conventions, past decisions.
Call cortexiq_search(query) to find what bears on the current turn.

Tools:
- cortexiq_search(query) — FIRST STOP. Semantisch zoeken over facts en mental models.
- cortexiq_reflect(query) — Vraag beantwoorden op basis van wat bekend is.
- cortexiq_remember(content) — Sla een beslissing of bevinding op.
```

| Element | Aanwezig? | Waarom |
|---|---|---|
| Aantal mental models / facts | ✓ | Geeft een reden om te kijken |
| Tool-namen + éénregelige when-to-call | ✓ | Geeft de ingang |
| Lijst van page-titels | ✗ | Maakt zoeken overbodig (Hindsight's meting) |
| Verplichte zoek-instructie | ✗ | Concureert met de eigenlijke taak |
| Token-budget | max ~150 tokens | Alles daarboven gaat ten koste van de taak |

**Meting boven gok.** Zet een teller op `cortexiq_search` aanroepen per sessie.
Als na een week blijkt dat de agent de tool niet gebruikt, verscherp de preamble
dan pas — niet preventief. Hindsight's data toont dat de.when-het-werkt-factor
vooral zit in **herhaling** (periodieke refresh tijdens lange sessies), niet in
de initiële preamble-tekst.

### 4. Mental models als "pages"

Hindsight heeft "pages" (mental models met een wiki-achtige structuur).
CortexIQ heeft al **mental models** — gecureerde, persistente samenvattingen
die bij elke `reflect` als eerste worden doorzocht. Deze worden gebruikt als
het equivalent van pages:

| Hindsight page | CortexIQ mental model |
|---|---|
| Architectuur-overzicht | Mental model "Architecture" met source query "What is the architecture of this project?" |
| Conventies | Mental model "Conventions" met source query "What coding conventions does this project follow?" |
| Lopende initiatives | Mental model "In-flight" met source query "What is currently being worked on?" |

Bij de eerste seed van een koude repo worden deze drie mental models
automatisch aangemaakt in de repo-namespace. Ze verversen automatisch bij
consolidatie (bestaand CortexIQ-mechanisme).

### 5. MCP tools

Bestaande CortexIQ MCP tools worden gebruikt, plus één nieuwe:

| Tool | Operatie | Beschrijving |
|---|---|---|
| `recall` | `recall` | Bestaand — semantisch + BM25 + graph zoeken |
| `reflect` | `reflect` | Bestaand — vraag beantwoorden met bronnen |
| `remember` | `remember` | Bestaand — episode opslaan |
| `list_namespaces` | `recall` | Bestaand — namespaces tonen |
| `mental_model_search` | `recall` | Bestaand — mental models doorzoeken |
| `mental_model_get` | `recall` | Bestaand — mental model lezen |
| **`cortexiq_search`** | `recall` | **Nieuw** — unified search over facts ÉN mental models, gerankt. Dit is de "first stop" tool die de preamble noemt. |

De nieuwe `cortexiq_search` tool is een dun wrappers rond bestaande recall +
mental_model_search, gecombineerd en gerankt. Hij bestaat zodat de preamble
eén duidelijke entrance geeft in plaats van de agent te laten kiezen uit een
lijst van tools.

## Integratie met het autorisatie-model

Dit ontwerp bouwt direct voort op [`design-authz-roles.md`](design-authz-roles.md).
De coding-agents integratie is de eerste concrete Consumer van dat model.

### Token-aanmaak bij installatie

Bij `cortexiq coding-agents install` wordt een token aangemaakt met.precies
de operaties die een coding agent nodig heeft:

```json
{
  "name": "coding-agents",
  "operations": ["recall", "remember", "reflect"],
  "memoryspaces": ["default"]
}
```

Met het autorisatie-model betekent dit:

- De agent kan **zoeken** (`recall`), **opslaan** (`remember`) en **vragen
  beantwoord krijgen** (`reflect`)
- De agent kan **niet wissen** — geen `forget`, geen `retract`, geen `purge`
- Als de account-eigenaar degradeert naar `viewer`, verliest het token bij de
  volgende request automatisch `remember` — de agent wordt read-only

### Namespace-niveau configuratie

Per repo-namespace kunnen skip terms en drempels worden gezet, gebruikmakend
van het bestaande namespace-config systeem:

```bash
# Geen secrets in het geheugen
cortexiq namespace config set /repos/cortexiq skip_terms "password,secret,api_key,token"

# Consolidatie pas bij meer bewijs
cortexiq namespace config set /repos/cortexiq similarity_threshold 0.85
```

### Wie mag welke repo-namespace zien?

Met het autorisatie-model kan een admin bepalen welke agents bij welke repo's
mogen:

```
Account "developer@corp.com" (role: editor)
├── Token "coding-agents"     operations: [recall, remember, reflect]
│                             memoryspaces: [default]
│                             → ziet alle /repos/* namespaces
│
├── Token "intern-agent"      operations: [recall, reflect]
│                             memoryspaces: [default]
│                             → read-only, geen remember
│
└── Token "cleanup-bot"       operations: [recall, remember, reflect, forget]
                              memoryspaces: [default]
                              → mag ruis opruimen (forget) maar niet retracten
```

## Installatie

```bash
# Eenmalig: installeer voor alle gedetecteerde agents
cortexiq coding-agents install all

# Of voor één agent
cortexiq coding-agents install claude-code
cortexiq coding-agents install cursor
cortexiq coding-agents install opencode

# Status: welke agents zijn gewired, hoeveel namespaces, hoeveel facts
cortexiq coding-agents status

# Verwijderen
cortexiq coding-agents uninstall all
```

De installer:

1. Detecteert welke agents geinstalleerd zijn (Claude Code, Cursor, opencode)
2. Maakt een token aan via de API (of vraagt om een bestaand token)
3. Registreert de MCP server bij elke agent (hergebruikt `internal/clients/`)
4. Installeert session hooks in de configuratie van elke agent
5. Schrijft `~/.cortexiq/coding-agents.json` met de configuratie

### Configuratiebestand

```json
{
  "server": "http://127.0.0.1:8080/mcp",
  "token": "cxq_pat_...",
  "memoryspace": "default",
  "namespaceTemplate": "/repos/{gitProject}",
  "requireGitRepo": true,
  "gitIngest": "log",
  "gitLogCommits": 200,
  "autoSeed": true,
  "injectPreamble": true,
  "mapPathToNamespace": {},
  "optInPaths": [],
  "harnesses": {
    "claude-code": { "enabled": true },
    "cursor": { "enabled": true },
    "opencode": { "enabled": false }
  }
}
```

## Namespace-strategie

Repo-namespaces leven onder `/repos/` in de default memoryspace:

```
/
├── repos/
│   ├── cortexiq/          ← automatisch aangemaakt bij eerste sessie
│   │   ├── (episodes: git log, sessies)
│   │   ├── (facts: geconsolideerd)
│   │   └── (mental models: Architecture, Conventions, In-flight)
│   ├── hindsight/
│   └── mijn-andere-project/
├── self/                  ← bestaand: persoonlijke voorkeuren
└── projects/              ← bestaand: handmatig aangemaakte project-namespaces
```

**Waarom `/repos/` en niet `/projects/`?** De bestaande `/projects/` namespace
wordt al handmatig gebruikt. `/repos/` is een aparte subtree voor automatisch
beheerde repo-geheugen, zodat handmatig en automatisch beheer niet in elkaar
grijpen. Een bestaand `/projects/cortexiq` en een automatisch `/repos/cortexiq`
kunnen naast elkaar bestaan.

**Memoryspace-keuze.** Standaard gaat alles naar `default`. Een account kan
een aparte memoryspace voor coding-geheugen aanmaken:

```bash
cortexiq memoryspace create coding
cortexiq coding-agents install --memoryspace coding
# → namespaces worden /repos/<project> in memoryspace "coding"
```

## Migratiepad

### Fase 1: Fundament (deze release)

- `cortexiq coding-agents install/uninstall/status` commando's
- Namespace-resolutie (git repo → `/repos/{gitProject}`)
- Git log ingestion (incrementeel, op basis van `gitlog-head` tag)
- SessionStart hook voor Claude Code (preamble + seed)
- SessionEnd hook voor Claude Code (transcript → remember)
- Nieuwe MCP tool `cortexiq_search`
- Automatische mental model creatie bij eerste seed

### Fase 2: Meer agents

- Cursor hooks (sessionStart, stop)
- opencode hooks
- Cline hooks

### Fase 3: Geavanceerd

- Per-commit diff ingestion (opt-in)
- Periodic refresh tijdens lange sessies
- Codebase survey (structural analyse van de repo, zoals Hindsight's survey)
- Cross-agent geheugen delen (zelfdezde namespace voor alle agents)

## Test-strategie

### Unittests

- Namespace-resolutie: worktrees, subdirectories, niet-git directories, probe-failures
- Git ingestion: incrementele updates, `gitlog-head` tagging, lege repo's
- Preamble-generatie: koude vs warme namespace, pages aanwezig vs afwezig

### Integratietests

- Volledige flow: installeer → start sessie in een repo → seed draait →
  preamble wordt geinjecteerd → agent kan `cortexiq_search` aanroepen
- Autorisatie: token zonder `remember` kan niet seeden; token zonder `recall`
  krijgt geen preamble
- Rolwijziging: account degradeert van editor naar viewer → bestaand token
  verliest `remember` bij volgende request

### End-to-end tests

- Draai een echte Claude Code sessie in een test-repo met de hooks geinstalleerd
- Verifieer dat git history is geingesteerd en de preamble is verschenen
- Verifieer dat de agent de `cortexiq_search` tool heeft aangeroepen

## Metrieken

Om te meten of dit werkt (naar analogie van Hindsight's AMB sdebench):

| Metriek | Hoe te meten |
|---|---|
| Correcties per taak | Aantal gebruikersinterventies in sessies met vs zonder geheugen |
| Token-kosten per taak | Input/output tokens per sessie, met vs zonder preamble |
| Search hit-rate | Hoe vaak leidt `cortexiq_search` tot een nuttig resultaat |
| Seed-dekkingsgraad | Percentage repo-sessies waar de seed succesvol was |

Een benchmark-runner vergelijkbaar met `eval/benchmark/` kan worden uitgebreid
met een coding-agents dataset.

## Vibe-integratie: per-beurt capture via hooks

Vibe heeft een rijk hook-systeem (`hooks.toml`) dat verder gaat dan Claude
Code's SessionStart/Stop hooks. Twee hook types maken **per-beurt** capture
mogelijk in plaats van per-sessie:

| Vibe hook | Claude Code equivalent | Wat het uniek maakt |
|---|---|---|
| `session_start` | SessionStart | `additional_context` voor preamble |
| `session_end` | Stop | Achtergrond, voor opruimen |
| **`pre_agent`** | *niet beschikbaar* | **Bij elke gebruikersbeurt**: `prompt` in payload → geheugen injecteren |
| **`post_agent`** | *niet beschikbaar* | **Na elke assistant beurt**: `response_text` in payload → beurt opslaan |

### Waarom geen transcript-parsing voor Vibe

Clause Codehooks ontvangen een `transcript_path` en de capture moet het JSONL-
bestand parsen. Vibe's `pre_agent` en `post_agent` hooks geven de turn-data
**direct in de payload**:

- `pre_agent` ontvangt `prompt` (wat de gebruiker typte) en `turn_id`
- `post_agent` ontvangt `response_text` (wat de assistant antwoordde) en `turn_id`

 dadurch is een transcript-parser niet nodig. De turn wordt opgebouwd uit twee
hook-aanroepen die via `turn_id` aan elkaar gekoppeld worden:

```
pre_agent  → { turn_id: "abc", prompt: "fix de authz bug" }
              ↓ sla op als pending turn in ~/.cortexiq/capture/vibe-turns.json
post_agent → { turn_id: "abc", response_text: "Ik heb de authz bug fixed..." }
              ↓ combineer met pending turn → verstuur als episode naar CortexIQ
```

### Turn-opslag

Pending turns (user prompt ontvangen, wacht op assistant response) worden
opgeslagen in `~/.cortexiq/capture/vibe-turns.json`, keyed by `turn_id`.
Bij `post_agent` wordt de pending turn opgehaald, gecombineerd met de
`response_text`, en als episode verstuurd via de bestaande `capture.Client`.

Een turn die na 1 uur nog geen `post_agent` heeft gehad, wordt als onvolledig
beschouwd en alsnog verstuurd met alleen de user prompt (met een markering).

### Hook configuratie (gegenereerd door `cortexiq hook install vibe`)

```toml
# ./.vibe/hooks.toml — gegenereerd door cortexiq hook install vibe
[[hooks]]
name = "cortexiq-session-start"
type = "session_start"
command = "cortexiq hook run --client vibe"
timeout = 5.0
description = "CortexIQ: inject project memory at session start."

[[hooks]]
name = "cortexiq-pre-agent"
type = "pre_agent"
match = "main"
command = "cortexiq hook run --client vibe"
timeout = 5.0
description = "CortexIQ: capture user turn and inject relevant memory."

[[hooks]]
name = "cortexiq-post-agent"
type = "post_agent"
match = "main"
command = "cortexiq hook run --client vibe"
timeout = 10.0
strict = false
description = "CortexIQ: capture assistant turn verbatim."

[[hooks]]
name = "cortexiq-session-end"
type = "session_end"
command = "cortexiq hook run --client vibe"
timeout = 5.0
description = "CortexIQ: flush pending turns at session end."
```

### Verschil met Claude Code capture

| Aspect | Claude Code | Vibe |
|---|---|---|
| **Data-bron** | Transcript-bestand (JSONL) | Hook payload (direct) |
| **Timing** | Bij session end (Stop hook) | Per beurt (pre_agent/post_agent) |
| **Parser nodig** | Ja, `ParseTurns` | Nee, payload bevat de tekst |
| **Geheugen-injectie** | Alleen bij SessionStart | Bij SessionStart ÉN bij elke beurt (pre_agent) |
| **Betrouwbaarheid** | Gevoelig voor formaat-wijzigingen | Robuust, payload is het contract |

### Fail-open principe

Net als de Claude Code hooks faalt elke Vibe hook open: een onbereikbare server,
ontbrekende configuratie of parse-fout resulteert in stilte (exit 0, geen
output), nooit in een geblokkeerde beurt. De enige synchrone operatie is de
geheugen-injectie bij `pre_agent`, begrensd door een timeout van 4 seconden.

## Beslissingen

Alle open vragen zijn beantwoord:

1. **CLI-subcommando, geen apart npm-pakket.** `cortexiq coding-agents install`
   is een subcommando van de bestaande Go-binary. CortexIQ is een Go-project —
   een subcommando is natuurlijker dan een npm-pakket en vereist geen extra
   distributie-kanaal. Hindsight koos npm omdat hun core in Python/TypeScript is.

2. **Transcript-parsing: fase 1 alleen Claude Code JSONL.** De eerste release
   ondersteunt alleen Claude Code's sessies-formaat. Cursor en opencode volgen
   in fase 2. Elke agent slaan sessies anders op; we beginnen met het formaat
   dat we het beste kennen.

3. **Preamble: kort en gedragsmatig, niet instructioneel.** De agent krijgt een
   ingang en een reden om die te gebruiken, geen commando. Geen pages-lijst
   (maakt zoeken overbodig), geen verplichte zoek-instructie (concureert met de
   taak). Max ~150 tokens. Meting boven gok: als de agent de tool niet gebruikt,
   verscherp de preamble dan pas.
