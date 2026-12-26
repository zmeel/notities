package web

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// Names of the settings in the database, and their defaults.
const (
	settingHomeLayout     = "home_layout"
	settingPreviewSeconds = "preview_seconds"

	defaultHomeLayout     = "today;topics,recent,about;pinned,tasks;security,image"
	defaultPreviewSeconds = 3
	maxPreviewSeconds     = 60
	homeRowCount          = 5 // rows offered on the settings page
)

// appSettings are the choices the user can make on the settings page.
type appSettings struct {
	Home           homeLayout
	PreviewSeconds int // 0 turns the automatic preview off
	Look           look
}

// defaultSettings returns the settings of a new installation.
func defaultSettings() appSettings {
	return appSettings{Home: parseHomeLayout(defaultHomeLayout), PreviewSeconds: defaultPreviewSeconds, Look: defaultLook()}
}

// homeBlock is a panel the home page can show. Wide panels get more room
// than the others in their row.
type homeBlock struct {
	ID, Name, About string
	Wide            bool
}

// homeBlocks lists every panel, in the order the settings page shows them.
func homeBlocks() []homeBlock {
	return []homeBlock{
		{"today", "Vandaag", "de afspraken van vandaag en morgen uit je kalender", true},
		{"topics", "Onderwerpen", "de hoofdonderwerpen, de grootste eerst", false},
		{"recent", "Recent gewijzigd", "de laatst gewijzigde notities", false},
		{"about", "Over je notities", "aantallen, taken, reservekopie en export", false},
		{"pinned", "Vastgemaakt", "de notities die je hebt vastgemaakt", true},
		{"tasks", "Openstaande taken", "de eerste drie open taken", true},
		{"security", "Beveiliging", "de notities met de tag #beveiliging", false},
		{"image", "Afbeeldingen", "elke dag andere afbeeldingen uit de bijlagen", false},
		{"featured", "Uitgelicht", "elke dag een vastgemaakte of langere notitie", true},
	}
}

// homeLayout holds the rows of the home page, each with the ids of its
// panels from left to right.
type homeLayout [][]string

// parseHomeLayout reads a layout like "topics,recent;current". Unknown and
// repeated ids and empty rows are left out.
func parseHomeLayout(text string) homeLayout {
	seen := map[string]bool{}
	var layout homeLayout
	for _, part := range strings.Split(text, ";") {
		var row []string
		for _, id := range strings.Split(part, ",") {
			id = renamedBlock(id)
			if isHomeBlock(id) && !seen[id] {
				seen[id] = true
				row = append(row, id)
			}
		}
		if len(row) > 0 {
			layout = append(layout, row)
		}
	}
	return layout
}

// renamedBlock keeps saved layouts working: "Actueel" became "Vastgemaakt"
// and "Wist je nog …" became "Beveiliging", in the same place on the page.
func renamedBlock(id string) string {
	switch id {
	case "current":
		return "pinned"
	case "forgotten":
		return "security"
	}
	return id
}

func isHomeBlock(id string) bool {
	return slices.ContainsFunc(homeBlocks(), func(b homeBlock) bool { return b.ID == id })
}

// String writes the layout in the form parseHomeLayout reads.
func (l homeLayout) String() string {
	rows := make([]string, len(l))
	for i, row := range l {
		rows[i] = strings.Join(row, ",")
	}
	return strings.Join(rows, ";")
}

// Has reports whether the home page shows the panel.
func (l homeLayout) Has(id string) bool {
	row, _ := l.position(id)
	return row > 0
}

// position returns the row of a panel and its place in that row, both
// counted from 1, or zeros when the panel is hidden.
func (l homeLayout) position(id string) (row, place int) {
	for i, ids := range l {
		if j := slices.Index(ids, id); j >= 0 {
			return i + 1, j + 1
		}
	}
	return 0, 0
}

// blocks returns the rows with the panels themselves instead of their ids.
func (l homeLayout) blocks() [][]homeBlock {
	rows := make([][]homeBlock, len(l))
	for i, ids := range l {
		for _, id := range ids {
			rows[i] = append(rows[i], blockByID(id))
		}
	}
	return rows
}

func blockByID(id string) homeBlock {
	blocks := homeBlocks()
	return blocks[slices.IndexFunc(blocks, func(b homeBlock) bool { return b.ID == id })]
}

// loadSettings reads the settings, using the default for each one that was
// never saved or cannot be read.
func (s *Server) loadSettings(ctx context.Context) (appSettings, error) {
	saved, err := s.store.Settings(ctx)
	if err != nil {
		return appSettings{}, err
	}
	settings := defaultSettings()
	settings.Look = lookFrom(func(key string) string { return saved[key] }, func(l lookSetting) string { return l.Key })
	if text, ok := saved[settingHomeLayout]; ok {
		settings.Home = parseHomeLayout(text)
	}
	if seconds, err := strconv.Atoi(saved[settingPreviewSeconds]); err == nil {
		settings.PreviewSeconds = seconds
	}
	return settings, nil
}

// saveSettings stores all settings.
func (s *Server) saveSettings(ctx context.Context, settings appSettings) error {
	values := settings.Look.saved()
	values[settingHomeLayout] = settings.Home.String()
	values[settingPreviewSeconds] = strconv.Itoa(settings.PreviewSeconds)
	return s.store.SaveSettings(ctx, values)
}
