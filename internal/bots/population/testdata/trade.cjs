// Run in internal/bots/population. Extract pure branches from pinned sources.
const {execFileSync}=require('node:child_process')
const {runInNewContext:run}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const src=name=>execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/Bot/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
function fn(s,name){
 const i=s.indexOf('function '+name+'(')
 if(i<0)throw Error(name)
 return s.slice(i,s.indexOf('\n}',i)+2)
}
const moduleForRoll={exports:{}}
run(src('AI/TendencyRoll'),{module:moduleForRoll})
const TendencyRoll=moduleForRoll.exports
let e
const beliefModule={exports:{}}
const MarketCounters={itemPriceEvidence:()=>({logMedian:Math.log(e.median),deals:e.deals}),
 firstPrice:()=>e.first,counterOf:()=>1,indexOf:()=>e.index}
const beliefSrc=src('Economy/PriceBelief')
run(beliefSrc.replace(fn(beliefSrc,'demandValue'),'function demandValue(){return demandInput()}'),{
 module:beliefModule,require:()=>({SELL:1,BUY:2,active:()=>false}),invoke:()=>MarketCounters,demandInput:()=>e.demand
})
const PriceBelief=beliefModule.exports
const price=src('Economy/PriceDecision')
const methods=['phi','saleUtility','purchaseCost','saleOutcome','willingUnitsAt','demandAtPrice','nearBest','prepareAskGrid','chooseAsk','chooseBid']
const constants=price.split('\n').filter(l=>/^const (GRID|NEAR_BEST|PERCEPTION|nearFloor) =/.test(l))
const {chooseAsk,chooseBid}=run(constants.concat(methods.map(k=>fn(price,k))).join('\n')+'\n;({chooseAsk,chooseBid})',{TendencyRoll,PriceBelief})
const query=src('Economy/OfferQuery')
const better=run(fn(query,'fill')+'\n'+fn(query,'betterOffer')+'\nbetterOffer',{lineCount:l=>l.count})
const rows=[]
for(let i=1;i<=72;i++){
 e={median:100+i,deals:i%14,ask:150,bid:95,first:120,demand:105,index:i%2?.2:null}
 const b=PriceBelief.prior(100+i,{knowledgeEnabled:false,board:{first:(_,side)=>({price:side===1?e.ask:e.bid})}})
 const trader={assertiveness:(i%5)/5,caution:(i%4)/4,wait:.1*(i%3)}
 const key=['dispose',i,102,'day','ask'],units=i%12+1
 const f={evidence:e,known:i%13!==0,demand:i%19,delay:i%6,ownTrip:5,npcLanded:180,keep:50,current:i%3?0:109,
  rivals:[{landed:118,units:i%4}]}
 const market={...f,demand:undefined,units,applicableUnits:f.demand,delayHours:f.delay,keepValue:f.keep,buyback:50,
  lot:i%3+1,buyersPerHour:i%7,purchaseCap:i%2?112.5:undefined}
 const ask=chooseAsk(b,market,trader,key,f.current)
 const terms={units,lot:market.lot,buyersPerHour:market.buyersPerHour,worth:100+i,cap:155,current:i%2?90:0,purchaseCap:market.purchaseCap}
 const bid=chooseBid(b,market,trader,terms,key,terms.current)
 const towns=['Dion','Giran'].map((town,k)=>({town,trip:k?5:i%16,npc:90+k,npcPrice:k?15:0,
  lines:[{price:1,owner:10,count:100},{price:8+k,owner:11,count:i%7+1,claimed:1},{price:11+k,owner:12,count:4},{price:17,owner:13,count:6}]
  .map((l,j)=>({...l,item:102,record:j+1,line:1,revision:1}))}))
 const money=10+i*2,maxPrice=i%2?16:13
 let order=null
 for(const t of towns)order=better(order,{money,maxPrice,excludeOwner:10,countOf:l=>l.count-(l.claimed||0)},units,t.town,t.trip,t.npcPrice,t.lines.map(l=>({...l,ownerId:l.owner})))
 rows.push({id:i,f,trader,terms,mu:b.mu,k:b.K,ask:ask.price,npc:ask.npc,sold:ask.sold||0,bid:bid?.price||0,book:{towns,maxPrice},money,
  town:order?.town||'',cost:order?.cost||0,count:order?.units||0,remainder:order?.npc||0})
}
require('node:fs').writeFileSync('testdata/trade.jsonl',rows.map(x=>JSON.stringify(x)).join('\n')+'\n')
