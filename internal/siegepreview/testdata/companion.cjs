// Run from internal/siegepreview with the pinned L2Solo checkout beside the repository.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
function source(name){
 return execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
}
function extract(path,fn,ctx={}){
 const js=source(path), i=js.indexOf('function '+fn+'(')
 if(i<0)throw Error(fn)
 return runInNewContext('('+js.slice(i,js.indexOf('\n}',i)+2)+')',ctx)
}
const transfer=extract('Actor/Generics/ReceivedHit','applyTransferPain',{EffectStats:{add:a=>a.rate}})
const wait=extract('Bot/AI/PetTankRule','ownerWaits')
const heal=extract('Bot/AI/PetHealRule','wantsHeal',{PET_HEAL_BELOW:+source('Bot/AI/PartyHealPolicy').match(/const HEAL_BELOW = ([\d.]+)/)[1]})
for(let i=0;i<96;i++){
 let hp=[1,4,69,70,71,100][i%6], rate=10*(1+i%5), z=[0,4000,4001,250][Math.floor(i/6)%4], hit=11+i
 let summon={fetchHp:()=>hp,fetchLocZ:()=>z,setHp:()=>{}}
 let a=[!!(i%2),!!(i%4<2),i%13,i%17,3,6]
 let [petCanTake,onOwner,ownerHate,petHate,nextHit,petHit]=a
 console.log(JSON.stringify({hp,rate,z,hit,amount:hit-transfer(null,{summon,rate},hit),heal:heal(hp,100),can:petCanTake,on:onOwner,ownerHate,petHate,wait:wait({petCanTake,onOwner,ownerHate,petHate,nextHit,petHit})}))
}
