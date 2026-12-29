import { execFile } from "node:child_process"

const binary = __BINARY__

// Keep OpenCode's UI responsive while a reviewer runs. Never send another
// prompt on the user's behalf; show the outcome and leave it for the next turn.
export const StackRudder = async ({ directory, client }) => {
  const turns = new Map()
  const feedback = new Map()
  const pending = new Set()

  function hook(name, sessionID, fields = {}) {
    return new Promise((resolve) => {
      const child = execFile(binary, ["hook", name], { cwd: directory }, (error, stdout) => {
        if (error) return resolve({ systemMessage: "StackRudder hook failed: " + name })
        try { resolve(JSON.parse(stdout || "{}")) }
        catch { resolve({ systemMessage: "Invalid StackRudder hook response" }) }
      })
      child.stdin.on("error", () => {}) // the process may already have exited
      child.stdin.end(JSON.stringify({ session_id: sessionID, cwd: directory, ...fields }))
    })
  }

  async function stop(id, turn) {
    const result = await hook("stop", id, { last_assistant_message: turn.answer })
    const message = result.systemMessage || result.reason
    if (!message) return
    if (result.reason) feedback.set(id, result.reason)
    await client.tui.showToast({ body: {
      title: "StackRudder", message: message.split("\n")[0], variant: "info"
    } })
  }

  return {
    "chat.message": async ({ sessionID, model }, { parts }) => {
      const prompt = parts.filter(p => p.type === "text" && !p.synthetic && !p.ignored)
        .map(p => p.text).join("\n")
      if (!prompt.trim()) return
      const start = await hook("start", sessionID, { model: model?.modelID })
      const submitted = await hook("prompt", sessionID, { prompt })
      const context = [
        start.hookSpecificOutput?.additionalContext,
        submitted.hookSpecificOutput?.additionalContext,
        feedback.get(sessionID)
      ]
        .filter(Boolean).join("\n")
      feedback.delete(sessionID)
      turns.set(sessionID, { context, answer: "" })
    },
    "experimental.chat.system.transform": async ({ sessionID }, output) => {
      const context = turns.get(sessionID)?.context
      if (context) output.system.push(context)
    },
    "shell.env": async ({ sessionID }, output) => {
      if (sessionID) output.env.OPENCODE_SESSION_ID = sessionID
    },
    "tool.execute.after": async ({ sessionID, tool, args }, output) => {
      if (turns.has(sessionID) && tool === "bash" && output.metadata?.exit === 0 &&
          typeof args.command === "string" && !args.workdir) {
        await hook("passed", sessionID, { tool_input: { command: args.command } })
      }
    },
    event: async ({ event: { type, properties } }) => {
      if (type === "message.updated") {
        const { info } = properties
        const turn = turns.get(info.sessionID)
        if (turn && info.role === "assistant") turn.assistant = info.id
      } else if (type === "message.part.updated") {
        const { part } = properties
        const turn = turns.get(part.sessionID)
        if (turn && part.type === "text" && turn.assistant === part.messageID) turn.answer = part.text
      } else if (type === "session.status" && properties.status.type === "idle") {
        const id = properties.sessionID
        const turn = turns.get(id)
        if (!turn) return
        turns.delete(id)
        const task = stop(id, turn)
        pending.add(task)
        try { await task } finally { pending.delete(task) }
      }
    },
    dispose: async () => { await Promise.allSettled(pending) }
  }
}
