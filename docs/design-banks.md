# Ontwerp: memoryspaces (ruimtes) met namespaces erin

Status: stap 1 en 2 gebouwd en uitgerold (v0.1.122, 2026-12-10). Van stap 3 is
alleen de back-up er; `delete` niet. Stap 4 niet.

Gebruik:

```bash
cortexiq memoryspace create prive
cortexiq token new --name telefoon --memoryspace prive   # regel in CORTEXIQ_API_TOKENS zetten, herstarten
cortexiq memoryspace list
```

Eén MCP-verbinding voor meerdere memoryspaces:

```bash
cortexiq token new --name claude --memoryspace default --memoryspace prive
```

Zo'n token (`"memoryspaces": ["default","prive"]`) krijgt in elke MCP-tool het
veld `memoryspace`. Lezen zonder keuze gaat naar de eerste uit de lijst;
schrijven moet de keuze noemen. Eén aanroep raakt altijd precies één
memoryspace. Een token met één memoryspace ziet het veld niet. De REST-API en
het dashboard gebruiken altijd de eerste.

Afwijkingen en grenzen van wat nu gebouwd is:

- De registerdatabase is geen aparte database: de lijst staat in een tabel in de
  hoofddatabase (die van `default`). Providers en prijzen stonden daar al.
- OAuth-verbindingen komen altijd in `default`. Een andere memoryspace bereik je
  alleen met een vast token.
- CLI-opdrachten zoals `recall` en `export` werken op `default`.
- Back-up en herstel nemen elke memoryspace mee (`scripts/backup-prod.sh`,
  `scripts/restore-prod.sh`, zie `docs/BACKUP.md`). Sinds v0.1.122 staan die
  twee ook op de server.

## Aanleiding

Namespaces ordenen goed, maar zijn geen grens. Een token is alleen `rw` of `ro`
(`internal/auth/auth.go`) en ziet elke namespace, ook `/self`. De eerdere lijst
met toegestane namespaces per token is op 2026-10-15 verwijderd.

Wens (Bo): een tweede laag erboven die echt gescheiden is, ook met het oog op
CortexIQ als dienst. Eén klant moet je in één handeling kunnen verwijderen.

Eis (Bo, 2026-12-10): een gebruiker moet zelf meerdere strikt gescheiden memoryspaces
kunnen aanmaken, bijvoorbeeld werk en privé.

## Twee lagen

| Laag | In de code | In de interface | Taak |
|---|---|---|---|
| Buiten | memoryspace | ruimte | beveiliging: eigen opslag en tokens |
| Binnen | namespace | map | ordening, zoals nu |

Geen derde laag.

## Besluit dat dit voorstelt

**Een memoryspace is een eigen Postgres-database. Een token noemt welke het mag gebruiken.**

(Eerst was het voorstel precies één per token. Gewijzigd op 2026-12-10: Hindsight
laat je in één MCP-verbinding de bank kiezen, en dat wil Bo hier ook.)

Daarmee kunnen zoeken, `reflect` en consolidatie niet over de grens heen: de
andere gegevens staan niet in de database waar ze op werken. Schema en queries
voor namespaces blijven zoals ze zijn.

Afgewezen:

| Alternatief | Waarom niet |
|---|---|
| Voorvoegsel in het pad (`werk:/projects/x`) | een naam, geen grens |
| Kolom `memoryspace_id` in alle tabellen | de grens houdt alleen zolang geen enkele query het filter vergeet |
| Rechten per namespace | regelt toegang, maar niet apart verwijderen, back-uppen of consolideren |
| Eén Postgres-schema per memoryspace | bijna dezelfde moeite als een database, maar back-up en rechten zijn minder los |

## Wat per memoryspace is en wat gedeeld

Per memoryspace (in de database van de memoryspace): alles wat uit herinneringen is
voortgekomen. Namespaces, episodes, feiten, hypothesen, doelen, mental models,
de embeddingcache, wachtrij, consolidatieschema, tellers en instellingen.

Gedeeld (in een kleine registerdatabase):

- de lijst van memoryspaces, hun verbinding en van welke gebruiker ze zijn;
- tokens en OAuth-clients, elk met de memoryspace waar ze bij horen;
- LLM-providers, modelkeuzes en prijzen.

De embeddingcache is bewust niet gedeeld: bij het verwijderen van een memoryspace mag
er niets van achterblijven. Embeddingmodel en vectorgrootte zijn voor alle
memoryspaces gelijk.

## Wat er in de code verandert

Nu bouwt `internal/bootstrap/bootstrap.go` één verbinding en één `Brain`.

1. **Kiezen.** Een `Brain` per memoryspace, aangemaakt bij het eerste gebruik.
2. **Token → memoryspace.** `scope.Principal` krijgt een veld `Memoryspace`. MCP en REST kiezen
   daarmee de `Brain`. Een MCP-aanroep mag kiezen, maar alleen uit wat het token
   toestaat.
3. **Achtergrondwerk.** Wachtrij en consolidatie lopen per memoryspace. Fouten in de
   ene memoryspace houden de andere niet op. Het maximum aantal LLM-aanroepen per run
   geldt per memoryspace.
4. **Migraties.** Bij het starten per memoryspace. Een mislukte memoryspace blijft dicht, de
   rest start.
5. **Dashboard.** Een gebruiker ziet de eigen memoryspaces, maakt er zelf een aan,
   wisselt ertussen en maakt per memoryspace tokens. Memoryspaces van anderen zijn onzichtbaar.
6. **Beheer.** Hetzelfde via `cortexiq memoryspace create|list|delete`. Verwijderen
   vraagt de naam ter bevestiging en maakt eerst een back-up, tenzij
   uitdrukkelijk overgeslagen.

## Bestaande installatie

De huidige database wordt de memoryspace `default`. Bestaande tokens zonder memoryspace horen
daarbij. Zonder tweede memoryspace verandert er niets.

## Stappen

| Stap | Wat | Code nodig |
|---|---|---|
| 0 | Alleen als `/self` nu al dicht moet: tweede instantie met eigen database | nee |
| 1 | Register, `Brain` per memoryspace, token → memoryspace, `memoryspace create` en `list` | ja |
| 2 | Achtergrondwerk en migraties per memoryspace | ja |
| 3 | `memoryspace delete`, back-up per memoryspace | ja |
| 4 | Dashboard: memoryspaces aanmaken en wisselen, woorden "ruimte" en "map" | ja |

Stap 1 en 2 gaan samen uit: een memoryspace zonder consolidatie is half werk.

**Wanneer:** na de read-only pilot met Gaia. Die moet eerst laten zien dat
CortexIQ Hindsight kan vervangen.

## Wat je ervoor inlevert

- Niet zoeken over memoryspaces heen: één aanroep, één memoryspace.
- Bij een token met meerdere memoryspaces kiest de AI. De grens tussen die twee
  is dan zo goed als die keuze; wat nooit gemengd mag worden, krijgt een eigen
  token.
- Een namespace naar een andere memoryspace verplaatsen vraagt export en import; dat
  bestaat nog niet.
- Elke memoryspace kost eigen databaseverbindingen. Prima voor tientallen memoryspaces; bij
  honderden is een grens op open verbindingen nodig.

## Voor een dienst nog niet geregeld

Memoryspaces lossen de scheiding van gegevens op, niet de rest: aanmelden, inloggen
per gebruiker, limieten en kosten per klant. Dat valt buiten dit ontwerp. Tot
die tijd is er één gebruiker, de beheerder, van wie alle memoryspaces zijn.

## Te testen

- Een token van memoryspace A vindt via MCP en REST niets uit memoryspace B, ook niet op id.
- Consolidatie van A wijzigt geen enkele rij in B.
- Na `memoryspace delete` staat er in geen enkele database nog inhoud van die memoryspace.
