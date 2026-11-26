package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"

	"github.com/Broderick-Westrope/prpost/internal/gh"
	"github.com/Broderick-Westrope/prpost/internal/post"
	"github.com/Broderick-Westrope/prpost/internal/zap"
)

const (
	destThread   = "thread"
	destOther    = "other"
	recentDays   = 3
	pickerHeight = 16
)

func main() {
	dryRun := &cli.BoolFlag{Name: "dry-run", Usage: "print what would be sent to the hook instead of sending it"}
	cmd := &cli.Command{
		Name:      "prpost",
		Usage:     "post PRs to Slack and keep their emoji current",
		ArgsUsage: "[PR url, number or branch]...",
		Flags:     []cli.Flag{dryRun},
		Action:    runPost,
		Commands: []*cli.Command{
			{
				Name:   "sync",
				Usage:  "swap the emoji on posted PRs that have merged or closed",
				Flags:  []cli.Flag{dryRun},
				Action: runSync,
			},
			{
				Name:  "install",
				Usage: "run sync in the background with a launchd agent (macOS)",
				Flags: []cli.Flag{&cli.DurationFlag{
					Name:  "every",
					Value: 15 * time.Minute,
					Usage: "how often to sync",
				}},
				Action: runInstall,
			},
			{
				Name:   "uninstall",
				Usage:  "stop and remove the launchd agent",
				Action: runUninstall,
			},
		},
	}
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "prpost:", err)
		os.Exit(1)
	}
}

func runPost(ctx context.Context, cmd *cli.Command) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	prs, err := choosePRs(ctx, cfg, cmd.Args().Slice())
	if err != nil {
		return err
	}

	target, err := askTarget(cfg)
	if err != nil {
		return err
	}
	heading, lines, err := askText(prs)
	if err != nil {
		return err
	}
	text := post.Text(heading, lines, cfg.Emoji)

	send := true
	if err := huh.NewConfirm().
		Title("Send this?").
		Description(text).
		Value(&send).
		Run(); err != nil {
		return err
	}
	if !send {
		return nil
	}

	client, err := hookClient(cmd.Bool("dry-run"))
	if err != nil {
		return err
	}
	if client == nil {
		return printPayload(os.Stdout, "post", zap.Post{Channel: target.Channel, ThreadTS: target.ThreadTS, Text: text})
	}
	if err := client.Post(ctx, zap.Post{Channel: target.Channel, ThreadTS: target.ThreadTS, Text: text}); err != nil {
		return err
	}

	log, err := post.OpenLog(logPath())
	if err != nil {
		return err
	}
	for _, line := range lines {
		log.Add(post.Entry{
			URL:      line.URL,
			Channel:  target.Channel,
			ThreadTS: target.ThreadTS,
			State:    line.State,
			PostedAt: time.Now(),
		})
	}
	return log.Save()
}

// choosePRs uses the PRs named on the command line, else the current
// branch's PR, else asks which of the recent PRs to post.
func choosePRs(ctx context.Context, cfg config, refs []string) ([]gh.PR, error) {
	if len(refs) == 0 {
		pr, viewErr := gh.View(ctx, "")
		if viewErr == nil {
			return []gh.PR{pr}, nil
		}
		prs, err := pickRecent(ctx, cfg)
		if errors.Is(err, huh.ErrUserAborted) {
			return nil, err
		}
		if err != nil {
			return nil, errors.Join(viewErr, err)
		}
		return prs, nil
	}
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

func pickRecent(ctx context.Context, cfg config) ([]gh.PR, error) {
	accounts := cfg.Accounts
	if len(accounts) == 0 {
		accounts = []string{""}
	}
	mergedSince := time.Now().AddDate(0, 0, -recentDays)
	var found []gh.PR
	var searchErr error
	seen := map[string]struct{}{}
	for _, account := range accounts {
		prs, err := gh.Recent(ctx, account, mergedSince)
		if err != nil {
			searchErr = errors.Join(searchErr, err)
			continue
		}
		for _, pr := range prs {
			if _, dup := seen[pr.URL]; !dup {
				seen[pr.URL] = struct{}{}
				found = append(found, pr)
			}
		}
	}
	if len(found) == 0 {
		if searchErr != nil {
			return nil, searchErr
		}
		return nil, fmt.Errorf("no open PRs or PRs merged in the last %d days; pass a PR URL", recentDays)
	}
	if searchErr != nil {
		fmt.Fprintln(os.Stderr, "prpost: some accounts were skipped:", searchErr)
	}

	repo := currentRepo(ctx)
	slices.SortStableFunc(found, func(a, b gh.PR) int {
		if rank := boolRank(b.Repo == repo) - boolRank(a.Repo == repo); rank != 0 {
			return rank
		}
		return b.UpdatedAt.Compare(a.UpdatedAt)
	})

	posted := map[string]struct{}{}
	if log, err := post.OpenLog(logPath()); err == nil {
		for _, entry := range log.Entries {
			posted[entry.URL] = struct{}{}
		}
	}

	options := make([]huh.Option[int], len(found))
	for i, pr := range found {
		label := fmt.Sprintf("%-40s %-6s %s", pr.Repo+"#"+path.Base(pr.URL), strings.ToLower(string(pr.State)), pr.Title)
		if _, done := posted[pr.URL]; done {
			label += "  (posted)"
		}
		options[i] = huh.NewOption(label, i)
	}
	var picked []int
	err := huh.NewMultiSelect[int]().
		Title("Which PRs?").
		Description("Open, or merged in the last " + strconv.Itoa(recentDays) + " days. x to select, / to filter.").
		Options(options...).
		Height(pickerHeight).
		Value(&picked).
		Run()
	if err != nil {
		return nil, err
	}
	if len(picked) == 0 {
		return nil, errors.New("no PRs picked")
	}
	prs := make([]gh.PR, len(picked))
	for i, index := range picked {
		prs[i] = found[index]
	}
	return prs, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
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

func askTarget(cfg config) (post.Target, error) {
	options := make([]huh.Option[string], 0, len(cfg.Channels)+2)
	for _, channel := range cfg.Channels {
		options = append(options, huh.NewOption("#"+channel.Name, channel.ID))
	}
	options = append(options,
		huh.NewOption("Reply in a thread (paste a permalink)", destThread),
		huh.NewOption("Another channel (paste its ID)", destOther),
	)
	var dest string
	if err := huh.NewSelect[string]().Title("Where?").Options(options...).Value(&dest).Run(); err != nil {
		return post.Target{}, err
	}

	switch dest {
	case destThread:
		var permalink string
		err := huh.NewInput().
			Title("Thread permalink").
			Validate(func(s string) error { _, err := post.ParseThread(s); return err }).
			Value(&permalink).
			Run()
		if err != nil {
			return post.Target{}, err
		}
		return post.ParseThread(permalink)
	case destOther:
		var channel string
		err := huh.NewInput().
			Title("Channel ID").
			Validate(func(s string) error {
				if strings.TrimSpace(s) == "" {
					return errors.New("required")
				}
				return nil
			}).
			Value(&channel).
			Run()
		return post.Target{Channel: strings.TrimSpace(channel)}, err
	default:
		return post.Target{Channel: dest}, nil
	}
}

const (
	styleOneGoal = "goal"
	styleBatch   = "batch"
)

// askText asks for the post's wording. Several PRs are either one goal (a
// heading, then each line names its repo) or a batch of unrelated changes
// (each line describes its PR), posted together to send one notification.
func askText(prs []gh.PR) (string, []post.Line, error) {
	style := styleBatch
	if len(prs) > 1 {
		err := huh.NewSelect[string]().
			Title("How do these PRs fit together?").
			Options(
				huh.NewOption("One goal: a heading, then each line names its repo", styleOneGoal),
				huh.NewOption("A batch of unrelated changes: each line describes its PR", styleBatch),
			).
			Value(&style).
			Run()
		if err != nil {
			return "", nil, err
		}
	}

	var heading string
	lines := make([]post.Line, len(prs))
	fields := make([]huh.Field, 0, len(prs)+1)
	if style == styleOneGoal {
		fields = append(fields, huh.NewInput().Title("Heading").Description("What the PRs do together").Value(&heading))
	}
	for i, pr := range prs {
		summary, description := pr.Title, pr.URL
		if style == styleOneGoal && pr.Repo != "" {
			summary, description = path.Base(pr.Repo), pr.Title+"\n"+pr.URL
		}
		lines[i] = post.Line{URL: pr.URL, State: pr.State, Summary: summary}
		fields = append(fields, huh.NewInput().
			Title("Summary").
			Description(description).
			Value(&lines[i].Summary))
	}
	if err := huh.NewForm(huh.NewGroup(fields...)).Run(); err != nil {
		return "", nil, err
	}
	return heading, lines, nil
}

func runSync(ctx context.Context, cmd *cli.Command) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	client, err := hookClient(cmd.Bool("dry-run"))
	if err != nil {
		return err
	}
	log, err := post.OpenLog(logPath())
	if err != nil {
		return err
	}

	changed := map[string]post.State{}
	var syncErr error
	for i := range log.Entries {
		entry := &log.Entries[i]
		if entry.State != post.StateOpen {
			continue
		}
		state, seen := changed[entry.URL]
		if !seen {
			pr, err := gh.View(ctx, entry.URL)
			if err != nil {
				syncErr = errors.Join(syncErr, err)
				continue
			}
			if pr.State == post.StateOpen {
				continue
			}
			update := zap.Update{PRURL: entry.URL, Emoji: cfg.Emoji.For(pr.State)}
			if client == nil {
				if err := printPayload(os.Stdout, "update", update); err != nil {
					return err
				}
				continue
			}
			if err := client.Update(ctx, update); err != nil {
				syncErr = errors.Join(syncErr, err)
				continue
			}
			fmt.Printf("%s %s\n", strings.ToLower(string(pr.State)), entry.URL)
			state = pr.State
			changed[entry.URL] = state
		}
		entry.State = state
	}
	if err := log.Save(); err != nil {
		return errors.Join(syncErr, err)
	}
	return syncErr
}

// hookClient returns nil on a dry run. The hook URL lets anyone post as
// Brodie, so it comes from the environment or the keychain, never the config.
func hookClient(dryRun bool) (*zap.Client, error) {
	if dryRun {
		return nil, nil
	}
	if url := os.Getenv("PRPOST_HOOK_URL"); url != "" {
		return &zap.Client{URL: url}, nil
	}
	url, err := keychainHookURL()
	if err != nil {
		return nil, fmt.Errorf("%w; or set PRPOST_HOOK_URL", err)
	}
	return &zap.Client{URL: url}, nil
}

func keychainHookURL() (string, error) {
	out, err := exec.Command("security", "find-generic-password", "-s", "prpost", "-a", "hook", "-w").Output()
	if err != nil {
		return "", errors.New("no hook URL in the keychain: run `security add-generic-password -s prpost -a hook -w <url>`")
	}
	return strings.TrimSpace(string(out)), nil
}

func printPayload(w io.Writer, action string, payload any) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s payload: %w", action, err)
	}
	_, err = fmt.Fprintf(w, "dry run, would send %s:\n%s\n", action, data)
	return err
}
