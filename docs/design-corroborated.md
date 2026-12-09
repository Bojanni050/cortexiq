# Voorstel: `corroborated` naast `confirmed`

Status: gebouwd op 2026-12-09, volgens de adviezen onderaan. Eén afwijking: geen
kolom `corroborated_at`, het logboek bewaart het moment al.

## Probleem

`confirmed` betekent nu twee dingen: een mens of agent heeft het bevestigd, óf de
consolidator vond tweemaal ondersteuning met zekerheid ≥ 0,9. In beide gevallen
ontstaat een gewoon fact. Gaia leest `confirmed` als "de persoon heeft het zelf
gezegd" en zou dus een oordeel van een model als waarheid presenteren.

## Voorstel

Een nieuwe status voor wat een model bereikt. De consolidator kan nooit meer
`confirmed` zetten.

| Status | Wie zet hem | Wordt het een fact? | Eindstation? |
|---|---|---|---|
| `proposed` | iedereen | nee | nee |
| `testing` | consolidator, agent, mens | nee | nee |
| `corroborated` | alleen de consolidator | **nee** | nee |
| `confirmed` | agent of mens, via een expliciete aanroep | ja | ja |
| `rejected` | iedereen | nee | ja |

```
proposed ──► testing ──► corroborated ──► confirmed
                │              │
                └──────────────┴────────► rejected
```

Overgangen:

- `testing → corroborated`: waar de consolidator nu bevestigt.
- `corroborated → confirmed` of `rejected`: door een mens of agent.
- `corroborated → rejected`: ook door de consolidator, als later bewijs het
  tegenspreekt. De toetsing blijft `corroborated` dus meenemen.
- `corroborated → proposed`: bij verfijnen, want de nieuwe tekst is niet getoetst.
- `testing → confirmed` blijft bestaan: een mens hoeft niet op het model te wachten.

## Gevolgen

- **Geen automatische facts meer uit hypothesen.** `recall` toont zo'n bewering
  dus pas na bevestiging. `reflect` neemt haar wel mee, gemarkeerd als
  "ondersteund, niet bevestigd".
- **`inferred` en `counter` mogen `corroborated` worden.** De blokkade uit
  v0.1.117 bestond omdat er een fact uit volgde; dat is dan niet meer zo.
- **Tegenpartij:** een hypothese wordt niet `corroborated` als haar tegenhanger al
  `corroborated` of `confirmed` is.
- **De limiet van vijf open `inferred`** telt `corroborated` mee: ze wachten op
  aandacht.

## Wat dit niet garandeert

`confirmed` betekent "iemand heeft `confirm_hypothesis` aangeroepen", en dat kan
een agent zijn. CortexIQ kan niet bewijzen dat er een mens achter zat. Het
logboek bewaart wel welk token het deed.

Als Gaia onder `confirmed` strikt "de persoon zelf" verstaat, zijn er twee wegen:

1. Gaia leest de actor uit `list_hypothesis_events` en vertrouwt alleen haar eigen
   lijst van menselijke tokens. Geen werk in CortexIQ.
2. CortexIQ staat bevestigen alleen toe vanuit het dashboard. Strenger, maar
   agents kunnen dan niet meer namens jou bevestigen.

Advies: weg 1.

## Bestaande data

Productie, geteld op 2026-12-09 (alleen gelezen):

| Status | `inferred` | `counter` |
|---|---|---|
| `proposed` | 54 | 54 |
| `testing` | 47 | 2 |
| `rejected` | 3 | 39 |
| `confirmed` | 0 | 0 |

Er is geen enkele `confirmed` hypothese en geen `asserted`. Er hoeft dus niets
omgezet te worden, en dit is het goedkoopste moment voor de wijziging.

Wel zichtbaar: ruim 150 hypothesen staan open. Een vervaldatum is het logische
volgende punt, los van dit voorstel.

## Wat er verandert

| Onderdeel | Wijziging |
|---|---|
| Migratie `00065` | `corroborated` toevoegen aan de CHECK op `status`, kolom `corroborated_at` |
| `internal/brain/hypothesis.go` | overgangen; `RefineHypothesis` vanuit `corroborated` |
| `internal/brain/consolidate_hypothesis.go` | `corroborated` zetten in plaats van `ConfirmHypothesis`; ook `corroborated` blijven toetsen; ondersteunende facts vastleggen |
| `hypothesis_match.go`, `hypothesis_proposal.go`, `counter_hypothesis.go` | `corroborated` meenemen in de statusfilters |
| `reflect.go` | label in de prompt |
| Dashboard (`app.js`) | statuslabel, filter, knoppen confirm en reject |
| MCP-teksten, CLI-help, README, `.env.example` | beschrijving van de levenscyclus |

De namen `CORTEXIQ_HYPOTHESIS_AUTO_CONFIRM_THRESHOLD` en
`hypotheses_auto_confirmed` blijven bestaan, zodat configuratie en API niet breken.
Ze tellen voortaan `corroborated`; de documentatie zegt dat erbij.

## Te beslissen

1. Levert `corroborated` een fact op? **Advies: nee.**
2. Wat betekent `confirmed` voor Gaia? **Advies: elke expliciete bevestiging, Gaia
   filtert zelf op actor.**
