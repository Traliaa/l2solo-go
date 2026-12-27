// From internal/bots/population. Extract the selected-target branch and its
// recursive helpers from the local reference. No world or board is loaded.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const js=execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/Bot/AI/GearAcquisitionPlanner.js'],{encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
function fn(name){
 const i=js.indexOf('function '+name+'(')
 if(i<0) throw Error(name)
 return js.slice(i,js.indexOf('\n}',i)+2)
}
const raw=fn('rawPlanFor')
const logic=['candidateEffort','marketEffort','sourceEffort','missingMaterials','hasReadyCraftComponent','farmSourceForMaterial'].map(fn).join('\n')+
 '\nfunction choose(target,state,planningOptions,options=planningOptions){\n'+raw.slice(raw.indexOf('const spots = options.spots || [];'))+
 '\n;({choose,candidateEffort})'
const {choose,candidateEffort}=runInNewContext(logic,{
 PurchaseFunding:{spendable:s=>s.cash},expectedAdenaPerKill:s=>s.perKill,
 combinationPurchase:()=>null,combinationBladeMarketPlan:()=>null,combinationMetadata:()=>null,
 C4RecipeItems:{resolveByRecipeId:()=>null,resolveByProductId:()=>null},
 inventoryMap:inv=>new Map(Object.entries(inv).map(([id,row])=>[+id,row.amount])),
 sourceForItem:(id,spots,s)=>s.drops[id],bestSourceForState:x=>x,
 soloSafeForSource:(s,x)=>!x.unsafe,partyNeedAssessmentForSource:(s,x)=>({need:x.unsafe?'required':'solo_ok'}),
 catalogItem:selfId=>({selfId}),marketOfferForTarget:(item,s)=>s.offers[item.selfId],
 marketTerms:(s,o)=>o,rankIndex:x=>+x,GearLifecycle:{phaseFor:()=>''},roleFor:()=>'',RATE_MODEL_VERSION:1
})
const rows=[]
for(const grade of [1,2,3])for(const cash of [0,200])for(const price of [0,160])for(let mode=0;mode<10;mode++){
 const item={selfId:100,etc:{rank:String(grade)}}
 const recipe=(id,part,amount)=>({recipeId:id,productCount:2,materials:[{selfId:part,amount}]})
 const target={item,recipe:mode===0?null:recipe(100,101,3)}
 const recipeCatalog=new Map([[101,recipe(101,102,2)]])
 const options={spots:[1],allowedRecipeIds:new Set([101]),recipeCatalog}
 const offers={}
 if(price)offers[100]={price,sourceType:'npc'}
 if(mode===4||mode===5)offers[101]={price:60,sourceType:'board',count:mode===4?3:1}
 const drops={}
 const drop=(id,y,unsafe=false)=>drops[id]={expectedYield:y,unsafe,npcId:id+10,spotId:'forest'}
 if(mode<7)drop(100,mode===1?.5:.05,mode===2)
 if(mode!==6&&mode!==9)drop(102,.2)
 if(mode===3)drop(101,.5)
 const inventory={101:{amount:mode===7?3:0},102:{amount:mode===8?4:0}}
 const state={cash,inventory,drops,offers,perKill:5}
 const effort=candidateEffort(target,state,options)
 const a=choose(target,state,options)
 rows.push({grade,cash,mode,offers,bag:{101:inventory[101].amount,102:inventory[102].amount},
  drops:Object.fromEntries(Object.entries(drops).map(([id,x])=>[id,{spot:x.spotId,npc:x.npcId,yield:x.expectedYield,requiresParty:x.unsafe}])),
  effort:Number.isFinite(effort)?effort:0,status:a.status,strategy:a.strategy,party:a.requiresParty,
  kills:a.expectedKills,cost:a.expectedEffort,next:a.next?.itemId||0,amount:a.next?.amount||0})
}
require('node:fs').writeFileSync('testdata/acquisition.jsonl',rows.map(x=>JSON.stringify(x)).join('\n')+'\n')
