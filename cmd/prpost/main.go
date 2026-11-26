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
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"

	"github.com/Broderick-Westrope/prpost/internal/gh"
	"github.com/Broderick-Westrope/prpost/internal/post"
	"github.com/Broderick-Westrope/prpost/internal/zap"
)

const (
	destThread = "thread"
	destOther  = "other"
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
