# Setting up the Zap

prpost doesn't talk to Slack itself. It sends small JSON requests to a Zapier webhook, and this Zap turns them into Slack messages posted and edited as you. You build it once, and after that prpost handles everything.

## What you're building

The Zap catches two kinds of request and takes a different path for each:

| `action` | prpost sends it when | The Zap |
|---|---|---|
| `post` | you confirm a post | posts `text` to `channel`, inside the thread `thread_ts` if one was given |
| `update` | `prpost sync` sees a PR merge or close | finds your message linking `pr_url`, and swaps the emoji at the start of that PR's line for `emoji` |

```json
{"action": "post", "channel": "C0123456789", "thread_ts": "1700000000.123456", "text": ":large_green_circle: <https://github.com/you/repo/pull/1|PR> Retry failed webhooks"}
{"action": "update", "pr_url": "https://github.com/you/repo/pull/1", "emoji": "large_purple_circle"}
```

Why search for the message instead of remembering it? Zapier answers the webhook before the Zap runs, so prpost never finds out the ID of the message it posted. Searching Slack for the PR link finds it again, and only the line with that link changes, so posts with several PRs work too.

## Before you start

- A Zapier plan with Paths and Webhooks, which means Professional or above.
- Your Slack account connected to Zapier. The Zap must post **as you, not as a bot**, because Zapier can only edit messages that the connected user posted.

## Option 1: let Zapier Copilot build it

Start a new Zap, open Copilot, and paste this:

```text
Build one Zap that posts and edits my Slack messages about GitHub pull requests. A local CLI sends it JSON.

TRIGGER
Webhooks by Zapier > Catch Hook. Every request is a JSON body with an "action" field set to "post" or "update". No child key; use the top-level fields.

Example "post" payload:
{"action":"post","channel":"C0123456789","thread_ts":"1700000000.123456","text":":large_green_circle: <https://github.com/you/repo/pull/1|PR> Retry failed webhooks"}
"thread_ts" is optional: when it's missing or empty, post to the channel itself, not into a thread.

Example "update" payload:
{"action":"update","pr_url":"https://github.com/you/repo/pull/1","emoji":"large_purple_circle"}

Then add a Paths step with two paths.

PATH A, "Post": runs only when action exactly matches "post".
1. Slack > Send Channel Message.
   - Channel: the "channel" field from the trigger (a channel ID; use a custom value, not the dropdown).
   - Message Text: the "text" field.
   - Thread: the "thread_ts" field.
   - Send as a bot: No. It must post as me, the connected Slack user, because Path B can only edit messages I posted.
   - Auto-expand links: No. Link names to usernames: No.

PATH B, "Update": runs only when action exactly matches "update".
1. Slack > Find Message.
   - Search query: "<pr_url field>" from:me   (the PR URL in double quotes, then from:me)
   - Sort by: timestamp, newest first.
   - If nothing is found, stop this path rather than fail the Zap.
2. Code by Zapier > Run JavaScript.
   Input Data: text = the found message's text from step B1, pr_url = the "pr_url" field, emoji = the "emoji" field.
   Code:
   const lines = inputData.text.split("\n").map((line) =>
     line.includes(inputData.pr_url)
       ? line.replace(/^:[a-z0-9_+-]+:/, `:${inputData.emoji}:`)
       : line,
   );
   output = { text: lines.join("\n") };
3. Slack > Edit Message.
   - Channel: the found message's channel ID from step B1.
   - Message timestamp: the found message's ts from step B1.
   - Text: "text" from the code step.

Use my personal Slack connection for all three Slack steps. Don't add other steps or filters, and don't reformat the text.
```

Copilot will stop and ask for sample data from the webhook. Jump to [Test it](#test-it), send the samples, then let it finish.

## Option 2: build it by hand

1. **Trigger: Webhooks by Zapier, Catch Hook.** Leave "Pick off a child key" empty. Copy the webhook URL it gives you.
2. **Paths.** Add two paths. Give Path A the rule `action` exactly matches `post`, and Path B `action` exactly matches `update`.
3. **Path A: Slack, Send Channel Message.**
   - Channel: choose a custom value and map `channel`.
   - Message Text: `text`.
   - Thread: `thread_ts`.
   - Send as a bot: **No**.
   - Auto-expand links: No.
4. **Path B, step 1: Slack, Find Message.** Set the search query to `"` + `pr_url` + `" from:me`, sorted newest first. Tick the option to continue (or stop quietly) when nothing is found, so a deleted message doesn't fail the Zap.
5. **Path B, step 2: Code by Zapier, Run JavaScript.** Add three input fields: `text` (the found message's text), `pr_url` and `emoji` (both from the trigger). Paste the code from [`update-emoji.js`](update-emoji.js).
6. **Path B, step 3: Slack, Edit Message.** Map the found message's channel and timestamp from step 1, and the code step's `text` as the new text.

## Test it

While the Zap is a draft, Zapier only records what reaches the webhook as samples, and nothing reaches Slack. Messages appear when you press **Test step** on a Slack step, so point the tests at a DM with yourself. To get its ID, open the DM, click your name at the top, and copy the ID at the bottom of the popup (it starts with `D`).

1. **Store the webhook URL** for prpost:

   ```sh
   security add-generic-password -s prpost -a hook -w '<webhook url>'
   ```

2. **Send a `post` sample.** Run `prpost <any PR url>`, pick **Another channel**, paste your DM's ID, and confirm.
3. **Send an `update` sample** for the same PR:

   ```sh
   curl -X POST -H 'Content-Type: application/json' \
     -d '{"action":"update","pr_url":"<same PR url>","emoji":"large_purple_circle"}' \
     "$(security find-generic-password -s prpost -a hook -w)"
   ```

4. **Load the samples.** In the Catch Hook step, press **Test trigger**. Use the `post` sample for Path A and the `update` sample for Path B.
5. **Test Path A's Slack step.** The line should appear in your DM.
6. **Test Path B's steps in order.** Find Message should return the DM message, the code step should show the text with the new emoji, and Edit Message should change the message in your DM.
7. **Publish the Zap.** Then `prpost install` keeps the emoji up to date in the background.

## If something's off

- **Find Message returns nothing.** Slack search can be fussy about full URLs inside link markup. Change the query to just the `owner/repo/pull/123` part of `pr_url`, built with a Formatter step or typed into the query field around the mapped value.
- **Edit Message fails.** Check who posted the message. If it shows as an app or bot, set "Send as a bot" to No in Path A and post again, since Zapier can only edit your own messages.
- **A real post lands in the wrong place during testing.** Check which sample each path is testing with. A Slack step tests against real channels, so a sample built from an example payload posts to whatever channel that example names.
