# Notities

Een persoonlijke notitie-app met een wiki-achtige opbouw: notities staan in
onderwerpen, en onderwerpen kunnen subonderwerpen hebben. Gemaakt als vervanger
van Memos, met een import van je Memos-database.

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
sudo docker compose up -d --build
```

Bijwerken:

```sh
cd /volume1/docker/notities
sudo git pull
sudo docker compose up -d --build
```

Open daarna `http://<adres-van-de-nas>:8080` en log in.

De database staat in `/volume1/docker/notities/data/notities.db`. Git negeert
`data/` en `.env`, dus `git pull` raakt ze niet aan.

**Back-ups.** De app maakt elke dag zelf een kopie van de database in
`data/backups/` en bewaart de nieuwste 7. Die staan wel op dezelfde schijf: neem
de map `data/` daarom ook mee in de back-up van de NAS (bijv. Hyper Backup).
Terugzetten: `sudo docker compose stop`, kopieer een bestand uit `data/backups/`
over `data/notities.db`, verwijder `data/notities.db-wal` en `data/notities.db-shm`
als die er nog staan, en `sudo docker compose start`.

**HTTPS.** Het sessiecookie wordt standaard alleen over HTTPS verstuurd. Zet de
app dus achter een reverse proxy met HTTPS (bijvoorbeeld die van de NAS). Wil je
eerst zonder HTTPS testen op je eigen netwerk, zet dan in `compose.yaml`
`NOTITIES_SECURE_COOKIE: "false"` aan.

## Memos importeren

1. Stop Memos, zodat alle wijzigingen in `memos_prod.db` zelf staan. Kopieer dan
   `memos_prod.db` uit de datamap van Memos (bij Docker meestal `/var/opt/memos`).
2. Ga in Notities naar **Importeren uit Memos** en kies het bestand.
3. Je ziet een voorbeeld: per tag kies je een onderwerp, of laat je de
   voorgestelde nieuwe onderwerpen staan (`huis/tuin` wordt *Huis › Tuin*).
4. Klik op **Importeren**. Notities zonder tag komen in **Ongesorteerd**.

Importeer je later nog eens, dan worden memo's die er al zijn overgeslagen.

## Als app op je telefoon

Open Notities in de browser van je telefoon en kies **Zet op beginscherm**
(Safari: deelknop; Chrome: menu ⋮ → *App installeren*). Dit werkt alleen via
HTTPS, dus achter de reverse proxy, niet via `http://<adres>:8080`.

## Wiki-links, taken en export

- Typ `[[` in een notitie en kies een titel om naar een andere notitie te linken.
  Een rode link wijst naar een notitie die nog niet bestaat; klik erop om hem te
  maken. Onderaan elke notitie zie je welke notities ernaar linken.
- `- [ ] Iets doen` is een taak. Openstaande taken staan op de startpagina en
  onder **Taken**; je kunt ze daar direct afvinken.
- **Exporteren als Markdown** (onderin de zijbalk) geeft een zip met een map per
  onderwerp en een `.md`-bestand per notitie.

## Notities ordenen

- **Ongesorteerd** toont notities zonder onderwerp, te filteren op tag.
- Vink notities aan (of *Alles selecteren*), kies een onderwerp en klik op
  **Verplaatsen**. Typ je bij *nieuw onderwerp* een pad als `Huis/Tuin`, dan
  wordt dat aangemaakt.
- Ook vanuit zoekresultaten en vanuit een onderwerp kun je zo verplaatsen.
- Druk op `/` om te zoeken.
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
| `NOTITIES_DATA` | `./data` (in Docker `/data`) | Map voor database en tijdelijke uploads |
| `NOTITIES_PASSWORD` | verplicht | Wachtwoord om in te loggen |
| `NOTITIES_SECURE_COOKIE` | `true` | `false` om zonder HTTPS te testen |
| `NOTITIES_MAX_UPLOAD_MB` | `200` | Maximale grootte van een importbestand |
| `NOTITIES_BACKUPS` | `7` | Aantal dagelijkse back-ups; `0` zet ze uit |
