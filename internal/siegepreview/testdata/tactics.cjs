// Run from internal/siegepreview with the pinned L2Solo checkout next to this repository.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
let now=1000
function load(name,extra=''){
 const src=execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const mod={exports:{}}
 runInNewContext(src+'\n'+extra,{module:mod,require:()=>({classes:{}}),invoke:()=>({etcStatusUpdate:()=>null}),
 Date:{now:()=>now},setTimeout:()=>({unref(){}}),clearTimeout(){}})
 return mod.exports
}
const f=load('Formulas'),c=load('Skills/ChargeLifecycle')
const retreat=load('Bot/AI/BotRetreatPlanner','module.exports.distanceToSegment=distanceToSegment')
for(const men of [10,25,36,44])for(const damage of [1,30,150,500,1500])for(const cancelAdd of [0,-18,-40,-53,-93]){
 const i=damage+men-cancelAdd
 const actor={}
 now=1000
 const cap=1+i%7,need=1+i%3
 for(let j=0;j<=i%10;j++){c.increase(null,actor,1,cap);now+=1000}
 const result=c.consume(null,actor,need)
 const chance=f.calcCastBreakChance({damage,men,cancelAdd})
 const point=(locX,locY)=>({locX,locY})
 const gap=retreat.distanceToSegment(point(men,damage),point(10,0),point(150,cancelAdd))
 console.log(JSON.stringify({men,damage,cancelAdd,cap,need,previous:result.previous,next:result.next,until:actor.chargeExpiresAt||0,chance,gap}))
}
