# qworkflows

A local dashboard for the Claude Code and agy (Antigravity CLI) agents on your machine. It shows which leads and subagents run, what they work on, their live conversation, and how many tokens they use. You can also start a lead from the browser and approve each of its writes.

qworkflows reads the transcripts that Claude Code and agy already write. It sends them nowhere.

## Pages

| Page | What it is for |
| --- | --- |
| Overview | Agents at work, the usage and cost report of today, 7 or 30 days with a daily budget, and the companion |
| Workspace | Running agents, a delegation graph, recent activity and a 3D companion that says what needs you. Terminal opens the conversation of an agent beside them |
| Chat | Opens in Workspace. Start a lead in an allowed project, talk to it, allow or deny its actions |
| History | All known agents, with search and filters |
| Usage | Daily tokens and estimated cost; pick a day to see its models and most expensive runs |

Costs are estimates at the API list price. On a claude.ai plan you do not pay these amounts.

## Companion

The 3D companion is served by qworkflows itself and makes no external requests. It stops when it is paused, hidden or off screen, follows the reduced motion setting of your system, and shows a picture when WebGL is not available.

To use your own character, set `QW_COMPANION_VRM` to the absolute path of a VRM 1.0 file of up to 100 MB and restart; use only files whose licence allows your use. The file stays where it is, is served to signed-in users only, and a credit line shows under the card when the file asks for one. To replace the bundled character in your own build, replace `internal/platform/web/assets/static/models/companion.vrm` with another VRM file, ideally under 3 MB, and run `make build`. The source and licence of the included model are in `COMPANION-LICENSE` in the same folder.

## Install

You need Go 1.27.5 or newer, and the `claude` command for Chat. macOS and Linux are supported.

```sh
git clone https://github.com/dinhson22121/qworkflows.git
cd qworkflows
make build
./bin/qworkflows init
```

`init` creates `~/.qworkflows/env` with a new session secret. Then:

1. In the [Google Cloud console](https://console.cloud.google.com/apis/credentials), create an OAuth client of type "Web application" with the redirect URI `http://127.0.0.1:8090/auth/google/callback`.
2. Put its ID and secret in `~/.qworkflows/env` as `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`.
3. Set `QW_ALLOWED_EMAILS` to the Google accounts that may sign in.
4. Run `./bin/qworkflows` and open http://127.0.0.1:8090.

## Settings

Environment variables win over the settings file. The settings file is `.env` in the current folder if there is one, otherwise `~/.qworkflows/env`; a `.env` is used only when it is your own regular file with mode 600, and otherwise the app stops and names it, so a cloned repository's `.env` is never used.

| Setting | Meaning | Default |
| --- | --- | --- |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | Google OAuth client | required |
| `QW_ALLOWED_EMAILS` | Accounts that may sign in, separated by commas | required |
| `QW_SESSION_SECRET` | Signs the session cookies, at least 32 bytes | required, set by `init` |
| `QW_ADDR` | Listen address | `127.0.0.1:8090` |
| `QW_BASE_URL` | Address in the browser. Must be https unless it is a loopback address | from `QW_ADDR` |
| `QW_LEAD_PROJECTS` | Folders where Chat may start a lead, separated by commas | none |
| `QW_CLAUDE_BIN` | Path of the `claude` command | `claude` |
| `QW_TRANSCRIPTS_DIR` | Claude Code transcripts | `~/.claude/projects` |
| `QW_AGY_DIR` | Data folder of agy. Skipped when it does not exist | `~/.gemini/antigravity-cli` |
| `QW_HISTORY_DAYS` | Days of transcript history to load (`1`–`365`) | `30` |
| `QW_SANDBOXES_DIR` | See [Sandboxes](#sandboxes) | `~/.qworkflows/sandboxes` |
| `QW_BUDGET_FILE` | The daily budget set on the Overview | `~/.qworkflows/budget.json` |
| `QW_LIMITS_FILE` | See [Usage limits](#usage-limits) | `~/.qworkflows/limits.json` |
| `QW_PRICES` | Extra or changed prices in USD per million tokens: `model=input/output/cacheRead` | API list price |
| `QW_AUDIT_LOG` | Log of every approval and denial | `data/leadchat-audit.jsonl` |
| `QW_COMPANION_AGENT` | `true` gives the companion her own agent, see [Companion agent](#companion-agent) | `false` |
| `QW_COMPANION_MODEL` | Model of the companion agent, for example `claude-haiku-5-5` | none, required when on |
| `QW_COMPANION_DAILY_TOKENS` | Tokens the companion may use per local day, cached tokens included | `200000` |
| `QW_COMPANION_VRM` | Absolute path of your own VRM 1.0 character, up to 100 MB; use only files whose licence allows your use | none, the bundled character |
| `QW_REVOCATIONS_FILE` | Signed-out sessions | `data/session-revocations.jsonl` |

## Security

- Only accounts in `QW_ALLOWED_EMAILS` can sign in. Every page and API needs a session.
- Known secret formats and values of secret-looking keys are hidden in conversations. This is pattern matching, so an unusual secret can still show.
- A lead started in Chat works in one allowed project. Common read-only actions run at once, everything else waits for your approval, and each decision is logged.
- Conversations contain your code and commands. Keep the default loopback address, or put an https proxy in front.

## Companion agent

Off by default. When on, the companion answers through the installed `claude` command on your Claude subscription. `ANTHROPIC_API_KEY` is not passed to it, so sign `claude` in first (`CLAUDE_CODE_OAUTH_TOKEN` works on a server).

- She can read a short, redacted view of agents, history and cost, keep private notes and draft a message for you to send. She cannot run commands, edit files, send or approve.
- She reports a waiting lead, finished work or repeated failure only while a Workspace page is open, at most 4 times an hour.
- Notes and the day's token count are private files beside the limits file. The audit log records the tokens of every turn, never the text.

API: `GET /api/companion` (add `?watch=1` while the Workspace page is visible) and `POST /api/companion/talk` with `{"message":"..."}`.

## Sandboxes

qworkflows reads the Claude Code transcripts in `~/.claude/projects`. It also reads every direct subfolder of `~/.qworkflows/sandboxes` (change it with `QW_SANDBOXES_DIR`). Each subfolder is one sandbox.

To show a sandbox on the dashboard, mount its Claude `projects` folder there when you create it:

```sh
mkdir -p ~/.qworkflows/sandboxes/my-sandbox
docker run -v ~/.qworkflows/sandboxes/my-sandbox:/home/agent/.claude/projects ...
```

Use the home folder of the user that runs Claude Code in the container. New sandboxes appear within a few seconds. qworkflows needs no change and no restart.

qworkflows only reads these folders. It does not follow links out of them and does not run git in them.

## Usage limits

The workspace shows the 5-hour and 7-day limits of a claude.ai plan. Claude Code gives these numbers only to its status line command, so turn on the one from qworkflows:

1. Run `make build`.
2. Add this to `~/.claude/settings.json`, with the full path of the binary:

```json
{
  "statusLine": { "type": "command", "command": "/path/to/qworkflows/bin/qworkflows statusline" }
}
```

The command prints one line, for example `Opus 5.5 · 5h 24% · 7d 41%`, and saves the limits to `~/.qworkflows/limits.json`. They appear after the first answer in a session. This replaces the status line you have now.

If you change the path with `QW_LIMITS_FILE`, set it in the environment of Claude Code too. The command does not read `.env`.

## Development

`make check` runs the formatter check, vet, staticcheck, the Go tests with an 80% coverage minimum, and the JavaScript tests. `make dist VERSION=v1.2.3` builds the macOS and Linux archives. Pushing a `v*` tag runs the release workflow, which publishes them on GitHub.
