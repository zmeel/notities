# SPEC: Notities

Dit document beschrijft wat de app doet. Hoe we het bouwen staat in [CLAUDE.md](CLAUDE.md).

## 1. Doel

Een snelle, eenvoudige notitie-app met een wiki-achtige opbouw, als vervanger van Memos.

- Notities zijn ingedeeld in **onderwerpen**. Een onderwerp kan **subonderwerpen**
  hebben, zo diep als nodig.
- **Snel terugvinden** is het belangrijkste: een duidelijk overzicht per onderwerp en
  zoeken dat direct resultaat geeft.
- **Bestaande Memos-notities importeren** komt als eerste, zodat de gebruiker met
  echte notities kan bepalen hoe de indeling moet worden.
- Notities zijn **makkelijk te verplaatsen**, ook veel tegelijk.

### Niet in scope (voorlopig)

- Meerdere gebruikers, delen of samenwerken.
- Een eigen mobiele app (de webapp werkt op de telefoon).
- Offline bewerken met synchronisatie.
- Een uitgewerkte vormgeving: de layout is eerst bewust sober (zie §8).

## 2. Begrippen

| Begrip | Betekenis |
|---|---|
| **Onderwerp** | Een map in de boom. Heeft een naam, optioneel een korte beschrijving, en kan subonderwerpen en notities bevatten. |
| **Hoofdonderwerp** | Een onderwerp zonder bovenliggend onderwerp, bijvoorbeeld "Huis". |
| **Notitie** | Een stuk tekst in Markdown. Hoort bij precies één onderwerp, of bij geen onderwerp. |
| **Ongesorteerd** | De verzameling notities zonder onderwerp. Geïmporteerde notities komen hier terecht, tenzij ze bij de import aan een onderwerp zijn gekoppeld. |
| **Tag** | Een `#woord` uit Memos. Blijft bewaard om bij het sorteren te helpen, maar is geen onderdeel van de indeling. |

## 3. Datamodel

Tijden zijn Unix-tijden in seconden (UTC), net als in Memos.

### topics

| Kolom | Type | Toelichting |
|---|---|---|
| `id` | INTEGER PK | |
| `parent_id` | INTEGER NULL | Verwijst naar `topics.id`. `NULL` = hoofdonderwerp. |
| `name` | TEXT | Verplicht. Uniek binnen hetzelfde bovenliggende onderwerp (in code gecontroleerd, omdat SQLite `NULL`-waarden in een `UNIQUE`-index als verschillend ziet). |
| `description` | TEXT | Optioneel, Markdown. |
| `position` | INTEGER | Volgorde binnen het bovenliggende onderwerp. 0 = op naam gesorteerd (zie 4.15). |
| `created_at`, `updated_at` | INTEGER | |

Een onderwerp kan nooit onder zichzelf of onder een eigen subonderwerp worden
geplaatst; dat controleert de code bij elke verplaatsing.

### notes

| Kolom | Type | Toelichting |
|---|---|---|
| `id` | INTEGER PK | |
| `topic_id` | INTEGER NULL | Verwijst naar `topics.id`. `NULL` = ongesorteerd. |
| `title` | TEXT | Optioneel. Leeg = titel wordt afgeleid uit de inhoud (zie hieronder). |
| `content` | TEXT | Markdown. |
| `pinned` | INTEGER | 0 of 1. Vastgemaakte notities staan bovenaan in hun onderwerp. |
| `archived` | INTEGER | 0 of 1. Gearchiveerde notities zijn verborgen in lijsten, wel vindbaar met zoeken. |
| `title_key` | TEXT | De volledige titel in kleine letters, voor het opzoeken van wiki-links. |
| `source` | TEXT | Herkomst, bijvoorbeeld `memos`. Leeg voor notities die in de app zijn gemaakt. |
| `source_id` | TEXT | Het id in de bron. Samen met `source` uniek, zodat een import nooit dubbel wordt uitgevoerd. |
| `created_at`, `updated_at` | INTEGER | Bij import overgenomen uit de bron. |
| `column_count` | INTEGER | 1, 2 of 3: in hoeveel kolommen de tekst staat, zoals een krant. Standaard 1. |
| `look` | TEXT | Eigen weergave van de notitie, bijvoorbeeld `leading=loose size=large note=reading`. Leeg = volgt Instellingen. |

**Weergegeven titel**: de `title` als die is ingevuld. Anders de eerste regel tekst
van de inhoud (buiten codeblokken), ingekort tot 80 tekens zonder Markdown-tekens.
Is die regel een kop, dan is dat dus de kop. Memos-notities hebben geen titel, dus dit is belangrijk.

**Korte tekst** in lijsten (Ongesorteerd, Archief, Vastgemaakt, zoekresultaten): de
regels zonder Markdown-tekens achter elkaar, met " · " tussen lijstitems en koppen.
Een tabelrij wordt haar cellen met " · " ertussen ("Naam · Platform"); de
scheidingsregel onder de kop (`|---|---|`) en losse lijnen (`---`) vallen weg.

### note_tags

| Kolom | Type |
|---|---|
| `note_id` | INTEGER, verwijst naar `notes.id` (`ON DELETE CASCADE`) |
| `tag` | TEXT |

Primaire sleutel: `(note_id, tag)`.

### note_links

| Kolom | Type |
|---|---|
| `note_id` | INTEGER, verwijst naar `notes.id` (`ON DELETE CASCADE`) |
| `target_key` | TEXT, de titel waarnaar de notitie linkt, in kleine letters |

Primaire sleutel: `(note_id, target_key)`. Wordt bij elke wijziging van een notitie
opnieuw gevuld, en geeft de lijst "Links naar deze notitie".

### attachments

| Kolom | Type | Toelichting |
|---|---|---|
| `id` | INTEGER PK | |
| `note_id` | INTEGER | Verwijst naar `notes.id` (`ON DELETE CASCADE`). |
| `filename` | TEXT | De naam zoals hij is geüpload. |
| `mime_type` | TEXT | |
| `size` | INTEGER | In bytes. |
| `sha256` | TEXT | Het bestand zelf staat in `data/files/ab/abcdef…`, genoemd naar deze hash. |
| `source`, `source_id` | TEXT | Herkomst bij een import; samen uniek, zodat een bijlage nooit dubbel komt. |
| `created_at` | INTEGER | |

### note_versions

| Kolom | Type | Toelichting |
|---|---|---|
| `id` | INTEGER PK | |
| `note_id` | INTEGER | Verwijst naar `notes.id` (`ON DELETE CASCADE`). |
| `title`, `content` | TEXT | De eerdere tekst. |
| `saved_at` | INTEGER | Wanneer die tekst geschreven is. |

### photo_dates

| Kolom | Type | Toelichting |
|---|---|---|
| `path` | TEXT, primaire sleutel | Pad van de foto in de fotomap. |
| `taken` | TEXT | Wanneer de foto is genomen, plaatselijke tijd (`2026-12-20 10:11:12`). |
| `size`, `modified` | INTEGER | Grootte en wijzigingstijd van het bestand, om te zien of de foto is veranderd. |

Zie 4.27. De app maakt deze lijst uit de foto's zelf.

### contacts

Per contact de gegevens van de CardDAV-server (zie 4.30): `note_id`, `href` (adres op de
server), `etag`, `vcard` (zonder foto's), `org`, `phone` (voor de lijst), `search`,
`numbers` (nummers als cijfers) en `gone` (staat niet meer op de server). `contacts_fts` is
de zoekindex.

### contact_versions

Hoe een contact op de server was vlak voor een wijziging door Notities: `id`, `note_id`,
`vcard` (met foto) en `saved_at`.

### file_texts en file_pages

De tekst van bijlagen, om in te zoeken (zie 4.28). `file_texts`: `sha256` en `read_at`, één rij per
gelezen bestand, ook als er geen tekst in zit. `file_pages`: `sha256`, `number` (0 zonder
bladzijden) en `text`. `file_pages_fts` en `attachments_fts` (op bestandsnaam) zijn de zoekindexen.
De tekst gaat weg met de laatste bijlage die het bestand gebruikt.

### calendars, calendar_events en calendar_months

Een kopie van de kalenders op de CalDAV-server (zie 4.31). `calendars`: `href`, `name` en
`color`. `calendar_events`: `calendar_id`, `href`, `etag`, `ics` (zonder bijlagen), `search`,
`first_at` en `last_at` (leeg = loopt door); een herhalende afspraak is één rij.
`calendar_fts` is de zoekindex. `calendar_months`: `note_id` en `month` ("2026-12") van de
notities van soort `month`.

`calendar_versions` is hoe een afspraak was vlak voor een wijziging door Notities: `calendar` en
`href` (adressen op de server), `ics` (met bijlagen), `deleted` en `saved_at`.

`event_notes` zegt bij welke afspraak een notitie hoort: `note_id`, `uid` (die houdt een afspraak ook
in een andere kalender), `day` (voor één keer van een reeks), en `title` en `start_at` van toen de
notitie werd gemaakt.

### settings

| Kolom | Type | Toelichting |
|---|---|---|
| `key` | TEXT PK | Naam van de instelling: `home_layout`, `preview_seconds`, `line_height`, `text_size`, `page_width`, `note_width` of `contacts_hidden_books`. |
| `value` | TEXT | De gekozen waarde. De indeling van de hoofdpagina is bijvoorbeeld `today;topics,recent,about;pinned,tasks;security,image`: rijen gescheiden door `;`, vlakken door `,`. |

### notes_fts

Een FTS5-tabel over `title` en `content` van `notes`, bijgehouden met triggers.
Tokenizer `unicode61 remove_diacritics 2`, zodat "italie" ook "Italië" vindt.

### sessions

| Kolom | Type |
|---|---|
| `token_hash` | TEXT PK (SHA-256 van het sessietoken) |
| `expires_at` | INTEGER |

### schema_version

Houdt bij welke migraties zijn uitgevoerd.

## 4. Functies

Fasen geven de volgorde van bouwen aan. Fase 1 is het "framework" waarmee de
gebruiker zijn Memos-notities kan importeren en indelen.

### Fase 1: basis en import

#### 4.1 Onderwerpen

- Onderwerp aanmaken: als hoofdonderwerp of onder een bestaand onderwerp.
- Naam en beschrijving wijzigen.
- Onderwerp verplaatsen naar een ander onderwerp of naar het hoogste niveau.
- Onderwerp verwijderen. De notities en subonderwerpen gaan dan naar het
  bovenliggende onderwerp, of naar Ongesorteerd en het hoogste niveau als het een
  hoofdonderwerp was. Er gaat dus nooit een notitie verloren. De gebruiker bevestigt
  eerst, en ziet hoeveel notities en subonderwerpen er verhuizen.

- **Pagina van een onderwerp**: titel, kruimelpad en beschrijving. Daaronder een
  gekleurd vak per subonderwerp (in de eigen volgorde, drie naast elkaar, op de
  telefoon onder elkaar) met de naam en het aantal notities, de vijf nieuwste notities
  die direct in dat subonderwerp staan (vastgemaakte eerst, met rechts een rustige
  grijze datum: "vandaag", "gisteren" of "16 dec"), de subonderwerpen daarvan
  als links, en "en nog N · Naar … →". Daarna de notities die direct in het onderwerp
  staan als blokken: titel, het begin van de tekst, de eerste afbeelding als klein
  plaatje, datum en tags. Vastgemaakte notities eerst, daarna de nieuwste. De hele
  kaart is aanklikbaar; het selectievakje, het plaatje en de tags werken los daarvan.
- Het begin van de tekst is opgemaakt zoals de notitie zelf (tabellen, lijsten, taken,
  vet, code), wat kleiner, tot een vaste hoogte waarna de tekst zacht wegloopt. Links
  staan er als gekleurde tekst in en vinkjes zijn niet af te vinken: een klik opent
  de notitie. Afbeeldingen in de tekst vallen weg, koppen worden vetgedrukte regels,
  en een brede tabel wordt rechts afgekapt. Een linknotitie toont hoeveel links ze
  heeft en de nieuwste titels.

#### 4.2 Notities

- Notitie aanmaken in een onderwerp of in Ongesorteerd.
- Notitie bekijken: weergegeven als Markdown, met kruimelpad bovenaan
  (Notities / Huis / Verbouwing).
- Notitie bewerken: titel (optioneel) en inhoud in een tekstveld. Opslaan kan ook
  met Ctrl+S of ⌘S. Op de telefoon staan Opslaan en Annuleren in een vaste balk
  onderaan het scherm, boven het toetsenbord.
- Geen tekst kwijt: wie de editor verlaat met wijzigingen die nog niet zijn
  opgeslagen, krijgt eerst een vraag van de browser. Daarnaast bewaart de browser
  de tekst tijdens het typen als concept (`localStorage`, per notitie). Opent de
  gebruiker de notitie later opnieuw, dan komt het concept terug met de melding
  "Je tekst die nog niet was opgeslagen is teruggezet" en een knop **Verwerpen**.
  Dat gebeurt alleen als de opgeslagen notitie sindsdien niet veranderde. Opslaan
  of Annuleren wist het concept. Op de iPhone werkt de vraag bij het verlaten niet;
  daar beschermt het concept de tekst.
- Op de telefoon staat rechtsonder een ronde **+**-knop voor een nieuwe notitie, in
  het onderwerp waar de gebruiker op dat moment is (niet in de editor). Bij naar
  beneden scrollen schuift hij weg, zodat hij niets bedekt; bij omhoog scrollen
  komt hij terug.
- Notitie vastmaken, archiveren en verwijderen (met bevestiging op een eigen pagina). Vastmaken en
  archiveren zijn rustige knoppen met pictogram en tekst rechts naast de tabs,
  even hoog als de tabtekst. De knop noemt alleen de actie ("Losmaken",
  "Archiveren"); of de notitie vastgemaakt of gearchiveerd is, staat als label
  onder de titel. Op de telefoon staan ze met Geschiedenis achter een knop **⋯**,
  met hun naam erbij. Na archiveren staat er "Gearchiveerd." met een knop
  **Ongedaan maken**.
- **Meldingen** na een actie ("Opgeslagen.", "3 notities verplaatst naar …") hebben
  een sluitknop en verdwijnen na 4 seconden vanzelf. Foutmeldingen zijn rood en
  blijven staan, net als een melding met Ongedaan maken. Op de telefoon zweeft
  de melding onderaan boven de pagina, zodat de pagina niet naar beneden schuift.
- Ondersteunde Markdown: koppen, vet, cursief, lijsten, afvinklijstjes
  (`- [ ]`), links, citaten, code en tabellen (GitHub-stijl).
- Een icoon rechtsboven in een codeblok kopieert de hele code, zonder de laatste regelovergang: een
  geplakte opdracht start zo niet vanzelf. Alleen met JavaScript, en niet in kaarten en de editor.
- Codeblokken krijgen kleuren voor commentaar, tekst tussen aanhalingstekens,
  getallen, sleutelwoorden en sleutels (YAML, JSON) als de taal achter de backticks
  staat: `sh` (ook `bash`, `shell`, `zsh`), `yaml`/`yml`, `go`, `python`/`py`,
  `js`/`javascript`/`ts`, `json`, `sql` en `dockerfile`. Zonder taal, of met een
  andere, blijft het blok zonder kleuren. De kleuren zitten alleen in de weergave;
  de tekst en de export blijven gewoon Markdown.
- Afvinklijstjes zijn in de weergave direct aan te vinken.
  Het vakje hangt in de kantlijn, zodat tekst en een plaatje direct onder een
  afvinkregel gewoon doorlopen.
- Per notitie in te stellen bij **Eigenschappen** onder **Weergave**: **Kolommen** (1, 2 of 3). Met meer
  kolommen loopt de tekst door zoals in een krant. Een kolom wordt nooit smaller dan
  ca. 17 rem; is daar geen plaats voor, dan komen er minder kolommen (op de telefoon één).
- Ook bij **Weergave**: regelafstand, tekstgrootte, breedte van de tekst en grootte van foto's. Elk staat op
  "Standaard (…)" en volgt dan Instellingen. Kiest een notitie een eigen breedte, dan
  geldt voor die notitie ook de volle paginabreedte, zodat alleen de notitie bepaalt
  hoe breed ze is.
- Een keuze bij Weergave is meteen te zien en wordt meteen bewaard, zonder de pagina te
  herladen; zonder JavaScript is er een knop **Toepassen**. Het telt niet als bewerken:
  geen versie en `updated_at` blijft gelijk. De editor heeft deze keuzes niet, en een
  linknotitie toont ze niet (een eerder gekozen weergave blijft daar gelden).

#### 4.3 Verplaatsen

Dit moet heel makkelijk zijn, want na de import moeten honderden notities een plek krijgen.

- **Eén notitie**: op de notitiepagina een keuzelijst "Verplaats naar" met alle
  onderwerpen als ingesprongen boom, plus "Ongesorteerd".
- **Meerdere notities**: in elke lijst met notities (onderwerp, Ongesorteerd,
  zoekresultaten, filter op tag) staat een selectievakje per notitie, een knop
  "Alles selecteren" en een balk "Verplaats geselecteerde naar …". Op de pagina van
  een onderwerp staat die balk onder de notities, onderaan de pagina; in de andere
  lijsten bovenaan, waar hij in beeld blijft tijdens het aanvinken.
- In dezelfde balk kan de gebruiker **meteen een nieuw onderwerp aanmaken** als doel,
  zodat hij niet eerst naar een ander scherm hoeft.
- De knop Verplaatsen werkt pas als er een notitie is aangevinkt en een bestemming
  gekozen (met JavaScript); anders zou je je selectie verliezen.
- Na het verplaatsen blijft de gebruiker op dezelfde lijst, met een melding
  "12 notities verplaatst naar Huis › Tuin".
- Werkt zonder JavaScript (gewoon formulier); JavaScript voegt "Alles selecteren"
  en het onthouden van de laatst gekozen bestemming toe.

#### 4.4 Ongesorteerd en tags

- De pagina **Ongesorteerd** toont alle notities zonder onderwerp, nieuwste eerst.
- Bovenaan staan de tags die in deze notities voorkomen, met aantallen
  (`#recepten 42`, `#werk 17`). Klikken filtert de lijst op die tag.
- Zo kan de gebruiker in twee klikken alle notities met één tag selecteren en
  verplaatsen.

#### 4.5 Zoeken

- Eén zoekveld bovenaan elke pagina. Sneltoets `/`.
- Zoekt in titel en inhoud via FTS5, gerangschikt op relevantie (bm25), met titel
  zwaarder dan inhoud.
- Elk woord matcht ook als begin van een woord: "verbouw" vindt "verbouwing".
- Hoofdletters en accenten maken niet uit.
- Een woord met `#` vindt alleen notities met precies die tag: `#sam` vindt geen notitie
  waarin alleen de naam Sam staat. Heeft geen notitie die tag (bijvoorbeeld omdat je nog
  typt), dan telt het als gewoon woord.
- Resultaten tonen: titel, onderwerp-pad, en een stukje tekst met de gevonden
  woorden gemarkeerd.
- Filter "alleen in dit onderwerp" (inclusief subonderwerpen) wanneer je zoekt
  vanaf een onderwerppagina.
- Met JavaScript verschijnen resultaten tijdens het typen (na 150 ms pauze);
  zonder JavaScript werkt het als gewoon formulier. Op de zoekpagina ververst de
  lijst zelf; op alle andere pagina's klapt onder het zoekveld een korte lijst open
  (`quick=1`): maximaal 3 onderwerpen en 6 notities, en "Alle resultaten voor …".
  Pijltjestoetsen kiezen, Enter opent, Escape sluit.
- **Onderwerpen**: een onderwerp waarvan de naam het zoekwoord bevat, staat bovenaan
  in een blok "Onderwerpen" (met pad en aantal notities), namen die ermee beginnen
  eerst. Zo vindt "tuin" ook het onderwerp Huis › Tuin.
- De filterknoppen per hoofdonderwerp staan er alleen als er resultaten zijn, en
  alleen voor hoofdonderwerpen met resultaten.
- Doel: resultaat binnen 20 ms op de server bij 10.000 notities.

#### 4.6 Memos-import

**Bron**: het databasebestand van Memos **v0.31.0**, `memos_prod.db`. Bij een
Docker-installatie van Memos staat dat standaard in de datamap `/var/opt/memos`.
Maak de kopie terwijl Memos gestopt is, of neem ook `memos_prod.db-wal` mee.

**Werkwijze voor de gebruiker**:

1. Ga naar **Importeren** en upload `memos_prod.db`.
2. De app toont een voorbeeld: aantal notities, aantal gearchiveerde notities, en
   alle tags met aantallen.
3. Per tag kiest de gebruiker optioneel een onderwerp: een bestaand onderwerp, een
   nieuw onderwerp met dezelfde naam, of niets (dan gaat de notitie naar
   Ongesorteerd). Geneste tags (`#huis/tuin`) krijgen als voorstel het pad
   Huis › Tuin.
4. Keuze: gearchiveerde Memos-notities wel of niet meenemen (standaard wel, als
   gearchiveerd).
5. Na **Importeren** volgt een samenvatting: zoveel geïmporteerd, zoveel
   overgeslagen omdat ze al bestonden.

**Relevante tabellen in Memos v0.31.0** (uit `store/migration/sqlite/LATEST.sql`):

```sql
CREATE TABLE memo (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  uid TEXT NOT NULL UNIQUE,
  creator_id INTEGER NOT NULL,
  created_ts BIGINT NOT NULL,          -- Unix-tijd in seconden
  updated_ts BIGINT NOT NULL,
  row_status TEXT NOT NULL,            -- 'NORMAL' of 'ARCHIVED'
  content TEXT NOT NULL DEFAULT '',
  visibility TEXT NOT NULL,            -- wordt genegeerd
  pinned INTEGER NOT NULL DEFAULT 0,
  payload TEXT NOT NULL DEFAULT '{}',  -- JSON, zie hieronder
  space_id INTEGER DEFAULT NULL        -- wordt genegeerd
);

CREATE TABLE memo_relation (
  memo_id INTEGER NOT NULL,
  related_memo_id INTEGER NOT NULL,
  type TEXT NOT NULL                   -- 'COMMENT' of 'REFERENCE'
);

CREATE TABLE user (id INTEGER PRIMARY KEY, username TEXT, role TEXT, ...);
CREATE TABLE attachment (id, uid, filename, blob, type, size, memo_id,
                         storage_type, reference, ...);
```

`memo.payload` is JSON met onder meer `{"tags": ["huis/tuin"], "property":
{"title": "…"}}`. Memos berekent de tags en de titel (de eerste H1-kop) zelf uit de
inhoud, dus de importer gebruikt die direct.

**Wat wordt overgenomen**:

| Memos | Notities |
|---|---|
| `content` | `content`, ongewijzigd (tags blijven in de tekst staan) |
| `created_ts`, `updated_ts` | `created_at`, `updated_at` |
| `row_status = 'ARCHIVED'` | `archived = 1` |
| `pinned` | `pinned` |
| `payload.tags` | rijen in `note_tags`; als `payload` geen tags heeft, worden ze uit de tekst gehaald (`#tag`, `#a/b`) |
| `payload.property.title` | `title`; leeg als Memos geen titel vond |
| `uid` | `source = 'memos'`, `source_id` |

**Reacties en verwijzingen**:

- In Memos is een **reactie** een eigen memo met een `COMMENT`-relatie naar de
  oorspronkelijke memo. Reacties worden geen losse notities: ze komen onderaan de
  oorspronkelijke notitie onder de kop `## Reacties`, elk met datum, oudste eerst.
- Een **verwijzing** (`REFERENCE`) tussen twee memo's wordt een regel
  `Zie ook: [[Titel van de andere notitie]]` onderaan de notitie. Tot de wiki-links
  in fase 2 werken, is dat gewone tekst.

**Regels**:

- Het geüploade bestand wordt alleen-lezen geopend en na de import verwijderd.
- Opnieuw importeren is veilig: notities die al bestaan (zelfde `source_id`) worden
  overgeslagen en niet overschreven.
- De importer controleert eerst of de tabellen en kolommen hierboven bestaan.
  Ontbreekt er iets, dan stopt hij met een duidelijke melding in plaats van half te
  importeren.
- Bevat de database memo's van meer dan één gebruiker, dan kiest de gebruiker in het
  voorbeeld wiens memo's worden geïmporteerd. Standaard: de gebruiker met de meeste memo's.
- Het voorbeeld toont ook hoeveel bijlagen er meegaan; zie 4.17.
- De import gebeurt in één transactie: lukt iets niet, dan verandert er niets.

#### 4.7 Inloggen

- Eén wachtwoord, ingesteld via `NOTITIES_PASSWORD`.
- Na inloggen een sessie van 30 dagen.
- Na inloggen opent de hoofdpagina. Alleen wie een link wilde bewaren (`/links/add`) komt daar
  weer uit; elk ander adres in `back` wordt genegeerd.
- Na 5 foute pogingen per minuut vanaf hetzelfde IP-adres volgt een korte pauze. Een
  poging telt al mee zodra het wachtwoord gecontroleerd wordt, en pas een goed wachtwoord
  wordt weer afgetrokken; zo komen ook veel pogingen tegelijk niet langs de limiet.
- Het inlogformulier mag hooguit 4 kB zijn; een groter verzoek wordt niet gelezen.
- Na een wachtwoordwissel eindigen bij de volgende start alle sessies. Notities
  bewaart daarvoor een vingerafdruk van het wachtwoord in `settings` (PBKDF2-SHA-256,
  600.000 rondes, met zout), nooit het wachtwoord zelf.
- Elk verzoek moet binnen een minuut binnen zijn; alleen een ingelogde gebruiker
  krijgt 30 minuten voor een upload.
- Elke pagina krijgt een Content-Security-Policy: alleen de eigen scripts (plus het
  ene inline script, op hash), geen frames door andere sites, formulieren alleen naar
  Notities zelf, afbeeldingen van Notities of via https. Verder `nosniff`,
  `Referrer-Policy: same-origin` en `Cross-Origin-Opener-Policy: same-origin`. Pdf-bijlagen krijgen geen policy, omdat de
  pdf-viewer van de browser daar niet mee werkt.
- Cookies (sessie en melding) zijn `HttpOnly`, `SameSite=Lax` en met HTTPS ook
  `Secure`, met het voorvoegsel `__Host-`: een andere app op hetzelfde domein kan ze
  dan niet zetten of vervangen. De knop "Ongedaan maken" in een melding mag alleen
  naar `/notes/{id}/archive` posten, omdat het meldingscookie niet ondertekend is.
- Poort 5231 staat alleen open op de NAS zelf (`127.0.0.1`), voor de reverse proxy.
  Move en Stap bereiken de API via het Docker-netwerk `notities-api`
  (`http://notities:8080`), dus niet onversleuteld over het thuisnetwerk.

#### 4.8 Installatie

- Eén Docker-image op basis van een minimale image (bijv. `distroless/static`).
- De app staat op de NAS in `/volume1/docker/notities`; de data in de submap
  `data/` daarvan (`./data` in `compose.yaml`, genegeerd door git).
- Back-ups staan in `data/backups/` (zie 4.13), bijlagen in `data/files/` (zie 4.16).
- `compose.yaml` als voorbeeld. De map is van root, de foto's zijn van een
  DSM-gebruiker en de database van Fail2Ban is van root. Daarom draait de container als root
  (`user: "0:0"`), maar zonder de speciale rechten die Docker root standaard geeft
  (`cap_drop: ALL`). Alleen `DAC_OVERRIDE` blijft: bestanden lezen en schrijven, van welke
  eigenaar ook. Met `no-new-privileges` komen er geen rechten bij.

### Fase 2: wiki en gemak

#### 4.9 Wiki-links

- `[[Titel van notitie]]` linkt naar de notitie met die titel (hoofdletters maken
  niet uit). Met `[[Titel|andere tekst]]` staat er een andere tekst in de link.
- Bestaat de notitie niet, dan is de link rood. Een klik opent het formulier voor
  een nieuwe notitie met die titel, in hetzelfde onderwerp.
- Een link die eindigt op `…` (zoals de Memos-import ingekorte titels schrijft)
  vindt de notitie waarvan de titel zo begint.
- Hebben meerdere notities dezelfde titel, dan wint een niet-gearchiveerde, daarna
  de laatst gewijzigde.
- Links in code (blokken of `inline`) blijven gewone tekst.
- Een link naar een andere website (`http://`, `https://`, `www.`) opent in een nieuw
  tabblad en heeft een klein ↗ erachter. Links binnen Notities, zoals wiki-links,
  openen in hetzelfde tabblad.
- Tijdens het typen van `[[` stelt de editor bestaande titels voor, ook in de beschrijving
  van een onderwerp.

#### 4.10 Links naar deze notitie

Onderaan elke notitie staat welke notities ernaar linken.

#### 4.11 Openstaande taken

- De startpagina toont de eerste 7 open afvinkvakjes (`- [ ]`) uit alle
  niet-gearchiveerde notities, met de notitie erbij; `/tasks` toont ze allemaal.
  Afvinken kan op beide plekken direct. Staat dezelfde taak twee keer op een pagina, dan
  gaat het andere vinkje mee.
- **Datum**: `@` met een dag in de tekst van de taak, zoals `- [ ] Zaden bestellen @15 maart`.
  Kan ook: `@vandaag`, `@morgen`, `@overmorgen`, een weekdag (`@vrijdag`, `@vr`; altijd na
  vandaag), `@15 mrt`, `@15-3`, `@15/3` en met een jaar erbij. Zonder jaar is het de eerstvolgende
  keer. Bij het opslaan wordt het een vaste datum, `@15-03-2027`; alleen die vorm telt. Alleen de
  eerste datum op de regel van het vinkje telt, niet in code. Iets anders achter een `@` blijft
  gewone tekst.
- Een notitie toont de datum als label: "vandaag", "morgen", "wo 30 december" (tot een week
  vooruit), "15 maart", of met een jaar als het meer dan 300 dagen scheelt. Rood als de dag voorbij is en de
  taak open.
- `/tasks` toont eerst de taken met een datum, onder Te laat, Vandaag, Komende week en Later, en
  daarna de andere per notitie.
- Taken met een datum staan ook bij Vandaag (4.20) en in de maand (4.31), maar alleen in Notities:
  ze gaan niet naar de kalender op de server en geven geen melding. Er zijn geen tijden en
  geen herhaling.

#### 4.12 Export

- "Exporteren als Markdown" in de zijbalk downloadt een zip met een map per
  onderwerp (`Huis/Tuin/Titel.md`) en `Ongesorteerd/` voor de rest.
- Elk bestand begint met de gegevens van de notitie (datums, tags, vastgemaakt,
  gearchiveerd) tussen `---`-regels. De beschrijving van een onderwerp staat in
  `_onderwerp.md` in de map van dat onderwerp.
- Tekens die niet in bestandsnamen mogen, worden vervangen; dubbele namen krijgen
  ` (2)`, ` (3)`, ….

#### 4.13 Automatische back-up

- Bij het starten en daarna elk uur kijkt de app of er al een kopie van vandaag is.
  Zo niet, dan maakt hij `data/backups/notities-JJJJ-MM-DD.db`.
- De kopie wordt gemaakt met `VACUUM INTO`: een volledige, kloppende database,
  terwijl de app gewoon doorwerkt. Hij wordt eerst onder een tijdelijke naam
  geschreven, zodat een halve kopie nooit voor een back-up wordt aangezien.
- De nieuwste 7 kopieën blijven bewaard (`NOTITIES_BACKUPS`; 0 zet het uit).
- Verandert een update de database, dan maakt de app eerst `data/backups/voor-update-NNNN.db`
  (het nummer van de laatste migratie die er al in zat). De nieuwste 2 blijven bewaard, los van
  de dagelijkse kopieën. Lukt de kopie niet, dan start de app niet en verandert er niets. Met
  `NOTITIES_BACKUPS=0` is er ook geen kopie voor een update.
- Terugzetten: stop de container, kopieer een back-up over `data/notities.db` en verwijder
  `data/notities.db-wal` en `data/notities.db-shm` als die er nog staan. Een kopie van voor een
  update hoort bij de vorige versie van de app; een nieuwere versie werkt haar weer bij.

#### 4.14 Installeerbaar als app

- Een manifest (`/manifest.webmanifest`) en iconen maken de app installeerbaar,
  op de telefoon via "Zet op beginscherm".
- Een kleine service worker (`/sw.js`) toont een nette pagina als de server niet
  bereikbaar is. Pagina's komen verder altijd van de server, zodat je nooit een
  oude versie van een notitie ziet.

#### 4.15 Onderwerpen ordenen

- Standaard staan onderwerpen op alfabet. Via "Volgorde aanpassen" (op de
  startpagina en bij de subonderwerpen van een onderwerp) zet je ze met ↑ en ↓ in
  een eigen volgorde.
- Vanaf dan komen nieuwe of verplaatste onderwerpen onderaan dat niveau.
- "Op alfabet zetten" zet een niveau weer terug.
- De kleur van een hoofdonderwerp hangt af van wanneer het is gemaakt, niet van
  zijn plek, zodat ordenen de kleuren niet verandert.

### Fase 3: bijlagen en geschiedenis

#### 4.16 Bijlagen en afbeeldingen

- Een notitie kan bestanden hebben: foto's, pdf's, wat dan ook. Toevoegen kan in het
  formulier (knop "Bijlagen kiezen"), door een bestand in de tekst te **plakken of te
  slepen**, en bij **Eigenschappen** van een notitie ("Bijlage toevoegen", handig op de telefoon;
  kiezen is meteen uploaden). In plaats van het bestandsveld van de browser staat er
  een eigen knop met de gekozen bestandsnamen, zodat alles Nederlands is.
- Plakken of slepen zet op die plek `![naam](bijlage:naam)` in de tekst. Bij het
  opslaan wordt dat de echte link. Bestanden zonder zo'n plek komen onderaan.
  Afbeeldingen verschijnen in de tekst, andere bestanden als link.
- Afbeeldingen in de tekst zijn nooit breder dan de tekst. Een klik opent de afbeelding
  groot in een nieuw tabblad.
- Afbeeldingen op opeenvolgende regels (zoals **Foto uit Photos** ze neerzet) of op één
  regel vormen een rij, met zo veel naast elkaar als er passen. Een lege regel ertussen
  begint een nieuwe rij.
- Hoe groot ze worden kies je met **Grootte van foto's** bij Instellingen, en per
  notitie onder **Weergave** bij Eigenschappen:

  | Keuze | Losse afbeelding (max. hoogte) | Rij (hoogte) | Rij op de telefoon |
  |---|---|---|---|
  | Klein | 14rem (45% van het scherm) | 9rem | 5,5rem |
  | Normaal (standaard) | 22rem (60% van het scherm) | 13rem | 7,5rem |
  | Groot | 34rem (75% van het scherm) | 18rem | 10rem |
  | Volle breedte | geen: zo breed als de tekst | 22rem | 12rem |
- Onder elke notitie staan de bijlagen als tegels. Afbeeldingen die al in de tekst
  staan, zijn ingeklapt ("1 afbeelding staat in de tekst"), zodat dezelfde foto niet
  twee keer te zien is. De tegels hebben een voorbeeld voor
  afbeeldingen, de grootte, "Verplaatsen" en "Verwijderen". Verwijderen haalt ook de
  links uit de tekst (de oude tekst blijft in de geschiedenis).
- **Verplaatsen** opent een pagina met de laatst bewerkte notities en een zoekveld;
  "Hierheen" geeft de bijlage aan die notitie. Stond de bijlage in de tekst, dan gaat de
  link uit de oude tekst en komt er een aan het einde van de nieuwe. Het adres van het
  bestand blijft hetzelfde. Linknotities en de eigen notitie staan niet in de lijst.
- Maximale grootte per keer opslaan: `NOTITIES_MAX_UPLOAD_MB`. Is het te groot, dan
  wordt er niets opgeslagen, ook de tekst niet, met een duidelijke melding.
- **Opslag**: bestanden staan in `data/files/`, genoemd naar de SHA-256 van hun
  inhoud. Dezelfde foto twee keer kost één keer ruimte, en een bestand verandert
  nooit. Bestanden die niet meer gebruikt worden, ruimt de dagelijkse back-up op,
  maar alleen als ook geen van de bewaarde back-ups ze nog gebruikt; nieuwe
  uploads krijgen een uur de tijd.
- **Veilig tonen** (`/files/{id}/{naam}`): alleen na inloggen; `nosniff`; een
  `sandbox`-CSP; alleen afbeeldingen, video, audio, pdf en platte tekst openen in de
  browser, al het andere (zoals HTML of SVG) wordt gedownload.
- **Export**: bijlagen komen in een map `bijlagen/` naast de notitie, met links in de
  tekst die daarheen wijzen.

#### 4.17 Bijlagen uit Memos

- Memos bewaart bijlagen in zijn database (standaard), als los bestand in zijn
  datamap, of extern (S3 of een link).
- Bijlagen uit de database gaan altijd mee. Losse bestanden gaan mee als de gebruiker
  de map `assets` uit de datamap van Memos kopieert naar `data/memos/` (de app probeert
  het opgeslagen pad en elk korter staartstuk ervan, binnen die map). Externe
  bijlagen blijven buiten de import.
- Bijlagen van een reactie komen bij de notitie waar de reactie onder staat.
- Het voorbeeld telt hoeveel bijlagen er op welke manier meegaan.
- Opnieuw importeren voegt ontbrekende bijlagen toe, ook aan notities van een
  eerdere import; bijlagen die er al zijn, worden overgeslagen.

#### 4.18 Geschiedenis

- Wijzig je een notitie die minstens 10 minuten rust heeft gehad, dan wordt de oude
  tekst bewaard als versie. Zo geeft één schrijfsessie één versie. Afvinken telt ook
  als wijziging.
- Tabblad **Geschiedenis** (op de telefoon achter **⋯**, en overal via de datum bij
  Eigenschappen): alle versies,
  nieuwste eerst. Per versie zie je wat er sindsdien is veranderd (regels erbij en
  weg, met twee regels context) en hoe de notitie eruitzag.
- **Terugzetten** maakt een versie weer de huidige tekst. De tekst die vervangen
  wordt, wordt altijd eerst bewaard, dus ook terugzetten is ongedaan te maken.
- Tekst wordt opgeslagen met gewone regeleinden (LF), ook als de browser CRLF stuurt.

#### 4.19 Voorbeeld tijdens het schrijven

- Stop je 3 seconden (in te stellen, zie 4.21) met tikken in de editor, dan verschijnt op de plek van de tekst
  hoe de notitie eruit komt te zien (titel, opmaak, vinkjes, wiki-links en geplakte
  afbeeldingen die nog niet zijn opgeslagen).
- De eerste toets brengt je terug naar de Markdown, met de cursor waar hij was; die
  toets komt gewoon in de tekst. Klikken of tikken op het voorbeeld doet hetzelfde.
- Het tekstvak houdt de hele tijd de focus, zodat het toetsenbord op de telefoon
  open blijft. Het voorbeeld schuift mee naar de plek waar je aan het schrijven was.
- Bovenaan het voorbeeld staat een blauw label "Voorbeeld · tik op de tekst om verder
  te schrijven". Naast Opslaan staat een knop **Voorbeeld** die het voorbeeld meteen
  toont of weer sluit; die werkt ook als het automatische voorbeeld uit staat.
  Zolang het voorbeeld er staat, heet de knop **Bewerken**.
- Is het titelveld leeg, dan staat daarin lichtgrijs de titel die de notitie uit
  haar eerste regel krijgt ("Verbouwing badkamer"), met eronder klein "Leeg laten:
  de titel komt dan uit de eerste regel."
- Een nieuwe notitie heeft geen tabbalk: er is nog niets om te lezen.
- De server maakt het voorbeeld op (`POST /notes/preview`), dus het is precies gelijk
  aan de notitiepagina. Zonder JavaScript werkt de editor zoals voorheen.

#### 4.20 Hoofdpagina in portaalstijl

De hoofdpagina is opgebouwd uit gekleurde vlakken, zoals de voorpagina van een wiki.
Een vlak zonder inhoud valt weg; de rijen schuiven vanzelf aan op smallere schermen.
Welke vlakken er staan, en in welke rij en volgorde, kies je bij Instellingen (4.21).
Standaard:

1. Vandaag
2. Onderwerpen · Recent gewijzigd · Over je notities
3. Vastgemaakt · Openstaande taken
4. Beveiliging · Afbeeldingen

De vlakken:

- **Vandaag**: alle afspraken van vandaag uit de kalender (4.31), met tijd, kleur en plaats, en
  de eerste drie van morgen. Wat voorbij is wordt grijs. Een afspraak van meer dagen toont
  "vanaf", "hele dag" of "tot". Een klik opent het formulier, of de dag in de maand als de
  afspraak hier niet te wijzigen is. Daaronder de open taken met een datum van vandaag of eerder
  ("2 dagen te laat"), en onder Morgen de eerste drie van morgen. Zonder kalender is het vak er
  alleen als er zulke taken zijn. Een eerder opgeslagen
  indeling kreeg het vak eenmalig als bovenste rij (migratie 0017).
- **Onderwerpen**: alleen de hoofdonderwerpen, met hun kleur en aantal notities, de
  grootste eerst. Daaronder hoeveel notities nog geen onderwerp hebben. Het vak wordt
  niet hoger dan de andere vakken in de rij: de lijst scrolt binnen het vak. Op de
  telefoon staan de vakken onder elkaar en toont het vak de acht grootste
  onderwerpen, met een knop "Alle N onderwerpen" voor de rest (zonder JavaScript de
  hele lijst).
- **Recent gewijzigd**: de vier laatst gewijzigde notities, met een datumblokje.
- **Over je notities**: aantallen, open taken, ongesorteerde notities, het grootste
  onderwerp, de laatste reservekopie en een link naar de export.
- **Vastgemaakt**: alle vastgemaakte notities, met hun onderwerp en het begin van de
  tekst. Is er niets vastgemaakt, dan blijft het vak staan met een korte uitleg.
- **Openstaande taken**: de eerste drie open taken als kaartjes, af te vinken op de
  pagina zelf. In een smal vak staan ze onder elkaar. Het datumblokje is de datum
  waarop de notitie is gewijzigd; de datum van een taak staat als label achter de tekst.
- **Beveiliging**: alle notities met de tag `beveiliging`, de laatst gewijzigde eerst
  (vastgemaakte bovenaan), met een datumblokje en hun onderwerp. Notities zet hier zelf
  Beveiligingsmeldingen (4.24) en Fail2Ban (4.29) in; elke andere notitie komt erbij
  met die tag. Zonder zulke notities blijft het vak staan met een korte uitleg. Een
  opgeslagen indeling met het oude vak "Wist je nog …" krijgt op die plek Beveiliging.
  Een notitie met een kop **Opvallend** (van elk niveau) krijgt achter haar titel een
  rood label "Opvallend", ook onder Recent gewijzigd. Fail2Ban schrijft die kop alleen
  op een dag met iets opvallends (4.29), Beveiligingsmeldingen zolang er iets te doen is (4.24);
  een eigen notitie kan hem ook gebruiken.
- **Afbeeldingen**: elke dag andere afbeeldingen uit de bijlagen van niet-gearchiveerde
  notities, als vierkante tegels: vier (2 × 2) in een gewoon vlak, zes op een rij als
  het vlak minstens ca. 34 rem breed is. Een tegel opent de notitie; onderaan staat
  **Alle afbeeldingen →**.
- **Uitgelicht** (standaard uit): een vastgemaakte notitie, elke dag een andere als er
  meer zijn. Is er niets vastgemaakt, dan een van de langere notities (vanaf 200
  tekens). Met het opgemaakte begin van de tekst, zoals in de blokken van een
  onderwerp, en de eerste afbeelding; de titel is de link.
- "Elke dag een andere" wisselt om middernacht en is de hele dag hetzelfde, ook na
  herladen.

#### 4.21 Instellingen

- Een pagina **Instellingen** (onderaan in de zijbalk) met:
  - **Hoofdpagina**: per vlak een rij (1 tot en met 5, of "Niet tonen") en een plaats
    in die rij. Vlakken met dezelfde plaats houden de volgorde van de lijst; lege
    rijen vallen weg. Onder de lijst een schets van de huidige indeling.
  - **Weergave**: regelafstand (Compact 1,4 · Normaal 1,5 · Ruim 1,65 · Extra ruim 1,8),
    tekstgrootte van notities (Klein 92% · Normaal · Groot 112% · Extra groot 125%),
    breedte van de pagina (Volle breedte · Breed 90 rem · Smal 68 rem) en breedte van
    de tekst van een notitie (Past bij de stijl · Volle breedte · Breed 100 tekens ·
    Leesbreedte 72 tekens)
    en grootte van foto's (Klein · Normaal · Groot · Volle breedte, zie 4.16).
    De keuze wordt een class op `<html>` (zoals `leading-loose`); de CSS bepaalt wat die
    doet, zodat er geen opmaak in de templates staat.
  - **Stijl**: Standaard · Veldgids · Veldglas · Liquid Glass (zie 8). Ook een class op `<html>` (`style-veldgids`),
    dus alle andere keuzes blijven werken en gaan voor op de stijl. Geldt op elk
    apparaat en ook op de inlogpagina. Een losse notitie heeft geen eigen stijl.
  - **Thema**: Zoals het apparaat (standaard) · Licht · Donker. Dezelfde keuze als de
    knop met de maan of zon rechtsboven. Staat in een cookie (`notities_theme`) en niet
    in de database, zodat elk apparaat zijn eigen keuze houdt.
  - **Schrijven**: na hoeveel seconden zonder typen de editor het voorbeeld toont
    (0 tot en met 60; 0 zet het uit). Standaard 3.
- **Standaard herstellen** zet alles terug naar de standaard.
- Instellingen staan in de tabel `settings`. Wat nooit is opgeslagen, krijgt de
  standaardwaarde.

#### 4.22 API voor andere apps

- `POST /api/log` voegt één regel toe aan een notitie. Bedoeld voor andere eigen
  apps (Move, Stap) die bijvoorbeeld elke inlogpoging vastleggen.
- Toegang met `Authorization: Bearer <token>`, zonder sessie, met een token uit
  `NOTITIES_LOG_TOKENS` (één per app). Zonder tokens staat `/api/log` uit (404). Tokens
  worden in constante tijd vergeleken. Een token moet minstens 32 tekens hebben, met
  minstens 10 verschillende; anders start de app niet. Geweigerde tokens komen in de
  log. Foute pogingen worden in de app niet beperkt (zie Beslissingen); daarvoor is
  een rate-limitregel in Cloudflare. Een token voor `/api/links` opent `/api/log`
  niet, en andersom.
- Invoer (JSON, max. 16 kB): `note` (titel, max. 200 tekens), `text` (wordt één regel,
  max. 1000 tekens) en optioneel `time` (RFC 3339).
- De API schrijft alleen in **lognotities**: notities die ze zelf heeft gemaakt
  (`source = 'api'`, `source_id` = de titel in kleine letters). Die worden op titel
  gezocht (hoofdletters tellen niet). Bestaat er geen, dan wordt ze in Ongesorteerd
  gemaakt, tenzij de gebruiker zelf een notitie met die titel heeft: dan `409`.
  Migratie 0009 markeert bestaande lognotities aan hun eerste regel.
- De regel komt bovenaan, zodat de nieuwste melding eerst staat: `- 2026-12-17 09:30:12 · tekst`, in de tijdzone van `TZ`.
  Alle ASCII-leestekens in de tekst krijgen een backslash, zodat de tekst geen link,
  afbeelding, wiki-link of opmaak kan worden en een webadres niet klikbaar wordt.
- Zo'n regel is geen bewerking: geen versie in de geschiedenis en `updated_at` blijft
  gelijk, zodat een lognotitie niet steeds bovenaan "Recent gewijzigd" staat.
- Antwoord in JSON: `201` of `200` met `{"note": id, "url": "/notes/id"}`, anders
  `{"error": "…"}` met 400, 401, 404 of 409.

#### 4.23 Links bewaren

Wens van de gebruiker: een kleine vervanger van Linkwarden. Links komen binnen via een
iPhone-opdracht en worden kaartjes met een voorbeeld van de pagina.

- `POST /api/links` met `NOTITIES_LINKS_TOKEN` en JSON `{"url": "…", "comment": "…"}`. In
  `url` mag ook tekst rond de link staan; het eerste http(s)-adres telt (max. 2000
  tekens). `comment` is optioneel (max. 500 tekens).
- Notities haalt de pagina op (max. 10 seconden, max. 1 MB) en leest de titel, de
  beschrijving, de naam van de site en de afbeelding uit de Open Graph- en
  Twitter-tags, of anders uit `<title>`. De afbeelding (JPEG, PNG, GIF of WebP, max.
  4 MB) wordt opgeslagen in de map met bestanden, zodat het lezen niets van de site
  laadt. Lukt het ophalen niet, dan wordt de link toch bewaard, met het adres als titel.
- Alleen openbare adressen worden opgehaald: geen loopback, privé-netwerken
  (`10.…`, `172.16–31.…`, `192.168.…`, `fc00::/7`), link-local (`169.254.…`),
  `100.64.0.0/10` (CGNAT en Tailscale) of multicast. Dat wordt gecontroleerd bij het
  verbinden, dus ook na een doorverwijzing (hooguit 3) en bij DNS-trucs. Zo kan
  niemand die een link laat bewaren via Notities het thuisnetwerk aftasten.
- De link komt in de **linknotitie** "Nieuwe links" in het onderwerp "Links"; beide
  worden zo nodig gemaakt. Een link die al in een linknotitie staat, komt er niet
  nog een keer bij (antwoord `200` in plaats van `201`, met `message`).
- Een linknotitie is een gewone notitie met `kind = 'links'`. Elke link is één regel:
  `- [ ] 2026-12-17 · [Titel](<https://…>) · opmerking #tag`; een vinkje betekent gelezen.
  De voorbeelden staan apart in `link_previews`, per adres.
- De pagina van een linknotitie toont bovenaan alle linknotities met het aantal
  ongelezen links (de inbox eerst) en een knop voor een nieuwe linknotitie. Daaronder
  de ongelezen links als kaartjes, de nieuwste eerst, en ingeklapt "Gelezen (n)".
- **Tags per link**: "Tags…" op de kaart opent een veld voor een of meer tags,
  met of zonder `#`, met spaties of komma's ertussen. Het veld vervangt alle tags van de
  link; leeg haalt ze weg. Tags staan achteraan de regel en gaan mee bij verplaatsen. De
  linknotitie zelf krijgt de tags van al haar links (een `#` in een paginatitel telt niet).
  Een klik op een tag zoekt erop: de zoekpagina toont dan onder "Links" de links met die
  tag uit alle linknotities, ook de gelezen.
- Per link: afvinken of terugzetten, verplaatsen naar een andere linknotitie of naar
  een nieuwe (die komt in het onderwerp "Links"), en verwijderen. Links verdwijnen
  nooit vanzelf.
- Het vakje heeft het woord "gelezen?" eronder. Verplaatsen zit achter een uitklapper
  "Verplaatsen…", zodat een kaart rustig blijft. Het verplaatsen van de linknotitie
  zelf naar een ander onderwerp staat bij **Eigenschappen**, zoals bij elke notitie.
- Afvinken, tags wijzigen, verplaatsen en verwijderen zijn geen bewerking: geen versie en
  `updated_at` blijft gelijk. Linknotities tellen niet mee bij Openstaande taken.
- Op een onderwerppagina toont het blok van een linknotitie hoeveel links er te lezen
  zijn en de drie nieuwste titels.
- De iPhone-opdracht staat klaar in `docs/iphone/Save to Notities.shortcut`
  (ongetekend; de gebruiker tekent hem op een Mac met `shortcuts sign`). Bij het
  importeren vraagt Opdrachten om het adres en het token. De opdracht toont `message`
  uit het antwoord; daarom staat bij een fout de reden ook in `message`.
- **Link bewaren** (`/links/add`): een formulier met link, opmerking en tags, te openen met
  **+ Link toevoegen** bij de linknotities. Daar staat ook een knop om naar de favorietenbalk van
  een browser op de computer te slepen. Die knop (een bookmarklet) opent het formulier in een klein
  venster, met het adres en de titel van de pagina ingevuld. Zo is er geen extensie of token nodig,
  bijvoorbeeld op een werk-pc; je moet wel ingelogd zijn. De titel uit de browser gaat voor die
  van de opgehaalde pagina, want die kan achter een inlog zitten.
- De **Firefox-extensie** staat in `extensions/firefox` (Manifest V3, geen buildstap, geen
  packages). De knop in de werkbalk bewaart de pagina in dit tabblad, met een opmerking en
  tags; de tags gaan achteraan `comment` mee, dus de API is gelijk aan die van de iPhone.
  Een link op een pagina gaat via het rechtermuismenu en geeft een melding. Het adres (alleen
  https) en het token staan in de opslag van de extensie. Die krijgt alleen toegang tot het
  adres van Notities, en ziet een pagina pas als je op de knop klikt. Het testen van de
  instellingen stuurt een lege link: met een goed token antwoordt Notities `400` en
  bewaart ze niets. Het versturen gebeurt op de achtergrond, dus ook als je het paneel
  meteen sluit.

### Fase 4: onderhoud

#### 4.24 Beveiligingsmeldingen

- Eén keer per dag controleert Notities of er bekende kwetsbaarheden zijn in de
  pakketten van Notities zelf en van andere apps (nu Move, Stap, Kasboek en qPCR-assay-check). Hij vraagt dat
  na bij **OSV.dev**, de open database van Google met meldingen voor Go, PyPI, npm
  en meer.
- Verandert `NOTITIES_VULN_REPOS`, dan controleert Notities na de herstart meteen, ook als dat die
  dag al gebeurd was.
- **Notities zelf**: de Go-versie en de pakketten waarmee de binary gebouwd is
  (`runtime/debug.ReadBuildInfo`): precies wat er draait.
- **Andere apps** (in `NOTITIES_VULN_REPOS` in `.env`; nu `zmeel/move/requirements.lock@main`,
  `zmeel/stappenchallenge/package-lock.json`, `zmeel/kasboek/requirements.lock@main` en
  `zmeel/qpcr-assay-check/requirements.lock@main`): het bestand met hun pakketten wordt
  via de GitHub-API gelezen; voor openbare repo's zonder token. Alleen voor een
  privé-repo is een alleen-lezen token nodig (`NOTITIES_GITHUB_TOKEN`).
  Met `@branch` van die branch, anders van de standaardbranch van de repo op GitHub.
  Ondersteund:
  - `requirements.lock` of `requirements*.txt` (pip): regels `naam==versie`, de
    exacte versies die draaien. Move, Kasboek en qPCR-assay-check installeren hun
    image uit `requirements.lock`, met hashes.
  - `pyproject.toml`: de lijsten `dependencies` en `optional-dependencies`, op de
    **laagste versie die is toegestaan** (`>=`, `==` of `~=`). Alleen voor een app
    zonder lockfile: wat echt draait is dan onbekend, dus een melding kan daar al
    opgelost zijn. Pakketten zonder versie staan als "niet gecontroleerd" in de notitie.
  - `package-lock.json` (versie 2 en 3): de exacte versies, ook van
    ontwikkelpakketten (gemarkeerd), omdat SvelteKit een deel daarvan in de app bundelt.
  - `go.mod`: de versies uit `require`.
- De uitkomst staat in de notitie **Beveiligingsmeldingen** (Ongesorteerd; verplaatsen
  mag). Bovenaan staat wanneer er voor het laatst is gecontroleerd, met een overzicht
  van één regel per pakket: welke app, welke versie, naar welke versie bijwerken alles
  oplost en hoeveel meldingen dat zijn. Die versie is per melding de eerste oplossing
  na de gebruikte versie, en daarvan de hoogste (testversies zoals `-rc` tellen niet).
- Is er een kwetsbaarheid gevonden, van welke ernst ook, of kon een app niet worden gecontroleerd,
  dan staat dat overzicht onder een kop **Opvallend**. Daardoor krijgt de notitie op de hoofdpagina
  het rode label (4.20). Is alles in orde, dan zijn kop en label weg.
- Daarna per app een kop, en per pakket een kop met de meldingen, de ernstigste
  eerst: ernst, link naar OSV.dev, CVE-nummer, de versie waarin het is opgelost en
  een korte omschrijving. De inhoudsopgave van de notitie toont zo apps en pakketten.
  Onderaan staan apps die niet gelezen konden worden (bijvoorbeeld een verlopen
  token) en wat je kunt doen.
- Dezelfde melding onder meerdere namen (GHSA en PYSEC) komt één keer in de lijst.
- Verandert de uitkomst niet, dan verandert alleen de tijd van de controle: geen
  nieuwe versie en "laatst bewerkt" blijft gelijk. Verandert ze wel, dan is dat een
  gewone bewerking, zodat de geschiedenis laat zien wanneer iets opdook of verdween.
- De notitie eindigt met de regel `#beveiliging`, zodat ze op de hoofdpagina in het
  vak **Beveiliging** staat (4.20). Ze wordt niet vastgemaakt.
- Is OSV.dev onbereikbaar, dan blijft de notitie zoals ze was en probeert de app het
  een uur later opnieuw. Is de notitie verwijderd, dan maakt de volgende controle
  haar opnieuw. Eigen aantekeningen in de notitie gaan bij een wijziging verloren.
- Wat de controle niet doet: kijken of de code het kwetsbare deel echt gebruikt (dat
  kan `govulncheck`), en de Docker-images controleren: de Python- of Node-versie van
  de apps en de Linux-pakketten in de images. Een vaste kop "Wat niet
  gecontroleerd wordt" onderaan de notitie zegt dat. Die worden bijgewerkt door elke
  week opnieuw te bouwen met `--pull` (`scripts/rebuild.sh` in de DSM-taakplanner, zie
  de README).

#### 4.25 Archief

- **Archief** staat in de zijbalk in het onderste rijtje, boven Instellingen, met het
  aantal gearchiveerde notities erachter (geen getal als het archief leeg is).
- De pagina toont alle gearchiveerde notities zoals Ongesorteerd: titel, begin van de
  tekst, onderwerp en datum, de laatst bewerkte bovenaan. Leeg: "Het archief is leeg."
- Notities selecteren werkt als elders, met **Alles**. De knop **Uit archief halen**
  zet de geselecteerde notities terug; hij staat pas aan als er iets geselecteerd is.
  Een notitie komt terug in haar eigen onderwerp, want archiveren verandert dat niet.
- Gearchiveerde notities blijven ook vindbaar met zoeken.

#### 4.26 Afbeeldingen

- **Afbeeldingen** staat in de zijbalk in het onderste rijtje, boven Archief.
- De pagina toont alle afbeeldingen uit de bijlagen van niet-gearchiveerde notities,
  de nieuwste eerst, als vierkante tegels met daaronder klein de titel van de notitie.
- Een klik op de afbeelding opent haar groot in een nieuw tabblad (in de app op de
  iPhone: een venster met Gereed, zodat je niet vastzit); de titel opent de notitie.
- Per keer 60 afbeeldingen. **Meer afbeeldingen** laadt de pagina met 60 meer en
  springt naar de eerste nieuwe, ook zonder JavaScript. Er worden geen verkleinde
  versies gemaakt; afbeeldingen laden pas als ze in beeld komen.
- Foto's uit Synology Photos waar een notitie naar linkt (4.27) staan er ook tussen,
  met als tijd de laatste wijziging van de notitie, en tellen mee in het aantal.
  Ze doen ook mee voor de hoofdpagina.

#### 4.27 Foto's uit Synology Photos

- Staat `NOTITIES_PHOTOS` ingesteld, dan kan Notities de fotomap van Synology Photos
  lezen, **alleen lezen**: de map is in Docker read-only gekoppeld en de app opent
  alles via `os.Root`, zodat niets buiten de map (ook niet via `..` of een symlink)
  bereikbaar is. Alleen foto's worden getoond (jpg, jpeg, png, gif, webp, avif, heic,
  heif), geen svg of andere bestanden. Mappen en bestanden die met `.`, `@` of `#`
  beginnen (zoals `@eaDir` en `#recycle`) blijven verborgen.
- Een notitie linkt naar een foto, ze wordt niet gekopieerd:
  `![IMG_6601](/photos/Vakantie%202023/IMG_6601.HEIC)`. Wordt een foto in Photos
  verplaatst of hernoemd, dan is de link stuk.
- `/photos/…` geeft standaard de grote JPEG die Synology zelf maakt
  (`@eaDir/<bestand>/SYNOPHOTO_THUMB_XL.jpg`), zodat ook HEIC in elke browser werkt;
  zonder die versie het origineel. `?size=small` en `?size=medium` geven de kleine
  versies (voor tegels), `?size=original` het origineel.
- **Photos** (via **Afbeeldingen** → "Bladeren in Photos") toont de mappen en de foto's
  van een map als tegels, 240 per keer met **Meer foto's**.
- In de editor staat de knop **Foto uit Photos**. Die opent een venster waarin je door
  de mappen bladert; een klik op een foto kiest haar, nog een klik haalt haar weer weg.
  Gekozen foto's krijgen een nummer en blijven gekozen als je een andere map of periode
  opent. **Toevoegen** zet ze samen, in die volgorde, op de plek van de cursor: regels
  direct onder elkaar, dus naast elkaar in de notitie. **Wis keuze** begint opnieuw. Het
  venster onthoudt de laatste map. Zonder JavaScript opent de knop Photos in een nieuw
  tabblad.
- Boven elke map, in het venster en op de pagina, staat een **datumfilter**: **Van** en
  **Tot en met** (één van de twee mag leeg blijven), en de knoppen **Vandaag**,
  **Afgelopen 7 dagen** en **Deze maand**. Het zoekt in die map en alle mappen eronder.
  De nieuwste foto's staan eerst, per dag, met onder elke foto haar map; een klik daarop
  opent die map. **Wis filter** gaat terug naar de mappen. Werkt ook zonder JavaScript,
  als gewoon formulier (`from` en `to` in het adres).
- De datum van een foto is de eerste van: de opnamedatum in de EXIF-gegevens
  (`DateTimeOriginal`, anders `DateTimeDigitized`; JPEG, HEIC, HEIF, AVIF), een datum in
  de bestandsnaam (`IMG_20261220_…`, WhatsApp, schermafbeeldingen), de wijzigingsdatum
  van het bestand. Het is de plaatselijke tijd zoals de camera haar schreef.
- Die datums staan in de tabel `photo_dates` (pad, datum, grootte, wijzigingstijd). De
  app werkt de lijst op de achtergrond bij: bij het starten, elke nacht om 03:00, en als
  iemand Photos opent en de vorige keer langer dan een minuut geleden is. Alleen nieuwe
  en gewijzigde foto's worden geopend, de nieuwste eerst; verdwenen foto's gaan van de
  lijst, behalve als een map niet te lezen was. Zolang dit loopt staat bij het resultaat
  hoe ver het is, met **Vernieuwen**.
- De export kopieert gekoppelde foto's (het origineel) naar `bijlagen/` naast de
  notitie en zet de link daarheen. Een foto die weg is houdt haar link.
- Zonder `NOTITIES_PHOTOS` is er geen knop en geeft `/photos/` 404.

#### 4.28 Bijlagen

- **Bijlagen** staat in de zijbalk in het onderste rijtje, onder Afbeeldingen.
- De pagina toont alle bijlagen van niet-gearchiveerde notities die geen afbeelding
  zijn (pdf's, documenten, tekst), de nieuwste eerst, één per regel: de naam (opent
  of downloadt het bestand), het soort bestand naar de extensie (PDF, DOCX, …), de
  grootte, de datum, de notitie waar het bij hoort, en **Verplaatsen** (zie 4.16).
- Per keer 100 bijlagen. **Meer bijlagen** werkt zoals **Meer afbeeldingen**.
- **Zoeken** (4.5) vindt bijlagen op naam en op inhoud, in een lijst **Bijlagen** boven de
  notities: hoogstens tien, eerst die met alle woorden in de naam, dan de nieuwste. Elk woord mag
  in de naam of in de tekst staan. Erbij staan het stuk tekst, de bladzijde (de eerste met alle
  woorden) en de notitie. Een klik opent het bestand, een pdf op die bladzijde als de browser dat
  kan. Afbeeldingen doen niet mee. Zoeken in een onderwerp geldt ook voor bijlagen.
- Op inhoud: pdf, `.docx`, `.odt`, `.txt`, `.md`, `.csv` en `.log`; de rest alleen op naam. Net als
  scans zonder tekst, pdf's met een wachtwoord of 256-bits beveiliging, en beschadigde bestanden.
- Notities kijkt elke minuut of er nieuwe bijlagen zijn, en leest die één voor één. Een bestand
  dat niet te lezen is, wordt niet opnieuw geprobeerd. Van een bestand telt hoogstens 5 MB tekst.
- Elk bestand wordt gelezen in een apart proces (`notities read-file`) met hoogstens 2 minuten tijd,
  2 GB adresruimte, één processor en zonder omgevingsvariabelen. Een kapot bestand kan
  Notities zo niet laten vastlopen.
- In een pdf is een spatie vaak alleen een sprong. Notities leidt spaties en regels daarom af uit de
  plek en breedte van de letters.

#### 4.29 Fail2Ban

- Staat `NOTITIES_FAIL2BAN` ingesteld (het pad van `fail2ban.sqlite3`, in
  `compose.yaml` gekoppeld vanuit `NOTITIES_FAIL2BAN_DIR`), dan schrijft Notities elke
  dag vanaf 06:00 een samenvatting in de notitie **Fail2Ban** (zonder onderwerp).
  Elke vijf minuten kijkt hij of het tijd is; na een herstart later op de dag komt de
  samenvatting meteen. Lukt het niet, dan probeert hij het een uur later opnieuw.
- Notities opent de database alleen-lezen (`mode=ro`, `query_only`), in een map die
  alleen-lezen is gekoppeld. Dat kan omdat Fail2Ban zijn journal in het geheugen houdt
  (`journal_mode = MEMORY`): er is geen journal-bestand om terug te draaien.
  Gelezen worden de tabellen van Fail2Ban (databaseversie 4):
  - `jails`: de jails met `enabled = 1`, ook die zonder bans;
  - `bans`: de bans van de 24 uur vóór de samenvatting (`timeofban`, `bancount`);
  - `bips`: de adressen die nu geblokkeerd zijn (`bantime < 0` is voor altijd, anders
    `timeofban + bantime` na nu).
- De notitie:
  - een regel met het moment van de samenvatting en het begin van de periode;
  - **Opvallend** (alleen als er iets is), zie hieronder;
  - **Per jail**: nieuwe bans en nu geblokkeerd, met een totaalregel;
  - **Meest actieve adressen**: de 10 adressen (per jail) met de meeste bans, met
    *Totaal geband* (de hoogste `bancount` van Fail2Ban) en de laatste ban; daaronder
    hoeveel adressen niet in de lijst staan;
  - **Bans per dag**: de afgelopen 7 dagen. Fail2Ban gooit oude bans weg (`dbpurgeage`),
    dus Notities bewaart zelf het aantal per dag in de instellingen
    (`fail2ban_daily`, 30 dagen).
- De notitie wordt elke dag opnieuw geschreven met `UpdateNote`; de tekst van de dag
  ervoor komt daardoor in de geschiedenis (4.18).
- **Opvallend** bovenaan de notitie:
  - een ban in een jail uit `NOTITIES_FAIL2BAN_WATCH`;
  - minstens 10 bans en meer dan 3 keer het gemiddelde van de dagen ervoor in de
    trend, als er minstens 3 zulke dagen zijn.
- De notitie eindigt met de regel `#beveiliging` (4.20) en wordt niet vastgemaakt.
- Getallen en adressen in tabellen van notities breken niet meer midden in een woord;
  een te brede tabel scrollt (geldt voor alle notities).

#### 4.30 Contacten

- Staat `NOTITIES_CONTACTS_URL` ingesteld, dan haalt Notities bij het starten en daarna elk
  kwartier de contacten op via CardDAV, of meteen met **Nu bijwerken**. Synology blijft de
  bron.
- Het adres mag dat van een adresboek of van het account zijn; in het laatste geval neemt
  Notities alle adresboeken die bij Instellingen aan staan. Alleen contacten met een andere ETag worden opgehaald. Groepen
  worden overgeslagen, foto's niet bewaard.
- Elk contact is een notitie van de soort `contact`. De titel is de naam; de gegevens staan
  in de tabel `contacts`; de tekst van de notitie is van de gebruiker en gaat niet naar
  Synology. De tab **Bewerken** wijzigt de gegevens, **Tekst** de eigen tekst.
- Bewerken kan de voornaam, achternaam, het bedrijf, de functie, bijnaam, verjaardag (met of
  zonder jaar) en notitie, en meerdere nummers, e-mailadressen, adressen en websites. Een
  regel leegmaken verwijdert die. De knoppen voor een extra regel werken zonder JavaScript.
- Opslaan haalt eerst het contact op zoals het nu op de server staat, en verandert daarin
  alleen de regels die in het formulier anders zijn. Alle andere regels, ook onbekende en
  foto's, blijven letterlijk gelijk. Zonder verschil wordt niets verstuurd.
- Is het contact veranderd sinds het formulier werd geopend, dan wordt er niets opgeslagen.
  Het formulier toont de nieuwste gegevens, met wat de gebruiker had ingevuld erboven. Elke
  wijziging gaat met `If-Match`, een nieuw contact met `If-None-Match: *`.
- Een server kan even nodig hebben voordat een wijziging te lezen is. Notities probeert het
  een paar keer en bewaart anders wat er is verstuurd; de volgende keer bijwerken leest het
  opnieuw. Elk formulier voor een nieuw contact heeft een eigen UID: het nog eens versturen
  maakt nooit een tweede contact.
- Een eigen label van een ander apparaat blijft behouden; een nieuw eigen label maken kan
  niet.
- Vóór een wijziging of verwijdering bewaart Notities het contact, met foto, in
  `contact_versions` (de laatste 20). Bij **Geschiedenis** is dat terug te zetten, ook na
  verwijderen.
- Zijn er meer adresboeken, dan staat bij een contact in welk adresboek het staat. Weigert
  Synology een wijziging, dan noemt de melding dat adresboek.
- Bij meer dan een adresboek toont **Instellingen** een keuze per adresboek (`contacts_hidden_books`).
  Zonder keuze is alleen **Team Contacts** uit. Contacten uit een adresboek dat uit gaat, worden
  behandeld als contacten die niet meer in Synology staan; aanzetten haalt ze terug.
- **Nieuw contact** staat boven de lijst. Zijn er meer adresboeken, dan kiest de gebruiker.
- Nieuwe contacten komen in het onderwerp **Contacten**, dat Notities zelf maakt. Hernoemen
  en verplaatsen mag. Is het verwijderd, dan komt er een nieuw en gaan contacten zonder
  onderwerp daarheen.
- De pagina van een onderwerp toont contacten als lijst op naam, met telefoonnummer en
  filter op tag, los van de gewone notities.
- Contacten staan niet bij **Recent gewijzigd** en zijn nooit de uitgelichte notitie.
- Zoeken vindt ook de gegevens. Een telefoonnummer is te vinden met of zonder spaties en
  met `06` of `+31 6`.
- Staat een contact niet meer in Synology, dan wordt de notitie verwijderd. Heeft de
  gebruiker er tekst of bijlagen aan toegevoegd, haar vastgemaakt, of het contact of de tekst
  eerder in Notities bewerkt, dan gaat ze naar het archief. Komt het contact terug, dan komt die notitie uit het archief.
- Geeft de server ineens geen enkel contact, dan verandert er niets.
- Een contact verwijderen haalt het na bevestiging uit Synology; de notitie gaat naar het
  archief. Pas daar kan de notitie definitief weg.
- In de lijst zijn contacten aan te vinken, met **Alles** voor wat de lijst toont. **Archiveren**
  verandert alleen Notities. **Verwijderen…** toont eerst de namen, haalt ze daarna een voor een
  uit Synology en archiveert de notities. Weigert Synology er een, dan gaan de andere door; valt
  de verbinding weg, dan stopt het. De melding zegt hoeveel er weg zijn en waarom de rest niet.
- Weigert de server het wachtwoord, dan wacht Notities tot **Nu bijwerken** of een herstart,
  zodat de NAS het adres niet blokkeert. De lijst toont in gewone taal wat er mis is.
- Doorverwijzingen worden niet gevolgd, en het wachtwoord gaat alleen naar het ingestelde
  adres.

#### 4.31 Kalender

- Staat `NOTITIES_CALENDAR_URL` ingesteld, dan haalt Notities bij het starten en daarna elk
  kwartier de gewijzigde afspraken op via CalDAV. Weigert de server het
  wachtwoord, dan probeert Notities het pas weer na **Nu bijwerken**.
- Het adres mag van één kalender zijn of van het account; dan komen alle kalenders mee.
  Takenlijsten worden overgeslagen.
- Het onderwerp **Kalender** maakt Notities zelf. Het toont deze maand, met daaronder **Andere
  maanden**: twaalf kleine maanden, de vorige en de elf die volgen. Een klik daarop opent die maand,
  met weer de kleine maanden eromheen. Achter **Heel jaar 2026** staat een jaar met twaalf maanden,
  het aantal afspraken per maand, en of er eigen tekst bij staat (`?year=2026`).
- Open taken met een datum (4.11) staan in de maand op hun dag, na de afspraken, met een vakje in
  plaats van een kleur. In de lijst zijn ze af te vinken. Ze tellen niet mee in het jaar en staan
  niet in de export van de maand, want ze staan al in hun eigen notitie.
- Elke maand in het jaar en elke kleine maand toont haar dagen. Onder een dag met een afspraak staat een stip in de
  kleur van die kalender, één per kalender en hoogstens drie; een afspraak van meer dagen heeft op elke
  dag een stip. Een klik op het vak opent de maand. In het jaar staan de maanden op een telefoon (tot 600px) onder
  elkaar en zijn in het huidige jaar de voorbije maanden verborgen achter **Eerdere maanden**.
  Dat gaat met `:target`, dus zonder JavaScript. Een schermlezer leest alleen de maand en het aantal.
- Een maand heeft één notitie, met een vaste titel zoals "December 2026". Deze maand en de
  volgende krijgen er vanzelf een. Een andere maand is te bekijken zonder notitie; die ontstaat
  pas als de gebruiker er iets schrijft. Lege maanden staan niet bij de recente notities.
- De pagina van een maand toont een overzicht met een vak per dag, de kleine maanden en een lijst.
  Tot 780px is een afspraak in het overzicht een stip en een taak een vakje, staat de lijst er direct
  onder en komen de kleine maanden als laatste. De lijst heeft
  dag, tijd, naam, plaats en uitklapbare omschrijving. In de huidige maand zijn de voorbije
  dagen ingeklapt. Een afspraak tot na middernacht hoort bij de dag waarop die begint.
- Elke kalender krijgt een van acht vaste kleuren: de vrije kleur die het meest lijkt op die in
  Synology. Zo is alles leesbaar in licht en donker.
- Herhalingen rekent Notities zelf uit: per dag, week, maand of jaar, met uitzonderingen en
  verplaatste keren. Herhaling op weeknummer of dag van het jaar kent Notities niet; dan staat
  alleen de eerste keer er, met een uitleg.
- Zoeken vindt afspraken op naam, plaats en omschrijving, en toont de eerstvolgende keer of
  anders de laatste. De export zet de afspraken boven de eigen tekst.
- **Bewerken**: een afspraak maken, wijzigen en verwijderen gaat meteen naar de server. Het
  formulier heeft naam, kalender (alleen bij een nieuwe), hele dag, begin, einde, plaats en
  omschrijving. Alleen de regels die veranderen worden herschreven; de tijdzone, herinneringen
  en onbekende velden blijven staan.
- Elke wijziging noemt de versie waarop die is gebaseerd. Is de afspraak intussen veranderd, dan
  wordt er niets opgeslagen of verwijderd, en ziet de gebruiker de nieuwste gegevens naast wat
  was ingevuld. Een nieuw formulier heeft een vast kenmerk: twee keer versturen maakt één
  afspraak. Staat er de tweede keer iets anders in, dan vraagt Notities eerst of het er nog een is.
- Elke dag heeft een **+** voor een afspraak op die dag, ook als er al iets staat.
- Herhalende afspraken en afspraken met genodigden zijn hier niet te wijzigen of te verwijderen.
- **Notitie bij een afspraak**: achter elke afspraak bij Vandaag (4.20) en in de lijst van de maand
  staat **+ Notitie**, of het label **Notitie** als die er al is. De editor begint met de naam en de
  dag als titel ("Tandarts, 28 december 2026"); de notitie ontstaat pas bij het opslaan en is verder
  een gewone notitie. Bovenaan staat de afspraak met dag, tijd en plaats, zoals die nu in de
  kalender staat, met een link naar die dag. Een notitie van een eerdere afspraak met dezelfde naam
  of uit dezelfde reeks staat erbij als "Vorige keer"; een nieuwe notitie begint in hetzelfde
  onderwerp.
- De notitie blijft bij de afspraak als die verschuift of naar een andere kalender gaat. Elke keer
  van een herhalende afspraak heeft een eigen notitie, op de dag waarop die keer gepland was. Is de
  afspraak verwijderd, dan blijft de notitie en staat dat erbij. Synology weet niets van de notitie.
- Vóór elke wijziging en verwijdering bewaart Notities de afspraak in `calendar_versions` (de
  laatste 100). Op **Eerdere wijzigingen** is die terug te zetten.

#### 4.32 Routes

- Een bijlage die op `.gpx` eindigt, staat onder de notitie als kaart met de route, niet als tegel.
  Een bestand dat niet te lezen is, blijft een gewone bijlage.
- Onder de kaart: de naam (downloadt het bestand), **Verplaatsen** en **Verwijderen**, de afstand, de
  stijging, het hoogste punt, de duur en een hoogteprofiel. Wat niet in het bestand staat, wordt
  weggelaten. Stijging telt pas vanaf 3 meter verschil, want een gps schommelt altijd iets.
- Opgenomen tracks (`trk`) gaan voor geplande routes (`rte`): een bestand met beide heeft dezelfde
  weg twee keer. Punten met een naam (`wpt`) staan erbij; bij meer dan 25 staan de namen er alleen
  als je ze aanwijst. Punten op 0,0 tellen niet mee: zo schrijven programma's "plek onbekend".
- De server tekent de kaart als SVG, dus hij werkt zonder JavaScript. Met `static/js/route.js` kun je
  schuiven, zoomen en de kaart schermvullend maken. In de pagina scrolt één vinger de pagina en
  opent een tik de schermvullende kaart; daar schuift één vinger de kaart. Twee vingers zoomen altijd.
- De kaart komt van `tile.openstreetmap.org`, via `/tiles/{zoom}/{x}/{y}`. De server haalt alleen op
  wat iemand bekijkt, met hoogstens twee verbindingen en een eigen naam, zonder adres van de
  gebruiker of van Notities. Stukjes blijven minstens 7 dagen in `data/tiles/`; een ouder stukje is goed
  genoeg als ophalen niet lukt. Wat 60 dagen verouderd is, gaat weg. De bron staat op de kaart.

#### 4.33 Notities naast elkaar

- Bij een notitie opent **Naast elkaar** een pagina om een tweede notitie te kiezen: de laatst bewerkte,
  of zoeken. De eerste staat links, de gekozen rechts. Het adres noemt beide, dus een paar is als
  favoriet te bewaren.
- Vanaf 1000 pixels breed staan ze naast elkaar en scrolt elke helft apart. Op een smaller scherm staan
  ze onder elkaar.
- Elke helft toont de notitie met de bijlagen, routes, contactgegevens of maand. Afvinken kan aan beide
  kanten. Eigenschappen en acties staan op de eigen pagina; een klik op de titel gaat daarheen.
- **Bewerken** opent de gewone editor in die helft; de andere blijft staan. Er is steeds één editor
  open, en wisselen met tekst die nog niet is opgeslagen geeft de gewone vraag van de browser.
  Opslaan en Annuleren gaan terug naar het paar.
- Het kruisje sluit die notitie; de andere opent op haar eigen pagina.
- Linknotities doen niet mee: die hebben hun eigen knoppen en de hele breedte nodig.

### Later

- Kleinere voorbeeldafbeeldingen (nu wordt het origineel verkleind getoond).

## 5. Pagina's en routes

Server-gerenderde HTML. URL's in het Engels, teksten op de pagina in het Nederlands.

| Methode en pad | Pagina of actie |
|---|---|
| `GET /` | Hoofdpagina met de vlakken uit de instellingen |
| `GET /settings`, `POST /settings` | Instellingen bekijken en opslaan |
| `POST /settings/reset` | Instellingen terug naar de standaard |
| `POST /api/log` | Regel toevoegen aan een notitie, voor andere apps (token, geen sessie) |
| `GET /links/add`, `POST /links/add` | Link bewaren in "Nieuwe links" vanuit de browser |
| `POST /api/links` | Link bewaren in "Nieuwe links", voor de iPhone-opdracht en de Firefox-extensie (token, geen sessie) |
| `GET /links` | Naar de linknotitie "Nieuwe links" |
| `POST /links/new` | Nieuwe linknotitie maken |
| `GET /links/image/{sha256}` | Afbeelding van een linkvoorbeeld |
| `POST /notes/{id}/links/read` | Link afvinken of terugzetten |
| `POST /notes/{id}/links/tags` | Tags van een link vervangen |
| `POST /notes/{id}/links/move` | Link verplaatsen naar een andere of nieuwe linknotitie |
| `POST /notes/{id}/links/delete` | Link verwijderen |
| `POST /theme` | Licht of donker thema kiezen op dit apparaat, en terug naar de pagina |
| `GET /tasks` | Alle openstaande taken, per notitie |
| `GET /export` | Alle notities als zip met Markdown-bestanden |
| `GET /topics/{id}` | Onderwerp: kruimelpad, beschrijving, subonderwerpen, notities |
| `GET /topics/new?parent={id}` | Formulier nieuw onderwerp |
| `POST /topics` | Onderwerp aanmaken |
| `GET /topics/{id}/edit` | Formulier onderwerp wijzigen of verplaatsen |
| `POST /topics/{id}` | Onderwerp opslaan |
| `POST /topics/{id}/delete` | Onderwerp verwijderen |
| `POST /contacts/sync` | Contacten nu bijwerken met Synology Contacts |
| `GET /calendar` | Naar de huidige maand |
| `GET /calendar/{jjjj-mm}` | Een maand; bestaat de notitie, dan daarheen |
| `GET /calendar/{jjjj-mm}/write`, `POST /calendar/{jjjj-mm}` | Eigen tekst schrijven bij een maand zonder notitie |
| `POST /calendar/sync` | Afspraken nu bijwerken met Synology Calendar |
| `GET /events/new`, `POST /events` | Nieuwe afspraak; `?day=jjjj-mm-dd` kiest de dag |
| `GET /events/{id}`, `POST /events/{id}` | Afspraak bewerken |
| `POST /events/{id}/delete` | Afspraak verwijderen uit Synology |
| `GET /events/changes`, `POST /events/changes/{id}/restore` | Eerdere wijzigingen bekijken en terugzetten |
| `GET /contacts/new`, `POST /contacts` | Nieuw contact |
| `POST /contacts/archive` | Aangevinkte contacten naar het archief; in Synology blijven ze staan |
| `GET /contacts/delete?id=…`, `POST /contacts/delete` | Aangevinkte contacten verwijderen uit Synology, na bevestiging |
| `GET /notes/{id}/contact`, `POST /notes/{id}/contact` | Gegevens van een contact bewerken in Synology |
| `POST /notes/{id}/contact/restore` | Eerdere gegevens van een contact terugzetten in Synology |
| `GET /topics/order?parent={id}` | Volgorde van de subonderwerpen (zonder `parent`: de hoofdonderwerpen) |
| `POST /topics/{id}/order` | Onderwerp één plek omhoog of omlaag (`direction=up` of `down`) |
| `POST /topics/order` | Onderwerpen onder `parent` weer op alfabet |
| `GET /notes/{id}` | Notitie bekijken |
| `GET /notes/{id}/beside` | Een tweede notitie kiezen om ernaast te openen (`?q=` zoekt) |
| `GET /notes/{id}/beside/{ander}` | Twee notities naast elkaar; `?edit={id}` bewerkt een van de twee |
| `GET /notes/new?topic={id}&title={titel}` | Formulier nieuwe notitie (titel ingevuld bij een rode link) |
| `GET /notes/{id}/history` | Geschiedenis van een notitie |
| `GET /notes/{id}/history/{versie}` | Eerdere versie: verschillen en de oude tekst |
| `POST /notes/{id}/history/{versie}/restore` | Versie terugzetten |
| `POST /notes/{id}/attachments` | Bestanden toevoegen aan een notitie |
| `GET /files/{id}/{naam}` | Bijlage tonen of downloaden |
| `POST /files/{id}/delete` | Bijlage verwijderen |
| `GET /attachments/{id}/move?q={tekst}` | Kiezen naar welke notitie een bijlage gaat |
| `POST /attachments/{id}/move` | Bijlage naar een andere notitie (`note`) verplaatsen |
| `POST /notes/preview` | Opgemaakt voorbeeld van de editortekst (HTML-fragment) |
| `GET /notes/titles?q={tekst}` | Titels die op de tekst lijken, als JSON (voorstellen bij `[[`) |
| `POST /notes` | Notitie aanmaken (met bestanden: `multipart/form-data`) |
| `GET /notes/{id}/edit` | Notitie bewerken |
| `POST /notes/{id}` | Notitie opslaan |
| `GET /notes/{id}/delete` | Vragen of de notitie echt weg mag |
| `POST /notes/{id}/delete` | Notitie verwijderen |
| `POST /notes/{id}/pin` | Notitie vastmaken of losmaken |
| `POST /notes/{id}/archive` | Notitie archiveren of terugzetten |
| `POST /notes/{id}/look` | Weergave van een notitie: kolommen, regelafstand, tekstgrootte, breedte en grootte van foto's |
| `POST /notes/{id}/task` | Afvinkvakje omzetten (volgnummer van het vakje in het formulier) |
| `POST /notes/move` | Eén of meer notities verplaatsen |
| `POST /notes/restore` | Eén of meer notities uit het archief halen |
| `GET /archive` | Archief: alle gearchiveerde notities |
| `GET /attachments?count={n}` | Alle bijlagen die geen afbeelding zijn, de nieuwste eerst; `count` is hoeveel (100, 200, …) |
| `GET /images?count={n}` | Alle afbeeldingen, de nieuwste eerst; `count` is hoeveel (60, 120, …) |
| `GET /photos/{pad}` | Map in Synology Photos (met `picker=1` alleen de inhoud, voor het venster in de editor; `count` voor meer foto's; `from` en `to`, als `2026-12-20`, voor de foto's uit die periode in de map en alles eronder), of een foto: `size=small`, `medium` of `original`, standaard groot |
| `GET /unsorted?tag={tag}` | Ongesorteerd, optioneel gefilterd op tag |
| `GET /tiles/{zoom}/{x}/{y}` | Een stukje van de kaart onder een route (zie 4.32) |
| `GET /search?q={q}&topic={id}` | Zoekresultaten (met `partial=1` alleen de lijst, voor live zoeken; met `quick=1` de korte lijst onder het zoekveld) |
| `GET /import` | Importpagina |
| `POST /import/preview` | Memos-bestand uploaden en voorbeeld tonen |
| `POST /import/run` | Import uitvoeren |
| `GET /login`, `POST /login`, `POST /logout` | Inloggen en uitloggen |
| `GET /static/…` | CSS, JavaScript, lettertypes, iconen en de offline-pagina |
| `GET /manifest.webmanifest`, `GET /sw.js` | Om de app te installeren (zonder inloggen bereikbaar) |

## 6. Configuratie

| Variabele | Standaard | Betekenis |
|---|---|---|
| `NOTITIES_ADDR` | `:8080` | Adres en poort van de server |
| `NOTITIES_DATA` | `./data` | Map voor de database, bijlagen (`files/`), back-ups (`backups/`), Memos-bestanden (`memos/`) en tijdelijke uploads |
| `NOTITIES_PASSWORD` | (verplicht) | Wachtwoord om in te loggen |
| `NOTITIES_SECURE_COOKIE` | `true` | Zet op `false` als je zonder HTTPS test |
| `NOTITIES_MAX_UPLOAD_MB` | `200` | Maximale grootte van een importbestand, en van de bijlagen per keer opslaan |
| `NOTITIES_BACKUPS` | `7` | Aantal dagelijkse back-ups dat bewaard blijft; `0` zet back-ups uit |
| `NOTITIES_LINKS_TOKEN` | (leeg) | Token van de iPhone-opdracht voor `/api/links`, minstens 32 tekens met 10 verschillende. Leeg = uit |
| `NOTITIES_LOG_TOKENS` | (leeg) | Tokens voor `/api/log`, één per app, gescheiden door komma's, elk minstens 32 tekens met 10 verschillende. Leeg = uit |
| `NOTITIES_API_TOKEN` | (leeg) | Oud, gedeeld token. Geldt voor `/api/links` of `/api/log` als die geen eigen token hebben; bij het starten volgt een waarschuwing |
| `NOTITIES_VULN_CHECK` | `off` (`on` in `compose.yaml`) | `on`: elke dag controleren op bekende kwetsbaarheden (zie 4.24) |
| `NOTITIES_VULN_REPOS` | (leeg) | Bestanden met de pakketten van andere apps, gescheiden door komma's, als `eigenaar/repo/pad` of `eigenaar/repo/pad@branch`, bijvoorbeeld `zmeel/move/requirements.lock@main` |
| `NOTITIES_GITHUB_TOKEN` | (leeg) | Fine-grained GitHub-token met alleen *Contents: Read-only* op die repo's; alleen nodig voor privé-repo's, leeg voor openbare |
| `NOTITIES_CONTACTS_URL` | (leeg) | CardDAV-adres van Synology Contacts. Leeg = geen contacten (zie 4.30) |
| `NOTITIES_CONTACTS_USER`, `NOTITIES_CONTACTS_PASSWORD` | (leeg) | Naam en wachtwoord voor dat adres |
| `NOTITIES_CONTACTS_CERT_CHECK` | `on` | `off` = het certificaat van de server niet controleren |
| `NOTITIES_CALENDAR_URL` | (leeg) | CalDAV-adres van Synology Calendar. Leeg = geen kalender (zie 4.31) |
| `NOTITIES_CALENDAR_USER`, `NOTITIES_CALENDAR_PASSWORD`, `NOTITIES_CALENDAR_CERT_CHECK` | als bij de contacten | Alleen als ze anders zijn |
| `NOTITIES_FAIL2BAN` | (leeg) | De database van Fail2Ban (in `compose.yaml` `/fail2ban/fail2ban.sqlite3`, gekoppeld vanuit `NOTITIES_FAIL2BAN_DIR`). Leeg = geen samenvatting (zie 4.29) |
| `NOTITIES_FAIL2BAN_WATCH` | (leeg) | Jails waar één ban onder **Opvallend** komt in de notitie Fail2Ban, gescheiden door komma's |
| `NOTITIES_PHOTOS` | (leeg) | Map met de foto's van Synology Photos (in `compose.yaml` `/photos`, gekoppeld vanuit `NOTITIES_PHOTOS_DIR`). Leeg = uit |
| `TZ` | `Europe/Amsterdam` in `compose.yaml` | Tijdzone. De tijdzonegegevens zitten in de binary (`time/tzdata`), want de container heeft ze niet |

## 7. Kwaliteitseisen

- **Snelheid**: elke pagina binnen 50 ms op de server bij 10.000 notities.
  Geen externe lettertypen of bibliotheken; één CSS-bestand en één klein JS-bestand.
- **Betrouwbaarheid**: SQLite in WAL-modus met `foreign_keys=ON`; schrijfacties
  in transacties.
- **Veiligheid**: zie CLAUDE.md, "Beveiliging".
- **Toegankelijkheid**: werkt volledig met het toetsenbord, voldoende contrast,
  labels bij alle invoervelden.
- **Telefoon**: bruikbaar vanaf 360 px breed.

## 8. Vormgeving

Een moderne wiki-look, gebaseerd op het prototype `mijn-wiki.html`.

- **Lettertype** (stijl Standaard): Instrument Sans voor alles: tekst, titels en koppen, met een
  regelafstand van 1,5 (in te stellen, zie 4.21). Grote paginatitels zijn bescheiden (1,6 tot 2 rem). De letter
  wordt door de app zelf geleverd (`static/fonts/`), niet door Google: dat is privé
  en werkt ook zonder internet.
- **Kleuren**: rustig grijs met blauwe links. Elk hoofdonderwerp krijgt een eigen kleur
  en een tegel met de eerste letter; alles eronder deelt die kleur.
- **Indeling**: links een lichte zijbalk met het menu en de onderwerpenboom (in- en
  uitklapbaar, open rond de huidige pagina). Bovenin een vaste zoekbalk (`/` of
  Ctrl+K). Op de telefoon schuift de zijbalk in achter een menuknop.
- **Pagina's** hebben tabbladen zoals een wiki (Lezen, Bewerken, …), een vette
  titel en daaronder het pad (`Notities / Huis / Tuin`).
- **Breedte**: pagina's en notities gebruiken standaard de volle breedte van het
  venster (`--content-width` en `--note-width`); bij Instellingen kies je smaller (4.21).
  Een smallere pagina staat altijd in het midden, met de zoekbalk erboven uitgelijnd.
  Een notitiepagina wordt zo breed als de tekst plus de inhoudsopgave, en dat hele blok
  (tabbladen, titel, tekst en inhoud) staat in het midden.
  Hulpteksten en formulieren houden ca. 70 tekens.
- **Kolommen**: een notitie in kolommen krijgt een dunne lijn tussen de kolommen; koppen
  blijven bij de tekst eronder en lijstpunten breken niet over twee kolommen.
- **Notities**: bij twee of meer koppen verschijnt rechts een inhoudsopgave die
  meeloopt met het lezen (op smallere schermen boven de tekst).
- **Eigenschappen**: onder de titel van een notitie staat één regel die openklapt, ook
  zonder JavaScript, en altijd dicht begint. Daarin per regel: onderwerp (het hele pad),
  verplaatsen, tags (een klik zoekt de notities met die tag), weergave (zie 4.2), gewijzigd (link naar de
  geschiedenis), gemaakt, bijlage toevoegen (niet bij een linknotitie) en verwijderen.
  Een regel met alleen tags staat daarom niet in de getoonde tekst (ook niet in het
  voorbeeld van de editor en op kaarten); een tag in een zin, lijst of codeblok wel. De
  tekst zelf verandert niet: bij Bewerken staat de regel er gewoon.
  Binnen het blok klapt niets meer open. Onder de tekst staan alleen de bijlagen en
  **Links naar deze notitie**, omdat die bij het lezen horen.
- **Hoofdpagina**: vlakken in zachte kleuren (mint, beige, lavendel, olijf,
  lichtblauw) met korte vette koppen en een lijn eronder, zoals de voorpagina van
  een wiki. Datums staan in blokjes: donkerblauw voor recent
  gewijzigd, lichtblauw bij Vastgemaakt, groen voor taken. Zie 4.20.
- **Kruimelpad en terug-pijltje**: op de computer staat op elke pagina behalve de
  hoofdpagina bovenaan het kruimelpad, boven de tabs. Het begint met het logo en
  "Notities" en eindigt bij het niveau erboven, dus waar het pijltje heen gaat
  (bij Zoeken en Taken alleen "Notities"). Op de telefoon staat in plaats daarvan
  het terug-pijltje links in de rij van de tabs, zodat de titel hoger begint.
  Extra tabs van een onderwerp (Nieuwe notitie, Subonderwerp) staan daar achter
  **⋯**. Het eerste woord in de tabbalk ("Notitie", "Onderwerp") is een grijs
  label, geen tab.
- **Terug-pijltje**: boven elke pagina behalve de hoofdpagina staat klein en grijs
  "← naam" naar het niveau erboven: van een notitie naar haar onderwerp (of
  Ongesorteerd), van een subonderwerp naar het bovenliggende onderwerp, van een
  hoofdonderwerp naar de hoofdpagina, van bewerken of geschiedenis naar de notitie,
  van een nieuwe notitie of nieuw subonderwerp naar het onderwerp, en van de overige
  pagina's naar de hoofdpagina.
- **Contrast**: de kleuren van de onderwerpen hebben een lichte en een donkere
  variant (`light-dark()`), zodat de letter in een gekleurd blokje overal minstens
  4,5:1 contrast heeft.
- **Telefoon**: aanraakdoelen zijn minstens 44 px (menu, onderwerpenboom,
  terug-pijltje, selectievakjes, links in vakken). Inhoud blijft vrij van de notch en
  de thuisbalk (`env(safe-area-inset-*)`). Het startscherm van de geïnstalleerde app
  is donkerblauw (de kleur van het logo), zodat het in licht en donker past.
- **Wiki-links** zijn blauw; links naar een notitie die nog niet bestaat zijn rood.
- **Logo en app-icoon**: de "verbonden N": een witte N van vier punten met lijnen
  ertussen (notities die naar elkaar linken) op een blauw verloop (#3b6ae0 naar
  #27407a). De bron is `static/icons/logo.svg`; het logo in de zijbalk, op de
  inlogpagina en op de offline-pagina en het favicon gebruiken dat bestand. De
  PNG-iconen (favicon, iPhone, app, maskable) zijn ervan afgeleid.
- Licht en donker thema volgen de instelling van het apparaat. Met de knop rechtsboven
  (maan of zon) kies je zelf licht of donker; die keuze geldt per apparaat (4.21).
- **Stijl Veldgids** (te kiezen bij Instellingen): crème papier (in donker bijna zwart),
  zwarte letters en één oranje accent. Titels groot, smal en in hoofdletters in
  Bricolage Grotesque; de tekst van notities in Newsreader, een schreefletter, in een
  kolom van 40 rem; rechte hoeken; links met een oranje streep eronder. De indeling is
  dezelfde. De stijl is vooral een tweede set waarden voor de variabelen in `app.css`;
  `--radius-scale: 0` maakt alle hoeken recht. De browser laadt alleen de lettertypes
  van de gekozen stijl.
- **Stijl Veldglas** (te kiezen bij Instellingen) ligt bovenop Veldgids; `<html>` krijgt beide
  classes. Drie lagen: een landkaart in heel licht crème met hoogtelijnen (vast, de pagina
  schuift erover), notities en vakken op bijna dekkend papier, en doorzichtig glas voor wat
  blijft staan: zijbalk, zoekveld, ronde knoppen, inhoudsopgave en tabbladen. De hoogtelijnen
  zijn één masker (`static/img/contours.svg`, een zelfbedacht landschap), dus hun kleur is een
  variabele. Wie op het apparaat minder transparantie of meer contrast kiest, krijgt dichte
  vlakken. De kleuren zijn met de gebruiker gekozen: niet wijzigen zonder te vragen.
- **Stijl Liquid Glass** (te kiezen bij Instellingen): de kleuren, het verloop op de achtergrond
  en het glas van de stijl met die naam in Signal2Web, met het lettertype van Standaard. De
  indeling in drie lagen is die van Veldglas en staat één keer in `app.css`, onder de class
  `glass` die beide stijlen krijgen; `style-veldglas` en `style-liquid` geven alleen kleuren en
  achtergrond. Tekst heeft overal een contrast van minstens 4,5 (grote titels 3), gemeten tegen
  wat er echt achter staat. Daarom zijn links iets donkerder dan in Signal2Web en zijn de vakjes
  met een letter dicht.
- Alle maten, kleuren en lettertypes zijn CSS-variabelen in `:root`, zodat een nieuw
  ontwerp vooral een nieuw CSS-bestand is.

## 9. Beslissingen

| Datum | Beslissing | Reden |
|---|---|---|
| 2026-12-16 | Go en SQLite | Snel genoeg, eenvoudig te onderhouden, één binary, snelle builds. |
| 2026-12-16 | SQLite in plaats van losse `.md`-bestanden | Snel zoeken, verplaatsen en hernoemen zonder extra synchronisatie. Export naar `.md` komt in fase 2. |
| 2026-12-16 | Onderwerpen in plaats van thema's, onbeperkt genest | Wens van de gebruiker. |
| 2026-12-16 | Server-gerenderde HTML, JavaScript alleen als verbetering | Snel, eenvoudig, en de layout blijft los van de logica. |
| 2026-12-16 | Import via het Memos-databasebestand | Werkt zonder API-token en neemt alles in één keer mee. |
| 2026-12-16 | Importer gericht op Memos v0.31.0 | De versie die de gebruiker draait. Tags en titel komen uit `memo.payload`. |
| 2026-12-16 | Memos-reacties worden onderdeel van de oorspronkelijke notitie | Een reactie zonder context is als losse notitie niet bruikbaar. |
| 2026-12-16 | Titel = eerste regel tekst als er geen titel is ingevuld | Eenvoudig en voorspelbaar; werkt ook voor Memos-notities zonder kop. |
| 2026-12-16 | Vastmaken en archiveren als losse acties op de notitiepagina | Memos kent beide; zo gaat er bij de import niets verloren. |
| 2026-12-16 | Vormgeving van het moderne wiki-prototype | Gekozen door de gebruiker. Naar voren gehaald uit fase 3. |
| 2026-12-16 | Lettertypes zelf leveren in plaats van via Google Fonts | Geen verzoeken naar Google, en het werkt zonder internet. |
| 2026-12-16 | Een korte eerste regel die als titel dient, staat niet nog eens in de tekst | Anders staat de titel van Memos-notities er twee keer. Lijsten en lange regels blijven staan. |
| 2026-12-16 | Wiki-links opzoeken via `title_key` en een tabel `note_links` | Snel, ook bij veel notities, en "Links naar deze notitie" is één query. |
| 2026-12-16 | Een link die op `…` eindigt, zoekt op het begin van de titel | De Memos-import schrijft verwijzingen met ingekorte titels. |
| 2026-12-16 | Back-up met `VACUUM INTO`, één per dag, nieuwste 7 bewaard | Een kloppende kopie zonder de app te stoppen, zonder extra software. |
| 2026-12-16 | Service worker alleen voor een offline-pagina, geen offline lezen | Notities komen altijd vers van de server; offline bewerken vraagt om synchronisatie. |
| 2026-12-16 | Onderwerpen ordenen met ↑/↓ in plaats van slepen | Werkt zonder JavaScript, met het toetsenbord en op de telefoon. |
| 2026-12-16 | Bijlagen als bestanden in `data/files/`, genoemd naar hun SHA-256 | De database en de back-ups blijven klein; gelijke bestanden één keer; een bestand verandert nooit. |
| 2026-12-16 | Ongebruikte bestanden pas weg als geen bewaarde back-up ze nog gebruikt | Een back-up terugzetten geeft nooit bijlagen zonder bestand. |
| 2026-12-16 | Plakken en slepen via het bestandsveld met een `bijlage:`-plek in de tekst | Werkt hetzelfde voor nieuwe en bestaande notities, en zonder JavaScript via het gewone veld. |
| 2026-12-16 | Bijlagen tonen met `sandbox`-CSP, `nosniff` en downloaden voor alles behalve media | Een geüpload HTML- of SVG-bestand kan zo nooit als onderdeel van de app draaien. |
| 2026-12-16 | Losse Memos-bestanden via de map `data/memos/` in plaats van uploaden | Werkt ook voor veel en grote bestanden; kopiëren op de NAS is eenvoudig. |
| 2026-12-16 | Een versie per schrijfsessie (10 minuten rust) | Genoeg om terug te kijken, zonder tientallen versies per keer opslaan. |
| 2026-12-16 | Eigen regel-diff (langste gemeenschappelijke deelrij) in plaats van een bibliotheek | Klein, en geen extra dependency. |
| 2026-12-16 | Voorbeeld na 3 seconden stilte op de plek van de editor | Wens van de gebruiker (eerst 5 seconden, daarna 3). Het tekstvak blijft gefocust, zodat verder typen direct werkt, ook op de telefoon. |
| 2026-12-17 | Hoofdpagina in de stijl van de voorpagina van Wikipedia, zonder welkomstkop | Wens van de gebruiker. Wat elke dag wisselt, hangt af van de datum, zodat het niet bij elk bezoek verspringt. |
| 2026-12-17 | Volle schermbreedte voor pagina's en notities | Wens van de gebruiker. De breedte is één CSS-variabele, dus makkelijk terug te draaien. |
| 2026-12-17 | Indeling van de hoofdpagina en de wachttijd van het voorbeeld zijn in te stellen | Wens van de gebruiker. Rij en plaats per vlak werkt zonder JavaScript; opgeslagen in een eenvoudige tabel `settings`. |
| 2026-12-17 | Onderwerpenvak toont alleen hoofdonderwerpen; Uitgelicht standaard uit | Wens van de gebruiker. |
| 2026-12-17 | Instrument Sans in plaats van Inter, regelafstand 1,5 | De gebruiker vond de letter en regelafstand van de Claude-app mooi. Die letter is niet vrij te gebruiken; Instrument Sans (OFL) komt qua verhoudingen het dichtst in de buurt. |
| 2026-12-17 | Ook titels en koppen in Instrument Sans; Source Serif 4 vervalt; kleinere paginatitels | Wens van de gebruiker. Eén letter maakt de pagina rustiger en scheelt een download van 120 kB. |
| 2026-12-17 | Regelafstand en breedtes als vaste keuzes in Instellingen, als class op `<html>` | Wens van de gebruiker. Vaste keuzes houden de pagina netjes en de opmaak blijft in de CSS. |
| 2026-12-17 | Kolommen per notitie (1 tot 3), als kolom `column_count` bij de notitie | Wens van de gebruiker: een notitie als een krant. CSS-kolommen met een minimale breedte, zodat een smal scherm vanzelf één kolom toont. |
| 2026-12-17 | Knop voor licht en donker thema, onthouden per apparaat in een cookie | Wens van de gebruiker. Per apparaat, omdat een telefoon en een laptop vaak anders staan. De server zet de class op `<html>`, dus geen flits bij het laden en geen JavaScript nodig. |
| 2026-12-17 | Smallere pagina's en notities gecentreerd | Wens van de gebruiker: links uitgelijnd liet rechts een lege strook. Bij een notitie staat titel, tekst en inhoudsopgave samen in het midden; een lege kolom links als tegenwicht voor de inhoudsopgave maakte de tekst bij een smalle pagina te smal. |
| 2026-12-17 | Regelafstand, tekstgrootte en breedte per notitie aan te passen; tekstgrootte ook algemeen | Wens van de gebruiker. Opgeslagen als één tekstkolom `look` bij de notitie, zodat er later makkelijk een keuze bij kan. |
| 2026-12-17 | API met één vast token uit `.env` en één route om regels toe te voegen | Wens van de gebruiker: Move en Stap leggen inlogpogingen vast. Eén token past bij een app voor één gebruiker; meer routes kunnen later. |
| 2026-12-17 | Links als regels in linknotities, voorbeelden apart per adres | De tekst blijft leesbaar, doorzoekbaar en te bewerken; verplaatsen is een regel van de ene naar de andere notitie. Het voorbeeld hoeft dan niet mee. |
| 2026-12-17 | Pagina's uitlezen zonder HTML-parser | Alleen een paar `<meta>`-tags en `<title>` nodig; zo blijft het bij de standaardbibliotheek. |
| 2026-12-17 | Onderwerppagina met een vak per subonderwerp en de eigen notities als blokken; verplaatsbalk onderaan | Wens van de gebruiker: een onderwerp leest als een kleine hoofdpagina. De notities per subonderwerp komen in één query (`ROW_NUMBER`), de eerste afbeeldingen ook. |
| 2026-12-17 | Vak Vastgemaakt in plaats van Actueel; „vastzetten” heet overal „vastmaken” | Wens van de gebruiker. Actueel liet maar één notitie zien, die ook al bovenaan Recent gewijzigd stond. Een opgeslagen indeling met Actueel krijgt op die plek Vastgemaakt. |
| 2026-12-17 | Tijdzone via `TZ`, met tijdzonegegevens in de binary | De container had geen tijdzones, dus tijden stonden in UTC. |
| 2026-12-16 | App in `/volume1/docker/notities`, data in de submap `data/`; container draait als root | Eén map voor alles; `git pull` raakt de data niet. Werkt zonder de rechten op de NAS aan te passen. |
| 2026-12-17 | Logo "verbonden N" als SVG, iconen als PNG daarvan afgeleid | Gekozen uit vier opties; blijft herkenbaar op 16 pixels en past bij de wiki-links. Eén SVG-bron voor logo en favicon. |
| 2026-12-17 | Terug-pijltje boven elke pagina, naast het kruimelpad | Eén vaste plek om een niveau omhoog te gaan, ook op de telefoon; het kruimelpad blijft voor verder springen. |
| 2026-12-17 | Verbeteringen na een review door een ontwerper: zoeken op elke pagina, onderwerpen in de zoekresultaten, concept in de browser, opslaan-balk en +-knop op de telefoon | Snel terugvinden, snel vastleggen op de telefoon en geen tekst kwijt waren de grootste winst. Het concept staat in `localStorage` omdat iOS de vraag bij het verlaten negeert. |
| 2026-12-17 | Dagelijkse controle op kwetsbaarheden via OSV.dev, met de uitkomst in een notitie | Eén plek voor Go, PyPI en npm, met een gratis API zonder account. Een notitie past bij de app: ze staat vast op de hoofdpagina zodra er iets nieuws is en de geschiedenis laat zien wanneer iets veranderde. |
| 2026-12-17 | Move wordt gecontroleerd op de laagste toegestane versie uit `pyproject.toml` (vervangen, zie de volgende regel) | Keuze van de gebruiker (optie b): Move heeft geen lockfile. Dit kan vals alarm geven voor meldingen die in de draaiende versie al zijn opgelost. |
| 2026-12-17 | Move krijgt toch een lockfile (`requirements.lock`, optie a) en Notities leest die | De eerste echte controle gaf 23 meldingen voor Move op de ondergrenzen uit `pyproject.toml`; met de exacte versies 0. Vals alarm maakt de notitie onbruikbaar. `pyproject.toml` lezen blijft voor apps zonder lockfile. |
| 2026-12-18 | Een bron kan een branch noemen (`…/requirements.lock@main`) | De standaardbranch op GitHub is bij Move en Stap niet `main` (een werkbranch), en daar stond de lockfile niet. Op de NAS draait `main`, dus die moet gecontroleerd worden. |
| 2026-12-18 | "Wat te doen" toont alleen advies voor soorten pakketten met meldingen | Algemeen advies voor alle soorten maakte de notitie lang en het Python-advies was na de lockfile verouderd. |
| 2026-12-18 | Linkvoorbeelden alleen van openbare adressen, gecontroleerd bij het verbinden | De security-review liet zien dat iedereen met het token, of een kwaadaardige pagina die doorverwijst, de NAS interne adressen kon laten ophalen (SSRF). Controle in `net.Dialer.Control` dekt ook doorverwijzingen en DNS-rebinding. De titel blijft in het antwoord: interne pagina's worden niet meer gelezen. |
| 2026-12-18 | Eigen tokens voor `/api/links` en per app voor `/api/log`; `NOTITIES_API_TOKEN` blijft als terugval | Een gelekt token opent zo één functie en is los te vervangen. De terugval zorgt dat een update de iPhone, Move en Stap niet direct breekt. |
| 2026-12-18 | `/api/log` schrijft alleen in eigen lognotities, met de tekst als platte tekst | Logregels bevatten wat vreemden intypen (gebruikersnamen); als Markdown konden die volgpixels en phishing-links in de notities zetten. Een gelekt log-token kan de eigen notities niet meer veranderen. |
| 2026-12-18 | Content-Security-Policy, `nosniff` en `Referrer-Policy` op elke pagina; afbeeldingen via https blijven toegestaan | Tweede verdedigingslinie tegen XSS en framing. Externe afbeeldingen blijven, omdat notities uit Memos ernaar verwijzen. |
| 2026-12-18 | Sessies eindigen na een wachtwoordwissel; inloggen max. 4 kB; verzoeken binnen een minuut, uploads 30 minuten na de inlogcheck | Een gestolen sessiecookie werkt zo niet meer na een nieuw wachtwoord, en vreemden kunnen geen grote of trage verzoeken sturen. De eerste start na deze update logt eenmalig iedereen uit. |
| 2026-12-18 | Poort 5231 alleen op `127.0.0.1`; Move en Stap via het Docker-netwerk `notities-api` | Via het thuisnetwerk gingen wachtwoord en tokens zonder HTTPS over (wifi-)LAN. Een extern netwerk dat eenmalig met de hand wordt gemaakt, zodat de drie apps in elke volgorde kunnen starten. `NOTITIES_BIND` zet de poort zo nodig weer open. |
| 2026-12-18 | Cookies met `__Host-` en `Secure`; "Ongedaan maken" alleen naar archiveren | Een overgenomen app op hetzelfde domein kon anders een melding met een knop naar bijvoorbeeld verwijderen planten. Ondertekenen is dan niet meer nodig. Zonder HTTPS (testen) blijven de oude namen. |
| 2026-12-18 | Strenge eisen aan API-tokens, geen limiet op foute tokens in de app; wel een rate-limitregel in Cloudflare | Achter de proxy delen alle verzoeken één adres. Een limiet die geldige tokens doorlaat verraadt nog steeds welk token klopt; een limiet die alles blokkeert legt de iPhone en de logs stil. Met 32+ willekeurige tekens is raden onhaalbaar. |
| 2026-12-18 | Nieuwe logregels bovenaan een lognotitie | De laatste inlogpoging is meestal waarvoor je de notitie opent. Migratie 0010 draait bestaande lognotities één keer om, zodat ze overal met de nieuwste beginnen. |
| 2026-12-18 | Blokken tonen het begin van een notitie opgemaakt, niet als platte tekst | Een tabel of takenlijst als platte tekst was onleesbaar. Alleen de eerste 24 regels worden opgemaakt, zodat een onderwerp met veel notities snel blijft. Links worden tekst, want het hele blok is al één link; los klikbare links en vinkjes in een klein blok gaven misklikken. Vastgemaakt en zoekresultaten blijven platte tekst: daar is te weinig ruimte. |
| 2026-12-18 | Links naar andere websites openen in een nieuw tabblad, met ↗ | Notities blijft open op de plek waar je was, ook met een half bewerkte notitie in de voorvertoning. Het pijltje zegt vooraf dat er een tabblad opengaat, net als op de linkpagina; schermlezers horen "opent in nieuw tabblad". `rel="noopener noreferrer"`, zodat de andere site Notities niet kan aansturen en het adres niet ziet. |
| 2026-12-18 | Archiefpagina in het onderste rijtje van de zijbalk | Gearchiveerde notities waren alleen met zoeken te vinden. Het archief gebruik je zelden, dus het staat bij Instellingen en niet tussen de dagelijkse links. Terugzetten kan per selectie, zoals verplaatsen. |
| 2026-12-18 | Tabellen in de korte tekst als cellen met " · " | Een tabel stond in lijsten als `|Naam|Platform|·|---|---|`. Alleen rijen die met `|` beginnen of eindigen tellen als tabelrij, zodat een losse streep in een zin blijft staan. |
| 2026-12-18 | Meer afbeeldingen op de hoofdpagina en een pagina met alle afbeeldingen | Eén afbeelding per dag liet weinig zien. Vierkante tegels houden het rustig, hoe de foto's ook zijn. "Meer afbeeldingen" laadt een langere pagina in plaats van een volgende, zodat terugscrollen kan en het zonder JavaScript werkt. Geen verkleinde versies: dat vraagt een extra package voor HEIC en extra opslag; lui laden en 60 per keer houden het licht genoeg. |
| 2026-12-18 | Foto's uit Synology Photos via links, alleen lezen | Kopiëren zou elke foto dubbel opslaan. Links naar `/photos/…` werken alleen achter het inloggen, en de grote JPEG van Synology maakt HEIC zichtbaar zonder extra package. Nadeel: een verplaatste of hernoemde foto geeft een kapotte link, en de foto's zitten niet in de back-up van Notities (wel in de export). Alleen de persoonlijke ruimte, want de gedeelde ruimte (`/volume1/photo`) bestaat niet. |
| 2026-12-18 | Afbeeldingen in een notitie hoogstens 22rem hoog; klikken opent ze groot | Een staande foto over de hele breedte van de tekst was ruim 1100 px hoog en vulde meerdere schermen. Een maximale hoogte houdt de verhouding en laat liggende foto's breder dan staande. De hoogte is één CSS-variabele (`--image-height`). |
| 2026-12-18 | Afbeeldingen op opeenvolgende regels staan als rij naast elkaar | Wens van de gebruiker. Alleen CSS: de regelafbreking tussen twee afbeeldingen valt weg, zodat het ook voor bestaande notities en bijlagen werkt en de Markdown leesbaar blijft (één foto per regel, ook in de export). Foto's in een rij zijn lager, zodat er meer naast elkaar passen, ook op de telefoon. |
| 2026-12-18 | Bijlagen verplaatsen via een eigen pagina met zoeken | Wens van de gebruiker: alleen verwijderen kon. Een pagina met zoeken werkt zonder JavaScript en met honderden notities; een keuzelijst met alle notities niet. De link in de tekst gaat mee, zodat een foto zichtbaar blijft. Het adres staat onder `/attachments/`, want onder `/files/{id}/` kan een bestand ook "move" heten. |
| 2026-12-18 | Grootte van foto's als weergave-instelling, ook per notitie | Wens van de gebruiker. Het is een gewone weergave-instelling (class `images-…` op `<html>` die `--image-height` en `--image-row-height` zet), zodat het net als regelafstand en breedte bij Instellingen staat en per notitie te overschrijven is, zonder nieuwe opslag. |
| 2026-12-18 | Pagina Bijlagen met alleen de bestanden die geen afbeelding zijn, als lijst | Wens van de gebruiker. Afbeeldingen hebben al een eigen pagina met tegels; voor pdf's en documenten zegt een tegel weinig, de naam, het soort en de notitie wel. 100 per keer, omdat een regel veel kleiner is dan een tegel. |
| 2026-12-19 | Elke week opnieuw bouwen met `--pull`; bijwerken altijd met `build --pull` | De security-sessie zag dat dezelfde controle met Go 1.26.0 53 meldingen gaf en met 1.26.12 geen; `up -d --build` houdt de oude basis-image. De runtimes en images van Move en Stap ziet de controle niet. Een script in de taakplanner is eenvoudiger dan ook die images controleren, en de notitie noemt het gat zelf. Het script doet geen `git pull`, zodat er niets ongezien wordt uitgerold. |
| 2026-12-19 | Kasboek in de controle via `requirements.txt@main`; qPCR-assay-check nog niet | Wens van de gebruiker: beide draaien op de NAS. Kasboek heeft vaste versies (`==`), al staan de pakketten waar die van afhangen er niet in. qPCR-assay-check heeft alleen ondergrenzen in `pyproject.toml`; dat gaf 16 meldingen voor versies die niet draaien (zoals Jinja2 3.1 en requests 2.31), net als eerder bij Move. Eerst een lockfile, zoals bij Move. |
| 2026-12-19 | Geen GitHub-token meer voor de kwetsbaarhedencontrole | Alle gecontroleerde repo's zijn openbaar, dus een token voegt alleen een geheim toe dat na een jaar verloopt. `NOTITIES_GITHUB_TOKEN` blijft bestaan voor een repo die ooit privé wordt. Zonder token geeft GitHub 60 verzoeken per uur, ruim genoeg voor één controle per dag; de foutteksten zeggen nu of de repo openbaar is en noemen die grens in plaats van het token. |
| 2026-12-19 | Kasboek en qPCR-assay-check via een `requirements.lock` met hashes | Op verzoek van de gebruiker, zoals bij Move. Hun images installeren nu alleen de lockfile (`--require-hashes`), gemaakt door `scripts/lock_requirements.sh` in elke repo. Kasboek: 20 pakketten in plaats van de 6 uit `requirements.txt`. qPCR-assay-check: 34 pakketten en geen valse meldingen meer (eerst 16, door de ondergrenzen in `pyproject.toml`). |
| 2026-12-19 | De lijst met repo's voor de controle staat in `.env`, niet meer in `compose.yaml` | Wens van de gebruiker. Zo staat alles wat per NAS verschilt op één plek, en verandert een `git pull` de lijst niet. `compose.yaml` geeft de variabele alleen door (standaard leeg: dan controleert Notities alleen zichzelf). |
| 2026-12-19 | Kasboek en qPCR-assay-check ook in de wekelijkse herbouw; `rebuild.sh` geeft de commit mee | Advies van de security-sessie, akkoord van de gebruiker: elke app uit de controle moet ook nieuwe basis-images krijgen. qPCR-assay-check bouwt normaal met `scripts/build_gui.sh`, dat de commit meegeeft voor zijn rapporten; met een gewone `docker compose build` zouden die "commit not known" zeggen. Het script zet daarom per map `QAC_GIT_COMMIT` en `QAC_GIT_DIRTY` op dezelfde manier; andere apps negeren ze. |
| 2026-12-19 | De inlogrem telt een poging vóór de wachtwoordcontrole | Bevinding van de security-sessie: de rem keek eerst of er nog een poging mocht en telde een fout pas na de controle. Veel trage verzoeken tegelijk kwamen zo allemaal langs (50 in plaats van 5), bijvoorbeeld vanaf het Docker-netwerk zonder Cloudflare Access. Nu leest Notities eerst het formulier en telt dan in één stap met de controle; een goed wachtwoord wordt weer afgetrokken. Een test met trage verzoeken tegelijk faalt op de oude volgorde. |
| 2026-12-17 | npm-ontwikkelpakketten tellen mee, gemarkeerd | SvelteKit bundelt een deel ervan (zoals `@sveltejs/kit`) in de app die op de server draait; overslaan zou echte problemen missen. |
| 2026-12-17 | Derde ronde na de review: compacte kop op de telefoon (pijltje naast de tabs), acties achter ⋯, neutrale knoppen met de stand als label, +-knop die wegschuift, meldingen zwevend onderaan, kruimelpad overal op de computer, dubbele afbeeldingen ingeklapt, zoeklijst voor schermlezers | De titel staat op de telefoon ruim 50 px hoger en knoppen zeggen wat ze doen. Alleen afbeeldingen worden ingeklapt: andere bestanden tonen onderaan hun grootte, wat de link in de tekst niet doet. |
| 2026-12-17 | Tweede ronde na de review: rustigere datums, kruimelpad bovenaan, rode foutmeldingen, Ongedaan maken na archiveren, eigen bestandsknop, grotere aanraakdoelen, betere contrasten | Minder visuele drukte en minder kans op vergissingen. Het voorbeeld blijft standaard na 3 seconden komen (eerdere wens van de gebruiker); er kwam alleen een knop Voorbeeld bij. |
| 2026-12-20 | Dagelijkse samenvatting van Fail2Ban door de database alleen-lezen te lezen | Wens van de gebruiker. De database heeft per ban de jail, het tijdstip en de `bancount`; `fail2ban-client` geeft alleen de huidige stand, en het logbestand is kwetsbaarder (rotatie, tekstformaat). Geen extra container of script, geen nieuwe afhankelijkheid (SQLite zit er al in). Eén notitie die elke dag opnieuw geschreven wordt, met de vorige dagen in de geschiedenis. Vastmaken bij een ban in een gekozen jail, of bij een plotselinge stijging; losmaken doet de gebruiker zelf. |
| 2026-12-20 | Tabelcellen in notities breken alleen tussen woorden | Op de telefoon braken IP-adressen en tijden midden in het getal af (`overflow-wrap: anywhere` van de notitietekst). Tabellen scrollen al zijwaarts als ze te breed zijn; dat is beter dan een kapot adres. |
| 2026-12-20 | Vak Beveiliging in plaats van Wist je nog …; Beveiligingsmeldingen en Fail2Ban krijgen de tag `beveiliging` en worden niet meer vastgemaakt | Wens van de gebruiker. Alles over beveiliging staat zo bij elkaar, ook eigen notities met die tag, en Vastgemaakt blijft voor wat de gebruiker zelf vastmaakt. De tag staat als laatste regel in de tekst, want tags komen uit de tekst: zo blijft ze ook na een eigen bewerking staan. Wat opvalt staat bovenaan de notitie zelf. Een opgeslagen indeling met `forgotten` krijgt op die plek `security`. |
| 2026-12-20 | Label "Opvallend" bij een notitie met een kop Opvallend | Wens van de gebruiker. Nu Fail2Ban niet meer wordt vastgemaakt, laat het label op de hoofdpagina zien dat er iets te bekijken is. Het hangt aan de kop in de tekst en niet aan Fail2Ban zelf, dus zonder nieuwe kolom of instelling, en ook bruikbaar in eigen notities. Een kop in een codeblok telt ook mee; dat is eenvoudiger en komt in de praktijk niet voor. |
| 2026-12-20 | Kleuren in codeblokken met een eigen, kleine kleurder (`markdown.Highlight`) | Wens van de gebruiker, die koos tussen deze, Chroma en highlight.js. Geen nieuwe dependency en geen JavaScript; de kleuren komen uit de server, dus ook in de voorbeeldweergave van de editor. Hij leest de code van links naar rechts in plaats van haar te ontleden, voor de talen uit de notities (shell, YAML, Go, Python, JavaScript, JSON, SQL, Dockerfile); een bijzonder geval kan een verkeerde kleur krijgen, maar de tekst blijft altijd gelijk. De kleuren zijn CSS-variabelen met minstens 4,5:1 contrast in licht en donker. |
| 2026-12-21 | Datumfilter voor foto's, op opnamedatum, met een lijst in de database (`photo_dates`) | Wens van de gebruiker: zoeken in alle submappen zonder te bladeren. De wijzigingsdatum van een bestand klopt vaak niet na kopiëren of bewerken, en alle foto's openen bij elke zoekopdracht is te traag. De app leest EXIF zelf (JPEG en de boxen van HEIC), alleen de datum, zonder nieuwe dependency. De lijst is altijd opnieuw te maken uit de foto's. |
| 2026-12-21 | Meer foto's tegelijk kiezen in **Foto uit Photos** | Wens van de gebruiker. Een klik kiest in plaats van meteen toe te voegen; één foto kost daardoor een klik meer. De nummers laten de volgorde in de tekst zien. |
| 2026-12-23 | Tweede stijl **Veldgids** als keuze bij Instellingen, voor alle apparaten | Wens van de gebruiker, naar het voorbeeld van een wiki die de gebruiker mooi vond. Het is een weergave-instelling zoals de andere (class op `<html>`), dus geen tweede stylesheet of andere templates. De lettertypes Bricolage Grotesque en Newsreader (OFL, samen 200 kB) zitten in de app. Alleen de vormgeving is nagevolgd, niet het logo of de genummerde lijsten. |
| 2026-12-23 | Breedte van de tekst krijgt **Past bij de stijl** als standaard; een opgeslagen "Volle breedte" gaat daarnaar over (migratie 0012) | Veldgids leest prettiger in een smalle kolom, maar een eigen keuze moet voorgaan. "Volle breedte" was de oude standaard en werd bij elke keer opslaan bewaard, dus daaraan was geen keuze te zien. In de stijl Standaard is er geen verschil. |
| 2026-12-23 | Uitklapbaar blok **Eigenschappen** onder de titel in plaats van de balk onder de notitie | Wens van de gebruiker. Alles over de notitie staat zo bij elkaar en is te vinden zonder te scrollen; dicht kost het één regel. Alleen het blok zelf klapt open. Bijlagen en links naar de notitie blijven onder de tekst: in een dicht blok zie je niet dat ze er zijn. |
| 2026-12-23 | Verwijderen vraagt bevestiging op een eigen pagina | De knop staat nu tussen andere knoppen en verwijderen is definitief. Een venster van de browser werkt niet zonder JavaScript; een pagina wel. |
| 2026-12-23 | Zoeken op `#tag` vindt alleen notities met die tag | Een tag bij Eigenschappen is een link naar zoeken, en die moet geen notities tonen waarin het woord toevallig staat. |
| 2026-12-23 | Regels met alleen tags worden niet getoond bij het lezen | Wens van de gebruiker. Tags op of boven de titelregel vielen al weg en tags eronder niet, dus de ene notitie toonde ze en de andere niet. Nu staan losse tags altijd alleen bij Eigenschappen. Een tag in een zin blijft staan, anders klopt de zin niet. |
| 2026-12-23 | Tags van een link staan achteraan zijn regel in de linknotitie | Wens van de gebruiker (`#lekker` bij een recept). Zo blijft de tekst van de notitie de enige bron: geen extra tabel, en de tags gaan mee bij verplaatsen, exporteren en bewerken. Zoeken op een tag toont de links zelf, want een linknotitie met veel links zegt te weinig. |
| 2026-12-24 | Weergave van een notitie staat bij **Eigenschappen** in plaats van in de editor | Wens van de gebruiker. Daar zie je het effect meteen op de notitie zelf, zonder eerst te bewerken. De server geeft de classes voor `<html>` terug, zodat de regels voor eigen keuzes en Instellingen op één plek staan. |
| 2026-12-25 | Eigen Firefox-extensie voor links, in deze repo | Wens van de gebruiker. Ze gebruikt de bestaande `/api/links`, dus de server verandert niet. De gebruiker laat haar zelf ondertekenen bij Mozilla ("On your own"), omdat Firefox niets anders blijvend installeert en ze niet in de openbare winkel hoeft. |
| 2026-12-26 | Contacten uit Synology Contacts, eerst alleen lezen | Wens van de gebruiker, die in Synology weinig kan bewerken. De iPhone synchroniseert met Synology, dus dat blijft de bron. Een fout bij het schrijven zou ook op de telefoon terechtkomen; daarom komt bewerken pas als lezen goed werkt. |
| 2026-12-26 | Eigen kleine CardDAV-client en vCard-lezer | Alleen lezen vraagt weinig code, en zo komt er geen externe package bij. |
| 2026-12-26 | Contacten bewerken, maken en verwijderen vanuit Notities | Wens van de gebruiker; lezen werkte. Een fout komt ook op de telefoon terecht. Daarom veranderen alleen de regels die de gebruiker wijzigt, wint een nieuwere versie op de server altijd, en is elke wijziging en verwijdering terug te zetten. |
| 2026-12-26 | Kalender uit Synology Calendar, één notitie per maand, eerst alleen lezen | Wens van de gebruiker. Synology blijft de bron, net als bij de contacten. Alleen lezen kan in de kalender niets stukmaken; bewerken komt pas als lezen goed werkt. |
| 2026-12-26 | Herhalende afspraken rekent Notities zelf uit | Of Synology dat zelf kan doen is niet zeker, en zo komt er geen externe package bij. De uitkomst is met 15.000 willekeurige regels vergeleken met python-dateutil. |
| 2026-12-26 | Afspraken maken, wijzigen en verwijderen vanuit Notities, behalve herhalende en die met genodigden | Wens van de gebruiker. Eerst is op de NAS gemeten dat Synology Calendar een wijziging op zijn plek laat en een verouderde versie weigert. Bij een herhaling is er te kiezen tussen één keer en de hele reeks, en een wijziging bij genodigden kan mail versturen; dat blijft in Synology. |
| 2026-12-26 | Vak Vandaag bovenaan de hoofdpagina | Wens van de gebruiker. Het leest de kopie die Notities al heeft, dus de hoofdpagina wacht niet op Synology. Een migratie zet het vak in een opgeslagen indeling, zodat verbergen daarna blijft werken. |
| 2026-12-26 | Keuze per adresboek; Team Contacts staat eerst uit | Wens van de gebruiker. Team Contacts is de lijst van accounts die Synology zelf bijhoudt; verwijderen of wijzigen weigert de server daar. |
| 2026-12-26 | Derde stijl **Veldglas** als keuze bij Instellingen | Wens van de gebruiker, die het ontwerp in een aparte sessie heeft gekozen. De stijl gebruikt de regels van Veldgids en voegt alleen toe wat anders is, zodat verbeteringen aan Veldgids ook hier gelden. |
| 2026-12-26 | De container blijft als root draaien, maar houdt van de speciale rechten alleen `DAC_OVERRIDE` | Een lek in de app kan zo minder schade doen. Een gewone gebruiker (uid 65532) kan niet bij de foto's en de database van Fail2Ban zonder die mappen op de NAS voor meer accounts open te zetten; de app start dan zelfs niet. |
| 2026-12-26 | Meer contacten tegelijk archiveren of verwijderen, met twee aparte knoppen | Wens van de gebruiker. Verwijderen werkt door op de telefoon en archiveren niet; dat verschil moet vooraf duidelijk zijn. Daarom toont verwijderen eerst de namen. |
| 2026-12-26 | Vierde stijl **Liquid Glass**, overgenomen uit Signal2Web | Wens van de gebruiker. De indeling met glas is gedeeld met Veldglas, zodat een verbetering voor beide geldt en Veldglas er hetzelfde uit blijft zien. |
| 2026-12-26 | Het jaaroverzicht toont per maand de dagen, met een stip per kalender | Wens van de gebruiker: er was ruimte over, en zo is te zien wanneer er iets is zonder elke maand te openen. |
| 2026-12-26 | Taken met een datum, geschreven als `@15 maart` in de tekst | Gekozen door de gebruiker uit een paar ideeën. De datum staat in de Markdown, dus er is geen extra tabel en een export houdt hem. Bij het opslaan wordt hij vast, omdat "morgen" elke dag iets anders betekent. |
| 2026-12-26 | Een notitie bij een afspraak hoort bij de UID, niet bij de rij in `calendar_events` | Gevraagd door de gebruiker. Zo blijft de notitie bij de afspraak als die verschuift of van kalender wisselt, en blijft ze bestaan als de afspraak weg is. Een keer uit een reeks is te herkennen aan de geplande dag, zodat een ander tijdstip voor de hele reeks niets losmaakt. Een bestaande notitie koppelen kan later. |
| 2026-12-26 | Zoeken in bijlagen, met `github.com/ledongthuc/pdf` als derde dependency | Gevraagd en goedgekeurd door de gebruiker. Klein en in puur Go. De eigen tekstfunctie van het pakket plakt in veel pdf's woorden aan elkaar; de lezer in `internal/filetext` volgt daarom zelf de tekenopdrachten. Op 164 openbare test-pdf's met tekst vindt die gemiddeld 90% van de woorden, tegen 54%. PDFium leest nog meer soorten, maar is vijf keer zo groot en start traag. |
| 2026-12-26 | Bijlagen lezen in een apart proces | Een van de 1175 test-pdf's bleef hangen en drie lieten het pakket crashen. Een proces is te stoppen, een goroutine niet. |
| 2026-12-27 | Indexen voor de lijsten op de hoofdpagina, taken en foto's, en zoekindexen op de eerste één tot drie letters | Uit een review van de database. Met 10.000 notities en 200 pdf's: hoofdpagina 3 keer zo snel of meer, taken 10 keer, zoeken tijdens het typen ruim 1,5 keer. De database en de back-ups worden ongeveer een kwart groter. Een index met een voorwaarde werkt alleen als de query letterlijk dezelfde voorwaarde heeft; `plan_test.go` bewaakt dat. |
| 2026-12-27 | Een kopie van de database vóór elke update die haar verandert | Een migratie is niet terug te draaien, en de dagelijkse back-up liep pas daarna. |
| 2026-12-27 | Routes uit gpx-bestanden op een kaart van OpenStreetMap, zonder kaartpakket | Gevraagd door de gebruiker. Een SVG waarvan alleen het zichtbare deel verandert, is genoeg voor schuiven en zoomen, en werkt ook zonder JavaScript. De kaart loopt via de eigen server: de browser praat dan alleen met Notities, en OpenStreetMap hoeft minder te sturen. OpenStreetMap ziet wel het adres van de NAS en welk gebied wordt bekeken. |
| 2026-12-29 | Ook Beveiligingsmeldingen krijgt het label "Opvallend", bij elke ernst en ook als een app niet te controleren was | Wens van de gebruiker. Een controle die niet lukt, zou anders op "alles in orde" lijken. |
| 2026-12-29 | Kalender begint met deze maand groot; de vorige en de elf volgende maanden staan er klein onder | Wens van de gebruiker. Een kalenderjaar zou in december vooral maanden tonen die voorbij zijn. Het jaaroverzicht blijft achter een link. |
| 2026-12-29 | Knop voor de favorietenbalk in plaats van een extensie voor Edge | Wens van de gebruiker: links bewaren op een werk-pc met alleen Edge. Een werkgever kan eigen extensies blokkeren, en een extensie zou het token leesbaar op die pc zetten. De knop werkt in elke browser op de computer en gebruikt de gewone inlog. |
| 2027-01-01 | Twee notities naast elkaar als eigen pagina, met één editor tegelijk en zonder linknotities | Wens van de gebruiker. De server maakt de pagina, dus het werkt zonder JavaScript en het adres is te bewaren. Met twee editors tegelijk zou opslaan aan de ene kant de tekst aan de andere kant kwijtraken. |

## 10. Open vragen

- Geen open vragen op dit moment. De app draait op de NAS; HTTPS en toegang via een Cloudflare Tunnel (`cloudflared` op de NAS, naar `http://localhost:5231`) met Cloudflare Access.
