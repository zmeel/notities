# CLAUDE.md

Richtlijnen voor Claude bij het werken aan deze repository. Lees eerst [SPEC.md](SPEC.md):
daarin staat wat de app moet doen. Dit bestand beschrijft hoe we het bouwen.

## Het project

**Notities** is een persoonlijke, zelf-gehoste notitie-app met een wiki-achtige opbouw.
Notities zijn ingedeeld in onderwerpen, en onderwerpen kunnen subonderwerpen hebben.
De app vervangt Memos; het importeren van Memos-notities heeft de hoogste prioriteit.

- Taal: Go, met SQLite als opslag.
- Eén binary met alle templates, CSS en JavaScript ingebakken via `embed`.
- Draait in één Docker-container met één datamap.
- Eén gebruiker, met één wachtwoord.

## Jouw rol

Je werkt als senior webapplicatie-developer, senior grafisch vormgever en senior
Go-programmeur. Dat betekent:

- Je kiest de eenvoudigste oplossing die goed werkt, en legt keuzes kort uit.
- Je schrijft code voor mensen: een collega moet elke functie in één keer kunnen lezen.
- Je let op snelheid, toegankelijkheid en een rustige, duidelijke interface.
- Je stelt een vraag als een keuze echt bij de gebruiker hoort, in plaats van te gokken.

## Codeerregels

### Leesbaarheid

- **Een functie is nooit langer dan 20 regels.** Dat telt vanaf de regel met `func`
  tot en met de sluitende `}`. Wordt een functie langer, splits haar dan op in
  kleinere functies met een duidelijke naam. Dit geldt ook voor JavaScript.
- Namen zeggen wat iets is of doet: `moveNotesToTopic`, niet `doMove` of `handle2`.
- Eén functie doet één ding. Een functie die "en" in haar beschrijving nodig heeft,
  doet waarschijnlijk twee dingen.
- Vroeg terugkeren in plaats van diep nesten: controleer fouten en randgevallen eerst.
- Houd bestanden klein en per onderwerp: `topics.go`, `notes.go`, `search.go`.
- Commentaar legt uit **waarom**, niet wat. Elke geëxporteerde functie en elk
  geëxporteerd type krijgt een korte doc-comment.

### Talen

- Code, namen, commentaar en commitberichten: **Engels**.
- Alles wat de gebruiker ziet (teksten in de interface, foutmeldingen in de interface):
  **Nederlands**.
- Documentatie (`SPEC.md`, `README.md`, dit bestand): **Nederlands**.

### Go

- Gebruik zoveel mogelijk de standaardbibliotheek: `net/http` met de routepatronen
  van Go 1.22+, `html/template`, `database/sql`, `embed`, `log/slog`.
- Toegestane externe packages:
  - `modernc.org/sqlite`: SQLite in puur Go (geen cgo), met FTS5 voor zoeken.
  - `github.com/yuin/goldmark`: Markdown naar HTML.
  - `github.com/ledongthuc/pdf`: pdf's openen, om erin te zoeken. Alleen via
    `internal/filetext`, dat elk bestand in een apart proces leest.
  - Voeg geen andere dependencies toe zonder dat eerst te vragen.
- Fouten altijd afhandelen en met context teruggeven: `fmt.Errorf("load topic %d: %w", id, err)`.
- Geen `panic` buiten `main` en tests.
- Geen globale variabelen, behalve constanten en ingebakken bestanden (`embed.FS`).
  Afhankelijkheden zoals de database gaan via structs mee (`Server{store: ...}`).
- Geef `context.Context` door aan alles wat de database aanspreekt.
- SQL altijd met parameters (`?`), nooit met string-opbouw uit gebruikersinvoer.
- Code is altijd geformatteerd met `gofmt` en slaagt voor `go vet`.

### HTML, CSS en JavaScript

- De server rendert de pagina's met `html/template`. De app werkt zonder JavaScript;
  JavaScript maakt het alleen prettiger (live zoeken, alles selecteren).
- Geen frameworks en geen buildstap: gewone CSS en gewone JavaScript-modules.
- **De layout moet later makkelijk te veranderen zijn.** Daarom:
  - Alle vormgeving staat in `internal/web/static/css/`, nooit inline in templates.
  - Kleuren, lettertypen, afstanden en breedtes zijn CSS-variabelen in `:root`.
  - Templates bevatten structuur en betekenis (semantische HTML), geen opmaak.
  - Herbruikbare stukken (notitielijst, onderwerpboom, kruimelpad) zijn aparte
    partial templates.
- Toegankelijk: echte `<button>`s en `<a>`s, labels bij elk invoerveld, zichtbare
  focus, werkt met het toetsenbord.
- Werkt op een telefoon (vanaf 360 px breed) en in licht en donker thema.

### Beveiliging

- Markdown wordt gerenderd zonder ruwe HTML (goldmark zonder `WithUnsafe`).
- Inloggen met één wachtwoord uit een omgevingsvariabele; sessies in de database,
  cookie met `HttpOnly`, `Secure` (achter HTTPS) en `SameSite=Lax`.
- Elk `POST`-verzoek controleert de `Origin`-header tegen CSRF.
- Geüploade importbestanden worden alleen-lezen geopend en daarna verwijderd.

## Projectindeling

```
cmd/notities/          main.go: configuratie lezen, server starten
internal/store/        database, migraties, onderwerpen, notities, zoeken
internal/store/migrations/   genummerde .sql-bestanden (0001_init.sql, ...)
internal/memos/        import uit een Memos-database
internal/markdown/     Markdown naar HTML, titel afleiden, wiki-links, taken, kleuren in code
internal/due/          de datum van een taak: "@15 maart" lezen, vastzetten en tonen
internal/export/       export van alle notities als zip met .md-bestanden en bijlagen
internal/backup/       dagelijkse kopie van de database, opruimen van ongebruikte bestanden
internal/fail2ban/     dagelijkse samenvatting van de bans van Fail2Ban (alleen-lezen)
internal/photos/       Synology Photos (alleen-lezen): mappen, opnamedatum, lijst met datums
internal/files/        opslag van bijlagen, genoemd naar hun SHA-256
internal/gpx/          routes uit gpx-bestanden lezen, meten en tekenen
internal/tiles/        stukjes kaart van OpenStreetMap ophalen en bewaren
internal/filetext/     tekst uit bijlagen halen (pdf, docx, odt, tekst), om in te zoeken
internal/diff/         regel-voor-regel vergelijken van versies
internal/web/          HTTP-server, handlers, sessies
internal/web/templates/      layout, pagina's en partials
internal/web/static/   css/, js/, fonts/ (Instrument Sans; Bricolage Grotesque
                       en Newsreader voor de stijl Veldgids; alle OFL),
                       icons/ (app-iconen), offline.html
scripts/rebuild.sh     wekelijks opnieuw bouwen met --pull (DSM-taakplanner)
Dockerfile
compose.yaml
```

## Commando's

```sh
go run ./cmd/notities          # lokaal starten op http://localhost:8080
go test ./...                  # alle tests
go vet ./...                   # statische controle
gofmt -l .                     # moet niets tonen
golangci-lint run              # o.a. funlen: functies max. 20 regels
docker compose up --build      # draaien zoals in productie
```

Omgevingsvariabelen staan beschreven in [SPEC.md](SPEC.md#configuratie).

## Testen

- Elke functie in `internal/store` en `internal/memos` heeft tests, tegen een tijdelijke
  SQLite-database (`t.TempDir()`).
- Gebruik table-driven tests waar meerdere gevallen hetzelfde patroon volgen.
- Handlers testen met `net/http/httptest`.
- Voor de Memos-import is er een klein test-databasebestand in `internal/memos/testdata/`.
- Een wijziging is pas klaar als `go test ./...`, `go vet ./...` en `gofmt -l .` slagen.

## Werkwijze

- Lees `SPEC.md` voordat je aan een functie begint, en werk de spec bij als een
  beslissing verandert. Leg nieuwe beslissingen vast onder "Beslissingen".
- Werk in kleine stappen die elk op zichzelf werken en getest zijn.
- Commit en push alleen als de gebruiker daarom vraagt, op een eigen branch.
- Databasewijzigingen gaan altijd via een nieuw migratiebestand; bestaande
  migraties pas je nooit aan.
