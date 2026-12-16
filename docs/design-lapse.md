# Voorstel: vervaldatum voor hypothesen (`lapsed`)

Status: gebouwd op 2026-12-09, volgens de adviezen onderaan.

## Probleem

Een hypothese die nooit bevestigd of afgewezen wordt, blijft voor altijd open.
Op productie staan er 157 open. Vijf open `inferred` hypothesen vullen een
namespace, daarna komen er geen nieuwe voorstellen meer. Tegenhypothesen (56
open) hebben geen enkele limiet.

## Voorstel

Een open hypothese waar 30 dagen niets over binnenkomt, krijgt de status
`lapsed`. Er is niets beslist: ze is niet waar en niet onwaar, alleen opzij
gelegd. Nieuw bewijs haalt haar terug.

```
proposed ─┐
          ├─ 30 dagen stil ──► lapsed ── nieuw bewijs of "revive" ──► proposed
testing ──┘
```

### Wat vervalt

| Status | Vervalt? |
|---|---|
| `proposed`, `testing` | ja, elke `method`: `asserted`, `inferred`, `counter` |
| `corroborated` | nee: die wacht op een mens, niet op bewijs |
| `confirmed`, `rejected` | nee, afgehandeld |

### Wat "stil" is

De tijd sinds de laatste vooruitgang: het laatste event dat de toestand van de
hypothese verandert (`proposed`, `testing`, `refined`, `revived`).

Niet meegeteld: `evidence` en `counter`. Bewijs dat sterk genoeg is om de status
te veranderen, schrijft zelf een statusevent. Al het andere (steun onder de
drempel, verzwakking, zwakke tegenspraak, steun die door een tegenhypothese wordt
geblokkeerd) laat de hypothese waar ze was. `counter` zegt alleen dat er een
tegenhypothese is gemaakt.

Gewijzigd op 2026-12-16. Tot dan telde `evidence` mee, waardoor een hypothese met
steeds terugkerende steun van 0,89 nooit verviel: op productie zaten alle 190
evidence-events onder de drempel en was 1 van de 14 `testing` stil, waar het er
zonder die reset 10 waren.

### Wanneer het gebeurt

Een eigen ronde op een eigen klok, elke zes uur, zoals de clean-up sweep. Alleen
SQL, geen modelaanroep. Niet als stap binnen de consolidatie: die draait niet
voor elke namespace, en juist de stille zouden dan nooit opgeruimd worden.
Namespaces met `consolidation.enabled: false` worden overgeslagen.

### Logboek

Event `lapsed`, actor `consolidator`, met als reden
`no progress for 30 days (last: <datum>)`. Bij een tegenhypothese staat in
`detail` ook `counter_of`.

Een vervallen tegenhypothese maakt geen blokkade vrij: alleen een
`corroborated` of `confirmed` tegenhypothese blokkeert, en die vervallen niet.

### Terugkomen

Vervallen hypothesen worden niet elke ronde meegetoetst, want dan is er niets
opgeruimd. In plaats daarvan:

- **Automatisch:** deelt een nieuw feit minstens drie onderscheidende woorden met
  een vervallen hypothese, dan gaat ze mee in de toetsing van die ronde (maximaal
  vijf per ronde, geen extra modelaanroep). Oordeelt het model niet neutraal,
  dan gaat ze terug naar `proposed`, met event `revived`, en wordt het oordeel
  toegepast.
- **Handmatig:** een knop `revive` in het dashboard.

Dezelfde hypothese komt hooguit twee keer automatisch terug, daarna alleen nog
handmatig. Zo ontstaat er geen lus van vervallen en herleven. Het event
`revived` legt in `detail.trigger_fact_ids` vast welke feiten de aanleiding
waren. Het aantal wordt uit het logboek geteld, niet in een kolom bijgehouden.
Een vervallen hypothese die op is, heet in het dashboard `lapsed, manual only`.

Omdat `corroborated` niet vervalt, telt het overzicht in het dashboard ze apart
("Waiting for you"), zodat die rij niet ongemerkt groeit.

**Acceptatietest:** op 2027-02-09 staat die teller onder de tien. Zo niet, dan
wordt hij genegeerd en is alsnog een tweede, langere klok nodig (bijvoorbeeld
90 dagen, daarna terug naar `proposed`).

De woordvergelijking is grof: ze mist bewijs dat andere woorden gebruikt. Dat is
de prijs voor geen extra kosten.

### Verder

- `reflect` neemt `lapsed` niet mee.
- `lapsed` telt niet mee voor de limiet van vijf, dus er komt plaats vrij.
- De consolidator stelt een vervallen bewering niet opnieuw voor, zolang ze bij de
  40 nieuwste hypothesen van de namespace zit (bestaande grens).

## Instelling

`CORTEXIQ_HYPOTHESIS_LAPSE_DAYS`, standaard `0` (uit). Op productie `30`.

## Wat er verandert

| Onderdeel | Wijziging |
|---|---|
| Migratie `00066` | `lapsed` toevoegen aan de CHECK op `status` |
| `internal/brain` | overgangen, de vervalronde, terughalen in de toetsing |
| `cmd/cli/consolidate.go`, `internal/config` | timer en instelling |
| Dashboard | statuslabel, knop `revive` |
| MCP-teksten, README, `.env.example` | beschrijving |

## Controle na uitrol

Geteld op 2026-12-09: bij 30 dagen vervallen er 72 van de 157 (50 `inferred`,
22 `counter`). Na de eerste ronde moet het aantal open hypothesen met ongeveer
dat aantal gezakt zijn. Het precieze getal schuift met de dag mee.

## Te beslissen

1. Vervalt `corroborated`? **Advies: nee.**
2. Automatisch terughalen nu meebouwen, of eerst alleen de knop?
   **Advies: meebouwen**, anders is vervallen in de praktijk hetzelfde als
   afwijzen.
3. Drempel van 30 dagen? **Advies: ja**, per omgeving aanpasbaar.

## Nog te bewijzen op echte data

Dat `corroborated` niet vervalt, is getest in CI en op een kopie met
nagemaakte gevallen; op productie bestond de status bij de uitrol niet. Controle
bij de eerste echte: nadat ze 30 dagen zonder event is gebleven, staat ze nog op
`corroborated` en is "Waiting for you" niet door een vervalronde gezakt. Eerder
bewijst het niets, want tot dan zou ze ook zonder de uitzondering blijven staan.

### Verwachte uitkomst

Neem de eerste vervalronde nadat die hypothese 30 dagen stil is. Tel vlak ervoor
de stille `proposed` en `testing`:

```sql
SELECT count(*) FROM (
  SELECT h.id FROM hypotheses h
  LEFT JOIN hypothesis_events e ON e.hypothesis_id = h.id AND e.event NOT IN ('counter', 'evidence')
  WHERE h.deleted_at IS NULL AND h.status IN ('proposed', 'testing')
  GROUP BY h.id
  HAVING COALESCE(max(e.created_at), h.created_at) < now() - interval '30 days'
) stil;
```

Trek daar de hypothesen in namespaces met `consolidation.enabled: false` van af.

**Geslaagd** als de logregel `Hypothesis lapse: N set aside` precies dat getal
noemt en de hypothese nog `corroborated` is. Eén meer betekent dat de ronde iets
heeft meegenomen dat moest blijven. Eén minder: zoek op welke hypothese tussen de
telling en de ronde een event kreeg, zoals bij #43 op 2026-12-09.

Op 2026-12-09, direct na de eerste ronde, gaf de telling 0.
