# qworkflows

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
