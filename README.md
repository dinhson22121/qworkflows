# qworkflows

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
