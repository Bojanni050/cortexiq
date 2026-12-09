# Ontwerp: banken (ruimtes) met namespaces erin

Status: voorstel, 2026-12-10. Niets gebouwd.

## Aanleiding

Namespaces ordenen goed, maar zijn geen grens. Een token is alleen `rw` of `ro`
(`internal/auth/auth.go`) en ziet elke namespace, ook `/self`. De eerdere lijst
met toegestane namespaces per token is op 2026-10-15 verwijderd.

Wens (Bo): een tweede laag erboven die echt gescheiden is, ook met het oog op
CortexIQ als dienst. Eén klant moet je in één handeling kunnen verwijderen.

Eis (Bo, 2026-12-10): een gebruiker moet zelf meerdere strikt gescheiden banken
kunnen aanmaken, bijvoorbeeld werk en privé.

## Twee lagen

| Laag | In de code | In de interface | Taak |
|---|---|---|---|
| Buiten | bank | ruimte | beveiliging: eigen opslag en tokens |
| Binnen | namespace | map | ordening, zoals nu |

Geen derde laag.

## Besluit dat dit voorstelt

**Een bank is een eigen Postgres-database. Een token hoort bij precies één bank.**

Daarmee kunnen zoeken, `reflect` en consolidatie niet over de grens heen: de
andere gegevens staan niet in de database waar ze op werken. Schema en queries
voor namespaces blijven zoals ze zijn.

Afgewezen:

| Alternatief | Waarom niet |
|---|---|
| Voorvoegsel in het pad (`werk:/projects/x`) | een naam, geen grens |
| Kolom `bank_id` in alle tabellen | de grens houdt alleen zolang geen enkele query het filter vergeet |
| Rechten per namespace | regelt toegang, maar niet apart verwijderen, back-uppen of consolideren |
| Eén Postgres-schema per bank | bijna dezelfde moeite als een database, maar back-up en rechten zijn minder los |

## Wat per bank is en wat gedeeld

Per bank (in de database van de bank): alles wat uit herinneringen is
voortgekomen. Namespaces, episodes, feiten, hypothesen, doelen, mental models,
de embeddingcache, wachtrij, consolidatieschema, tellers en instellingen.

Gedeeld (in een kleine registerdatabase):

- de lijst van banken, hun verbinding en van welke gebruiker ze zijn;
- tokens en OAuth-clients, elk met de bank waar ze bij horen;
- LLM-providers, modelkeuzes en prijzen.

De embeddingcache is bewust niet gedeeld: bij het verwijderen van een bank mag
er niets van achterblijven. Embeddingmodel en vectorgrootte zijn voor alle
banken gelijk.

## Wat er in de code verandert

Nu bouwt `internal/bootstrap/bootstrap.go` één verbinding en één `Brain`.

1. **Kiezen.** Een `Brain` per bank, aangemaakt bij het eerste gebruik.
2. **Token → bank.** `scope.Principal` krijgt een veld `Bank`. MCP en REST kiezen
   daarmee de `Brain`. De aanroeper kan de bank niet zelf meegeven: geen
   parameter in tools of URL.
3. **Achtergrondwerk.** Wachtrij en consolidatie lopen per bank. Fouten in de
   ene bank houden de andere niet op. Het maximum aantal LLM-aanroepen per run
   geldt per bank.
4. **Migraties.** Bij het starten per bank. Een mislukte bank blijft dicht, de
   rest start.
5. **Dashboard.** Een gebruiker ziet de eigen banken, maakt er zelf een aan,
   wisselt ertussen en maakt per bank tokens. Banken van anderen zijn onzichtbaar.
6. **Beheer.** Hetzelfde via `cortexiq bank create|list|delete`. Verwijderen
   vraagt de naam ter bevestiging en maakt eerst een back-up, tenzij
   uitdrukkelijk overgeslagen.

## Bestaande installatie

De huidige database wordt de bank `default`. Bestaande tokens zonder bank horen
daarbij. Zonder tweede bank verandert er niets.

## Stappen

| Stap | Wat | Code nodig |
|---|---|---|
| 0 | Alleen als `/self` nu al dicht moet: tweede instantie met eigen database | nee |
| 1 | Register, `Brain` per bank, token → bank, `bank create` en `list` | ja |
| 2 | Achtergrondwerk en migraties per bank | ja |
| 3 | `bank delete`, back-up per bank | ja |
| 4 | Dashboard: banken aanmaken en wisselen, woorden "ruimte" en "map" | ja |

Stap 1 en 2 gaan samen uit: een bank zonder consolidatie is half werk.

**Wanneer:** na de read-only pilot met Gaia. Die moet eerst laten zien dat
CortexIQ Hindsight kan vervangen.

## Wat je ervoor inlevert

- Niet zoeken over banken heen. Wie twee banken nodig heeft, heeft twee tokens
  en twee MCP-verbindingen.
- Een namespace naar een andere bank verplaatsen vraagt export en import; dat
  bestaat nog niet.
- Elke bank kost eigen databaseverbindingen. Prima voor tientallen banken; bij
  honderden is een grens op open verbindingen nodig.

## Voor een dienst nog niet geregeld

Banken lossen de scheiding van gegevens op, niet de rest: aanmelden, inloggen
per gebruiker, limieten en kosten per klant. Dat valt buiten dit ontwerp. Tot
die tijd is er één gebruiker, de beheerder, van wie alle banken zijn.

## Te testen

- Een token van bank A vindt via MCP en REST niets uit bank B, ook niet op id.
- Consolidatie van A wijzigt geen enkele rij in B.
- Na `bank delete` staat er in geen enkele database nog inhoud van die bank.

## Open vragen

1. Gaia leest tijdens de pilot de bestaande bank (alleen lezen). Een eigen bank
   voor Gaia is pas nuttig als Gaia gaat schrijven. Moet Gaia dan ook de
   werkbank kunnen lezen? Dat zijn twee verbindingen; één token voor meerdere
   banken verzwakt de grens.
