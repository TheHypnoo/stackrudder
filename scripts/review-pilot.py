#!/usr/bin/env python3
"""Read-only, paired review pilot. No providers run without --live."""
import argparse
import json
import os
from pathlib import Path
import shutil
from statistics import median
import subprocess
import tempfile
import time

# Inputs are literals, not files from the checkout. No solution is sent.
CASES = [
    ("full", "CanStart(active, cap) is true iff active is below cap.",
     "func CanStart(active, cap int) bool { return active <= cap }", "DEFECT"),
    ("interval", "In(x, a, b) tests membership in the half-open interval [a,b).",
     "func In(x, a, b int) bool { return !(x < a || x >= b) }", "PASS"),
    ("clamp", "Remaining(used, limit) is max(0, limit-used) for nonnegative integers.",
     "func Remaining(used, limit int) int { if used >= limit { return 0 }; return limit-used }", "PASS"),
]


def command(client, model):
    if client == "claude":
        return ["-p", "--model", model, "--effort", "medium",
                "--max-budget-usd", "1", "--output-format", "json", "--tools", "",
                "--no-session-persistence", "--strict-mcp-config", "--disable-slash-commands",
                "--setting-sources", "project"]
    return ["exec", "--ephemeral", "--ignore-user-config", "--json", "-m", model,
            "-c", 'model_reasoning_effort="medium"', "--sandbox", "read-only",
            "--disable", "hooks", "--disable", "shell_tool", "-c", 'web_search="disabled"',
            "--skip-git-repo-check", "-"]


def parse(client, data):
    if client == "claude":
        r = json.loads(data)
        if r.get("is_error") or r.get("subtype") != "success":
            raise ValueError("unsuccessful result")
        return r["result"], {"usd": r.get("total_cost_usd"),
                             "models": sorted(r.get("modelUsage", {}))}
    events = [json.loads(line) for line in data.splitlines()]
    turns = [e for e in events if e["type"] == "turn.completed"]
    if len(turns) != 1 or any(e["type"] in ("error", "turn.failed") for e in events):
        raise ValueError("expected one successful turn")
    answers = [e["item"]["text"] for e in events if e["type"] == "item.completed"
               and e["item"]["type"] == "agent_message"]
    usage = turns[0]["usage"]
    return answers[-1], {"input": usage["input_tokens"], "output": usage["output_tokens"],
                         "cached": usage.get("cached_input_tokens")}


def evaluate(config, client, case, wrapped):
    name, spec, code, expected = case
    model = getattr(config, client)
    row = dict(client=client, requested=model, arm="stackrudder" if wrapped else "native",
               case=name, expected=expected)
    prompt = ("Review only the following self-contained Go function. Do not use any tools. "
              "Reply with exactly PASS if correct, DEFECT if incorrect. No explanation.\n"
              + spec + "\n" + code + "\n")
    with tempfile.TemporaryDirectory() as d:
        path = Path(d)
        env = {k: v for k, v in os.environ.items() if not k.startswith("STACKRUDDER_")}
        env.update(STACKRUDDER_HOME=str(path / "state"), STACKRUDDER_CHECK="off",
                   STACKRUDDER_WORKER_MODEL="off", STACKRUDDER_MCP="all", PWD=d)
        argv = ([config.binary, client] if wrapped else [shutil.which(client)]) + command(client, model)
        start = time.monotonic()
        try:
            p = subprocess.run(argv, cwd=d, env=env, input=prompt, capture_output=True,
                               text=True, timeout=120, check=True)
            answer, measurement = parse(client, p.stdout)
            answer = answer.strip()
            row.update(measurement, verdict=answer if answer in ("DEFECT", "PASS") else "invalid")
        except (OSError, ValueError, KeyError, IndexError, subprocess.SubprocessError) as err:
            row.update(verdict="error", error=type(err).__name__)
        row["seconds"] = round(time.monotonic() - start, 3)
    return row


def report(path):
    rows = [json.loads(line) for line in path.read_text().splitlines()]
    expected = {name: answer for name, _, _, answer in CASES}
    cells = {(client, arm, case) for client in ("claude", "codex")
             for arm in ("native", "stackrudder") for case in expected}
    for r in rows:
        key = (r["client"], r["arm"], r["case"])
        if key not in cells or r["expected"] != expected[r["case"]]:
            raise SystemExit("Unexpected, duplicate or mislabeled cell")
        cells.remove(key)
    if cells:
        raise SystemExit("Incomplete comparison")
    for client in ("claude", "codex"):
        selected = [r for r in rows if r["client"] == client]
        if len({r["requested"] for r in selected}) != 1:
            raise SystemExit("Mismatched requested models")
        for arm in ("native", "stackrudder"):
            group = [r for r in selected if r["arm"] == arm]
            valid = [r for r in group if r["verdict"] in ("PASS", "DEFECT")]
            correct = sum(r["expected"] == r["verdict"] for r in valid)
            clean = [r for r in valid if r["expected"] == "PASS"]
            false_positives = sum(r["verdict"] == "DEFECT" for r in clean)
            cost = "unknown"
            if len(valid) == len(group):
                if client == "claude" and all(r.get("usd") is not None for r in group):
                    cost = f"${sum(r['usd'] for r in group):.5f}"
                if client == "codex":
                    cost = f"{sum(r['input'] + r['output'] for r in group)} tokens"
            print(client, arm, f"{correct}/{len(group)} correct",
                  f"{false_positives}/{len(clean)} false positives",
                  f"{len(group) - len(valid)} invalid",
                  f"{median(r['seconds'] for r in group):.3f}s median", cost)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--report", type=Path, help="summarize 12 saved results offline")
    mode.add_argument("--live", action="store_true", help="consume client quota: at most 12 launches")
    parser.add_argument("--binary", type=Path)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--claude", default="opus")
    parser.add_argument("--codex", default="gpt-6.3-astra")
    args = parser.parse_args()
    if args.report:
        report(args.report)
        return
    if not args.live:
        print("Offline preview: 3 cases x 2 clients x 2 arms. No launches.")
        return
    if not args.binary or not args.output:
        parser.error("live runs need --binary PATH and a fresh --output FILE")
    args.binary = args.binary.resolve(strict=True)
    for client in ("claude", "codex"):
        path = shutil.which(client)
        if not path or Path(path).resolve().name == "stackrudder":
            parser.error("put real clients before StackRudder links on PATH")
    with args.output.open("x") as f:
        stopped = set()
        for i, case in enumerate(CASES):
            for j, client in enumerate(("claude", "codex")):
                if client in stopped:
                    continue
                for wrapped in (bool((i+j) % 2), not bool((i+j) % 2)):
                    row = evaluate(args, client, case, wrapped)
                    print(json.dumps(row), file=f, flush=True)
                    print(client, row["arm"], case[0], row["verdict"], flush=True)
                    if row["verdict"] == "error":
                        stopped.add(client)
                        break
        if stopped:
            raise SystemExit("Stopped failing clients without retry. See sanitized result file.")


if __name__ == "__main__":
    main()
