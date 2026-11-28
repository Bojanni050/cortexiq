# Ontwerp: delta-bijwerken van mental models

Status: **ontwerp, niet gebouwd** (2026-11-28).

## Probleem

Een verversing is een volledige hersynthese: `RefreshMentalModel` stuurt `source_query` opnieuw door `Reflect` en de nieuwe tekst vervangt de oude. Het taalmodel ziet de vorige tekst niet. Daardoor:

- verschuiven formuleringen en opbouw ook als er inhoudelijk niets nieuws is;
- valt kennis weg zodra de herinnering niet meer bij de beste `source_limit` zit;
- kost elke verversing een volledige synthese. Een model is al verouderd als er ergens in zijn bereik iets verandert, ook als dat niets met het onderwerp te maken heeft (ook verval raakt `facts.updated_at`).

Dit is nog niet gemeten. Zie "Eerst meten".

## Voorstel in het kort

Een instelling per model, `refresh_mode`: `full` (standaard, huidig gedrag) of `delta`. In delta-modus krijgt het taalmodel de bestaande tekst plus alleen wat er is bijgekomen en weggevallen, en antwoordt het met bewerkingen per sectie.

## Wat is er veranderd?

**Weggevallen:** ids uit `based_on` die niet meer gelden. Gelden betekent: de rij bestaat, `deleted_at` is leeg en een fact heeft geen `valid_until` in het verleden. Let op: `retractedGrounding` kijkt nu alleen naar `deleted_at`; voor delta is dat te weinig.

**Bijgekomen:** herinneringen in het bereik van het model, binnen `source_tags` en `source_types`, met `created_at` na `last_memory_seen_at`, die bij de vraag passen. Recall kan dit nu niet: `known_from` geeft alles wat in het venster *gold*, ook oude feiten. Er is een nieuw filter op aanmaaktijd nodig. "Past bij de vraag" is een gelijkenisdrempel; welke waarde moet gemeten worden.

**Niets van beide:** geen modelaanroep, alleen de watermark vooruit.

## De modelaanroep

Niet via `Reflect` (die zoekt zelf bronnen en kent de bestaande tekst niet), wel met dezelfde `mentalModelInstructions`, lengte-instructie, missie en directives.

Invoer: de bestaande tekst opgedeeld in genummerde secties (op Markdown-kop), de nieuwe herinneringen, en de tekst van de vervallen herinneringen met de opdracht wat daarop rust te verwijderen of te verbeteren.

Uitvoer: een lijst bewerkingen, `replace`, `insert_after` of `delete` op een sectie. De code past ze toe. Secties zonder bewerking blijven teken voor teken gelijk; dat is een garantie van de code, niet een verzoek aan het model. Een lege lijst is een geldig antwoord. Een onleesbaar antwoord of een onbekende sectie: terugvallen op `full`.

## `based_on` moet optellen

Nu is `based_on` de bronnenlijst van de laatste synthese. Bij delta rust de tekst ook op oudere bronnen, dus: oude lijst, min vervallen, plus gebruikte nieuwe. Gebeurt dat niet, dan vindt een purge of intrekking de oude bron niet meer en blijft de informatie onopgemerkt in de tekst staan.

De lijst groeit daardoor. Een volledige verversing zet hem terug.

## Wanneer toch volledig

- eerste generatie, of een leeggemaakt model;
- `source_query` of een broninstelling gewijzigd;
- een bron is gepurged (de oude tekst mag dan niet als invoer dienen);
- meer dan 30% van `based_on` is vervallen;
- 10 delta's of 30 dagen sinds de laatste volledige;
- de tekst is meer dan een kwart langer dan `max_tokens` toelaat;
- het delta-antwoord was onbruikbaar.

De grenzen zijn voorstellen, niet gemeten. De periodieke volledige verversing is de rem op het grootste risico: een fout die van delta op delta blijft staan. Patronen en gewijzigde directives komen ook alleen zo binnen.

## Opslag en bediening

- Migratie: `refresh_mode TEXT NOT NULL DEFAULT 'full'`, `deltas_since_full INT NOT NULL DEFAULT 0`, `last_full_refresh_at TIMESTAMPTZ`.
- Historie: `replaced_by` krijgt de waarde `delta` (de kolom heeft geen CHECK).
- MCP, REST en dashboard: `refresh_mode` bij aanmaken en bijwerken; bij een handmatige verversing een keuze om volledig te forceren.

## Los hiervan: purge liet de huidige tekst staan (hersteld)

**Hersteld op 2026-11-28** (`purgeMentalModels`, plus een slot op de bronnen tijdens verversen). Zo was het: `purgeMentalModelVersions` wist de historie die op een gepurgede herinnering rustte, maar de rij in `mental_models` blijft ongemoeid. Het model wordt alleen als verouderd gemarkeerd (`retracted_grounding`). Daardoor blijft de gewiste informatie leesbaar en vindbaar tot de volgende verversing; met `auto_refresh` uit onbeperkt, en ook als die verversing geen bronnen vindt (dan blijft de oude tekst staan).

De purge leegt nu in dezelfde transactie `content` en `based_on` van elk model dat op een gepurgede bron rust, zodat het opnieuw wordt opgebouwd.

## Volgorde

1. Purge-gat dichten (gedaan).
2. Overslaan als er niets relevants is bijgekomen of weggevallen. Zonder delta-synthese, en vangt waarschijnlijk al een groot deel van het verspringen en de kosten.
3. Delta-synthese achter `refresh_mode`.

## Eerst meten

Voor stap 3 op een kopie van productie, per model na een reeks nieuwe herinneringen:

- aandeel zinnen dat ongewijzigd blijft, `full` tegen `delta`;
- staat een vervangen of ingetrokken bewering er nog;
- ontbreekt er iets dat in `full` wel staat;
- tokens en duur.

Vindt stap 2 het verspringen al genoeg terug, dan is stap 3 niet nodig.

## Niet in dit ontwerp

Handmatig bewerken van de tekst. Dat kan nu nergens (bijwerken wijzigt alleen de definitie), en delta zou zulke bewerkingen kunnen bewaren, maar dat vraagt eigen regels over herkomst.

## Open besluiten

1. Wordt `delta` ooit de standaard voor nieuwe modellen? Voorstel: nee, pas na meting.
2. Mag een purge een model leegmaken, ook als het daarna leeg blijft omdat er geen andere bronnen zijn? Voorstel: ja.
