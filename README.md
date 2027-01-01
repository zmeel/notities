# Notities

Een persoonlijke notitie-app met een wiki-achtige opbouw: notities staan in
onderwerpen, en onderwerpen kunnen subonderwerpen hebben. Gemaakt als vervanger
van Memos, met een import van je Memos-database.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/liquid-glass-dark.webp">
  <img src="docs/liquid-glass-light.webp" width="100%" alt="Een notitie met een tabel en taken, links het menu met onderwerpen, in de stijl Liquid Glass">
</picture>

Wat de app moet kunnen staat in [SPEC.md](SPEC.md); hoe we hem bouwen in
[CLAUDE.md](CLAUDE.md).

## Draaien op de NAS (Docker)

De app staat in `/volume1/docker/notities`, de data in de submap `data/`.

Eerste keer:

```sh
sudo git clone -b claude/spec-en-richtlijnen https://github.com/zmeel/notities.git /volume1/docker/notities
cd /volume1/docker/notities
echo 'NOTITIES_PASSWORD=kies-een-lang-wachtwoord' | sudo tee .env
sudo chmod 600 .env
sudo docker network create --subnet 172.16.90.0/24 notities-api   # eenmalig, zie "API voor andere apps"
sudo docker compose up -d --build
sudo chmod -R go-rwx data   # alleen de beheerder mag je notities lezen
```

Die laatste regel is nodig op een Synology: nieuwe bestanden in `/volume1/docker` kunnen
daar leesbaar zijn voor elk DSM-account, ook je database, back-ups en bijlagen. Notities
zelf draait als beheerder en kan er gewoon bij. Controleer het zo:

```sh
sudo ls -ld data data/notities.db                          # drwx------ en -rw-------
sudo /usr/syno/bin/synoacltool -get data/notities.db       # hoort "It's Linux mode" te melden
```

Bijwerken:

```sh
cd /volume1/docker/notities
sudo git pull
sudo docker compose up -d --build
```

De app wordt op de NAS zelf gebouwd uit de code, dus na `git pull` is `--build` nodig;
anders blijft de oude versie draaien. Docker bouwt dan met de Go-versie en basis-image
die het al had. Die worden elke week vernieuwd, zie
[Elke week opnieuw bouwen](#elke-week-opnieuw-bouwen). Wil je ze meteen vernieuwen,
bijvoorbeeld na een melding over `stdlib` in Beveiligingsmeldingen, bouw dan met
`--pull`:

```sh
sudo docker compose build --pull && sudo docker compose up -d
```

Verander je alleen `.env`, dan is opnieuw bouwen niet nodig: `sudo docker compose up -d`
is genoeg.

Notities luistert op poort 5231, maar alleen op de NAS zelf (`127.0.0.1`): zonder
HTTPS zouden wachtwoord en tokens leesbaar over je thuisnetwerk gaan. Je opent het via
een https-adres, zie [Bereikbaar via HTTPS](#bereikbaar-via-https). Testen op de NAS
zelf: `curl -I http://localhost:5231/login` (geeft `200`).

De database staat in `/volume1/docker/notities/data/notities.db`. Git negeert
`data/` en `.env`, dus `git pull` raakt ze niet aan.

**Back-ups.** De app maakt elke dag zelf een kopie van de database in
`data/backups/` en bewaart de nieuwste 7. Vóór een update die de database verandert,
maakt hij ook een kopie: `voor-update-….db`, waarvan de nieuwste 2 blijven. Die staan wel op dezelfde schijf: neem
de map `data/` daarom ook mee in de back-up van de NAS (bijv. Hyper Backup).
Terugzetten: `sudo docker compose stop`, kopieer een bestand uit `data/backups/`
over `data/notities.db`, verwijder `data/notities.db-wal` en `data/notities.db-shm`
als die er nog staan, en `sudo docker compose start`.

## Bereikbaar via HTTPS

Het sessiecookie gaat standaard alleen over HTTPS, dus Notities staat altijd achter
iets dat HTTPS verzorgt en doorstuurt naar `http://localhost:5231`. Twee manieren:

**Cloudflare Tunnel (zo draait het nu).** `cloudflared` draait op de NAS zelf en
Cloudflare verzorgt HTTPS en de toegang:

1. In Cloudflare Zero Trust, bij **Networks → Tunnels → je tunnel → Public Hostname**:
   een hostnaam (bijvoorbeeld `notities.example.nl`) met als Service
   `http://localhost:5231`.
2. Bij **Access → Applications** een applicatie voor die hostnaam, met je eigen
   inlogregel. Maak daarnaast een applicatie voor het pad `/api/links` op dezelfde
   hostnaam met de policy **Bypass** (iedereen): de iPhone-opdracht kan niet inloggen
   bij Cloudflare, het links-token beschermt dat pad. `/api/log` hoeft er niet bij:
   Move en Stap gebruiken het Docker-netwerk (zie [API voor andere apps](#api-voor-andere-apps)).
3. Optioneel een rate-limitregel voor `/api/` (zie de API-sectie).

Draait `cloudflared` niet op de NAS zelf maar in een gewone container, dan bereikt
die `localhost:5231` niet. Laat de container dan meedoen met het netwerk
`notities-api` (in zijn compose-bestand, of eenmalig met
`sudo docker network connect notities-api <container>`) en zet de Service op
`http://notities:8080`.

**Reverse proxy van de NAS.** In DSM bij *Configuratiescentrum → Aanmeldingsportaal →
Geavanceerd → Reverse proxy*: van `https://<je adres>` naar `http://localhost:5231`,
met een certificaat voor dat adres.

Draait de proxy op een andere machine, zet dan `NOTITIES_BIND=0.0.0.0` in `.env`:
poort 5231 staat dan weer open op je thuisnetwerk.

**Ander adres?** Verander je de hostnaam (bijvoorbeeld van een oud adres naar
`notities.example.nl`), pas dan drie dingen aan: de doorverwijzing naar
`http://localhost:5231`, de Bypass-uitzondering voor `/api/links` en het adres in de
iPhone-opdracht. Na het wisselen log je opnieuw in: cookies horen bij één adres.

**Zonder HTTPS testen** op je eigen netwerk kan met `NOTITIES_SECURE_COOKIE: "false"`
in `compose.yaml` en `NOTITIES_BIND=0.0.0.0` in `.env`. Zet beide terug als je klaar
bent.

## Links bewaren vanaf je iPhone

Met de opdracht "Save to Notities" stuur je vanuit het deelmenu van Safari (of een
andere app) een link naar Notities. De link komt in de linknotitie **Nieuwe links**
in het onderwerp **Links**, met de titel, een korte beschrijving en de afbeelding van
de pagina. Daar vink je links af als je ze gelezen hebt, verplaats je ze naar een
eigen linknotitie (zoals *Recepten*) of verwijder je ze. `/links` opent de inbox.

Met **Tags…** op de kaart geef je een link een of meer tags, zoals `#lekker`. Klik op de
tag, of zoek op `#lekker`, en je ziet alle links en notities met die tag.

Je hebt het links-token nodig (`NOTITIES_LINKS_TOKEN`, zie hieronder) en het
https-adres van Notities, thuis en onderweg hetzelfde. Zet je Cloudflare Access ervoor,
maak dan een uitzondering voor het pad `/api/links` (zie [Bereikbaar via HTTPS](#bereikbaar-via-https)):
de opdracht kan niet inloggen bij Cloudflare, het token beschermt dat pad.

De opdracht staat klaar in [`docs/iphone/Save to Notities.shortcut`](docs/iphone/Save%20to%20Notities.shortcut).
Apple neemt alleen ondertekende opdrachten aan, dus onderteken hem eenmalig op een Mac
(met je Apple ID aangemeld):

```sh
cd ~/Downloads
shortcuts sign --mode anyone --input "Save to Notities.shortcut" --output ~/Desktop/"Save to Notities.shortcut"
```

Open daarna het bestand op je bureaublad. Opdrachten vraagt om het adres van Notities
(bijvoorbeeld `https://notities.example.nl`, zonder `/` aan het eind) en het links-token.
Via iCloud staat de opdracht daarna ook op je iPhone; anders stuur je het getekende
bestand met AirDrop naar je iPhone. "Save to Notities" staat dan in het deelmenu
(soms onderaan, bij *Wijzig acties*).

Zelf maken kan ook, in de app **Opdrachten**: zet *Toon in deelmenu* aan met als invoer
alleen URL's, en voeg **Haal inhoud van URL op** toe met `POST` naar
`<adres>/api/links`, de header `Authorization: Bearer <token>` en als JSON het veld
`url` = **Invoer opdracht**. Toon daarna de waarde van `message` uit het antwoord met
**Toon melding**.

Werkt het niet, kijk dan in de melding: bij een fout staat daar de reden.

Notities haalt voor het voorbeeld alleen pagina's op het openbare internet op. Adressen
in je thuisnetwerk (de NAS, je router, `192.168.…`, `localhost`) worden nooit
opgehaald, ook niet via een doorverwijzing; zo'n link wordt bewaard met alleen het adres.

## Links bewaren vanuit Firefox

Met de extensie in [`extensions/firefox`](extensions/firefox) stuur je links vanaf je
computer naar **Nieuwe links**:

- **De pagina die je bekijkt:** klik op het Notities-icoon in de werkbalk. Je kunt er een
  opmerking en tags bij zetten, zoals `#lekker`.
- **Een link op een pagina:** klik er met rechts op en kies **Link bewaren in Notities**.

De extensie werkt op de computer met Firefox 140 of nieuwer, niet op de iPhone.

Firefox installeert alleen extensies die Mozilla heeft ondertekend. Dat is gratis en de
extensie komt niet in de openbare winkel. Je hebt er een Mozilla-account voor nodig:

1. Maak een zip van de extensie:

   ```sh
   cd extensions/firefox
   zip -r ~/Desktop/notities-firefox.zip .
   ```

2. Ga naar <https://addons.mozilla.org/developers/>, kies **Submit a New Add-on** en dan
   **On your own**. Upload de zip.
3. Download na de controle het ondertekende bestand (`.xpi`) en open het in Firefox.
4. De instellingen gaan vanzelf open. Vul het https-adres van Notities in en het
   links-token (`NOTITIES_LINKS_TOKEN`), en klik op **Bewaren en testen**. Firefox vraagt
   toestemming voor dat ene adres.

Eerst proberen kan zonder ondertekenen: open `about:debugging#/runtime/this-firefox`, klik op
**Load Temporary Add-on** en kies `manifest.json`. Na het afsluiten van Firefox is de
extensie weer weg.

Voor een nieuwe versie verhoog je `version` in `manifest.json` en upload je de zip opnieuw
bij dezelfde extensie. Het token staat leesbaar in je Firefox-profiel; gebruik de extensie
dus alleen op je eigen computer. Staat Cloudflare Access voor Notities, dan is dezelfde
uitzondering voor `/api/links` nodig als bij de iPhone.

## Links bewaren vanuit Edge, Chrome of een andere browser

Op een computer zonder Firefox, bijvoorbeeld op je werk, gebruik je een knop in de
favorietenbalk. Je installeert niets en er komt geen token op die computer; je moet wel
ingelogd zijn bij Notities.

1. Open Notities in die browser, ga naar **Nieuwe links** en klik op **+ Link toevoegen**.
2. Sleep de knop **Bewaar in Notities** naar de favorietenbalk (Ctrl + Shift + B toont de balk).
3. Klik op die knop als je een pagina wilt bewaren. Er gaat een klein venster open met de link
   erin. Zet er zo nodig een opmerking en tags bij en klik op **Bewaren**.

## API voor andere apps

Andere apps, zoals Move en Stap, kunnen een regel toevoegen aan een notitie,
bijvoorbeeld elke inlogpoging. Elke gebruiker van de API krijgt een eigen token:

- `NOTITIES_LINKS_TOKEN`: voor de iPhone-opdracht en de Firefox-extensie (`/api/links`).
- `NOTITIES_LOG_TOKENS`: voor `/api/log`, één token per app, gescheiden door komma's.

Lekt een token uit, dan opent het alleen die ene functie, en vervang je alleen dat
token. Maak ze zo aan en start opnieuw:

```sh
cd /volume1/docker/notities
echo "NOTITIES_LINKS_TOKEN=$(openssl rand -hex 24)" | sudo tee -a .env
echo "NOTITIES_LOG_TOKENS=$(openssl rand -hex 24),$(openssl rand -hex 24)" | sudo tee -a .env
sudo docker compose up -d
sudo grep -E "NOTITIES_(LINKS|LOG)_TOKENS?" .env   # links: iPhone; log: eerste voor Move, tweede voor Stap
```

Het oude gedeelde `NOTITIES_API_TOKEN` werkt nog voor een functie zonder eigen token,
zodat een update niets stukmaakt. Geef de iPhone, Move en Stap hun nieuwe token en
haal `NOTITIES_API_TOKEN` daarna uit `.env`.

Tokens moeten minstens 32 tekens lang zijn en minstens 10 verschillende tekens
bevatten; anders start Notities niet. `openssl rand -hex 24` voldoet altijd.

Notities beperkt het aantal foute tokens zelf niet: achter de proxy lijken alle
verzoeken van hetzelfde adres te komen, dus een limiet zou ook je iPhone blokkeren.
Een geraden token is met deze lengte onhaalbaar; wil je het toch afremmen, maak dan in
Cloudflare een regel onder **Security → WAF → Rate limiting rules**:

- *If incoming requests match*: Hostname gelijk aan je Notities-adres **en** URI Path
  begint met `/api/`.
- *With the same characteristics*: IP.
- *When rate exceeds*: 20 verzoeken per 10 seconden (bij het gratis abonnement is 10
  seconden de enige periode).
- *Then take action*: Block, 10 seconden (of langer bij een betaald abonnement).

Geweigerde tokens staan in de log: `sudo docker compose logs notities | grep "api token refused"`.

Andere apps op de NAS praten via het Docker-netwerk `notities-api` met Notities,
niet via het thuisnetwerk. Maak het eenmalig aan met
`sudo docker network create --subnet 172.16.90.0/24 notities-api`. Move en Stap doen mee met dat netwerk en
gebruiken als adres `http://notities:8080`. Staat de DSM-firewall aan, sta dan het
subnet `172.16.90.0/24` toe. Een app stuurt dan:

```sh
curl -X POST http://notities:8080/api/log \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"note": "Inlogpogingen", "text": "Move · gelukt · jan · 192.168.1.20"}'
```

- `note` is de titel van de lognotitie. Bestaat die nog niet, dan wordt ze gemaakt
  (in Ongesorteerd; verplaatsen mag, ze wordt op titel teruggevonden). De API schrijft
  alleen in notities die ze zelf heeft gemaakt: heb je zelf een notitie met die
  titel, dan volgt `409` en blijft je notitie ongemoeid.
- `text` komt als één regel bovenaan, de nieuwste staat dus altijd eerst: `- 2026-12-17 09:30:12 · Move · gelukt · …`.
  De tekst staat er letterlijk: Markdown erin wordt geen link, afbeelding of opmaak.
  Zo kan een vreemde die bij Move een gebruikersnaam intypt geen links in je notities
  zetten.
- Optioneel `"time": "2026-12-17T09:30:12+01:00"` voor het moment zelf.
- Antwoord: `201` (notitie gemaakt) of `200`, met `{"note": 12, "url": "/notes/12"}`.
  Fout: `400` (verkeerde invoer), `401` (verkeerd token), `404` (API staat uit) of
  `409` (de titel hoort bij een eigen notitie),
  met `{"error": "…"}`.
- Zulke regels tellen niet als bewerking: de notitie springt niet bovenaan bij
  "Recent gewijzigd" en er komen geen versies in de geschiedenis. Archiveer je de
  notitie, dan blijven er gewoon regels bij komen, maar staat ze niet in de lijsten.

## Memos importeren

1. Stop Memos, zodat alle wijzigingen in `memos_prod.db` zelf staan. Kopieer dan
   `memos_prod.db` uit de datamap van Memos (bij Docker meestal `/var/opt/memos`).
2. Ga in Notities naar **Importeren uit Memos** en kies het bestand.
3. Je ziet een voorbeeld: per tag kies je een onderwerp, of laat je de
   voorgestelde nieuwe onderwerpen staan (`huis/tuin` wordt *Huis › Tuin*).
4. Klik op **Importeren**. Notities zonder tag komen in **Ongesorteerd**.

Importeer je later nog eens, dan worden memo's die er al zijn overgeslagen.
Bijlagen die nog ontbreken, worden dan wel toegevoegd.

**Bijlagen uit Memos.** Bijlagen die in de database van Memos staan, gaan vanzelf
mee. Heeft Memos ze als losse bestanden bewaard (het voorbeeld laat zien hoeveel),
kopieer dan de map `assets` uit de datamap van Memos naar de datamap van Notities:

```sh
sudo mkdir -p /volume1/docker/notities/data/memos
sudo cp -r /pad/naar/memos-data/assets /volume1/docker/notities/data/memos/
```

en importeer opnieuw. Daarna mag `data/memos/` weer weg.

## Als app op je telefoon

Open Notities in de browser van je telefoon en kies **Zet op beginscherm**
(Safari: deelknop; Chrome: menu ⋮ → *App installeren*). Dit werkt alleen via
HTTPS, dus via het https-adres (Cloudflare of de reverse proxy).

## Beveiligingsmeldingen

Elke dag kijkt Notities bij [OSV.dev](https://osv.dev) of er bekende kwetsbaarheden
zijn in de pakketten van Notities zelf, Move, Stap, Kasboek en qPCR-assay-check. De
uitkomst staat in de notitie **Beveiligingsmeldingen**, die eindigt met de tag `#beveiliging`: op de
hoofdpagina staat ze in het vak **Beveiliging**. Is er iets gevonden, of kon een app niet worden
gecontroleerd, dan krijgt ze daar een rood label "Opvallend". Van elke app worden de exacte versies gecontroleerd die
in zijn image zitten: uit `requirements.lock` (Move, Kasboek, qPCR-assay-check) en
`package-lock.json` (Stap).

De repo's zijn openbaar, dus Notities leest ze zonder GitHub-token. Volg de
controle met:

```sh
cd /volume1/docker/notities
sudo docker compose logs notities | grep vulnerability
```

Welke repo's worden gecontroleerd, staat in `NOTITIES_VULN_REPOS` in `.env`: per app het
bestand met zijn pakketten, gescheiden door komma's. Zonder die regel controleert Notities
alleen zichzelf. Bijvoorbeeld:

```sh
NOTITIES_VULN_REPOS=zmeel/move/requirements.lock@main,zmeel/stappenchallenge/package-lock.json,zmeel/kasboek/requirements.lock@main,zmeel/qpcr-assay-check/requirements.lock@main
```

Na een wijziging: `sudo docker compose up -d`. Notities controleert dan meteen de nieuwe lijst. Zonder `@branch` leest Notities de standaardbranch van de repo op GitHub; met
`@main` (zoals bij Move) die branch. Kies de branch die op de NAS draait.
Uitzetten kan met `NOTITIES_VULN_CHECK=off` in `.env`.

Wordt een repo ooit privé, dan meldt de notitie onder "Kon niet worden
gecontroleerd" dat het bestand niet gevonden is. Maak dan een fine-grained token via
<https://github.com/settings/personal-access-tokens/new>, met alleen die repo en
alleen **Contents: Read-only**, en zet het als `NOTITIES_GITHUB_TOKEN=...` in `.env`.
Zonder token mag Notities 60 verzoeken per uur doen bij GitHub; dat is ruim genoeg
voor één controle per dag.

De controle ziet niet alles: de Python- of Node-versie van de apps en de
Linux-pakketten in de Docker-images worden niet gecontroleerd. Dat staat ook onderaan
de notitie. Die worden bijgewerkt door opnieuw te bouwen met `--pull`, zie hieronder.

### Elke week opnieuw bouwen

`scripts/rebuild.sh` bouwt apps opnieuw met de nieuwste basis-images (Go, Python,
Node en de Linux-pakketten daarin) en start ze opnieuw. De code van de apps blijft
zoals hij is: het script doet geen `git pull`. Lukt het bij één app niet, dan gaat het
door met de andere en eindigt het met een fout, zodat je een e-mail kunt krijgen.
Zet elke app uit `NOTITIES_VULN_REPOS` ook in deze taak: anders worden hun Python- of
Node-versie en Linux-pakketten nooit bijgewerkt, en die ziet de dagelijkse controle niet.
Het script geeft per app de commit mee, zodat de rapporten van qPCR-assay-check die
noemen, net als na `scripts/build_gui.sh`.

1. Kijk waar de apps staan: `sudo docker compose ls` toont per app de map met het
   compose-bestand.
2. In DSM: **Configuratiescherm → Taakplanner → Maken → Geplande taak →
   Door gebruiker gedefinieerd script**.
   - **Algemeen**: naam "Apps opnieuw bouwen", gebruiker **root**.
   - **Schema**: elke week, bijvoorbeeld zondag om 04:00.
   - **Taakinstellingen**: zet desgewenst "Uitvoergegevens per e-mail verzenden" aan,
     met "Alleen verzenden wanneer het script abnormaal wordt beëindigd". Script, met
     de mappen uit stap 1:

     ```sh
     /volume1/docker/notities/scripts/rebuild.sh /volume1/docker/notities /volume1/docker/move /volume1/docker/stap /volume1/docker/kasboek /volume1/docker/qpcr-assay-check
     ```
3. Probeer het één keer met **Uitvoeren** en kijk of de apps daarna werken.

Het script ruimt ook oude images op (`docker image prune -f`), anders loopt de schijf
langzaam vol.

## Bijlagen en geschiedenis

- Plak of sleep een foto of bestand in de tekst van een notitie, of kies
  **Bijlagen toevoegen**. Onder elke notitie staan de bijlagen als tegels.
- **Verplaatsen** bij een bijlage zet haar bij een andere notitie: zoek de notitie en
  klik op **Hierheen**. Stond ze in de tekst, dan gaat die regel mee.
- **Bijlagen** (onderin de zijbalk) toont alle bestanden die geen afbeelding zijn, de
  nieuwste eerst, met de notitie waar ze bij horen. Afbeeldingen staan bij
  **Afbeeldingen**.
- **Zoeken** vindt ook bijlagen: op naam, en bij pdf, Word (`.docx`), LibreOffice-tekst (`.odt`)
  en tekstbestanden ook op wat erin staat. Een nieuwe bijlage is na ongeveer een minuut te vinden. Gescande
  pdf's zonder tekst en pdf's met een wachtwoord vind je alleen op naam. Afbeeldingen doen
  niet mee.
- **Routes**: een `.gpx`-bestand bij een notitie zie je als route op de kaart, met de afstand,
  de stijging en een hoogteprofiel. Schermvullend maak je de kaart met de knop, of op de telefoon
  met een tik op de kaart. De kaart komt van OpenStreetMap: de NAS haalt de stukjes op en
  bewaart ze een tijd in `data/tiles/`. OpenStreetMap ziet het adres van je NAS en welk gebied je
  bekijkt, niet je route. Een back-up van `data/tiles/` is niet nodig.
- Bijlagen staan in `data/files/`. Ze zitten niet in de dagelijkse back-up van de
  database, dus neem de hele map `data/` mee in de back-up van de NAS.
- Stop je 3 seconden met tikken in de editor, dan zie je hoe de notitie eruit komt
  te zien. Tik verder en je bent terug in de Markdown. De wachttijd stel je in bij
  **Instellingen** (0 zet het uit).
- Geef een taak een datum met een `@`: `- [ ] Zaden bestellen @15 maart`. Ook `@morgen`,
  `@vrijdag` en `@15-3` werken; bij het opslaan wordt het een vaste datum. De taak staat dan op
  die dag bij **Vandaag** op de hoofdpagina en in de kalender, en blijft bij Vandaag staan tot je
  hem afvinkt. Taken staan alleen in Notities, niet in de agenda van je telefoon.
- Bij **Instellingen** kies je ook welke vlakken de hoofdpagina toont, in welke rij
  en in welke volgorde, en de regelafstand, tekstgrootte, breedte van pagina's en tekst
  en de grootte van foto's.
- Met **Stijl** bij **Instellingen** kies je het uiterlijk van de hele app: Standaard,
  Veldgids met crème papier, grote smalle titels en een schreefletter voor de tekst,
  Veldglas: Veldgids op een landkaart met hoogtelijnen, met een menu en knoppen van glas, of
  Liquid Glass: hetzelfde glas in blauw, op een achtergrond van zachte kleuren.
- Wil je één notitie anders, open dan **Eigenschappen** en kies bij **Weergave**:
  daar kies je voor die notitie een eigen regelafstand, tekstgrootte, breedte en
  grootte van foto's.
- Met de knop rechtsboven (maan of zon) wissel je tussen licht en donker. Die keuze
  geldt alleen op dat apparaat; bij **Instellingen** zet je hem terug op "Zoals het
  apparaat".
- Een notitie kan in twee of drie kolommen staan, zoals een krant: kies
  **Kolommen** bij **Eigenschappen**. Op een smal scherm wordt dat vanzelf één kolom.
- **Eigenschappen** (klik op de regel onder de titel van een notitie): het onderwerp, de
  tags, de weergave en de datums, en daar verplaats je de notitie, voeg je een bijlage toe of
  verwijder je haar. Een klik op een tag zoekt alle notities met die tag.
  Een regel met alleen tags zie je daarom niet in de tekst, wel bij het bewerken.
- **Geschiedenis** (tabblad bij een notitie, of de datum bij Eigenschappen):
  eerdere versies bekijken, vergelijken en terugzetten. Een versie wordt bewaard als
  je een notitie wijzigt die minstens tien minuten rust heeft gehad.

## Foto's uit Synology Photos

Notities kan de foto's van Synology Photos tonen, zonder ze te kopiëren en zonder
iets aan de foto's te veranderen.

1. Zet in `.env` naast `compose.yaml` de map met je foto's, meestal
   `/volume1/homes/<gebruiker>/Photos`:

   ```sh
   NOTITIES_PHOTOS_DIR=/volume1/homes/<gebruiker>/Photos
   ```

2. Start de app opnieuw met `sudo docker compose up -d`.

Daarna:

- In de editor staat **Foto uit Photos**: blader door de mappen, klik op één of
  meer foto's en dan op **Toevoegen**. Je keuze blijft staan als je een andere map opent.
  In de tekst komt een link, zoals `![IMG_6601](/photos/Vakantie%202023/IMG_6601.HEIC)`.
  Kies je meer foto's, dan staan ze in de notitie als rij naast elkaar;
  een lege regel ertussen begint een nieuwe rij. Klik op een foto om haar groot te zien.
- Zoeken op datum: vul **Van** en **Tot en met** in, of kies **Vandaag**, **Afgelopen
  7 dagen** of **Deze maand**. Notities zoekt in de map waar je bent en alle mappen
  eronder, op de opnamedatum die de camera in de foto zet. Ontbreekt die, dan telt de
  datum in de bestandsnaam, en anders de wijzigingsdatum van het bestand.
- De eerste keer leest Notities op de achtergrond de datum van al je foto's; daarna
  alleen van nieuwe en gewijzigde. Volg het met
  `sudo docker compose logs notities | grep "photo dates"`.
- **Afbeeldingen** → **Bladeren in Photos** toont alle mappen en foto's. Gekoppelde
  foto's staan ook tussen de afbeeldingen en op de hoofdpagina.
- HEIC-foto's van de iPhone werken in elke browser: Notities toont de JPEG die
  Synology zelf al maakt.
- Verplaats of hernoem je een foto in Photos, dan is de link in de notitie stuk.
- De foto's zitten niet in de back-up van Notities, wel in de export (in `bijlagen/`).

## Contacten uit Synology Contacts

Notities toont je contacten uit Synology Contacts, met je eigen tekst, tags, links en
bijlagen erbij. Je kunt ze hier ook wijzigen, maken en verwijderen. Synology blijft de bron:
apparaten die daarmee synchroniseren, zoals je iPhone, krijgen de wijzigingen vanzelf.

Maak eerst een export van je adresboek in Synology Contacts. Dan heb je altijd een kopie
buiten Notities.

1. Maak in DSM bij **Configuratiescherm → Gebruiker en groep** een aparte gebruiker voor
   Notities, met een eigen wachtwoord. Het wachtwoord komt in `.env` te staan; zo geeft het
   geen toegang tot de rest van je NAS.
   - Maak de gebruiker geen lid van de groep **administrators**.
   - Geef geen toegang tot gedeelde mappen.
   - Sta bij de toepassingen alleen **Synology Contacts** en **Synology Calendar** toe en
     weiger de andere.
2. Deel in Synology Contacts je adresboek met die gebruiker. Laat de gebruiker ook schrijven
   als je contacten in Notities wilt bewerken.
3. Log bij Synology Contacts in als die gebruiker, klik bij het gedeelde adresboek op **⋮**,
   kies **CardDAV** en kopieer het adres. Lukt inloggen niet, sta dan bij de toepassingen
   tijdelijk ook **DSM** toe.
4. Zet in `.env` het adres, en de naam en het wachtwoord van die gebruiker. De
   enkele aanhalingstekens zorgen dat tekens zoals `$` in het wachtwoord goed blijven:

   ```sh
   NOTITIES_CONTACTS_URL='https://192.168.1.10:5001/...'
   NOTITIES_CONTACTS_USER='<gebruiker>'
   NOTITIES_CONTACTS_PASSWORD='<wachtwoord>'
   NOTITIES_CONTACTS_CERT_CHECK=off
   ```

   Gebruik het IP-adres van de NAS en niet je domeinnaam: vanuit een container is de NAS op
   je domeinnaam vaak niet te bereiken.

   Neem liever `https://` met poort 5001 dan `http://` met poort 5000: dan gaat het
   wachtwoord versleuteld over je netwerk. Het certificaat past niet bij een IP-adres, daarom
   staat `NOTITIES_CONTACTS_CERT_CHECK=off` erbij. Gebruik dat alleen voor een adres in je
   eigen netwerk.
5. Start opnieuw: `sudo docker compose up -d`.

Je contacten staan daarna in het onderwerp **Contacten**, dat Notities zelf maakt. Elk
kwartier haalt Notities de wijzigingen op, of meteen met **Nu bijwerken** boven de lijst. Gaat
er iets mis, dan staat daar ook waarom.

- **Bewerken** wijzigt het contact in Synology. **Tekst** is je eigen tekst met tags; die
  blijft in Notities.
- Velden die Notities niet kent, zoals een foto, blijven staan. Is een contact intussen
  ergens anders gewijzigd, dan slaat Notities niets op en zie je eerst de nieuwste gegevens.
- Vóór elke wijziging bewaart Notities hoe het contact was. Bij **Geschiedenis** zet je dat
  terug, ook als je het contact in Notities had verwijderd.
- Meer contacten tegelijk: vink ze aan in de lijst en kies erboven **Archiveren** of
  **Verwijderen…**. Archiveren haalt ze alleen in Notities uit de lijst. Verwijderen haalt ze
  ook uit Synology en van je telefoon; je ziet eerst om welke contacten het gaat.
- Verwijder je een contact in Synology of op je telefoon, dan verdwijnt het ook hier. Had je
  er in Notities iets aan toegevoegd of gewijzigd, dan gaat de notitie naar het archief.
- Heb je in Synology meer adresboeken, dan kies je bij **Instellingen** welke je hier ziet.
  **Team Contacts**, de lijst die Synology zelf maakt van de gebruikers op de NAS, staat eerst
  uit: daar weigert Synology elke wijziging.
- Foto's toont Notities niet; je ziet initialen.
- De gegevens staan ook in de back-ups en in de export van Notities.

## Kalender uit Synology Calendar

Notities toont de afspraken uit Synology Calendar, met per maand één notitie voor je eigen
tekst, taken, tags en bijlagen. Je kunt afspraken hier ook maken, wijzigen en verwijderen.
Synology blijft de bron: je iPhone krijgt de wijzigingen vanzelf.

1. Open Synology Calendar, klik bij een kalender op het pijltje of **⋮** en kies
   **CalDAV-account**. Kopieer het adres. Eindigt het op `/caldav/`, zet er dan de naam van
   de DSM-gebruiker uit `.env` achter; daarmee komen alle kalenders van die
   gebruiker mee. Een adres van één kalender mag ook.
2. Zet het in `.env`, met het IP-adres van de NAS in plaats van je domeinnaam:

   ```sh
   NOTITIES_CALENDAR_URL='https://192.168.1.10:5001/caldav/<gebruiker>/'
   ```

   Naam, wachtwoord en `CERT_CHECK` zijn dezelfde als bij de contacten. Gebruik je die niet, of
   heb je voor de kalender een andere gebruiker, zet dan ook `NOTITIES_CALENDAR_USER`,
   `NOTITIES_CALENDAR_PASSWORD` en zo nodig `NOTITIES_CALENDAR_CERT_CHECK=off` erbij.
   Gebruik ook hier de aparte DSM-gebruiker van stap 1 bij de contacten en deel je kalender
   ermee. Om te bewerken moet die in de kalender mogen schrijven.
3. Start opnieuw: `sudo docker compose up -d`.

De maanden staan daarna in het onderwerp **Kalender**, dat Notities zelf maakt. Je ziet
daar eerst deze maand, met de vorige en de elf volgende maanden er klein onder. Een gekleurde
stip onder een dag betekent dat er een afspraak is; elke kalender heeft een eigen kleur. Klik op
een kleine maand om die groot te zien. Met **Heel jaar** zie je een jaar in één keer; op een
telefoon staan de voorbije maanden daar achter **Eerdere maanden**. Elk kwartier haalt Notities de wijzigingen op, of meteen met **Nu bijwerken**. Gaat er iets mis, dan staat
daar ook waarom.

- Deze maand en de volgende krijgen vanzelf een notitie. Door andere maanden kun je bladeren;
  die krijgen pas een notitie als je er iets schrijft.
- **Nieuwe afspraak** staat boven elke maand. In het overzicht kun je ook op een lege dag
  klikken, of op de **+** bij een dag waar al iets staat. Een afspraak wijzig of verwijder je door er in de lijst op te klikken.
- Herhalende afspraken en afspraken met genodigden wijzig je in Synology of op je telefoon. Ook
  een herinnering instellen, of een afspraak naar een andere kalender verplaatsen, doe je daar.
- Is een afspraak intussen ergens anders gewijzigd, dan slaat Notities niets op en zie je eerst
  de nieuwste gegevens.
- Vóór elke wijziging bewaart Notities hoe de afspraak was. Bij **Eerdere wijzigingen** in het
  onderwerp Kalender zet je dat terug, ook na verwijderen.
- Op de hoofdpagina staan in het vak **Vandaag** de afspraken van vandaag en de eerste drie van
  morgen. Bij **Instellingen** kies je een andere plaats, of verberg je het vak.
- Achter elke afspraak staat **+ Notitie**, voor bijvoorbeeld je vragen vooraf of een verslag.
  In de notitie zie je de afspraak bovenaan, met een link naar je notitie van de vorige keer. De
  notitie blijft bij de afspraak als je die verzet, en blijft bestaan als je die verwijdert. In
  Synology en op je telefoon zie je de notitie niet.
- Zoeken vindt ook afspraken, op naam, plaats en omschrijving.
- Herhalende afspraken staan op elke dag dat ze zijn. Een paar zeldzame herhalingen, zoals
  "in week 14", kent Notities niet; dat staat er dan bij.
- Taken uit Synology Calendar, herinneringen en uitnodigingen toont Notities niet.
- De afspraken staan ook in de back-ups, en in de export bij de maanden met een notitie.

## Fail2Ban

Draait Fail2Ban op de NAS, dan schrijft Notities elke ochtend om 06:00 een samenvatting
in de notitie **Fail2Ban**: per jail de nieuwe bans van de afgelopen 24 uur en hoeveel
adressen nu geblokkeerd zijn, de actiefste adressen, en de bans per dag van de
afgelopen week. Notities leest daarvoor alleen de database van Fail2Ban; aan
Fail2Ban zelf verandert niets.

1. Zoek de database: `sudo docker exec fail2ban fail2ban-client get dbfile`. Bij het
   image van linuxserver is dat `/config/fail2ban/fail2ban.sqlite3`, op de NAS dus in
   de map `config/fail2ban` van Fail2Ban.
2. Zet in `.env` die map, en de jails waar één ban al opvalt:

   ```sh
   NOTITIES_FAIL2BAN_DIR=/volume1/docker/fail2ban/config/fail2ban
   NOTITIES_FAIL2BAN_WATCH=vaulwarden-auth,homeassistant-auth
   ```

3. Start de app opnieuw met `sudo docker compose up -d`. Na 06:00 staat de notitie er
   meteen; volg het met `sudo docker compose logs notities | grep fail2ban`.

De notitie eindigt met de tag `#beveiliging`, dus op de hoofdpagina staat ze in het vak
**Beveiliging**. Bij iets opvallends staat bovenaan **Opvallend**, en krijgt de notitie
in dat vak een rood label "Opvallend": een ban in een jail
uit `NOTITIES_FAIL2BAN_WATCH`, of minstens 10 bans en meer dan drie keer het
gemiddelde van de dagen ervoor. Elke dag wordt de notitie opnieuw geschreven; eerdere dagen staan
onder **Geschiedenis**.

Fail2Ban bewaart oude bans maar kort (`dbpurgeage`, standaard een dag). Daarom houdt
Notities zelf het aantal per dag bij, voor de regel met de afgelopen week.

## Wiki-links, code, taken en export

- Typ `[[` in een notitie en kies een titel om naar een andere notitie te linken.
  Een rode link wijst naar een notitie die nog niet bestaat; klik erop om hem te
  maken. Onderaan elke notitie zie je welke notities ernaar linken.
- Kopieer een codeblok met het icoon rechtsboven in het blok.
- Zet de taal achter de backticks van een codeblok, zoals ```` ```sh ```` of
  ```` ```yaml ````, en het blok krijgt kleuren. Dat kan voor `sh`, `yaml`, `go`,
  `python`, `js`, `json`, `sql` en `dockerfile`.
- `- [ ] Iets doen` is een taak. Openstaande taken staan op de startpagina en
  onder **Taken**; je kunt ze daar direct afvinken.
- **Exporteren als Markdown** (onderin de zijbalk) geeft een zip met een map per
  onderwerp, een `.md`-bestand per notitie en de bijlagen in `bijlagen/`.

## Notities ordenen

- **Ongesorteerd** toont notities zonder onderwerp, te filteren op tag.
- Vink notities aan (of *Alles selecteren*), kies een onderwerp en klik op
  **Verplaatsen**. Typ je bij *nieuw onderwerp* een pad als `Huis/Tuin`, dan
  wordt dat aangemaakt.
- Ook vanuit zoekresultaten en vanuit een onderwerp kun je zo verplaatsen.
- Druk op `/` om te zoeken.
- **Naast elkaar** bij een notitie opent er een tweede notitie naast. Je kunt in beide
  afvinken, en in de ene schrijven terwijl de andere blijft staan. Op een smal scherm
  staan ze onder elkaar.
- Onderwerpen staan op alfabet. Met **Volgorde aanpassen** (op de startpagina en
  bij subonderwerpen) zet je ze met ↑ en ↓ in je eigen volgorde.

## Ontwikkelen

Nodig: Go 1.26.

```sh
NOTITIES_PASSWORD=test NOTITIES_SECURE_COOKIE=false go run ./cmd/notities
go test ./...
go vet ./...
gofmt -l .
golangci-lint run
```

### Instellingen

| Variabele | Standaard | Betekenis |
|---|---|---|
| `NOTITIES_ADDR` | `:8080` | Adres en poort |
| `NOTITIES_DATA` | `./data` (in Docker `/data`) | Map voor database, bijlagen, back-ups en tijdelijke uploads |
| `NOTITIES_PASSWORD` | verplicht | Wachtwoord om in te loggen |
| `NOTITIES_SECURE_COOKIE` | `true` | `false` om zonder HTTPS te testen |
| `NOTITIES_MAX_UPLOAD_MB` | `200` | Maximale grootte van een importbestand of van de bijlagen per keer |
| `NOTITIES_BACKUPS` | `7` | Aantal dagelijkse back-ups; `0` zet ze uit, ook die voor een update |
| `NOTITIES_LINKS_TOKEN` | leeg | Token van de iPhone-opdracht voor `/api/links` (min. 32 tekens, 10 verschillende); leeg = uit |
| `NOTITIES_LOG_TOKENS` | leeg | Tokens voor `/api/log`, één per app, gescheiden door komma's (elk min. 32 tekens, 10 verschillende); leeg = uit |
| `NOTITIES_BIND` | `127.0.0.1` | Alleen in `compose.yaml`: waar poort 5231 open staat. `0.0.0.0` = voor het hele netwerk |
| `NOTITIES_API_TOKEN` | leeg | Oud, gedeeld token: geldt voor een functie zonder eigen token. Vervang het door de twee hierboven |
| `NOTITIES_VULN_CHECK` | `off` (`on` in `compose.yaml`) | Elke dag controleren op bekende kwetsbaarheden |
| `NOTITIES_VULN_REPOS` | leeg | Andere apps om te controleren, als `eigenaar/repo/pad` of `eigenaar/repo/pad@branch`, gescheiden door komma's |
| `NOTITIES_GITHUB_TOKEN` | leeg | Alleen nodig als een van die repo's privé is: alleen-lezen GitHub-token |
| `NOTITIES_CONTACTS_URL` | leeg | Het CardDAV-adres van Synology Contacts; leeg = geen contacten |
| `NOTITIES_CONTACTS_USER` | leeg | De DSM-gebruiker voor de contacten |
| `NOTITIES_CONTACTS_PASSWORD` | leeg | Het wachtwoord van die gebruiker |
| `NOTITIES_CONTACTS_CERT_CHECK` | `on` | `off` = accepteer het certificaat dat de NAS zelf maakte; alleen voor een adres in je eigen netwerk |
| `NOTITIES_CALENDAR_URL` | leeg | Het CalDAV-adres van Synology Calendar; leeg = geen kalender |
| `NOTITIES_CALENDAR_USER`, `NOTITIES_CALENDAR_PASSWORD`, `NOTITIES_CALENDAR_CERT_CHECK` | zoals bij de contacten | Alleen nodig als ze anders zijn dan bij de contacten |
| `NOTITIES_FAIL2BAN_DIR` | leeg | Alleen in `.env`: de map met `fail2ban.sqlite3` van Fail2Ban; leeg = geen samenvatting |
| `NOTITIES_FAIL2BAN_WATCH` | leeg | Jails waar één ban al onder **Opvallend** komt in de notitie Fail2Ban, gescheiden door komma's |
| `TZ` | `Europe/Amsterdam` (in `compose.yaml`) | Tijdzone voor datums en tijden |
