# prpost

Tell your team about a PR in one line, and let the emoji keep up on its own.

```text
:large_green_circle: PR Retry failed webhooks with backoff
:large_purple_circle: PR Drop the legacy export endpoint     <- merged, so `prpost sync` swapped the emoji
```

## Why

Posting a PR in the channel where people care about it works better than hoping they read GitHub notifications. A short line with a link and a reason gets reviews, and an emoji that flips when the PR merges or closes tells everyone where things stand without anyone asking. Doing that by hand gets old fast: you copy the link, write the line, pick the channel, then come back days later to edit the emoji.

prpost does the boring parts. It finds your PRs, asks where the post should go and what it should say, and later swaps the emoji once each PR merges or closes. Several PRs go in one message, so people get one notification instead of five.

It never talks to Slack directly. It sends JSON to a [Zapier](https://zapier.com) webhook, and your Zap posts and edits through your own Slack connection, so there's no Slack app for your workspace admins to approve.

```mermaid
flowchart LR
  cli["prpost"] -- "post / update JSON" --> zap["Your Zap"] -- "as you" --> slack["Slack"]
  cli -. "PR state" .-> gh["gh CLI"]
```

## Quick start

You need Go, the [gh CLI](https://cli.github.com) logged in, and a Zapier plan with Paths and Webhooks (Professional or above).

1. **Install.**

   ```sh
   go install github.com/Broderick-Westrope/prpost/cmd/prpost@latest
   ```

2. **Build the Zap** with [`zapier/README.md`](zapier/README.md). It walks through every step, and has a prompt for Zapier's Copilot if you'd rather it did the clicking.

3. **Store the Zap's webhook URL** in your keychain. Anyone with the URL can post as you, so keep it out of files.

   ```sh
   security add-generic-password -s prpost -a hook -w '<webhook url>'
   ```

4. **Post.** On a branch with a PR, run `prpost`. Anywhere else, it lists your open PRs to pick from, with the current repo's first. Press tab to also show ones that merged or closed in the last few days.

5. **Keep the emoji current** with `prpost sync`, or have a launchd agent run it every 15 minutes with `prpost install`.

## Usage

```sh
prpost                    # this branch's PR, or pick from your recent ones
prpost <pr> <pr> ...      # several PRs in one message
prpost sync               # swap the emoji on PRs that merged or closed
prpost install            # sync in the background on macOS; prpost uninstall undoes it
prpost --dry-run          # show what would be sent
```

With several PRs, prpost asks whether they're **one goal** (a heading, then a line naming each repo) or **a batch** of unrelated changes (a description per PR).

## Config

Optional, in `~/.config/prpost/config.json`:

```json
{
  "channels": [{"name": "my-team", "id": "C0123456789"}],
  "emoji": {"open": "eyes", "merged": "tada", "closed": "wastebasket"},
  "accounts": ["work-login", "personal-login"]
}
```

- `channels` are the favourites in the channel picker. You can always paste a thread link or another channel ID instead.
- `emoji` defaults to `large_green_circle`, `large_purple_circle` and `red_circle`, which every workspace has.
- `accounts` is for people with more than one gh login. The PR list searches each one, passing it as `GH_ACCOUNT`, so it only helps if your gh setup reads that variable.
