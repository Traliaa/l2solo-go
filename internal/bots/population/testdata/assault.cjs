// Synthetic siege profiles. No network access, world writes or upstream changes.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const deps={
 'gludio_siege.json':{id:1,artifact:{},herald:{}},
 'c4_castle_sieges.json':{castles:[],npcs:[]},
 'c4_castle_services.json':{castles:[{id:1,npcs:[]}],taxRegions:{}},
 ClanService:{findById:id=>({id})},GeodataEngine:{hasLineOfSight:()=>true},
 BotSiegeProfiles:{profileFor:()=>profile}
}
function load(name){
 const module={exports:{}}
 const js=execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/Siege/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const resolve=p=>deps[p.split('/').pop()]||{}
 runInNewContext(js,{module,structuredClone,require:resolve,invoke:resolve})
 return deps[name]=module.exports
}
const rules=load('Rules'), plan=load('BotAttackPlan'), {CastleSiege}=load('CastleSiege')
const pt=locX=>({locX,locY:0,locZ:0})
const profile={camp:pt(0),approaches:[{door:1,outside:pt(300)},{door:2,outside:pt(2200)}]}
const noop=()=>{}
for(let i=0;i<96;i++){
 const owner=[0,8,9][i%3],multi=!!(i&1),other=!!(i&2),sealed=!!(i&4)
 const hp=[20000+(i%8)*100000,150000+(i%7)*120000]
 const melee=i%6,engine=i%5!==0
 const siege=Object.assign(Object.create(CastleSiege.prototype),{
  config:{interval:100000,applicationLead:100,duration:1000},clock:()=>100,
  definition:{artifacts:multi?[{npcId:21},{npcId:22}]:[{npcId:21}]},
  artifacts:new Set(),doors:new Map(hp.map((h,j)=>[j+1,{fetchHp:()=>h,isDead:()=>false}])),
  guards:new Map(Array.from({length:i%11},(_,j)=>[j,{spawnOrigin:pt(330)}])),
  state:{owner,startsAt:1,endsAt:1000,registrations:{7:'attacker',...(other?{10:'attacker'}:{}),...(owner?{11:'defender'}:{})},
   battle:{...rules.freshBattle(owner),seals:sealed?{22:7}:{},flags:{7:{hp:10}}},botAttacks:{7:{parties:[[1]]}}},
  ownsAnotherCastle:()=>false,participant:()=>'attacker',notify:noop,clearBattleObjects:noop,
  replaceDoors:noop,rebuildBattle:noop,evictInside:noop,refreshClanInfo:noop,commit(next){this.state=next}
 })
 const choice=plan.selectApproach(siege,engine?[{}]:[],melee)
 const target={siegeKey:21,fetchName:()=>''}
 siege.artifacts.add(target)
 siege.capture({fetchClanId:()=>7},target)
 const state=siege.state
 console.log(JSON.stringify({i,owner,multi,other,sealed,hp,melee,engine,door:choice?.door||0,golem:!!choice?.golem,
 winner:state.owner,finished:!state.battle,until:state.botGarrison?.until||0,
 sides:state.battle?[7,8,9,10,11].map(id=>rules.side(state,id)||''):[]}))
}
