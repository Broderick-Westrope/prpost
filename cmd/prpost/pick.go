package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/huh/v2/spinner"

	"github.com/Broderick-Westrope/prpost/internal/gh"
	"github.com/Broderick-Westrope/prpost/internal/post"
)

const (
	endedDays    = 3
	pickerHeight = 16
)

// choosePRs uses the PRs named on the command line, else the current
// branch's PR, else asks which of the recent PRs to post. The branch lookup
// and the search run at once, so a miss on the branch costs no extra time.
func choosePRs(ctx context.Context, cfg config, refs []string) ([]gh.PR, error) {
	if len(refs) > 0 {
		prs := make([]gh.PR, 0, len(refs))
		for _, ref := range refs {
			pr, err := gh.View(ctx, ref)
			if err != nil {
				return nil, err
			}
			prs = append(prs, pr)
		}
		return prs, nil
	}

	var (
		branchPR  gh.PR
		branchErr error
		recent    []gh.PR
		searchErr error
	)
	err := spinner.New().
		Title("Finding your PRs...").
		Context(ctx).
		ActionWithErr(func(ctx context.Context) error {
			searchCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			searched := make(chan struct{})
			go func() {
				defer close(searched)
				recent, searchErr = searchAccounts(searchCtx, cfg.Accounts)
			}()
			if branchPR, branchErr = gh.View(ctx, ""); branchErr == nil {
				return nil
			}
			<-searched
			return nil
		}).
		Run()
	if err != nil {
		return nil, err
	}
	if branchErr == nil {
		return []gh.PR{branchPR}, nil
	}
	if len(recent) == 0 {
		if searchErr != nil {
			return nil, errors.Join(branchErr, searchErr)
		}
		return nil, errors.New("no recent PRs found; pass a PR URL")
	}
	if searchErr != nil {
		fmt.Fprintln(os.Stderr, "prpost: some accounts were skipped:", searchErr)
	}
	return pickRecent(ctx, recent)
}

// searchAccounts searches every account at once and merges the results,
// keeping the first copy of a PR that two accounts can both see.
func searchAccounts(ctx context.Context, accounts []string) ([]gh.PR, error) {
	if len(accounts) == 0 {
		accounts = []string{""}
	}
	endedSince := time.Now().AddDate(0, 0, -endedDays)
	results := make([][]gh.PR, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() { results[i], errs[i] = gh.Recent(ctx, account, endedSince) })
	}
	wg.Wait()

	var merged []gh.PR
	seen := map[string]struct{}{}
	for _, prs := range results {
		for _, pr := range prs {
			if _, dup := seen[pr.URL]; !dup {
				seen[pr.URL] = struct{}{}
				merged = append(merged, pr)
			}
		}
	}
	return merged, errors.Join(errs...)
}

// pickRecent shows open PRs, most relevant first: the current repo's, then
// ones not posted yet, then the most recently updated. Tab shows or hides
// the PRs that merged or closed in the last few days.
func pickRecent(ctx context.Context, prs []gh.PR) ([]gh.PR, error) {
	posted := map[string]struct{}{}
	if log, err := post.OpenLog(logPath()); err == nil {
		for _, entry := range log.Entries {
			posted[entry.URL] = struct{}{}
		}
	}
	isPosted := func(pr gh.PR) bool { _, ok := posted[pr.URL]; return ok }
	repo := currentRepo(ctx)
	slices.SortStableFunc(prs, func(a, b gh.PR) int {
		return cmp.Or(
			firstWhen(a.Repo == repo, b.Repo == repo),
			firstWhen(!isPosted(a), !isPosted(b)),
			b.UpdatedAt.Compare(a.UpdatedAt),
		)
	})

	isOpen := func(pr gh.PR) bool { return pr.State == post.StateOpen }
	showEnded := !slices.ContainsFunc(prs, isOpen)
	var picked []string
	for {
		visible := make(map[string]bool, len(prs))
		options := make([]huh.Option[string], 0, len(prs))
		for _, pr := range prs {
			if !showEnded && !isOpen(pr) {
				continue
			}
			visible[pr.URL] = true
			label := fmt.Sprintf("%-40s %-6s %s", pr.Repo+"#"+path.Base(pr.URL), strings.ToLower(string(pr.State)), pr.Title)
			if isPosted(pr) {
				label += "  (posted)"
			}
			options = append(options, huh.NewOption(label, pr.URL))
		}
		hint := fmt.Sprintf("x select · / filter · tab shows PRs merged or closed in the last %d days", endedDays)
		if showEnded {
			hint = "x select · / filter · tab hides merged and closed PRs"
		}

		var hidden []string
		for _, url := range picked {
			if !visible[url] {
				hidden = append(hidden, url)
			}
		}
		form := huh.NewForm(huh.NewGroup(huh.NewMultiSelect[string]().
			Title("Which PRs?").
			Description(hint).
			Options(options...).
			Height(pickerHeight).
			Value(&picked)))
		toggled, err := runWithTabToggle(form)
		if err != nil {
			return nil, err
		}
		picked = append(picked, hidden...)
		if toggled {
			showEnded = !showEnded
			continue
		}
		break
	}

	var chosen []gh.PR
	for _, pr := range prs {
		if slices.Contains(picked, pr.URL) {
			chosen = append(chosen, pr)
		}
	}
	if len(chosen) == 0 {
		return nil, errors.New("no PRs picked")
	}
	return chosen, nil
}

// firstWhen sorts a before b when only a meets the condition.
func firstWhen(a, b bool) int {
	switch {
	case a && !b:
		return -1
	case b && !a:
		return 1
	default:
		return 0
	}
}

// tabToggle runs a form but stops early when tab is pressed, which huh would
// otherwise treat as moving to the next field.
type tabToggle struct {
	form    *huh.Form
	toggled bool
}

func (t tabToggle) Init() tea.Cmd { return t.form.Init() }

func (t tabToggle) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "tab" {
		t.toggled = true
		return t, tea.Quit
	}
	updated, cmd := t.form.Update(msg)
	t.form = updated.(*huh.Form)
	return t, cmd
}

func (t tabToggle) View() tea.View {
	if t.toggled {
		return tea.NewView("")
	}
	return tea.NewView(t.form.View())
}

func runWithTabToggle(form *huh.Form) (toggled bool, err error) {
	form.SubmitCmd = tea.Quit
	form.CancelCmd = tea.Interrupt
	final, err := tea.NewProgram(tabToggle{form: form}).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return false, huh.ErrUserAborted
	}
	if err != nil {
		return false, fmt.Errorf("run PR picker: %w", err)
	}
	result := final.(tabToggle)
	if result.form.State == huh.StateAborted {
		return false, huh.ErrUserAborted
	}
	return result.toggled, nil
}

// currentRepo is the owner/name of the current directory's origin, or "".
func currentRepo(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "git", "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	remote := strings.TrimSuffix(strings.TrimSpace(string(out)), ".git")
	parts := strings.FieldsFunc(remote, func(r rune) bool { return r == '/' || r == ':' })
	if len(parts) < 2 {
		return ""
	}
	return parts[len(parts)-2] + "/" + parts[len(parts)-1]
}
