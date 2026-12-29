# Client setup

For direct launches, follow the [quick start](../README.md#try-it).
`stackrudder claude` and `stackrudder codex` add session instructions and
hooks without replacing your normal client configuration. Pass client
arguments after the name, e.g. `stackrudder claude --continue`.

## Install a binary

Run `uname -sm` and choose the matching archive in
[GitHub Releases](https://github.com/TheHypnoo/stackrudder/releases).
Private repositories require GitHub access. If no assets are listed, use
the [source build](../README.md#try-it).

| Output | Archive |
| --- | --- |
| `Darwin arm64` | `stackrudder-darwin-arm64.tar.gz` |
| `Darwin x86_64` | `stackrudder-darwin-amd64.tar.gz` |
| `Linux aarch64` | `stackrudder-linux-arm64.tar.gz` |
| `Linux x86_64` | `stackrudder-linux-amd64.tar.gz` |

For example, on Apple silicon, download the archive and `SHA256SUMS`
from the same trusted release into a new folder. From that folder:

```sh
shasum -a 256 -c SHA256SUMS --ignore-missing
tar -xzf stackrudder-darwin-arm64.tar.gz
sh stackrudder-darwin-arm64/install.sh
export PATH="$HOME/.local/bin:$PATH"
stackrudder --help
```

On Linux use `sha256sum -c SHA256SUMS --ignore-missing`. Confirm that
your archive reports `OK` before extracting. The installer checks the
binary, writes only to `~/.local/bin` and never edits shell startup files.
No Go, network connection or administrator privileges are needed after
download. The macOS binaries aren't notarized.

To upgrade, move your existing binary aside first. To remove StackRudder,
run `stackrudder uninstall` before removing the binary you installed.

## Codex hooks

Run `stackrudder codex` in a Git project in an interactive terminal. Trust
the three hooks and complete a turn. Repeat if an update changes the hooks.
Noninteractive tools such as `codex app-server` can't ask for approval.
Temporary threads without a transcript don't get tracked work or checks.

## Orca, t3code and other launchers

```sh
stackrudder install
```

This optional command creates links named `claude`, `codex` and `stackrudder`
in `~/.stackrudder/bin`. Point the program at the appropriate link. For example,
use `~/.stackrudder/bin/codex` as its Codex executable.

Alternatively, put the directory first in `PATH` as the command suggests.
**Bare client names then use StackRudder too.** Keep the real executables
later in `PATH`. To bypass StackRudder, launch the real binary directly.

`stackrudder install --servers` also changes client configuration: it adds
missing Engram and CodeGraph servers if their tools are installed, plus
Context7. You can manage individual links and servers under **Install**.

`stackrudder uninstall` removes links pointing to this binary and servers
recorded as added by StackRudder. If a client is unavailable or a lookup
fails, restore access and retry. Local records and shell edits remain.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Client won't start | Run `stackrudder doctor`. At least one real client must be on `PATH`. Links are optional. |
| No tracked work or checks | Check Codex trust, `stackrudder set` and your Git root. A home directory kept in Git doesn't count as a project. |
| A server shows `?` | StackRudder couldn't determine its status. Check the client configuration and press `r` to reload. |
| Different settings in a desktop app | Use [saved settings](settings.md) rather than shell-only variables. |

Codex reports its MCP servers as JSON. Claude Code has no equivalent
listing, so StackRudder recognizes its explicit "No MCP server named"
diagnostic. An unfamiliar response leaves the status unknown rather than
risking a change to an existing server.

## Other instruction systems

StackRudder recognizes Gentle AI and suppresses its managed instructions,
hook commands and overlapping features for the session. It keeps your
own text. When necessary, Codex runs from `~/.stackrudder/codex` with links
to your existing client files. A custom `skills.config` takes precedence.

To describe another system, create `systems.json` in the StackRudder home.
Paths are relative to your user home. Detection uses the path or a marked
block such as `<!-- my-setup:id -->` … `<!-- /my-setup:id -->`.

```json
[{
  "name": "My setup",
  "detect": ".my-setup",
  "block": "my-setup",
  "command": "my-setup",
  "styles": ["My style"],
  "agents": ["my-reviewer"],
  "skills": ["my-skill"],
  "skillsFrom": {"file": ".my-setup/state.json", "key": "skills"}
}]
```
