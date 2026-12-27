// Run from internal/siegepreview against the pinned local L2Solo checkout.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const source=execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/Siege/BotSiegeTargets.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
let allies,near
const deps={
 World:{registeredActorById:i=>({session:allies[i]}),actorSessionsNear:()=>near},
 Runtime:{enemies:()=>true},Rules:{position:a=>a.d,distance:(a,b)=>Math.abs(a-b),contains:()=>true,SIEGE_SUMMONS:[13,299],SEAL:246},
 BotPvpThreats:{inPeace:()=>false,protectedTarget:()=>false,MEMORY_MS:15000},
 BotPvpRisk:{sameParty:()=>false},ArenaCombatRules:{canInteract:()=>true},
 GeodataEngine:{hasLineOfSight:()=>true},BotRoles:{inferRole:a=>a.role}
}
const mod={exports:{}}
const lookup=x=>deps[x.split('/').pop()]||{}
runInNewContext(source,{module:mod,require:lookup,invoke:lookup})
const actor=(id,clan)=>({fetchId:()=>id,fetchClanId:()=>clan,isDead:()=>false,fetchIsOnline:()=>true,state:{fetchDead:()=>false},d:0})
const bot=actor(1,7)
let seed=4711
const random=n=>((seed=Math.imul(seed,1664525)+1013904223>>>0)>>>8)%n
for(let i=0;i<96;i++){
 const me={actor:bot,botSiegeCastleId:1,pvpAggressors:new Map()}
 const focus=random(5)+10
 me.siegePvpFocus=me.siegeGuardClaim={id:focus}
 allies=[]
 const enemies=[],guards=[],rows=[]
 for(let id=10;id<15;id++){
  const count=random(6),d=random(900),priority=random(4),hp=random(50)+1
  const skill=i%4===0&&random(4)===0?246:i%3===0&&random(4)===0?13:0
  const threat=!!random(2),attacked=!!random(2)
  if(attacked)me.pvpAggressors.set(id,{at:99})
  const a=actor(id,8)
  Object.assign(a,{d,role:['fighter','mage','buffer','healer'][priority],fetchHp:()=>hp,fetchCp:()=>0,attack:{activeCast:{skill:{fetchSelfId:()=>skill},target:threat?bot:null}}})
  enemies.push({actor:a})
  guards.push({guard:a,threatening:threat,distance:d})
  for(let j=0;j<count;j++)allies.push({actor:actor(30+allies.length,7),botSiegeParty:true,botSiegeCastleId:1,siegeGuardClaim:{id,until:200},siegePvpFocus:{id,until:200}})
  rows.push([id,count,d,priority,hp,skill,+threat,+attacked,+(id===focus)])
 }
 near=[...allies,...enemies]
 const guard=mod.exports.selectGuard(me,{memberIds:allies.map((_,i)=>i)},guards,100)
 const rival=mod.exports.selectRival({definition:{id:1},participant:()=>true},me,bot,100,{defendSeal:true,protect:bot})
 console.log(JSON.stringify({rows,guard:guard.guard.fetchId(),rival:rival.fetchId()}))
}
