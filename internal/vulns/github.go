package vulns

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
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
// "zmeel/move/pyproject.toml": a repository and a path in it.
type Source struct {
	Repo string // "owner/name"
	Path string
}

// App is the name of the app in the report: the name of the repository.
func (s Source) App() string {
	return path.Base(s.Repo)
}

func (s Source) String() string {
	return s.Repo + "/" + s.Path
}

// ParseSources reads a comma-separated list such as
// "zmeel/move/pyproject.toml,zmeel/stap/package-lock.json".
func ParseSources(list string) ([]Source, error) {
	var sources []Source
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "/", 3)
		if len(parts) < 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			return nil, fmt.Errorf("%q is not owner/repository/path", item)
		}
		sources = append(sources, Source{Repo: parts[0] + "/" + parts[1], Path: parts[2]})
	}
	return sources, nil
}

// Fetch returns the contents of a file on the default branch.
func (g GitHub) Fetch(ctx context.Context, s Source) ([]byte, error) {
	address := g.BaseURL + "/repos/" + s.Repo + "/contents/" + s.Path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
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
	if err := githubError(resp.StatusCode); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxResponse))
}

// githubError explains a failed answer in Dutch, for the report.
func githubError(status int) error {
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return errors.New("het GitHub-token is ongeldig of verlopen (NOTITIES_GITHUB_TOKEN)")
	case http.StatusNotFound:
		return errors.New("niet gevonden: bestaat het bestand, en mag het GitHub-token deze repository lezen?")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return errors.New("GitHub weigert het verzoek (geen rechten of te veel verzoeken)")
	}
	return fmt.Errorf("GitHub antwoordde %d", status)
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
