// Run from internal/bots/population with the pinned sibling checkout.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const modules={}
function load(name,folder='Social'){
 const module={exports:{}}
 const js=execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/'+folder+'/'+name+'.js'],
  {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 runInNewContext(js,{module,invoke:()=>({}),require:key=>key==='crypto'?{}:modules[key]})
 return modules['./'+name]=module.exports
}
load('CombatHelpPolicy')
load('OpponentAidPolicy')
const layers=load('RelationshipLayers'),policy=load('InteractionMemoryPolicy')
const party=load('PlayerPartyRelationship'),social=load('BotSocialMemory','Bot/AI')
let state=policy.empty(1),index=0
const fast=new Map(),base=1000000000
function step(type,player,at,playedHours,delay=0,readHours=playedHours){
 const event={type,key:'s'+(++index),at,playedHours,hours:index%4*.25,traits:{loyalty:.8,resilience:.3}}
 const input={...event,sourceId:1,targetId:player,player:true}
 const now=Math.max(base,at),readAt=now+delay
 const result=policy.apply(state,input,now)
 state=result.snapshot
 const key='character:'+player
 if(result.status==='applied')fast.set(key,layers.fast(fast.get(key),input))
 const view=policy.view(state,()=>readHours,fast)
 const rel=policy.assess(view,{id:1},{id:player},{},readAt)
 const x=rel.personal
 console.log(JSON.stringify({event:{...event,bot:1,player},now,readAt,readHours,status:result.status,
  disposition:rel.disposition,label:social.relationship(x),refusal:party.combine({},rel).reason||'',
  scores:[...policy.FIELDS.map(k=>x[k]),x.grudge,x.gratitude,x.irritation],reasons:x.reasons}))
}
const types='hunted_together helped_in_combat healed resurrected resources_received mob_contested attacked killed aided_opponent invite_attempt party_formed party_refused party_dismissed party_kicked party_wiped chat supported_party trade_completed gave_useful_loot ignored_loot_request insulted crafted_for buff_service gift loot_taken'.split(' ')
types.forEach((t,i)=>step(t,2,base+i*1000,i/4,0,i/4+.1))
for(const [i,t] of ['healed','hunted_together','aided_opponent','resurrected','helped_in_combat'].entries())
 for(const ms of [0,1799999,1800000])step(t,i+3,base+ms)
step('killed',9,base,undefined,604800000)
step('gift',9,base-86400000)
for(const t of ['gift','party_formed','trade_completed','healed','attacked','killed'])step(t,10,base,2)
step('chat',10,base,2,0,202)
