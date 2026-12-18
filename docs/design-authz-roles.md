# Design: Rol-gebaseerde autorisatie en operatie-scopes

---
name: CortexIQ Authorization
description: Role-based access control and operation-level token scopes
---

## Probleem

CortexIQ kent nu een binaire scope op tokens: `rw` (read-write) of `ro` (read-only).
Een `rw`-token kan alles: `remember`, `forget`, `retract`, `purge`. Voor enterprise-
gebruik is dat te grof. Bedrijven willen:

- Agents die feiten mogen aanleveren maar niet wissen
- Gebruikers die mogen retracten (met reden) maar niet purgen (onomkeerbaar)
- Een admin die centraal beheer heeft over wie wat mag
- Een audit trail die terugleidt naar een persoon, niet alleen naar een token

## Huidige situatie

### Authenticatie (wie ben je)

Er zijn drie manieren om binnen te komen:

| Mechanism | Waar | Scope |
|---|---|---|
| Config-token | `CORTEXIQ_API_TOKENS` env var | `rw` of `ro`, statisch bij opstarten |
| Database-token | `api_tokens` tabel | `rw` of `ro`, aangemaakt via dashboard of door accounts |
| Account-sessie | `sessions` tabel (email link) | Dashboard-only, gekoppeld aan `accounts.id` |

### Autorisatie (wat mag je)

- `internal/auth/auth.go` — token-parsing, `Scope` veld is `"rw"` of `"ro"`
- `internal/scope/scope.go` — `Principal{Name, ReadOnly, Memoryspace, Memoryspaces}`
- `internal/brain/authz.go` — `requireWrite(ctx)` gooit `ErrReadOnly` voor ro-tokens
- `internal/webui/webui.go` — `readOnlyWeb` middleware blokkeert schrijf-POSTs voor ro-tokens

### Datamodel (relevant deel)

```sql
-- 00068_create_api_tokens.sql
CREATE TABLE api_tokens (
    id           BIGSERIAL   PRIMARY KEY,
    name         TEXT        NOT NULL,
    hash         BYTEA       NOT NULL UNIQUE,
    scope        TEXT        NOT NULL CHECK (scope IN ('rw', 'ro')),
    memoryspaces TEXT[]      NOT NULL CHECK (cardinality(memoryspaces) > 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at   TIMESTAMPTZ
);

-- 00069_create_accounts.sql
CREATE TABLE accounts (
    id          BIGSERIAL   PRIMARY KEY,
    email       TEXT        NOT NULL UNIQUE,
    memoryspace TEXT        NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    disabled_at TIMESTAMPTZ
);

-- 00070: api_tokens.account_id toegevoegd (nullable, NULL = admin-token)
-- 00073: accounts.unlimited toegevoegd
-- 00074: accounts.admin toegevoegd
```

### Het gat

1. **Geen operatie-niveau autorisatie.** `rw` is alles-of-niets. Een agent die
   feiten mag opslaan kan ook `purge` doen.
2. **Geen rollen op accounts.** Een account is een account. Er is `admin: true/false`
   maar geen tussenrollen zoals "mag retracten maar niet purgen".
3. **Tokens erven niet van hun eigenaar.** Als een account van rol verandert,
   veranderen bestaande tokens niet mee.

## Proposed model

Twee lagen die samenwerken:

```
┌─────────────────────────────────────────────────┐
│  Laag 1: Account-rol   (wie is deze persoon?)   │
│  admin / editor / viewer                        │
│  Beheerd door admin via dashboard               │
├─────────────────────────────────────────────────┤
│  Laag 2: Token-operaties (wat mag deze agent?)  │
│  [recall, remember, reflect, rate,              │
│   forget, retract, purge]  (7 operaties)        │
│  Subset van wat de account-rol toestaat          │
│  Beheerd door account-holder via dashboard      │
├─────────────────────────────────────────────────┤
│  Constraint: token-operaties ⊆ role-operaties   │
│  Afgedwongen bij aanmaken én bij elke request   │
└─────────────────────────────────────────────────┘
```

### Laag 1: Account-rollen

| Rol | Beschrijving | Token-operaties die mag delegeren | Dashboard-rechten |
|---|---|---|---|
| `admin` | De administrator. Beheert accounts en rollen, toegang tot default memoryspace. | Alle 7 operaties | + accounts beheren, rollen wijzigen |
| `editor` | Standaard rol. Mag feiten aanleveren, ophalen en terugtrekken. | `recall` t/m `retract` (niet `purge`) | Eigen memoryspaces en tokens beheren |
| `viewer` | Alleen-lezen. | `recall`, `reflect` | Alleen kijken, niets beheren |

De bestaande `admin BOOLEAN` kolom wordt vervangen door een `role TEXT` kolom.
Bestaande admin-accounts krijgen `role = 'admin'`, alle anderen `role = 'editor'`
(het huidige gedrag: een account kan al zijn eigen memoryspaces vol schrijven).

### Laag 2: Token-operatie-scopes

De binaire `scope TEXT CHECK (scope IN ('rw', 'ro'))` wordt vervangen door een
`operations TEXT[]` kolom met een lijst van toegestane operaties:

| Operatie | Wat het doet | Destructief? |
|---|---|---|
| `recall` | Memories ophalen (vector, BM25, graph) | Nee |
| `remember` | Nieuwe episodes opslaan | Nee |
| `reflect` | Vraag beantwoorden op basis van memories | Nee |
| `rate` | Facts up/downvoten (`rate_fact`) | Nee (schaalt rank, wijzigt niet) |
| `forget` | Soft delete — verborgen vanuit recall | Ja (omkeerbaar) |
| `retract` | Soft delete + record van wat en waarom | Ja (omkeerbaar, auditable) |
| `purge` | Hard delete — rij weg, geen undo | Ja (onomkeerbaar) |

Beheer-acties (memoryspaces aanmaken/verwijderen, tokens beheren, accounts
beheren) zijn **geen token-operaties**. Ze lopen via account-sessies in het
dashboard en worden geautoriseerd op basis van de account-rol. Zie
[Beslissing 3](#3-admin-is-geen-token-operatie).

Een token met `operations = '{recall,remember,reflect}'` kan een agent alles laten
doen wat hij nodig heeft zonder ooit iets te kunnen wissen.

### Laag 3: De constraint (token ⊆ owner)

Bij het aanmaken van een token wordt gevalideerd dat de gevraagde operaties een
subset zijn van wat de account-rol toestaat. Bij elke request wordt opnieuw
gecheckt — zo propageert een rolwijziging direct naar bestaande tokens.

```
Account role "viewer"   →  staat toe: [recall, reflect]
Token aanmaken met:     →  [recall, reflect, remember]  ❌ WEIGER (remember niet toegestaan)
                           [recall, reflect]             ✓ OK

Account role "editor"   →  staat toe: [recall, remember, reflect, rate, forget, retract]
Token aanmaken met:     →  [recall, remember, reflect, purge]  ❌ WEIGER (purge niet toegestaan)
                           [recall, remember, reflect, retract] ✓ OK

Account role "admin"    →  staat toe: alle 7 operaties
Token aanmaken met:     →  elke subset mag, inclusief [purge]
```

### Config-tokens (env var)

Bestaande `CORTEXIQ_API_TOKENS` config-tokens krijgen een `operations` veld in de
JSON. Het oude `scope: "rw"` / `scope: "ro"` blijft werken als deprecated alias:

```json
[
  {
    "name": "claude-agent",
    "token": "cxq_pat_...",
    "operations": ["recall", "remember", "reflect"],
    "memoryspaces": ["default"]
  },
  {
    "name": "read-only-dashboard",
    "token": "cxq_pat_...",
    "scope": "ro",
    "memoryspaces": ["default"]
  }
]
```

- `scope: "rw"` → mapt naar alle operaties (backward compatible)
- `scope: "ro"` → mapt naar `[recall, reflect]` (backward compatible)
- `operations: [...]` → expliciet, wint van `scope` als beide aanwezig zijn
- **Nieuw token zonder `operations` én zonder `scope`** → default `[recall, reflect]`
  (alleen-lezen). De oude impliciete alles-toegang wordt niet meer stilletjes toegekend.
- **`purge`** wordt nooit impliciet toegekend — ook niet via `scope: "rw"`
  voor nieuw aangemaakte tokens. Bestaande `scope: "rw"` tokens behouden het wel
  (backward compatibility), maar de documentatie waarschuwt expliciet.

Config-tokens krijgen **geen account-rol**. Ze staan per definitie boven het
account-systeem (gezet door de deployer, niet gedelegeerd door een account-holder).
Een directe operations-lijst is hiervoor explicieter dan een rol zou zijn.
Zie [Beslissingen](#beslissingen) voor de redenering.

## Beslissingen

Deze keuzes zijn bewust gemaakt na analyse van de bestaande code:

### 1. `forget` en `retract` blijven aparte operaties

De code maakt al een principieel onderscheid via de `judged` vlag in de
`retractions` tabel (`internal/brain/tombstone.go:22`):

| | `forget` | `retract` |
|---|---|---|
| `judged` | `false` | `true` |
| `value_key` | `NULL` — blokkeert niets | Gezet — blokkeert herval van de value |
| Reden | Niet vereist | Verplicht (`ErrReasonRequired`) |
| Herstel | Value mag vanzelf terugkomen | Alleen via `LiftRetraction` met reden |
| Semantiek | "Stop using this" (audit entry) | "This was wrong" (claim over de wereld) |

Dit zijn fundamenteel verschillende statements met verschillende gevolgen voor
het geheugen. Samenvoegen zou het onderscheid in de permissielaag plat slaan.
Bovendien opent het aparte operaties interessante rollen: een ops-agent die
`forget` mag (ruis opruimen) maar niet `retract` (geen inhoudelijke claims),
en een curator die alleen `retract` mag (correcties vastleggen) maar niet
`forget` (geen arbitiaire deletes).

### 2. Config-tokens krijgen geen account-rol

Config-tokens (`CORTEXIQ_API_TOKENS`) staan per definitie boven het
account-systeem: ze worden gezet door de deployer, niet gedelegeerd door een
account-holder, en hebben geen `account_id`. Een rol binden aan een config-token
zou een tussenlaag toevoegen die niets toevoegt — de operations-lijst is al
explicieter dan een rol zou zijn.

Wel wordt de **default aangescherpt**: een nieuw config-token zonder expliciete
`operations` of `scope` krijgt `[recall, reflect]` (alleen-lezen) in plaats van
impliciet alles. De operatie `purge` wordt nooit impliciet toegekend. Bestaande
`scope: "rw"` tokens behouden hun rechten (backward compatibility).

### 3. `admin` is geen token-operatie

Beheer-acties (memoryspaces aanmaken/verwijderen, tokens aanmaken/intrekken,
accounts beheren) lopen in de bestaande code al via **account-sessies**, niet
via API-tokens:

```go
// internal/account/selfservice.go — nemen een accountID uit de sessie,
// geen token-principal. Aangeroepen vanuit het dashboard, niet door agents.
func (s *Store) CreateSpace(ctx, accountID, label)
func (s *Store) CreateToken(ctx, accountID, ...)
func (s *Store) RevokeToken(ctx, accountID, tokenID)
func (s *Store) DeleteSpace(ctx, accountID, space)
```

Een `admin` operatie in de token-lijst zou beteken dat een agent-token
memoryspaces kan aanmaken — een onzinning combinie. Daarom zijn er **7
token-operaties** (data-operaties op geheugen-inhoud) en worden beheer-acties
puur geautoriseerd via de **account-rol** in het dashboard. Dat zijn twee
aparte autorisatie-domeinen:

| | Token-operaties | Account-rol |
|---|---|---|
| **Gaat over** | Geheugen-inhoud | Structuur en beheer |
| **Geautoriseerd via** | `operations` lijst op token | `role` op account |
| **Wie gebruikt het** | Agents, MCP clients | Ingelogde personen (dashboard) |

## Database migraties

### Migratie 00076: account-rollen

```sql
-- +goose Up
-- Vervang de binaire admin-vlag door een rol. Bestaande admins blijven admin,
-- alle andere accounts worden editor (het huidige gedrag: een account kan
-- alles in zijn eigen memoryspaces).
ALTER TABLE accounts ADD COLUMN role TEXT NOT NULL DEFAULT 'editor';
UPDATE accounts SET role = 'admin' WHERE admin = true;
ALTER TABLE accounts DROP COLUMN admin;

ALTER TABLE accounts ADD CONSTRAINT accounts_role_check
    CHECK (role IN ('admin', 'editor', 'viewer'));

-- +goose Down
ALTER TABLE accounts ADD COLUMN admin BOOLEAN NOT NULL DEFAULT false;
UPDATE accounts SET admin = true WHERE role = 'admin';
ALTER TABLE accounts DROP CONSTRAINT accounts_role_check;
ALTER TABLE accounts DROP COLUMN role;
```

### Migratie 00077: token-operatie-scopes

```sql
-- +goose Up
-- Vervang de binaire rw/ro scope door een lijst van operaties.
-- Bestaande 'rw' tokens krijgen alle operaties (backward compatible),
-- 'ro' tokens krijgen alleen de lees-operaties.
ALTER TABLE api_tokens ADD COLUMN operations TEXT[] NOT NULL DEFAULT '{}';

UPDATE api_tokens SET operations = '{recall,remember,reflect,rate,forget,retract,purge}'
    WHERE scope = 'rw';
UPDATE api_tokens SET operations = '{recall,reflect}'
    WHERE scope = 'ro';

ALTER TABLE api_tokens DROP COLUMN scope;

ALTER TABLE api_tokens ADD CONSTRAINT api_tokens_operations_check
    CHECK (operations <@ '{recall,remember,reflect,rate,forget,retract,purge}'::TEXT[]);

-- +goose Down
ALTER TABLE api_tokens ADD COLUMN scope TEXT NOT NULL DEFAULT 'ro';
UPDATE api_tokens SET scope = 'rw'
    WHERE operations @> '{remember}'::TEXT[];
ALTER TABLE api_tokens DROP CONSTRAINT api_tokens_operations_check;
ALTER TABLE api_tokens DROP COLUMN operations;
```

### Migratie 00078: rol-operatie mapping tabel

```sql
-- +goose Up
-- Leg vast welke operaties elke rol toestaat. De admin kan deze mapping
-- aanpassen zonder code-wijziging.
CREATE TABLE role_operations (
    role       TEXT NOT NULL CHECK (role IN ('admin', 'editor', 'viewer')),
    operation  TEXT NOT NULL CHECK (operation IN ('recall','remember','reflect','rate','forget','retract','purge')),
    PRIMARY KEY (role, operation)
);

INSERT INTO role_operations (role, operation) VALUES
    ('admin',  'recall'), ('admin',  'remember'), ('admin',  'reflect'),
    ('admin',  'rate'),   ('admin',  'forget'),   ('admin',  'retract'),
    ('admin',  'purge'),
    ('editor', 'recall'), ('editor', 'remember'), ('editor', 'reflect'),
    ('editor', 'rate'),   ('editor', 'forget'),   ('editor', 'retract'),
    ('viewer', 'recall'), ('viewer', 'reflect');

-- +goose Down
DROP TABLE role_operations;
```

## Code-wijzigingen per package

### `internal/scope/scope.go` — Principal uitbreiden

```go
type Principal struct {
    Name         string
    ReadOnly     bool     // deprecated: afgeleid van Operations, behouden voor compatibiliteit
    Operations   []string // nieuwe: lijst van toegestane operaties
    Role         string   // nieuwe: rol van het achterliggende account ("" voor config-tokens)
    AccountID    int64    // nieuwe: 0 voor config-tokens
    Memoryspace  string
    Memoryspaces []string
}

// Allowed reports whether the principal may perform the given operation.
func (p Principal) Allowed(op string) bool {
    return slices.Contains(p.Operations, op)
}
```

### `internal/brain/authz.go` — requireWrite vervangen door requireOperation

```go
var ErrOperationNotAllowed = errors.New("brain: operation not allowed for this token")
var ErrRoleNotAllowed = errors.New("brain: account role does not allow this operation")

// requireOperation rejects the call if the principal's token operations or
// account role do not include the requested operation. System calls (background
// consolidation, decay) carry no principal and are always allowed.
func requireOperation(ctx context.Context, op string) error {
    p, ok := scope.From(ctx)
    if !ok {
        return nil // system call
    }
    if !p.Allowed(op) {
        return ErrOperationNotAllowed
    }
    // Voor database-tokens: check ook de huidige account-rol.
    // Zo propageert een rolwijziging direct naar bestaande tokens.
    if p.AccountID != 0 && !roleAllows(p.Role, op) {
        return ErrRoleNotAllowed
    }
    return nil
}

// requireWrite is kept as a deprecated wrapper for backward compatibility.
func requireWrite(ctx context.Context) error {
    return requireOperation(ctx, "remember")
}
```

### Operatie-mapping in de brain

Elke muterende methode in `internal/brain/` krijgt een operatie-check:

| Methode | Operatie |
|---|---|
| `Remember` | `remember` |
| `Recall` | `recall` |
| `Reflect` | `reflect` |
| `RateFact` | `rate` |
| `ForgetEpisode` | `forget` |
| `RetractEpisode`, `RetractFact` | `retract` |
| `PurgeEpisode`, `PurgeFact`, `PurgeNamespace` | `purge` |

Beheer-methoden (`CreateSpace`, `DeleteSpace`, `CreateToken`, `RevokeToken` in
`internal/account/selfservice.go`) krijgen **geen** operatie-check. Ze worden
geautoriseerd via de account-sessie en -rol, zoals nu al gebeurt.

### `internal/auth/auth.go` — token-parsing uitbreiden

```go
type Token struct {
    Name         string   `json:"name"`
    Secret       string   `json:"token"`
    Scope        string   `json:"scope"`        // deprecated: "rw" of "ro"
    Operations   []string `json:"operations"`   // nieuw: expliciete operatie-lijst
    Memoryspace  string   `json:"memoryspace,omitempty"`
    Memoryspaces []string `json:"memoryspaces,omitempty"`
}

func (t *Token) resolveOperations() []string {
    if len(t.Operations) > 0 {
        return t.Operations
    }
    // Backward compatible: scope mappen naar operaties
    if t.Scope == "ro" {
        return []string{"recall", "reflect"}
    }
    return []string{"recall", "remember", "reflect", "rate", "forget", "retract", "purge"}
}
```

### `internal/account/selfservice.go` — token aanmaken met operatie-validatie

```go
func (s *Store) CreateToken(ctx context.Context, accountID int64, name, space string, operations []string) (string, error) {
    // ... bestaand: naam valideren, memoryspace-eigendom checken ...

    // Nieuw: valideer dat de operaties een subset zijn van de account-rol
    var role string
    if err := s.pool.QueryRow(ctx, "SELECT role FROM accounts WHERE id = $1", accountID).Scan(&role); err != nil {
        return "", fmt.Errorf("load account role: %w", err)
    }
    if !operationsSubsetOfRole(operations, role) {
        return "", ErrOperationsExceedRole
    }

    // ... bestaand: limiet checken, secret genereren ...

    // Nieuw: operations opslaan in plaats van scope
    // INSERT INTO api_tokens (name, hash, operations, memoryspaces, account_id)
}
```

### `internal/webui/webui.go` — middleware aanpassen

De `readOnlyWeb` middleware wordt vervangen door een operatie-bewuste middleware:

```go
// operationWeb maps HTTP requests to required operations and enforces them.
func operationWeb(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        op := operationForRequest(r)
        if op == "" {
            next.ServeHTTP(w, r) // geen operatie nodig (bv. statische assets)
            return
        }
        if err := brain.RequireOperation(r.Context(), op); err != nil {
            writeErr(w, http.StatusForbidden, err)
            return
        }
        next.ServeHTTP(w, r)
    })
}

func operationForRequest(r *http.Request) string {
    path := strings.TrimSuffix(r.URL.Path, "/")
    switch {
    case r.Method == http.MethodGet || r.Method == http.MethodHead:
        return "" // reads zijn altijd toegestaan op HTTP-niveau; de brain checkt verder
    case path == "/api/v1/recall":
        return "recall"
    case path == "/api/v1/reflect":
        return "reflect"
    case path == "/api/v1/remember":
        return "remember"
    case strings.HasPrefix(path, "/api/v1/forget"):
        return "forget"
    case strings.HasPrefix(path, "/api/v1/retract"):
        return "retract"
    case strings.HasPrefix(path, "/api/v1/purge"):
        return "purge"
    case strings.HasPrefix(path, "/api/v1/mental-models"):
        return "remember" // mental models aanmaken/wijzigen is een schrijfoperatie
    default:
        return "remember" // default: schrijfoperatie
    }
}
```

## Migratiepad voor bestaande data

### Stap 1: Deploy met nieuwe migraties (00076-00078)

De migraties zijn backward compatible:
- Bestaande `rw` tokens krijgen alle operaties → gedrag verandert niet
- Bestaande `ro` tokens krijgen `[recall, reflect]` → gedrag verandert niet
- Bestaande admin-accounts krijgen `role = 'admin'` → gedrag verandert niet
- Bestaande normale accounts krijgen `role = 'editor'` → gedrag verandert niet

### Stap 2: Admin hubert rollen (optioneel)

De admin kan via het dashboard accounts degraderen naar `viewer` of promoveren
naar `editor`. Bestaande tokens worden bij de volgende request automatisch
gecheckt tegen de nieuwe rol.

### Stap 3: Accounts verfijnen hun tokens (optioneel)

Account-holders kunnen bestaande tokens bewerken om operaties te verwijderen.
Bijvoorbeeld: een `rw`-token voor een agent verfijnen naar
`[recall, remember, reflect]` zodat de agent niet kan wissen.

### Stap 4: Config-tokens migreren (optioneel)

De `CORTEXIQ_API_TOKENS` env var kan worden bijgewerkt van `scope: "rw"` naar
expliciete `operations` lijsten. Het oude formaat blijft werken.

### Stap 5: Deprecatie (toekomstige release)

In een toekomstige release worden `scope: "rw"` / `scope: "ro"` en de
`ReadOnly` vlag op `Principal` verwijderd. Eerst een release notes waarschuwing,
dan een major version bump.

## Dashboard wijzigingen

### Account-beheer (admin)

- Nieuwe kolom "Rol" in de accounts-lijst: admin / editor / viewer
- Dropdown om de rol te wijzigen
- Bij rolwijziging: melding "Bestaande tokens worden direct aangepast"

### Token-beheer (account self-service)

- Bij token aanmaken: checkboxes per operatie in plaats van rw/ro toggle
- Grosseerde checkboxes voor operaties die de account-rol niet toestaat
- Bestaande tokens: "Bewerk operaties" knop
- Waarschuwing bij het toevoegen van destructieve operaties (`purge`)

### Audit-weergave

- `purge_log` en `retractions` tonen nu ook de account-rol en token-operaties
  van de actor, zodat zichtbaar is onder welke rechten een actie is uitgevoerd

## API wijzigingen

### `POST /api/v1/account/tokens` (nieuw operaties veld)

```json
// Oud (blijft werken)
{ "name": "my-agent", "space": "main", "read_only": false }

// Nieuw
{
  "name": "my-agent",
  "space": "main",
  "operations": ["recall", "remember", "reflect"]
}
```

### `PATCH /api/v1/account/tokens/{id}` (nieuw)

```json
{ "operations": ["recall", "remember", "reflect", "retract"] }
```

### `PATCH /api/v1/admin/accounts/{id}` (nieuw, admin-only)

```json
{ "role": "viewer" }
```

### Response değişiklik

Token-responses bevatten nu `operations` in plaats van `scope`:

```json
{
  "id": 42,
  "name": "my-agent",
  "operations": ["recall", "remember", "reflect"],
  "memoryspaces": ["abc123"],
  "created_at": "2026-12-17T10:00:00Z"
}
```

## Test-strategie

### Unittests

- `internal/brain/authz_test.go`: elke operatie × elke rol × token-subset combinaties
- `internal/account/selfservice_test.go`: token aanmaken met operaties die de rol overschrijden
- `internal/auth/auth_test.go`: backward compatibility van `scope` naar `operations` mapping

### Integratietests

- Rolwijziging propageert naar bestaande tokens (token werkt niet meer na degradatie)
- Config-token met `scope: "rw"` gedraagt zich identiek aan voorheen
- Purge wordt geweigerd voor editor-rol tokens, ook al staat `purge` in de token-operations
  (omdat de rol het niet toestaat)

### Migratietests

- Bestaande database met `rw`/`ro` tokens migreert correct naar `operations`
- Bestaande `admin: true` accounts migreren naar `role = 'admin'`

## Backward compatibility samenvatting

| Aspect | Oud gedrag | Nieuw gedrag | Compatibel? |
|---|---|---|---|
| Config-token `scope: "rw"` | Alles mag | Alle operaties | Ja |
| Config-token `scope: "ro"` | Alleen lezen | `[recall, reflect]` | Ja |
| DB-token `scope = 'rw'` | Alles mag | Alle operaties | Ja |
| DB-token `scope = 'ro'` | Alleen lezen | `[recall, reflect]` | Ja |
| Account `admin: true` | Admin rechten | `role = 'admin'` | Ja |
| Account `admin: false` | Eigen spaces beheren | `role = 'editor'` | Ja |
| `ReadOnly` op Principal | Binair | Afgeleid van Operations | Ja (deprecated) |
| `requireWrite()` | ro-check | Wrapper om `requireOperation("remember")` | Ja (deprecated) |

## Open vragen

Geen. Alle ontwerpkeuzes zijn gemaakt:

1. **`forget` / `retract` als aparte operaties** — ja, de code maakt al een
   principieel onderscheid via de `judged` vlag (Beslissing 1).
2. **Config-tokens zonder account-rol** — directe operations-lijst is voldoende
   (Beslissing 2).
3. **`admin` geen token-operatie** — beheer-acties lopen via account-sessies en
   rollen (Beslissing 3).
4. **`role_operations` in de database** — flexibeler, admin kan de mapping
   aanpassen zonder deploy (migratie 00078).
