// Run from internal/bots/population. Only pinned pure functions execute.
// Catalog, reachable route costs, beliefs and market outcomes are fixtures.
const {execFileSync}=require('node:child_process')
const {runInNewContext:run}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const src=name=>execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/Bot/'+name+'.js'],{encoding:'utf8'})
function fn(s,name){
 const i=s.indexOf('function '+name+'(')
 if(i<0) throw Error(name)
 return s.slice(i,s.indexOf('\n}',i)+2)
}
function load(file,invoke=()=>({})){
 const module={exports:{}}
 run(src(file),{module,invoke,require:invoke})
 return module.exports
}
const wish=src('Economy/WishNetwork')
const queue=run(['nonnegative','fundable','cashCharge','reservePaid'].map(k=>wish.split('\n').find(l=>l.startsWith('const '+k+' ='))).join('\n')+'\n'+wish.slice(wish.indexOf('const flooredValue ='),wish.indexOf('// Within a tier'))+fn(wish,'moneyQueue')+'\nmoneyQueue',{})
const TendencyRoll=load('AI/TendencyRoll')
const PriceDecision={chooseByValue:run('const NEAR_BEST = 0.02;'+fn(src('Economy/PriceDecision'),'chooseByValue')+'\nchooseByValue',{TendencyRoll})}
const Valuation=load('Economy/EconomicValuation')
const disposition=run(fn(src('Economy/MarketPricing'),'disposition')+'\ndisposition',{
 Valuation,PriceDecision,invoke:()=>({isGradeCrystal:i=>i.selfId===1458}),
 priceForSale:(id,ctx)=>ctx.priced,stockQuotePrice:()=>null,bestAnswer:()=>null
})
let rate=1
const pricing=load('Economy/BotEconomyPricing',()=>({profile:()=>({adena:rate})}))
const BotMarketPricing=load('Economy/BotMarketPricing',()=>pricing)
const items=src('Economy/ItemDisposition')
const price=run(fn(items,'saleEnchant')+'\n'+fn(items,'priceFor')+'\npriceFor',{BotMarketPricing})
const gear=src('AI/GearAcquisitionPlanner')
const select=run(['slotPriority','itemScore','shortlistCandidates','progressionPriceCap','opportunityScore'].map(k=>fn(gear,k)).join('\n')+
 '\n(function(state,allCandidates,requiredRank,hasCurrentGradeWeapon){const options={spots:[1],allowedRecipeIds:[]}, missingDualSword=false;'+
 gear.slice(gear.indexOf('const weaponFirst ='),gear.indexOf('\n}',gear.indexOf('const weaponFirst =')))+'\n})',{
 BotEquipmentCompatibility:{isWeaponSlot:s=>[7,14].includes(s)},ARMOR_SLOTS:new Set([6,9,10,11,12,15]),JEWEL_SLOTS:new Set([1,2,3,4,5]),
 roleFor:()=>'',classIdFor:()=>0,inventoryItems:()=>[],currentSlotScore:()=>0,
 BotWeaponCompatibility:{scoreWeapon:(p,m)=>2*p+m},candidateEffort:c=>c.effort||Infinity
})
const rows=[]
for(let id=1;id<=48;id++){
 const item=id%4===0?1458:2000+id,base=1001,point='тест🌲'+id,enchant=id%2
 rate=[1,2,.5,1e8][id%4]
 BotMarketPricing.useNpcOfferSnapshot([{selfId:item,price:1300}])
 const nominal=price({characterId:id},{selfId:item,enchant},{template:{price:base}})
 const v={reference:600,useful:id%3?650:0,caution:.4,wait:.5,room:id%5!==0,marketOnly:item===1458,askKnown:id%2===0,askPrice:900,askMoney:700,sold:3,residual:1,delay:id%3,marketUnits:4}
 const rollKey=['dispose',id,item,point]
 const ctx={priced:{market:{units:4,buyback:500},belief:{mu:Math.log(v.reference)},ask:{price:v.askPrice,money:v.askMoney,sold:3,residual:1,delayHours:v.delay,known:v.askKnown}},
 economy:{worth:()=>v.useful},moneyPrice:.001,trader:{caution:.4,wait:.5}}
 const action=disposition({selfId:item,count:4},ctx,{room:+v.room,rollKey}).action
 const wishes=[{key:'stock:a',price:20,reserved:20,valueHours:.1,progressionPriority:1},
 {key:'gear',price:1000,progressionPriority:1,valueHours:.25,supported:id%4!==0,worth:id%5?1000:500},
 {key:'cheap',price:10,valueHours:.2},{key:'other',price:45,valueHours:.1,resolved:id%2===0}]
 const wallet=id*50,q=queue(wishes,wallet,150,.001)
 const level=20+id%20,covered=id%2===0
 const candidates=[7,14,7,7,6,9].map((slot,i)=>({id:i+1,slot,grade:1,base:(i+1)*70000,pAtk:10+i,mAtk:2,pDef:12+i,effort:id%3===0&&i<3?0:4}))
 const goal=select({characterId:id,level},candidates.map(c=>({item:{selfId:c.id,etc:{slot:c.slot},template:{price:c.base},stats:c},effort:c.effort})),'d',covered)
 rows.push({id,item,point,rate,enchant,nominal,v,action,roll:TendencyRoll.roll(...rollKey),wallet,wishes:wishes.map(w=>({...w,priority:w.progressionPriority,unsupported:w.supported===false,unresolved:w.resolved===false})),
 gap:q.gap?.key||'',available:q.available,money:q.moneyPrice,funded:q.queue.filter(w=>w.funded).map(w=>w.key),level,covered,candidates,goal:goal?.item.selfId||0})
}
require('node:fs').writeFileSync('testdata/economy.jsonl',rows.map(row=>JSON.stringify(row)).join('\n')+'\n')
