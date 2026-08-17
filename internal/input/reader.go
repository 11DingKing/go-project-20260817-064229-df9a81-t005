package input

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"

	"github.com/oem-battery/capcheck/internal/config"
	"github.com/oem-battery/capcheck/internal/model"
)

// Loader reads supplier files concurrently and parses them into submissions.
type Loader struct {
	files    []string
	aliasMap *model.AliasMap
}

// NewLoader creates a Loader from a validated configuration.
func NewLoader(cfg *config.Config) *Loader {
	if cfg == nil {
		return &Loader{}
	}
	return &Loader{files: cfg.ResolvedSupplierFiles(), aliasMap: cfg.AliasMap()}
}

// LoadResult holds the outcome of loading all supplier files.
type LoadResult struct {
	Submissions []model.Submission
	Skipped     []string
	Issues      []model.Issue
}

// Load reads every configured supplier file. Missing or unreadable files are
// skipped and recorded in Skipped without aborting the run. The context is
// respected: a cancelled context causes not-yet-started files to be skipped
// with reason "cancelled".
func (l *Loader) Load(ctx context.Context) LoadResult {
	files := l.files
	results := make([]fileResult, len(files))
	var wg sync.WaitGroup
	sem := make(chan struct{}, max(1, runtime.NumCPU()))
	for i, f := range files {
		wg.Add(1)
		go func(i int, f string) {
			defer wg.Done()
			results[i] = l.loadOne(ctx, sem, f)
		}(i, f)
	}
	wg.Wait()

	var out LoadResult
	for _, r := range results {
		if r.skipped {
			out.Skipped = append(out.Skipped, fmt.Sprintf("%s (%s)", r.path, r.reason))
			out.Issues = append(out.Issues, r.issues...)
			continue
		}
		out.Submissions = append(out.Submissions, r.subs...)
		out.Issues = append(out.Issues, r.issues...)
	}
	out.Issues = append(out.Issues, detectAliasInconsistency(out.Submissions, l.aliasMap)...)
	sortIssues(out.Issues)
	return out
}

type fileResult struct {
	path    string
	subs    []model.Submission
	issues  []model.Issue
	skipped bool
	reason  string
}

func (l *Loader) loadOne(ctx context.Context, sem chan struct{}, f string) fileResult {
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return fileResult{path: f, skipped: true, reason: "cancelled"}
	}
	if err := ctx.Err(); err != nil {
		return fileResult{path: f, skipped: true, reason: "cancelled"}
	}
	content, err := os.ReadFile(f)
	if err != nil {
		if os.IsNotExist(err) {
			return fileResult{path: f, skipped: true, reason: "not found"}
		}
		return fileResult{path: f, skipped: true, reason: err.Error()}
	}
	if len(bytes.TrimSpace(content)) == 0 {
		return fileResult{path: f, issues: []model.Issue{{Type: model.IssueEmptyFile, File: f, Detail: "file is empty"}}}
	}
	subs, issues, fileSkipped, reason := parseFile(f, content, l.aliasMap)
	return fileResult{path: f, subs: subs, issues: issues, skipped: fileSkipped, reason: reason}
}

// detectAliasInconsistency flags supplier name variants that normalize to the
// same form but are not reconciled by a single alias group, which would cause
// the same supplier to be counted under different canonical names.
func detectAliasInconsistency(subs []model.Submission, am *model.AliasMap) []model.Issue {
	groups := make(map[string][]string)
	seen := make(map[string]bool)
	for _, s := range subs {
		if seen[s.RawSupplier] {
			continue
		}
		seen[s.RawSupplier] = true
		norm := model.NormalizeName(s.RawSupplier)
		groups[norm] = append(groups[norm], s.RawSupplier)
	}
	var issues []model.Issue
	for norm, names := range groups {
		if len(names) < 2 {
			continue
		}
		canonicals := make(map[string]bool)
		for _, n := range names {
			canonicals[am.Resolve(n)] = true
		}
		if len(canonicals) > 1 {
			issues = append(issues, model.Issue{
				Type:   model.IssueAliasInconsistency,
				Detail: fmt.Sprintf("supplier name variants %v normalize to %q but are not reconciled by supplier_aliases", names, norm),
			})
		}
	}
	return issues
}

func sortIssues(issues []model.Issue) {
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Type != issues[j].Type {
			return issues[i].Type < issues[j].Type
		}
		if issues[i].File != issues[j].File {
			return issues[i].File < issues[j].File
		}
		if issues[i].Line != issues[j].Line {
			return issues[i].Line < issues[j].Line
		}
		return issues[i].Detail < issues[j].Detail
	})
}
