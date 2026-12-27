// Offline fixtures. World projections and skill knowledge are supplied by the caller.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const deps={PopulationConfig:{pvpAggression:.5},PeopleKnowledge:{estimate:x=>x},Situations:{note(){}},DecisionTrace:{on:()=>false}}
function load(file){
 const module={exports:{}}
 const js=execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/'+file+'.js'],
  {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 runInNewContext(js,{module,global:{},require:path=>deps[path.split('/').pop()]||{}})
 return deps[file.split('/').pop()]=module.exports
}
for(const n of ['CombatHelpPolicy','OpponentAidPolicy','RelationshipLayers','InteractionMemoryPolicy'])load('Social/'+n)
const social=load('Clan/ClanSocialPolicy'),war=load('Clan/ClanWarPolicy'),config=load('Clan/ClanWarConfig')
load('PvpRules')
load('Social/PvpAggression')
load('Bot/AI/TendencyRoll')
load('Bot/AI/GearGradeRule')
const visible=load('Social/VisibleStrength')
deps.VisibleStrength={...visible,stateSide:members=>members[0]}
load('Social/ResourceCompetitionPolicy')
const spot=load('Bot/Population/SpotContest')
const types=['attacked','killed','killed','mob_contested','healed','helped_in_combat','aided_opponent','resurrected','resources_received','hunted_together']
let m=social.empty(1)
for(let i=0;i<64;i++){
 const at=1000000000+i*1800000,traits={commitment:.8,ambition:.7,assertiveness:.9,caution:.3,empathy:.4,sociability:.4,resilience:.6}
 const target=20+(i%10===1?0:i%3),own=i>=50
 const incident={key:'x'+i,episode:'e'+(i%10===1?i-1:i),type:i>=50?'killed':types[i%10],at,source:9,target,sourceClan:1,targetClan:own?1:2,targetLeader:20,
  responsibility:i%7===3?'provoked':'aggression',significant:i%11!==0,authorizedWar:i%13===7}
 const input={key:incident.key,type:incident.type,at,kind:'character',sourceId:9,targetId:target,clan:{...incident,sourceClanId:1,targetClanId:incident.targetClan}}
 m=social.apply(m,input,at,{leaderTraits:traits,targetLeaderId:20,authorisedWar:incident.authorizedWar})
 const personal={affinity:0,trust:i%2?6:0,hostility:0,fear:0}
 const read=social.assess(m,{id:target,clanId:2},personal,at)
 const row=m.relations.find(r=>r.kind==='clan'&&r.targetId===2)
 const evidence=m.relations.filter(r=>r.kind==='character').flatMap(r=>r.evidence).filter(e=>e.subjectClanId===2)
 const g=war.grievance({...row,evidence:[...row.evidence,...evidence]},traits,at,config)
 const pressure={losses:i%14,kills:i%7,victims:Math.min(i%14,i%9)}
 const response=war.lossResponse({pressure,traits,members:15,readyMembers:i%8,mutual:i%3!==0})||''
 const acceptance=war.accepts({traits,ownMembers:i%8,enemyMembers:i%10,hostility:g.hostility})
 const unit=(id,weapon)=>({key:'solo:'+id,id,clan:id===1||i%5===0?1:2,npc:7,level:40,size:1,hunters:1,people:1,weapon,persona:traits})
 const a=unit(1,i%3),b=unit(2,1)
 const asUnit=u=>({...u,npcId:7,state:{},members:[{people:1,look:{weapon:u.weapon,body:0,glow:0}}]})
 const capacity=[1,1.8,3,1.9][i%4]
 const feelings={affinity:0,trust:0,hostility:i%6*5,fear:0}
 const result=spot.contest({spot:{id:'s',npcEntries:[{selfId:7,count:1}]},npcId:7,arriving:asUnit(a),standing:[asUnit(b)],step:i,at,
  memory:{assess:()=>({ready:true,effective:feelings,sourceClanId:a.clan,targetClanId:b.clan})},personaFor:()=>({traits}),capacityForSpot:()=>capacity,pvp:true})
 const camp={spot:'s',step:i,capacity,spawns:{7:1},arrival:a,peers:[{...b,ready:true,towardPeer:feelings,towardArrival:feelings}],pvp:true}
 console.log(JSON.stringify({incident,traits,personal,revision:m.revision,effective:read.effective,stage:read.individual?.discipline?.stage||'',
  stance:social.stance(row,at),episodes:g.episodes,hostility:g.hostility,pressure,response,acceptance,camp,action:result.action,reason:result.reason||'',displaced:result.displaced||[]}))
}
