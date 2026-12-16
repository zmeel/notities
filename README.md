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

De database staat in `/volume1/docker/notities/data/notities.db`. Maak van de map
`data/` een back-up; meer is niet nodig. Git negeert `data/` en `.env`, dus
`git pull` raakt ze niet aan.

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

## Notities ordenen

- **Ongesorteerd** toont notities zonder onderwerp, te filteren op tag.
- Vink notities aan (of *Alles selecteren*), kies een onderwerp en klik op
  **Verplaatsen**. Typ je bij *nieuw onderwerp* een pad als `Huis/Tuin`, dan
  wordt dat aangemaakt.
- Ook vanuit zoekresultaten en vanuit een onderwerp kun je zo verplaatsen.
- Druk op `/` om te zoeken.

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
