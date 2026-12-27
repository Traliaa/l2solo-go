// Generate from internal/siegepreview using only the pinned checkout.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const fs=require('node:fs')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
function source(name){
 return execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
}
function run(name,expr,require=()=>({})){
 return runInNewContext(source(name)+'\n;'+expr,{module:{exports:{}},require})
}
const [towns,cells,zones,dungeons]=run('World/TownRespawn','[module.exports,CELL_TO_GROUP,RESPAWN_ZONES,DUNGEON_REGION_OVERRIDES]')
const gates=run('World/C4GatekeeperTeleports','module.exports',()=>({currentIndex:()=>()=>null}))
const travel=run('Bot/Travel/TravelRoutes','module.exports',p=>p.endsWith('TownRespawn')?towns:gates)
const t=Object.entries(towns.towns).map(([key,v])=>({key,x:v.locX,y:v.locY,z:v.locZ,gate:+Object.keys(travel.GATEKEEPER_TOWNS).find(id=>travel.GATEKEEPER_TOWNS[id]===key)||0}))
const edges=[],checks=[]
for(const a of t){
 for(const b of t){
 const r=travel.route(a.key,b.key)
 checks.push([a.gate,b.gate,r?.fee??-1,r?.hops??-1])
 if(r?.hops===1) {
 const p=r.steps[0]
 edges.push({from:a.key,to:b.key,fee:r.fee,x:p.locX,y:p.locY,z:p.locZ})
 }
 }
}
const shop=source('World/Generics/NpcShopBuyLists')
const [lists,shops]=runInNewContext(shop.slice(0,shop.indexOf('const FALLBACKS'))+'\n;[LISTS,NPC_LISTS]',{require:()=>({})})
const supplies=[]
for(const [npc,keys] of Object.entries(shops)){
 for(const row of keys.flatMap(k=>lists[k]||[])){
 if([2130,2131,168,220,291,1831,1061].includes(row.selfId))supplies.push([+npc,row.selfId,row.price])
 }
}
fs.writeFileSync('travel.json',JSON.stringify({towns:t,cells,zones,dungeons,edges,supplies})+'\n')
fs.writeFileSync('testdata/travel.json',JSON.stringify(checks)+'\n')
console.log(t.length,edges.length,checks.length,supplies.length,JSON.stringify(zones[0]).slice(0,120))
