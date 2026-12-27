// Offline checks against the pinned L2Solo checkout. World services are snapshots.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const deps={
 PartyMarketBreak:{FLOOR_REASONS:['inventory_capacity','inventory_overweight'],bagNeed:m=>m.bag&&{reason:m.bag}},
 RoundLoot:{addTo:(bag,[item])=>({...bag,[item.selfId]:(bag[item.selfId]||0)+item.amount})},
 CraftMaterialParty:{isObjective:()=>false},
 ColdCombatProfile:{profileFor:m=>m},C4SkillRules:{RESURRECT:'resurrect',resolve:s=>s},
 ColdCombatHelpMemory:{eventsFor:()=>[]},
 BotSkillIntent:{usable:(actor,s,reserve)=>!!s&&(actor.mp-s.mp)/100>=reserve,equivalentActive:()=>false},
 EffectStore:{list:()=>[],impairments:()=>({}),BUFF_LIMIT:20,DEBUFF_RESERVED_SLOTS:10,includedInBuffCount:()=>true},
 AttackRange:{isWithinRange:a=>a.anchored,fetchNormalAttackRange:()=>40},
 BotActionFeedback:{blocked:()=>false},SummonControl:{activeSummon:()=>null}
}
function load(file){
 const module={exports:{}}
 const js=execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/'+file+'.js'],
  {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const lookup=key=>deps[key.split('/').pop()]||{}
 runInNewContext(js,{module,require:lookup,invoke:lookup,utils:{}})
 return module.exports
}
deps.Formulas=load('Formulas')
const ai=name=>load('Bot/AI/'+name),pop=name=>load('Bot/Population/'+name)
const heal=ai('PartyHealPolicy'),tactics=ai('PartyClassTactics'),buff=ai('PartyBuffLoadout')
const stay=pop('PartyStay'),loot=pop('PartyAgreement'),revive=pop('ColdPartyRevival')
for(let i=0;i<48;i++){
 const hp=[15,30,35,44,45,50,60,69,70,84,85,100][i%12],mp=[10,30,100,50][Math.floor(i/12)]
 const skill={power:40,mp:8,castMS:100+i*50,kind:i%2?'hot':'heal',ticks:4}
 const score=heal.score({missingHp:100-hp,maxHp:100,power:40,cost:8,castMs:skill.castMS,periodic:i%2===1,ticks:4,recipients:2})
 const priority=heal.raidPriority(hp/100,i%2===0)
 const anchored=i%3!==0,activeMobs=i%4
 const actor={mp,anchored,fetchHp:()=>hp,fetchMaxHp:()=>100,skillset:{fetchSkill:id=>({mp:8,fetchSelfId:()=>id})}}
 const self=tactics.selfAction(actor,{role:'tank',activeMobs,target:{}})
 const facts={dead:i%13===0,bridgeReason:i%9===0?'weapon':'',outleveled:i%7===0,requiredObjective:i%2===0,needEnded:i%3===0,stillRequired:i%5===0,
  clanDuty:i%3===1,bagReason:['inventory_capacity','cleanup','',''][i%4],soloSooner:i%5===1}
 const decision=stay.decide({vitals:{hp:facts.dead?0:hp},bag:facts.bagReason,party:{partyId:7},stats:{partyNeedEnded:facts.needEnded?7:null,equipmentPlan:{requiresParty:facts.stillRequired}}},
  {...facts,bridgeReason:()=>facts.bridgeReason,soloSooner:()=>facts.soloSooner})
 const rng=()=>i/48,roster=[1,2,3].map(characterId=>({characterId,inventory:{}}))
 const agreement=loot.propose(roster[0],roster,{}, {rng})
 const allocation=loot.allocate(roster.map(state=>({state,result:{materialize:{items:state.characterId===2?[1,2,3,4].map(selfId=>({selfId,amount:1,partySpoil:selfId===3})):[]}}})),agreement,
  {rng,takes:(s,bag)=>Object.keys(bag).length<(s.characterId===1?i%3:1),needScore:(s,item)=>(s.characterId+item.selfId)%2})
 const owners=[0,0,0,0]
 for(const row of allocation.memberResults)for(const item of row.result.materialize.items)owners[item.selfId-1]=row.state.characterId
 const distance=i%2?400:401
 const members=roster.slice(0,2).map(({characterId:id})=>({characterId:id,phase:'cold',vitals:{hp:id===1?0:100,maxHp:101+i,mp},
  loc:{locX:id===1?0:distance,locY:0,locZ:0},skills:[{selfId:5,skillType:'resurrect',target:'corpse_player',mp:15,power:40,reuse:30000}]}))
 const rescue=revive.resolve({members,party:{partyId:7},timestamp:1000,episodeId:'e'})
 const effect=['chantOfBattle','Chant of Flame','chant_of_victory','song_of_earth','Holy Weapon','focus'][i%6]
 const family=buff.family(effect,i%7===0?'pAtk':'')
 console.log(JSON.stringify({hp,mp,skill,score,priority:Number.isFinite(priority)?priority:4,anchored,activeMobs,self:self?.skill.fetchSelfId()||0,
  facts,decision,mode:agreement.mode,owners,cursor:allocation.agreement.cursor,distance,restored:rescue?.memberResults[0].result.patch.vitals.hp||0,effect,family}))
}
