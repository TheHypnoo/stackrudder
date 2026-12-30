<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.png">
    <img src="docs/assets/logo.png" alt="StackRudder logo: three stacked layers forming a rudder fin" width="128">
  </picture>
</p>

# StackRudder

StackRudder launches **Claude Code, Codex or OpenCode** with two additions: a second
opinion on risky changes and a record of unfinished work.

## Why a second opinion?

You ask an agent to limit a queue to ten jobs. Its tests pass with nine jobs
and with eleven. **Can it start another job when there are exactly ten?**

A fresh reviewer can try that case in a disposable copy of your project.
To send the change back, it must show a failing test. The agent gets the
test, command and output, then StackRudder checks the fix against that test.

Reviews use your client quota. In an interactive session, StackRudder asks
before reviewing risky changes by default.

<details>
<summary>Watch the queue example · 13 seconds</summary>

![A reviewer catches job 11, the agent replaces <= with <, and the same test passes.](docs/assets/demo.gif)

Illustrated walkthrough using a simulated client and a real Go test.
</details>

## Try it

You need Git and a working client on macOS, Linux or [Windows](docs/setup.md#windows).
OpenCode support is experimental.

**Without Go:** download your platform's archive from
[Releases](https://github.com/TheHypnoo/stackrudder/releases) when available.
Extract it and run `sh install.sh` inside the extracted folder, or follow the
[Windows steps](docs/setup.md#windows).
[Binary downloads, Homebrew, Linux, Windows and updates](docs/setup.md#install-a-binary).

<details>
<summary>Build from source if there is no release yet (Go 1.27.5+)</summary>

```sh
git clone https://github.com/TheHypnoo/stackrudder.git
cd stackrudder
go install ./cmd/stackrudder
```

Put your Go binary directory on `PATH`.
</details>

From **your own Git project**, choose one:

```sh
stackrudder claude
stackrudder codex
stackrudder opencode   # experimental
```

For Codex, accept the three hooks in a terminal on first use. You don't need
`stackrudder install` unless you want [optional integrations](docs/setup.md).

## Pick up where you left off

For longer requests, the agent records your words, tasks and checks locally.
Reopen the same checkout to resume. Run `stackrudder work show` to see the
plan or `stackrudder` to browse work, reviews and settings.

[First session](docs/guide.md) · [How checks work](docs/checks.md) ·
[Settings](docs/settings.md)

## Contribute

Want to connect another client? Start with the
[adapter guide](CONTRIBUTING.md#add-a-client) and [code map](docs/architecture.md).
[Research tools and results](docs/research/README.md) are separate from everyday use.

[MIT License](LICENSE) · Copyright (c) 2026 TheHypnoo
