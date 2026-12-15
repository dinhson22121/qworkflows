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
