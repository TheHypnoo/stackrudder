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

## Homebrew and Linux

These online paths require a published release accessible to the downloader.
For a private repository use the authenticated manual download above.

**Homebrew** (macOS or Linux):

```sh
brew tap thehypnoo/stackrudder https://github.com/TheHypnoo/stackrudder.git
brew install thehypnoo/stackrudder/stackrudder
```

If Homebrew requests trust, inspect [the formula](../Formula/stackrudder.rb)
before trusting it. Use `brew upgrade thehypnoo/stackrudder/stackrudder` to
update. Do not mix package managers.

**Linux** (also works on macOS): inspect the [downloader](../scripts/get.sh)
first. From the repository run `sh scripts/get.sh`, or without a checkout:

```sh
curl -fsSL https://raw.githubusercontent.com/TheHypnoo/stackrudder/v0.1.0/scripts/get.sh | sh
```

It downloads the latest archive and its manifest over HTTPS and checks the
archive before extraction. A checksum detects corruption, not a compromised
release account.

## Update or remove

Use `sh scripts/get.sh --update` or run `sh install.sh --update` inside a
newly verified archive. The installer only replaces an unchanged binary
whose digest matches its receipt. For older installations without a receipt,
inspect and move the old binary aside first.

Run `stackrudder uninstall` before removing the binary. For a manual install
also remove the matching `~/.local/bin/.stackrudder.sha256` receipt. For
Homebrew use `brew uninstall thehypnoo/stackrudder/stackrudder`.

## OpenCode (experimental)

Run `stackrudder opencode` with OpenCode installed. Tested with 1.19.6 using
a local simulated provider. A session-only [plugin](../internal/launch/opencode.mjs)
forwards prompts, successful shell commands and idle events. It restores
tracked context and shows check results in the TUI; it does not automatically
send new prompts. Use the same session for follow-up feedback.

OpenCode may install its own plugin support on first use. Don't use
`--pure` for tracked work. If set, `OPENCODE_CONFIG_CONTENT` must be a JSON
object. Put JSONC in the client's config file instead. Existing instruction
and plugin entries are retained.

There is no native OpenCode reviewer, cross-client worker or MCP management.
Explicitly select an installed reviewer if needed:

```sh
STACKRUDDER_REVIEWER=codex stackrudder opencode
```

## Codex hooks

Run `stackrudder codex` in a Git project in an interactive terminal. Trust
the three hooks and complete a turn. Repeat if an update changes the hooks.
Noninteractive tools such as `codex app-server` can't ask for approval.
Temporary threads without a transcript don't get tracked work or checks.

## Orca, t3code and other launchers

```sh
stackrudder install
```

This optional command creates links named `claude`, `codex`, `opencode` and `stackrudder`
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
