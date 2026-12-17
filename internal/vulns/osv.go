package vulns

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// OSVURL is the address of the OSV.dev API.
const OSVURL = "https://api.osv.dev"

// batchSize is the most packages OSV.dev answers in one request.
const batchSize = 1000

// maxResponse limits what we read of one answer.
const maxResponse = 16 << 20

// OSV asks OSV.dev which known vulnerabilities affect packages.
type OSV struct {
	HTTP    *http.Client
	BaseURL string // OSVURL, or a test server
}

type osvQuery struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Version string `json:"version"`
}

type osvBatchAnswer struct {
	Results []struct {
		Vulns []struct {
			ID string `json:"id"`
		} `json:"vulns"`
	} `json:"results"`
}

// Find returns the known vulnerabilities of the packages, with their
// details. A problem known under several ids is reported once.
func (o OSV) Find(ctx context.Context, packages []Package) ([]Finding, error) {
	ids, err := o.vulnerabilityIDs(ctx, packages)
	if err != nil {
		return nil, err
	}
	details := map[string]osvVulnerability{}
	var findings []Finding
	for i, pkgIDs := range ids {
		for _, id := range pkgIDs {
			if _, ok := details[id]; !ok {
				if details[id], err = o.vulnerability(ctx, id); err != nil {
					return nil, err
				}
			}
			findings = append(findings, details[id].finding(packages[i]))
		}
	}
	return dropAliases(findings), nil
}

// vulnerabilityIDs returns for each package the ids of its vulnerabilities.
func (o OSV) vulnerabilityIDs(ctx context.Context, packages []Package) ([][]string, error) {
	ids := make([][]string, 0, len(packages))
	for start := 0; start < len(packages); start += batchSize {
		batch, err := o.queryBatch(ctx, packages[start:min(start+batchSize, len(packages))])
		if err != nil {
			return nil, err
		}
		ids = append(ids, batch...)
	}
	return ids, nil
}

func (o OSV) queryBatch(ctx context.Context, packages []Package) ([][]string, error) {
	queries := make([]osvQuery, len(packages))
	for i, p := range packages {
		queries[i].Package.Name, queries[i].Package.Ecosystem, queries[i].Version = p.Name, p.Ecosystem, p.Version
	}
	var answer osvBatchAnswer
	if err := o.post(ctx, "/v1/querybatch", map[string]any{"queries": queries}, &answer); err != nil {
		return nil, err
	}
	if len(answer.Results) != len(packages) {
		return nil, fmt.Errorf("osv.dev answered %d results for %d packages", len(answer.Results), len(packages))
	}
	ids := make([][]string, len(packages))
	for i, result := range answer.Results {
		for _, vuln := range result.Vulns {
			ids[i] = append(ids[i], vuln.ID)
		}
	}
	return ids, nil
}

func (o OSV) vulnerability(ctx context.Context, id string) (osvVulnerability, error) {
	var vuln osvVulnerability
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.BaseURL+"/v1/vulns/"+url.PathEscape(id), nil)
	if err != nil {
		return vuln, err
	}
	return vuln, o.do(req, &vuln)
}

func (o OSV) post(ctx context.Context, path string, body, answer any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return o.do(req, answer)
}

// do sends a request and reads the JSON answer.
func (o OSV) do(req *http.Request, answer any) error {
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("ask osv.dev: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ask osv.dev %s: %s", req.URL.Path, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(answer); err != nil {
		return fmt.Errorf("read answer of osv.dev %s: %w", req.URL.Path, err)
	}
	return nil
}
