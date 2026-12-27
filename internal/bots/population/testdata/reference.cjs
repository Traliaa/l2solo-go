// From the Go repository root, run node internal/bots/population/testdata/reference.cjs.
// Evaluate only the pinned policy methods, never the upstream server or database.
const {execFileSync} = require('node:child_process')
const {runInNewContext: run} = require('node:vm')
const rev = 'a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const source = file => execFileSync('git',['-C','../L2Solo','show',
  rev+':src/GameServer/Bot/Population/'+file+'.js'],{encoding:'utf8'})
function section(src,start,end) {
  const a=src.indexOf(start), b=src.indexOf(end,a+start.length)
  if(a<0 || b<0) throw Error(start)
  return src.slice(a,b)
}
const service=source('PopulationService'), hot=source('HotActivation')
const act=run(section(hot,'const HOT_PLANS','// An activation')+
  section(hot,'function activationPlan','function distance2d')+'activationPlan')
const errands={exports:{}}
run(source('BotErrands'),{module:errands})
const cooldown={exports:{}}
run(source('Cooldown'),{module:cooldown,require:()=>({}),invoke:()=>({
  fetchVisibleRealPlayers:s=>s.visible?[{actor:{},accountId:'user'}]:[]
})})
const keep=section(source('PopulationConfig'),'const HOT_HYSTERESIS','module.exports')
const methods=section(service,'    activationCandidate(state) {','    showWalkersNear(loc,')+
  section(service,'    cooldownEligibleHot() {','    formationEnded() {')
const now=1000000
const point=x=>({x,y:0})
const row=(id,x,activity='hunting',extra={})=>({id,at:point(x),activity,...extra})
const body=(id,x,extra={})=>({id,at:point(x),...extra})
const scenarios=[
 {name:'priority',players:[0],limit:2,refuse:[1],cold:[
   row(1,1),row(2,2,'dead'),row(3,3,'shopping'),row(4,4),row(5,7600,'crafting',{craftShop:true})]},
 {name:'eligibility',players:[0],cold:[
   row(1,1,'traveling'),row(2,2,'pk_hunting'),row(3,3,'merchant'),row(4,4,'crafting'),
   row(5,5,'shopping',{supplyErrand:true}),row(6,6,'crafting',{craftShop:true,mammonReturn:true}),
   row(7,7,'resting'),row(8,7601),row(9,7600,'shopping',{needsRest:true})]},
 {name:'shared budget',players:[0,10000],limit:2,cold:[row(2,5000),row(1,5000),row(3,10001)]},
 {name:'radius and grace',players:[0,30000],hot:[
   body(1,9000),body(2,9001,{age:120000}),body(3,10000,{age:119999}),body(4,29999),body(5,15000)]},
 {name:'hysteresis',radius:10000,players:[0],hot:[body(1,11400),body(2,11401)]},
 {name:'batch before trade check',players:[0],batch:2,hot:[body(1,11000),body(2,13000,{trade:true}),body(3,12000)]},
 {name:'no players',players:[],refuse:[2],hot:[body(3,5),body(2,8),body(1,9),body(4,0,{age:1})]},
 {name:'exclusions',players:[],hot:[
   body(1,0,{chatArrival:true}),body(2,0,{plan:'merchant'}),body(3,0,{plan:'merchant',coldCraft:true}),
   body(4,0,{pkProfile:true}),body(5,0,{siegeParty:true}),body(6,0,{clanQuest:true}),
   body(7,0,{companion:true}),body(8,0,{following:true}),body(9,0,{plan:'pk_hunting'})]},
 {name:'holds',players:[],hot:['paused','competitionCommit','defense','revenge','provocation','clanAmbition',
   'returningSupply','trade','activeTrade','negotiation','dead','visible'].map((flag,i)=>body(i+1,0,{[flag]:true}))}
]
async function check(s){
 const accepted=new Set(), attempts=[],holds={}
 const sessions=(s.hot||[]).map(h=>({...h,accountId:'bot_'+h.id,
   actor:{fetchLocX:()=>h.at.x,fetchLocY:()=>h.at.y,state:{fetchDead:()=>h.dead}},
   populationHotAt:h.age?now-h.age:0,chatArrivalActive:h.chatArrival,coldCraftState:h.coldCraft,
   botSiegeParty:h.siegeParty,clanAllianceQuest:h.clanQuest,partyCompanion:h.companion,
   followPlayerSession:h.following,constActivityPaused:h.paused,hotCompetitionCommit:h.competitionCommit,
   pvpDefense:h.defense,pvpRevenge:h.revenge,pendingPvpProvocation:h.provocation,
   clanAmbitionActive:h.clanAmbition,supplyErrandPhase:h.returningSupply?'returning':'',activeNegotiation:h.negotiation}))
 const Config={activationRadius:s.radius||7600,cooldownRadius:9000,cooldownGraceMs:120000,
   cooldownBatchSize:s.batch||20,maxActivationsPerScan:s.limit||6}
 run(keep,{PopulationConfig:Config})
 const api=run(section(service,'function distance2d(','const PopulationService =')+'({'+methods+'})',{
   Config,Date:{now:()=>now},invoke:()=>({sessions}),PlayerRings:{publish(){}},BotErrands:errands.exports,
   ACTIVATION_BUSY_FLAGS:['supplyErrand'],FloorAwareActivationPolicy:{filterCandidates:accepted=>({accepted})},
   Metrics:{recordActivationRefusal(){}},logPartyFailure(){},
   LifeState:{coldNear:async(loc,r,n)=>(s.cold||[]).filter(c=>!accepted.has(c.id)&&Math.abs(c.at.x-loc.locX)<=r)
    .sort((a,b)=>Math.abs(a.at.x-loc.locX)-Math.abs(b.at.x-loc.locX)||a.id-b.id).slice(0,n)
    .map(c=>({...c,characterId:c.id,stats:c}))}
 })
 Object.assign(api,{activationSettled:new Set(),showWalkersNear(){},isRestingActivationState:c=>c.needsRest,
   realPlayerSessions:()=>s.players.map((x,i)=>({actor:{fetchLocX:()=>x,fetchLocY:()=>0,fetchLocZ:()=>0,fetchId:()=>i+1}})),
   requestActivation:async(c,_,opts)=>{
     attempts.push('hot:'+c.id+':'+act(c,opts))
     const ok=!s.refuse?.includes(c.id)
     if(ok)accepted.add(c.id)
     return {ok,id:c.id}
   },
   cooldownSession:async h=>{
     const result=cooldown.exports.canCooldown(h)
     if(!result.ok){holds[h.id]=result.reason;return result}
     attempts.push('cold:'+h.id)
     return {ok:!s.refuse?.includes(h.id),id:h.id}
   }})
 const activated=await api.activateNearPlayers(),cooled=await api.cooldownEligibleHot()
 s.want={attempts,held:holds,activated:activated.map(x=>x.id),cooled:cooled.map(x=>x.id),more:api.activationRowsLeft}
}
async function main(){
 for(const s of scenarios)await check(s)
 console.log(scenarios.map(s=>JSON.stringify(s)).join('\n'))
}
main().catch(e=>{console.error(e);process.exitCode=1})
