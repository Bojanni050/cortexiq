# Ontwerp: klanten melden zichzelf aan

Status: stap 1 uitgerold (v0.1.123), stap 2 uitgerold (v0.1.124) en openbaar op https://cortexiq.higaia.nl/ui/login, stap 3 uitgerold (v0.1.125), stap 4 uitgerold (v0.1.126), stap 5 uitgerold (v0.1.127) met de schakelaar uit, stap 7 uitgerold (v0.1.128), stap 6
niet gebouwd (2026-12-10).

Stap 2, zolang aanmelden dicht staat:

```bash
cortexiq account create klant@example.com   # maakt ook de memoryspace
cortexiq account list
cortexiq account disable klant@example.com  # logt direct uit, memories blijven
```

De klant logt in op `/ui/login`. Dat vraagt deze instellingen op de server:

```
CORTEXIQ_PUBLIC_URL=https://<adres van het dashboard>
CORTEXIQ_SMTP_HOST=studiovanderheide.nl
CORTEXIQ_SMTP_PORT=465
CORTEXIQ_SMTP_FROM=cortex@studiovanderheide.nl
CORTEXIQ_SMTP_PASSWORD=<wachtwoord van die mailbox>
```

Besluit van Bo (2026-12-10): klanten melden zich zelf aan. Zij krijgen geen
docker-opdrachten en Bo hoeft niets met de hand te doen. Inloggen gaat met een
link per e-mail.

Stap 3: op `/ui/account` maakt de klant zelf tokens (maximaal 10) en memoryspaces
(maximaal 3), met de MCP-configuratie om te plakken. Een token van een account
bereikt alleen een eigen memoryspace en stopt als het account wordt uitgeschakeld.
Het MCP-adres is `CORTEXIQ_PUBLIC_URL` + `/mcp`.

Stap 4: per account maximaal 1000 herinneringen (alle memoryspaces samen) en 200
LLM-aanroepen per dag (UTC). Daarboven volgt een weigering met uitleg (429). De
beheerder en eigen memoryspaces zonder account hebben geen limiet. De aantallen
staan in `internal/account/limits.go`. Embeddings en reranking tellen niet mee.

De beheerder kan een account vrijstellen met `cortexiq account unlimited <e-mail>`
(terug met `--off`). Zo'n account heeft ook geen grens op memoryspaces en tokens;
het verbruik wordt wel geteld.

Met `cortexiq account admin <e-mail>` (terug met `--off`) bereikt het eigen account
van de beheerder ook de standaard-memoryspace: inloggen opent die, en op
`/ui/account` is er een token voor te maken. Wie bij de mailbox van dat account
kan, kan daarmee bij al die herinneringen. `--off` trekt de tokens weer in.

Stap 5: met `CORTEXIQ_SIGNUP_OPEN=true` meldt iedereen zichzelf aan via
`/ui/login`. Standaard staat dat uit. Het account en de database ontstaan pas als
de link uit de mail wordt gebruikt. Per adres maximaal 3 links en per IP 10
aanvragen per kwartier. Er is geen grens op het totaal aantal accounts.

Stap 7: de klant verwijdert zelf het account op `/ui/account` (eigen e-mailadres
intypen); de beheerder met `cortexiq account delete --yes <e-mail>`. De databases
van de memoryspaces worden gedropt en alle rijen van het account verwijderd.
Back-ups houden de gegevens vast tot ze opgeruimd worden: `backup-prod.sh` wist
`cortexiq-*`-bestanden ouder dan 7 dagen bij elke back-up. Op de server draait die
dagelijks (`cortexiq-backup.timer`, 03:30) en daarnaast bij elke uitrol, dus
verwijderde gegevens zijn na ongeveer 8 dagen ook uit de back-ups verdwenen.

Tokens uit stap 1, voor de beheerder:

```bash
cortexiq token create --name klant --memoryspace klant-x   # werkt direct
cortexiq token list
cortexiq token revoke <id>                                 # werkt direct
```

Dit vraagt dat er al een token in de configuratie staat (`CORTEXIQ_API_TOKEN` of
`CORTEXIQ_API_TOKENS`); zonder dat staat authenticatie uit.

Bouwt voort op [design-banks.md](design-banks.md) (memoryspaces).

## Wat de klant doet

1. Gaat naar de aanmeldpagina en vult een e-mailadres in.
2. Klikt op de inloglink in de mail.
3. Heeft een eigen memoryspace.
4. Maakt in het dashboard een token en plakt de getoonde MCP-config in de eigen
   AI-client.

## Wat er nu ontbreekt

| Nu | Nodig |
|---|---|
| Tokens in `CORTEXIQ_API_TOKENS`, wijzigen vraagt een herstart | tokens in de database |
| Geen gebruikers | accounts, elk eigenaar van de eigen memoryspaces |
| Dashboard vraagt een token | inloggen als persoon |
| Eén beheerderswachtwoord voor OAuth, altijd `default` | OAuth per account en memoryspace |
| Geen e-mail | inloglinks versturen |
| LLM-limiet alleen per consolidatierun | verbruikslimiet per account |

## Stappen

Elke stap is los uit te rollen. Aanmelden staat dicht tot en met stap 4.

| Stap | Wat | Klaar als |
|---|---|---|
| 1 | Tokens in de database, gehasht. `CORTEXIQ_API_TOKENS` blijft werken. | een nieuw token werkt zonder herstart, een ingetrokken token direct niet meer |
| 2 | Accounts, inloggen per mail, sessie in het dashboard | account A ziet niets van account B |
| 3 | Zelf memoryspaces en tokens maken in het dashboard | de vier stappen hierboven werken zonder beheerder |
| 4 | Limieten per account | een account over de limiet krijgt een duidelijke weigering, de rest merkt niets |
| 5 | Aanmelden open, achter een schakelaar die standaard uit staat | met de schakelaar uit verandert er niets; aan ontstaat een account pas na de bevestigde mail |
| 6 | OAuth per account (nodig voor connectors die geen vast token kennen) | |
| 7 | Account verwijderen, inclusief de memoryspaces | er staat nergens meer inhoud van die klant |

Betalen staat er niet in. Dat is een apart besluit.

## Grenzen die vast moeten staan

- **Beheerder is iets anders dan `default`.** Nu mag elk token van `default` aan
  providers en modelsleutels (`defaultMemoryspaceOnly` in
  `cmd/cli/memoryspace.go`). Een klant krijgt nooit een `default`-token en kan
  geen beheerrechten aanmaken.
- **Klanten verbruiken Bo's LLM-tegoed.** Daarom komen limieten (stap 4) vóór
  open aanmelden: maximaal aantal memoryspaces, herinneringen en LLM-aanroepen
  per account.
- **Elke aanmelding maakt een database.** De database wordt pas gemaakt na de
  bevestigde mail, en aanmeldpogingen zijn begrensd per IP en per adres.
- **Aantal databases.** Elke open memoryspace houdt eigen verbindingen vast. Bij
  tientallen klanten prima, bij honderden moet er een grens op open verbindingen
  komen.

## Inloggen

Gekozen: **inloglink per e-mail**, zonder wachtwoorden. Er is dan niets te
vergeten of te lekken, en er is geen aparte herstelprocedure nodig. Het vraagt
een SMTP-account; versturen kan met de Go-standaardbibliotheek, dus zonder
nieuwe dependency.

| Alternatief | Nadeel |
|---|---|
| E-mail en wachtwoord | heeft voor herstel alsnog e-mail nodig, plus opslag van wachtwoorden |
| Inloggen met Google of GitHub | geen mail nodig, maar elke klant moet daar een account hebben |

## Open vragen

1. Kloppen 1000 herinneringen en 200 LLM-aanroepen per dag in de praktijk?
2. Wordt er betaald, en zo ja wanneer?
3. Juridisch: klantgegevens opslaan vraagt voorwaarden, een privacyverklaring en
   een verwerkersovereenkomst.

## Overzichtspagina (2026-12-10)

Na het inloggen toont `/ui/spaces` het verbruik en de memoryspaces met hun nieuwste
feiten, en daar worden ruimtes aangemaakt, hernoemd en verwijderd. `/ui/account`
gaat alleen nog over tokens en het account zelf.

## Pagina per memoryspace (2026-12-14)

Vervangt de lijst hierboven. `/spaces/<naam>` toont één memoryspace (status,
aantallen, nieuwste feiten, kennisgraaf, verbruik), met een dropdown om te
wisselen; `/spaces` en `/ui/spaces` sturen door naar de gekozen space. De naam is
het label van het account en staat er zonder gebruiker in: wie vraagt volgt uit
de sessie. `default` bestaat alleen voor de beheerder en is als eigen naam
gereserveerd, net als `.` en `..`.
