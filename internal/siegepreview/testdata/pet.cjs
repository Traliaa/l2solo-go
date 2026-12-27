// Run from internal/siegepreview with the pinned local checkout.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
function source(name){
 return execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/Pets/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
}
const rules=source('PetRules'),mount=source('PetMount')
const db=new Map()
const api=runInNewContext(rules.slice(rules.indexOf('function levelPenalty'),rules.indexOf('function skillLevel'))+
 mount.slice(mount.indexOf('function stats(actor)'),mount.indexOf('module.exports')) .replace('function stats(actor)','function ride(actor)')+
 ';({levelPenalty,deathLoss,ride})',{stats:(_,l)=>db.get(l)})
for(let i=0;i<160;i++){
 const level=i%80+1,delta=10000+i*127,gap=i%20-2
 db.set(level,{exp:1000});db.set(level+1,{exp:1000+delta})
 const pet={petData:{},fetchLevel:()=>level,fetchPAtk:()=>300,fetchCollectiveRunSpd:()=>200,fetchCollectiveWalkSpd:()=>100}
 const {pAtk,run}=api.ride({mounted:true,pet,fetchLevel:()=>level-gap})
 console.log(JSON.stringify({level,delta,gap,pAtk,run,loss:api.deathLoss(1,level),penalty:api.levelPenalty(level,level-gap)}))
}
