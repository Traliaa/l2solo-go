// Run in internal/bots/population. No network, server, storage or model.
const {execFileSync}=require('node:child_process')
const {runInNewContext:run}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const src=name=>execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/Bot/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
const econ=name=>src('Economy/'+name)
function fn(s,name){
 const i=s.indexOf('function '+name+'(')
 if(i<0)throw Error(name)
 return s.slice(i,s.indexOf('\n}',i)+2)
}
function load(text,bindings={}){
 const module={exports:{}}
 run(text,{module,require:()=>({}),invoke:()=>({}),...bindings})
 return module.exports
}
const TendencyRoll=load(src('AI/TendencyRoll'))
const learning=src('AI/KnowledgeLearning')
const Learning=run(fn(learning,'learnedError')+'\n'+fn(learning,'stageError')+'\n;({stageError})',{halfLifeOf:()=>3})
const PriceLearning=load(econ('PriceLearning'),{invoke:()=>Learning})
const negotiation=econ('BotNegotiationService')
const policy=run(negotiation.slice(negotiation.indexOf('const PRICE_MODIFIER'),negotiation.indexOf('function summary'))+'\npricePolicy',{
 templateFor:()=>null,BotEconomyPricing:{scalePrice:n=>n},MAX_UNIT_PRICE:1e9,
 BotSocialMemory:{getSnapshot:p=>p,relationship:m=>m.relationship}})
const SELL=1,BUY=3
let deals=0
const MarketCounters={counterOf:()=>1,counter:()=>({deals}),itemDeals:()=>({deals})}
const PriceBelief=load(econ('PriceBelief'),{require:()=>({SELL,BUY}),invoke:()=>MarketCounters})
const PriceDecision=load(econ('PriceDecision'),{require:()=>TendencyRoll,invoke:k=>k.endsWith('PriceBelief')?PriceBelief:{}})
const pricing=econ('MarketPricing')
const prior=()=>({mu:Math.log(120),K:.3})
PriceBelief.prior=prior
const helpers=['bid','rivalMoved','lineState','look'].map(k=>fn(pricing,k)).join('\n')
const BidPurchaseAlternative={cashCap:()=>500,forLine:()=>Infinity,cap:()=>Infinity}
const {look,bid,reasonOf}=run(helpers+'\n'+fn(econ('BoardLook'),'reasonOf')+'\n;({look,bid,reasonOf})',{
 SELL,BUY,PriceBelief,PriceDecision,MarketCounters,beliefFor:prior,BidPurchaseAlternative,
 scalarWorth:()=>190,shotRecipeCap:(s,id,n)=>n,marketFor:(id,ctx,{units})=>({...ctx.market,units}),
 invoke:()=>({hasSource:()=>true,isGradeCrystal:()=>false,gnomeStock:()=>null})
})
const rows=[]
for(let i=1;i<=60;i++){
 const traits={caution:(i%5)/4,assertiveness:(i%4)/3,ambition:(i%7)/6}
 const drive=['progression','social','wealth'][i%3]
 const relationship=['friendly','trusted','wary','familiar','stranger'][i%5]
 const listed=i%2?137:0,base=113+i
 const p=policy({persona:{primaryDrive:drive,traits}},{relationship},{fetchSelfId:()=>102,fetchPrice:()=>base},3,listed?{price:listed}:null)
 const actor=i,experience=i%12,understanding=i%8/7
 const bias=(2*TendencyRoll.roll('n45e',actor,102)-1)*PriceLearning.errorOf(understanding,experience)
 const buy=i%2===0,visit=i%3===0,price=50+i*3,fills=i%4,quantity=i%6+1
 deals=i%22
 const line={ownerId:actor,recordId:7,lineId:9,revision:2,selfId:102,town:'Dion',count:quantity,price,fills,storeType:buy?BUY:SELL,
  pricing:{price,sigma:.23,seenCount:quantity,seenCounter:0,seenFills:0,worth:buy?190:0}}
 const trader={...traits,wait:.12}
 const market={known:true,delayHours:1,applicableUnits:10,buyback:44,ownTrip:0,npcLanded:Infinity,rivals:[],buyersPerHour:3,lot:2}
 const ctx={trader,characterId:actor,visit,market,purchaseCaps:new Map(),travelDetails:()=>({known:true,fees:5})}
 ctx.reviewReasons=new Map([[9,reasonOf(line,ctx,visit)]])
 const belief=prior()
 PriceBelief.learn(belief,PriceBelief.lineObservations(line,belief,ctx))
 const result=look({},[line],ctx)
 const money=80+i*8
 const chosen=bid(102,ctx,{units:8,town:'Dion',money,worth:190,cap:Math.min(190,money),rollKey:['bid',actor,102]})
 rows.push({actor,traits,drive,relationship,base,listed,minimum:p.minimumUnitPrice,maximum:p.maximumUnitPrice,desired:p.desiredUnitPrice,
 experience,understanding,bias,buy,visit,price,fills,quantity,deals,mu:belief.mu,k:belief.K,
 change:result?.reprices[0]?.price||0,withdraw:!!result?.withdrawals.length,money,bid:chosen?.price||0,count:chosen?.count||0})
}
require('node:fs').writeFileSync('testdata/market.jsonl',rows.map(x=>JSON.stringify(x)).join('\n')+'\n')
