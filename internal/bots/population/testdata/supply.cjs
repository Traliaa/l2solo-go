// Run from internal/bots/population. Only the pinned upstream policies run.
// World, inventory writes, item prices and clocks are isolated test inputs.
const {execFileSync}=require('node:child_process')
const {runInNewContext:run}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const src=name=>execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],{encoding:'utf8'})
const deps={},get=name=>deps[name.split('/').pop()]||{}
function load(name){
 const module={exports:{}}
 run(src('Bot/'+name),{module,invoke:get,require:get,Date:{now:()=>100000},setTimeout:()=>0})
 return deps[name.split('/').pop()]=module.exports
}
const emit=c=>console.log(JSON.stringify(c))
const target=load('Economy/ConsumableTarget')
const kit=load('Economy/KitRule')
const econ=load('Economy/EconomicValuation')
const prices={1060:20,1061:50,727:60,1539:150,736:100,1835:8}
deps.StaticMerchantPricing={botNpcListPrice:id=>prices[id],botBuyPrice:id=>prices[id]}
deps.BotRoles={isRanged:r=>['mage','archer'].includes(r),shouldRestForMana:()=>false}
const pot=load('AI/HealingPotionStock')
const inv=bag=>Object.fromEntries(Object.entries(bag).map(([selfId,amount])=>[selfId,{selfId:+selfId,amount}]))
for(const [name,hp,role,bag,dangerMoment=false] of [
 ['quick',120,'dps',{1540:1,1061:1}],['save quick',121,'dps',{1540:1}],
 ['melee edge',350,'dps',{1060:1,1061:1}],['ranged',350,'mage',{1061:1}],
 ['small',250,'mage',{1060:1}],['strong',200,'healer',{727:2,1539:1}],
 ['danger',600,'dps',{1060:1},true],['same strength',330,'dps',{727:1,1061:1}],
 ['empty',110,'dps',{}]
]){
 const selected=pot.selectPotion(inv(bag),hp,1000,role,{dangerMoment})
 emit({kind:'potion',name,hp,role,bag,dangerMoment,want:selected?.selfId||0})
}
const shots=src('Inventory/ShotStock')
const beginner=src('Items/C4BeginnerShots')
const section=(s,a,b)=>s.slice(s.indexOf(a),s.indexOf(b,s.indexOf(a)))
const choose=run('const module={};'+beginner+';const BeginnerShots=module.exports;'+
 section(shots,'const SOULSHOT_BY_RANK','// Quest rewards')+
 section(shots,'function choosesBlessed','\n}')+'\n};choosesBlessed')
for(const [name,grade,bag,prefer] of [['normal',0,{2509:2},true],['tutorial',0,{5790:2},true],
 ['blessed',0,{3947:2,5790:4},false],['c grade',2,{},true],['regular',5,{3952:1},false]]){
 const b=choose(null,['none','d','c','b','a','s'][grade],id=>bag[id]||0,()=>prefer,2)
 emit({kind:'charge',name,grade,bag,prefer,want:(b?3947:2509)+grade})
}
for(const [name,props,bag,wallet] of [
 ['basic',{}, {},10000],['stronger',{}, {1539:2,727:1,1060:10,1540:1,5789:50},500],
 ['load',{freeLoad:50},{},10000],['no slots',{slotHours:0},{},500],
 ['no shots',{restockShots:false,shotsPay:false},{1835:5},500],
 ['closed',{closed:true},{736:1},400],['cheap walk',{scrollHours:0.01},{},400],
 ['extra rest',{restUse:4},{},1200],['low cash',{restUse:4},{},200]
]){
 const r={shotUse:40,potionUse:2,restUse:0,freeLoad:1000,slotHours:2,dropLoadPerHour:50,
   restockShots:true,shotsPay:true,scrollHours:0.2,hourAdena:1000,...props}
 const hours=target.bagHours({slotHours:r.slotHours,freeLoad:r.freeLoad,loadPerHour:r.dropLoadPerHour,
  stock:[{use:r.shotUse,mass:2},{use:r.potionUse+r.restUse,mass:10}]})
 const k=kit.kitReader({...r,bagHours:hours,shotsCanRestock:r.restockShots,potionRestUse:r.restUse},
 {shotId:1835,potionId:1061,shots:(bag[1835]||0)+(bag[5789]||0),potions:bag[1061]||0,scrolls:bag[736]||0,
 hour:r.hourAdena,closed:r.closed},wallet,id=>prices[id])
 const stock=pot.stockAmounts({level:20,inventory:inv(bag)},{targetAmount:k.stock('potions').target})
 emit({kind:'kit',name,bag,wallet,rates:r,hours,reserve:k.reserve,
  targets:['potions','scrolls','shots'].map(key=>k.stock(key).target),count:Object.values(stock).reduce((a,b)=>a+b,0)})
}
for(const [name,required,amount,hours,benefit,known=true] of [
 ['worth',false,10,0.2,1],['loss',false,10,1,0.1],['required',true,10,0.05,0],
 ['partial',true,2,0.01,0],['partial worth',true,2,0.01,0.02],['unknown',true,10,0,5,false],
 ['free',false,1,0,0]
]){
 const road={known,hours,fees:0,moneyPrice:0.001}
 const ok=econ.visitPays(road,[{amount,wanted:10,unitPrice:10,valueHours:benefit,required}],road)
 emit({kind:'trip',name,required,amount,road,benefit,ok})
}
deps.Karma={closesTowns:()=>false}
deps.TripPayment={SCROLL_CAST_MS:20000,fee:()=>30,hasActorScroll:b=>b.scroll,actorAdena:b=>b.cash,fareShort:(_,fee,cash)=>cash<fee,payActor(){}}
deps.TownTransitPolicy={townAt:b=>b.inTown?'A':''}
const town=load('AI/BotTownTravel')
for(const [name,distance,scroll,cash,extra={}] of [
 ['boundary',2500,true,50],['cast',2501,true,30],['no scroll',9000,false,80],
 ['poor',9000,true,29],['forced',1,false,30,{forceScroll:true}],
 ['combat',5000,true,60,{combat:true}],['incoming',5000,true,60,{ago:5000}],
 ['clear',5000,true,60,{ago:5001}],['pending',4000,true,50,{arrivalPending:true}],
 ['held',4000,false,20,{walkHeld:true}],['town',4000,true,50,{atTown:true}]
]){
 const session={currentTargetId:extra.combat?5:0,incomingThreatId:extra.ago?5:0,incomingThreatAt:100000-extra.ago,
  spotRelocation:extra.arrivalPending?{arrivalPending:true}:null,townWalkFailed:extra.walkHeld?{spotId:null}:null}
 const bot={cash,scroll,inTown:extra.atTown,fetchLocX:()=>0,fetchLocY:()=>0,fetchLocZ:()=>0,state:{setCasts(){}},moveTo(){}}
 const result=town.request(session,bot,{},{},{announce:false,destinationTown:{name:'A',x:distance,y:0,z:0},forceScrollOfEscape:extra.forceScroll})
 emit({kind:'travel',name,distance,scroll,cash,...extra,result})
}

deps.Formulas={REGEN_TICK_MS:3000}
deps.BotCombatUtility={seatedHpPerMs:a=>a.hpRate/1000,seatedMpPerMs:a=>a.mpRate/1000}
deps.StatsPacket={lineOf:k=>k,hourAdena:m=>m}
deps.RestPolicy={THRESHOLDS:{rested:{hp:0.95,mp:0.95}},sitsForMana:a=>a.mana,petRested:()=>true}
const cold=src('Bot/Population/ColdRest')
deps.ColdRest=run(section(cold,'function requiresManaRecovery','\n}')+'\n}\n'+
 section(cold,'function restSeconds','\n}')+'\n}\n({restSeconds})',{Formulas:deps.Formulas})
const rest=load('AI/RestPotion')
for(const [name,hp,mp,hour,line,mana] of [
 ['profitable',450,100,10000,1,false],['keep last',450,100,10000,3,false],
 ['mana slower',450,1,10000,1,true],['too dear',450,90,1,1,false],
 ['minor wound',870,100,10000,1,false],['small',750,90,10000,1,false]
]){
 const bag={1060:1,1061:2}
 const actor={hpRate:10,mpRate:1,mana,fetchMaxHp:()=>1000,fetchMaxMp:()=>100,fetchHp:()=>hp,fetchMp:()=>mp}
 const choice=rest.betweenFights(actor,{stats:{money:hour,kitRates:line},inventory:inv(bag)})
 emit({kind:'rest',name,bag,hp,mp,hour,line,mana,want:choice?.selfId||0})
}

// Exercise the actual seller selection, virtual wallet and basket grouping
// with fixed targets and an unrestricted cash-only funding adapter.
deps['node:worker_threads']={isMainThread:true}
deps.BotAfkMarketService={buyOrderEscrow:()=>0}
deps.EconomyDiagnostics={active:()=>false}
deps.ItemTemplateIndex={find:()=>({etc:{stackable:true}})}
deps.ArrowStock={isArrow:()=>false,admitted:(_s,_id,n)=>n}
deps.PurchaseFunding={survivalTranche:()=>null,payable:s=>s.adena,packetAfterPurchase(){}}
deps.EconomyContext={keptKit:()=>({})}
deps.TownShotLoad={limitRestock:()=>88}
deps.ShotStock={planForState:()=>({selfId:1835}),restockPlan:()=>({npcAmount:88})}
deps.HealingPotionStock={purchasePotionFor:()=>({selfId:1061}),restockPlan:()=>({amount:5})}
deps.ScrollStock={restockPlan:()=>({amount:1})}
const npc=load('Economy/NpcRestockPlan')
for(const wallet of [0,49,100,300,400,2000]){
 const offers=[[1061,1,60],[1061,2,50],[736,1,100],[1835,2,8]]
 deps.MarketOpportunity={npcOffers:id=>offers.filter(o=>o[0]===id).map(([,sourceId,price])=>({town:'A',sourceId,price}))}
 const rows=npc.collect({currentRegion:'A',adena:wallet,inventory:{}})
 emit({kind:'basket',name:String(wallet),wallet,offers,lines:rows.flatMap(b=>b.lines.map(l=>[b.seller.sourceId,l.selfId,l.amount,l.unitPrice]))})
}
