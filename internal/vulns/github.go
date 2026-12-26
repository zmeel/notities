package vulns

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// GitHubURL is the address of the GitHub API.
const GitHubURL = "https://api.github.com"

// GitHub reads files from repositories, with a token for private ones.
type GitHub struct {
	HTTP    *http.Client
	BaseURL string // GitHubURL, or a test server
	Token   string // read access to the contents; empty for public repositories
}

// Source is a file with the dependencies of an app, such as
// "zmeel/move/requirements.lock@main": a repository, a path in it and
// optionally the branch the app runs from.
type Source struct {
	Repo string // "owner/name"
	Path string
	Ref  string // a branch, tag or commit; empty: the default branch on GitHub
}

// App is the name of the app in the report: the name of the repository.
func (s Source) App() string {
	return path.Base(s.Repo)
}

func (s Source) String() string {
	if s.Ref != "" {
		return s.Repo + "/" + s.Path + "@" + s.Ref
	}
	return s.Repo + "/" + s.Path
}

// sourceList writes sources the way ParseSources reads them.
func sourceList(sources []Source) string {
	items := make([]string, len(sources))
	for i, source := range sources {
		items[i] = source.String()
	}
	return strings.Join(items, ",")
}

// ParseSources reads a comma-separated list such as
// "zmeel/move/requirements.lock@main,zmeel/stap/package-lock.json".
func ParseSources(list string) ([]Source, error) {
	var sources []Source
	for _, item := range strings.Split(list, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		source, err := parseSource(item)
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// parseSource reads "owner/repository/path", with "@branch" at the end when
// the app does not run from the default branch.
func parseSource(item string) (Source, error) {
	location, ref := item, ""
	if at := strings.LastIndex(item, "@"); at > 0 {
		location, ref = item[:at], item[at+1:]
	}
	parts := strings.SplitN(location, "/", 3)
	if len(parts) < 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" || strings.HasSuffix(item, "@") {
		return Source{}, fmt.Errorf("%q is not owner/repository/path or owner/repository/path@branch", item)
	}
	return Source{Repo: parts[0] + "/" + parts[1], Path: parts[2], Ref: ref}, nil
}

// contentsURL is the GitHub address of the file; without a ref GitHub
// reads the repository's default branch.
func (g GitHub) contentsURL(s Source) string {
	address := g.BaseURL + "/repos/" + s.Repo + "/contents/" + s.Path
	if s.Ref != "" {
		address += "?ref=" + url.QueryEscape(s.Ref)
	}
	return address
}

// Fetch returns the contents of a file on its branch.
func (g GitHub) Fetch(ctx context.Context, s Source) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.contentsURL(s), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	if g.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s lezen van GitHub: %w", s, err)
	}
	defer resp.Body.Close()
	if err := githubError(resp.StatusCode, g.Token != ""); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxResponse))
}

// githubError explains a failed answer in Dutch, for the report.
// withToken says whether a token was sent: without one only public
// repositories can be read, with a lower limit on requests.
func githubError(status int, withToken bool) error {
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return errors.New("het GitHub-token is ongeldig of verlopen (NOTITIES_GITHUB_TOKEN)")
	case http.StatusNotFound:
		return notFoundError(withToken)
	case http.StatusForbidden, http.StatusTooManyRequests:
		return refusedError(withToken)
	}
	return fmt.Errorf("GitHub antwoordde %d", status)
}

// notFoundError explains a 404: a wrong path or branch, or a private repository.
func notFoundError(withToken bool) error {
	const where = "niet gevonden: staat het bestand op die branch (zonder @branch: de standaardbranch op GitHub)"
	if withToken {
		return errors.New(where + ", en mag het GitHub-token deze repository lezen?")
	}
	return errors.New(where + ", en is de repository openbaar?")
}

// refusedError explains a 403 or 429, which is mostly the rate limit.
func refusedError(withToken bool) error {
	if withToken {
		return errors.New("GitHub weigert het verzoek (geen rechten of te veel verzoeken)")
	}
	return errors.New("GitHub weigert het verzoek, waarschijnlijk te veel verzoeken: " +
		"zonder token zijn dat er 60 per uur. Morgen wordt het opnieuw geprobeerd")
}

// ReadPackages reads the dependencies from a file, by its name.
func ReadPackages(s Source, data []byte) (AppPackages, error) {
	file := path.Base(s.Path)
	if strings.HasPrefix(file, "requirements") && (strings.HasSuffix(file, ".lock") || strings.HasSuffix(file, ".txt")) {
		return RequirementsPackages(s.App(), file, data), nil
	}
	switch file {
	case "pyproject.toml":
		return PyprojectPackages(s.App(), data), nil
	case "package-lock.json":
		return PackageLockPackages(s.App(), data)
	case "go.mod":
		return GoModPackages(s.App(), data), nil
	}
	return AppPackages{}, fmt.Errorf("onbekend bestand %s: gebruik requirements.lock, pyproject.toml, package-lock.json of go.mod", file)
}
