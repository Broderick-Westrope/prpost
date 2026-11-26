# prpost

Posts PRs to Slack the way Brodie does by hand, then keeps their emoji current:

```
:large_green_circle: <https://github.com/o/r/pull/1|PR> why this PR matters
```

`prpost` posts, and `prpost sync` swaps the open emoji for the merged or closed one. Neither talks to Slack directly. Both POST JSON to a Zapier Catch Hook, and the Zap posts or edits through Brodie's own Slack connection. Using Zapier means no Slack app needs workspace approval.

## Use

```sh
go install ./cmd/prpost
prpost                      # the current branch's PR, else pick from your recent PRs
prpost <url|number> ...     # several PRs in one post, so people get one notification
prpost sync                 # update every logged PR that has merged or closed
prpost --dry-run            # print the hook payload instead of sending it
prpost install [--every 15m]  # run sync in the background (macOS launchd)
prpost uninstall
```

`install` writes a launchd agent to `~/Library/LaunchAgents/dev.broderick-westrope.prpost.sync.plist` and loads it. The agent runs `sync` at login and then every interval, and logs to `~/.local/state/prpost/sync.log`. It records the binary's path and your current `PATH` (so it finds `gh`), so run `install` again after moving the binary. The agent can't see `PRPOST_HOOK_URL`, so `install` requires the hook URL in the keychain.

With no PR named and none for the current branch (on `main`, say), prpost lists your open PRs and those merged in the last 3 days, across every repo. The current repo's PRs come first, and ones you've already posted are marked. `x` selects, `/` filters.

Several PRs go in one of two styles, chosen each time:

- **One goal**: a heading saying what they do together, then one line per PR naming its repo.
- **A batch** of unrelated changes: no heading, and each line describes its PR (starting from the title).

The channel picker offers your favourite channels, a thread (paste a message permalink), or any channel ID. Each summary starts as the PR title.

- **Config**: `~/.config/prpost/config.json`. `channels` are the picker's favourites. `emoji` is optional: any name left out falls back to `large_green_circle`, `large_purple_circle` and `red_circle`, which every workspace has.

  ```json
  {
    "channels": [{"name": "my-team", "id": "C0123456789"}],
    "emoji": {"open": "new-pull-request", "merged": "merged", "closed": "pr-closed"},
    "accounts": ["work-login", "personal-login"]
  }
  ```

  `accounts` is optional. The PR list searches once per account, passing it as `GH_ACCOUNT` for a gh wrapper that picks a token from it. Leave it out and gh uses its active account.

- **Hook URL**: `PRPOST_HOOK_URL`, or the keychain: `security add-generic-password -s prpost -a hook -w <url>`. Anyone holding the URL can post as you, so keep it out of the config.
- **Log of posted PRs**: `~/.local/state/prpost/log.json`. `sync` reads it.

## The Zap

One Catch Hook, then a Paths step on `action`:

- **`post`** `{channel, thread_ts, text}`: Slack **Send Channel Message**. Set the Thread TS to `thread_ts`, and post as the user, not the bot.
- **`update`** `{pr_url, emoji}`:
  1. Slack **Find Message**, query `<pr_url> from:me`.
  2. **Code by Zapier** with `zapier/update-emoji.js`, inputs `text` (the found message), `pr_url` and `emoji`.
  3. Slack **Edit Message** with the found message's channel and ts, and the code step's `text`.

The hook answers before the Zap runs, so prpost never learns a message's ts. That's why `update` searches for the message instead. Untested so far: whether Slack search matches a URL that sits inside `<url|PR>` link markup. If it doesn't, query the `owner/repo/pull/N` part instead.
