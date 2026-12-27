// Run inside internal/siegepreview with L2Solo checked out alongside the project.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const js=execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/World/Generics/NpcShopBuyLists.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
const tax=js.slice(js.indexOf('function withTax('),js.indexOf('\n}',js.indexOf('function withTax('))+2)
const lists=js.slice(js.indexOf('const ADEN_PET_SUPPLY_BASE'),js.indexOf('const LISTS ='))
const shops=runInNewContext(tax+'\n'+lists+'\n;[withTax(ADEN_PET_SUPPLY_BASE,1.2),withTax(GIRAN_PET_SUPPLY_BASE,1.2)]')
for(const [i,stock] of shops.entries()){
 for(const item of stock)console.log(JSON.stringify([i===0?7731:7829,item.selfId,item.price]))
}
