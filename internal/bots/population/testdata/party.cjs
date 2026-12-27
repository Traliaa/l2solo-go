// Run from internal/bots/population. No server, database or network.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const deps={
 BotPersona:{of:s=>s.persona},
 BotRoles:{isSpoiler:s=>s.stats.role==='spoiler'},
 PartyRequestPlanner:{closed:s=>s.closed,seeksParty:s=>s.seeking,seeksProgress:()=>false}
}
function load(name,folder='Bot/Population'){
 const module={exports:{}}
 const js=execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/'+folder+'/'+name+'.js'],
  {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const lookup=key=>deps[key.split('/').pop()]
 runInNewContext(js,{module,require:lookup,invoke:lookup})
 return deps[name]=module.exports
}
load('TendencyRoll','Bot/AI')
const rewards=load('PartyRewardMath','Actor')
load('BackgroundPartyAffinity')
load('PartyMemoryPreference')
const persona=load('PersonaPartyPolicy')
const composition=load('BackgroundPartyComposition')
const ids=rows=>rows.map(s=>s.characterId)
for(let i=0;i<48;i++){
 const pool=[],states=[]
 for(let j=1;j<=8;j++){
  const role=['dps','healer','tank','buffer','crafter','spoiler','healer','tank'][(i+j)%8]
  const level=Math.max(1,(i%4===0?3:30)+(j*7+i)%9-4)
  const clan=(j+i)%3,requested=j<=i%5,required=requested&&j===1,seeking=j===3
  const closed=j===7&&i%2===0,waiting=j===6&&i%3===0
  const drive=['social','progression','wealth'][j%3]
  const traits={sociability:(j%5)/5,commitment:.6,empathy:.3,caution:.8,ambition:.45}
  const history={},memory={}
  const peer=j%8+1
  history[peer]={runs:(i+j)%5,lastGroupedAt:1}
  memory[peer]={trust:(i*j)%12-5,affinity:3,hostility:1,fear:0}
  const intentKey='spot'+i
  const profile=j%4?{traits,primaryDrive:drive}:null
  pool.push({id:j,role,level,clan,requested,required,seeking,closed,waiting,drive,persona:profile?.traits,history,memory,intentKey})
  states.push({characterId:j,level,clanId:clan,closed,seeking,spotId:intentKey,persona:profile,
    stats:{role,partyHistory:history,coldCompetition:{wait:waiting},partyRequest:{priority:required?'required':''}}})
 }
 const available=states.filter(s=>!s.closed&&!s.stats.coldCompetition.wait&&persona.backgroundIntent(s).accept)
 const asked=available.filter(s=>pool[s.characterId-1].requested)
 const options={anchorIds:new Set(ids(asked)),maxSize:2+i%5,minSize:2,
  memory:{assess:(a,b)=>({ready:true,personal:pool[a.id-1].memory[b.id]})}}
 let group=composition.selectMembers(asked,options)
 if(!group.length)group=composition.selectMembers(available,options)
 const leader=composition.chooseLeader(group)?.characterId||0
 const shares=rewards.sharesForLevels(group.map(s=>s.level),103,17)
 const recruits=composition.selectRecruits(group.slice(0,2),available,options)
 console.log(JSON.stringify({pool,maximum:options.maxSize,willing:ids(available),members:ids(group),leader,shares,recruits:ids(recruits)}))
}
