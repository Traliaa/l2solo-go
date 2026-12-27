/* Run from the Go repository root with the pinned L2Solo checkout alongside it.
   Only the original router runs. All service dependencies are test doubles. */
const fs = require("node:fs")
const vm = require("node:vm")
const git = require("node:child_process").execFileSync
const rev = "a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e"
const src = git("git", ["-C","../L2Solo","show",rev+":src/GameServer/Bot/AI/PartyLLMRouter.js"], {encoding:"utf8"})
const clock = class extends Date { static now(){return 1000} }
const budget = {reserveForBotId:()=>({ok:true}),markStarted(){},settle(){}}
let data
const gateway = {config:()=>({partyRouterModel:"mock"}),isConfigured:()=>true,
    request:async()=>({ok:true,data})}
const sandbox = {module:{}, Date:clock, require:()=>budget,
    invoke:name=>name.endsWith("OpenRouterGateway")?gateway:
        name.endsWith("LangfuseTracing")?{withObservation:(_a,_b,_c,run)=>run()}:{}}
vm.runInNewContext(src,sandbox)
async function main(){
    const candidates = [{id:7},{id:12}]
    const cases = []
    for (const [route,botId,reason] of [
        ["bot",12,"addressed"],["bot",55,"unknown"],["party",null,"everyone"],
        ["none",null,"ambiguous addressee"],["none",null,"not ambiguous"],
        ["clarify",null,"which bot"],["none",null,"no reply"]
    ]) {
        data={route,botId,reason,intent:"conversation",confidence:0.8}
        const {ok,route:action,candidate,intent,confidence,reason:why} =
            await sandbox.module.exports.route({text:"test",candidates})
        cases.push({ids:candidates.map(c=>c.id),data,want:{ok,route:action,botId:candidate?.id??0,intent,confidence,reason:why}})
    }
    process.stdout.write(JSON.stringify(cases,null,2)+"\n")
}
main().catch(e=>{console.error(e);process.exitCode=1})
