// Feed observed OpenCode events to the generated plugin, without a model.
import assert from "node:assert/strict"
import {readFileSync} from "node:fs"
import {StackRudder} from "./plugin.mjs"

const shown = []
const hooks = await StackRudder({
  directory: process.cwd(),
  client: {tui:{showToast: async ({body}) => shown.push(body.message)}}
})
const sessionID="ses_test"
const msg = () => hooks["chat.message"]({sessionID, model:{modelID:"demo"}}, {
  parts: [{type:"text",text:"request"}, {type:"text",synthetic:true,text:"not user text"}]
})
const event = (type,properties) => hooks.event({event:{type,properties}})
await msg()
const result={system:[]}
await hooks["experimental.chat.system.transform"]({sessionID},result)
assert.deepEqual(result.system,["resume plan\nprevious work finished"])
const shell={env:{}}
await hooks["shell.env"]({sessionID},shell)
assert.equal(shell.env.OPENCODE_SESSION_ID,sessionID)
for (const exit of [1,undefined,0]) {
  await hooks["tool.execute.after"]({sessionID,tool:"bash",args:{command:"go test ."}},{metadata:{exit}})
}
await event("message.updated",{info:{id:"reply",role:"assistant",sessionID}})
await event("message.part.updated",{part:{sessionID,messageID:"reply",type:"text",text:"Risk: high"}})
for(let i=0;i<2;i++) await event("session.status",{sessionID,status:{type:"idle"}})
await hooks.dispose()
const calls=readFileSync("calls","utf8").trim().split("\n").map(line=>JSON.parse(line))
assert.deepEqual(calls.map(c=>c[0]),["start","prompt","passed","stop"])
assert.equal(calls[1][1].prompt,"request")
assert.equal(calls[2][1].tool_input.command,"go test .")
assert.equal(calls[3][1].last_assistant_message,"Risk: high")
assert.deepEqual(shown,["check result"])
