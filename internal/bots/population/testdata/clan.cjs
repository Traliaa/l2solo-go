// Run in internal/bots/population. No server, model, database or network.
const {execFileSync}=require('node:child_process')
const {runInNewContext:run}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const src=file=>execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/'+file+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
const deps={
 'node:crypto':require('node:crypto'),
 BotRoles:{inferRole:b=>b.role,isSpoiler:b=>b.role==='spoiler'},
 BotServiceIdentity:{isStaticService:b=>b.static},
 ProgressionRates:{profile:()=>({adena:1})},
 ClanCandidateCapabilities:{contextualCapability:(b,kind)=>b.role===(kind==='mainBuffer'?'buffer':kind)},
 ClanEquipmentPolicy:{isAcquisitionPlan:()=>false},
 ClanAllianceRules:{BOT_LEVEL:60}
}
const lookup=path=>deps[path.split('/').pop()]||{}
function load(name,file='Clan/'+name){
 const module={exports:{}}
 run(src(file),{module,invoke:lookup,require:lookup,global:{},process:{env:{}}})
 return deps[name]=module.exports
}
load('ClassProgression','ClassProgression')
load('ClanSimulationConfig')
load('ClanSimulationContracts')
const rules=load('ClanRules'),policy=load('ClanSimulationPolicy'),dues=load('ClanContributionPolicy')
const strategy=load('ClanStrategyPolicy'),goals=load('ClanGoalPolicy')
const service=src('Clan/ClanSimulationService')
const recruits=run(service.slice(service.indexOf('function recruitmentScore'),service.indexOf('async function joinExisting'))+'\nselectRecruitment',{Policy:policy,number:Number})
const roles=['healer','tank','mage','dps','spoiler','buffer','crafter']
const traits=(i,j)=>({ambition:((i+j)%11)/10,assertiveness:((i+j*3)%11)/10,sociability:((i*3+j)%11)/10,
 commitment:((i+j*4)%11)/10,empathy:((i*2+j)%11)/10,caution:((i*5+j)%11)/10})
const ids=rows=>rows.map(x=>x.characterId)
for(let i=0;i<48;i++){
 const pool=Array.from({length:7},(_,j)=>({id:j+1,level:65-(i+j)%15,classId:j===0?[0,1,49,50,57,88,118,119][i%8]:5,
  role:roles[(i+j)%7],drive:['progression','social','wealth'][(i+j)%3],persona:traits(i,j),
  history:{9:{runs:(i+j)%6}},memory:{1:{affinity:i,trust:j-2,familiarity:i%16}}}))
 const members=pool.map(b=>({...b,characterId:b.id,partyHistory:b.history,phase:'cold',socialRelations:b.memory,persona:{primaryDrive:b.drive,traits:b.persona}}))
 const leader=members[0],level=i%6
 const clan={id:9,leaderId:1,level,members:members.slice(0,5),state:{mode:'autonomous'}}
 const thresholds=policy.founderThresholds(members.map(b=>b.persona))
 const eligibility=policy.founderEligibility(leader,{founderThresholds:thresholds,quorumCount:5})
 const team=ids(recruits(leader,members,4))
 const score=policy.clanSuitability(members[5],clan).score
 const rate=dues.duesRate(clan.members.map(b=>b.persona.traits))
 const t=leader.persona.traits
 const income=i*4123,cash=i%2?800000:4000
 const snap=strategy.snapshot(clan,{income,warehouse:[{selfId:57,amount:cash}]})
 const pick=strategy.fallback(snap)
 const operation=goals.operationMembers(goals.levelReadyMembers(clan.members,60))
 console.log(JSON.stringify({pool,level,capacity:rules.memberLimit(level),thresholds,reason:eligibility.reasons[0]||'',lead:eligibility.score,team,score,
  rate,personal:dues.memberRate(rate,t),invest:dues.investFraction(t),income,cash,objective:pick.objective,
  reserve:snap.candidates.find(s=>s.objective==='treasury')?.target.adena||0,operation}))
}
