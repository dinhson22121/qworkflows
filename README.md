# qworkflows

A local dashboard for the Claude Code and agy (Antigravity CLI) agents on your machine. It shows which leads and subagents run, what they work on, their live conversation, and how many tokens they use. You can also start a lead from the browser and approve each of its writes.

qworkflows reads the transcripts that Claude Code and agy already write. It sends them nowhere.

## Pages

| Page | What it is for |
| --- | --- |
| Overview | Agents at work, the usage and cost report of today, 7 or 30 days with a daily budget |
| Workspace | Running agents, a delegation graph, and recent activity. Terminal opens the conversation of an agent beside them |
| Chat | Opens in Workspace. Start a lead in an allowed project, talk to it, allow or deny its actions |
| History | All known agents, with search and filters |
| Usage | Daily tokens and estimated cost; pick a day to see its models and most expensive runs |

Costs are estimates at the API list price. On a claude.ai plan you do not pay these amounts.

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
| `QW_REVOCATIONS_FILE` | Signed-out sessions | `data/session-revocations.jsonl` |
| `QW_TMUX` | Panes of host leads in tmux: `off`, `view` (read the screen), `write` (read and type) | `view` |
| `QW_REMOTE_ADDR` | Listen address of the device port, for example `:8443`. Set together with `QW_REMOTE_URL` | off |
| `QW_REMOTE_URL` | Address the devices use: `https://<name or IP>[:port]`, no path. Set together with `QW_REMOTE_ADDR` | off |
| `QW_REMOTE_DIR` | Certificates and the device list (folder 700, files 600) | `~/.qworkflows/remote` |

## Security

- Only accounts in `QW_ALLOWED_EMAILS` can sign in. Every page and API needs a session.
- Known secret formats and values of secret-looking keys are hidden in conversations. This is pattern matching, so an unusual secret can still show.
- A lead started in Chat works in one allowed project. Common read-only actions run at once, everything else waits for your approval, and each decision is logged.
- Conversations contain your code and commands. Keep the default loopback address, or put an https proxy in front.
- Panes are reachable only for host leads that run in a tmux pane in the foreground. With `QW_TMUX=write`, text and keys are typed into that pane: a message is refused while a question is open, a key must answer the question you saw, every input is logged with its masked text, and control characters are removed so nothing can leave the paste. Whoever gets into the page can then run commands as you, so `write` starts only when `QW_ADDR` and `QW_BASE_URL` are loopback addresses. Keep `QW_TMUX=view` unless you want to type into a lead from the browser.

## Use it from your phone or PC

A second listener, `QW_REMOTE_ADDR`, serves other devices over TLS 1.3. It accepts only a client certificate that this program issued and that is still on the device list, so no Google sign-in is needed there. The local address (`QW_ADDR`, `QW_BASE_URL`) stays on loopback.

1. Give the Mac a stable name. Either a dynamic DNS name (it must point at your home address and follow it when it changes), or the plain IP address. Set `QW_REMOTE_URL` to that name or IP, and `QW_REMOTE_ADDR` to a free port, for example `:8443`.
2. For a Windows PC, a name without dynamic DNS also works: add a line `203.0.113.7 qworkflows-home` to `C:\Windows\System32\drivers\etc\hosts` and use `qworkflows-home` as `QW_REMOTE_URL`. The line must change when the home IP changes.
3. Forward one port on your router to this Mac (the `QW_REMOTE_ADDR` port). Never forward 8090, the local port.
4. Allow the port in the macOS firewall only for `qworkflows`, and keep the firewall on.
5. Restart qworkflows, open `/devices` locally, and choose Add device: Windows, iPhone/iPad or other.
6. Send the file to the device by AirDrop or a cable only, install it, then delete the file from both places. The password is shown once on the page; the phone or PC asks for it during install.
   - Windows: the page gives PowerShell for the current user (no administrator): import the `.crt` into Trusted Root and the `.pfx` into Personal with the password. Then restart the browser. Firefox keeps its own certificate store and needs the `.crt` imported there too.
   - iPhone/iPad: install the profile, then turn on full trust under Settings > General > About > Certificate Trust Settings.
   - Other: install the `.crt` as a trusted root and the `.p12` as a personal certificate.
7. Turn access off for a device with view only, remove it, or use **Block all remote access** on the page. Both close its open connections at once.

A lost phone or PC: remove its device on the Mac. A device certificate is valid for two years; a changed `QW_REMOTE_URL` makes a new server CA, so every device must be set up again.

What stays exposed: one port on your home address, your home IP in DNS or in the hosts file, and a stolen phone that is unlocked or has the certificate installed. Remote devices can run commands as you when they have write access; give view access when that is enough.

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
