package markdown

import "strings"

// language is what Highlight knows of a language.
type language struct {
	lineComments []string
	blockComment [2]string // open and close, or empty
	strings      []delimiter
	keywords     string // separated by spaces
	ignoreCase   bool   // keywords in any case, as in SQL
	keys         bool   // colour keys, as in YAML and JSON
	shellLike    bool   // "#" starts a comment only after a space, and a quote in a word is an apostrophe
	wordExtras   string // characters that are part of a word too, like "-" in "docker-compose"
}

// languageAliases are other names for the languages, as "alias=name".
const languageAliases = "golang=go bash=sh shell=sh zsh=sh py=python javascript=js ts=js typescript=js " +
	"yml=yaml sqlite=sql docker=dockerfile"

// isKeyword reports whether word is a keyword of the language.
func (l language) isKeyword(word string) bool {
	if l.ignoreCase {
		word = strings.ToLower(word)
	}
	return strings.Contains(" "+l.keywords+" ", " "+word+" ")
}

// languageNamed is the language with name, or an alias of it.
func languageNamed(name string) (language, bool) {
	for pair := range strings.FieldsSeq(languageAliases) {
		if alias, canonical, _ := strings.Cut(pair, "="); alias == name {
			name = canonical
		}
	}
	if lang, ok := programmingLanguage(name); ok {
		return lang, true
	}
	return dataLanguage(name)
}

// programmingLanguage is one of the languages that code is written in.
func programmingLanguage(name string) (language, bool) {
	switch name {
	case "go":
		return goLanguage(), true
	case "python":
		return pythonLanguage(), true
	case "js":
		return jsLanguage(), true
	case "sh":
		return shellLanguage(), true
	case "dockerfile":
		return dockerfileLanguage(), true
	}
	return language{}, false
}

// dataLanguage is one of the languages that data or settings are in.
func dataLanguage(name string) (language, bool) {
	switch name {
	case "json":
		return jsonLanguage(), true
	case "yaml":
		return yamlLanguage(), true
	case "sql":
		return sqlLanguage(), true
	}
	return language{}, false
}

// quotes are strings between double and single quotes, on one line.
func quotes(escapes bool) []delimiter {
	return []delimiter{{`"`, `"`, false, true}, {"'", "'", false, escapes}}
}
