// Run in internal/bots/population with the pinned sibling repository.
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
const equip=src('AI/BotEquipmentUpgrade'),compat=src('AI/BotEquipmentCompatibility'),weapons=src('AI/BotWeaponCompatibility')
const BotEquipmentCompatibility=run(['isWeaponSlot','equipmentSlotKey','equipmentReplacementConflict'].map(k=>fn(compat,k)).join('\n')+
 '\n;({isWeaponSlot,equipmentSlotKey,equipmentReplacementConflict})')
const BotWeaponCompatibility=run(fn(weapons,'scoreWeapon')+'\n'+fn(weapons,'stopgapWeapon')+'\n;({scoreWeapon,stopgapWeapon})',{isCasterRole:r=>r==='mage'})
const find=run(equip.slice(equip.indexOf('const ARMOR_SLOTS'),equip.indexOf('const UPGRADE_COOLDOWN'))+
 equip.slice(equip.indexOf('function scoreItem('),equip.indexOf('function canApplyNow('))+'\nfindBestUpgrades',{
 BotEquipmentCompatibility,BotWeaponCompatibility,BotRoles:{inferRole:a=>a.role},
 isSuitableItem:(a,i,w)=>!!i?.suitable&&(w||!i.worn),rankAllowed:()=>true,
 ArmorPolicy:{ARMOR_SLOTS:new Set(),completeSets:()=>[]}
})
const cold=src('Economy/ColdCraftingService'),profit=src('Economy/CraftProfitPolicy')
const Profit=run(['requirements','batchesFor','craftableBatches'].map(k=>fn(profit,k)).join('\n')+
 '\n;({requirements,batchesFor,craftableBatches})',{RecipeCatalog:{inputsFor:()=>null}})
const {readyRecipeFor,requiredCraftCount}=run(['hasMaterials','requiredCraftCount','readyRecipeFor'].map(k=>fn(cold,k)).join('\n')+
 '\n;({readyRecipeFor,requiredCraftCount})',{Profit,recipeForState:(s,r)=>r,stationForRecipe:()=>true,
 componentFor:(s,id)=>s.recipes[id],ItemTemplateIndex:{find:()=>({etc:{rank:'c'}})},DataCache:{}})
const rows=[]
for(let i=0;i<48;i++){
 const caster=i%2===0
 const items=[]
 function add(slot,pDef,worn=false,mAtk=0,mp=0){
  const id=items.length+1
  items.push({instance:id+500,id,slot,pDef,pAtk:pDef,mDef:pDef,mAtk,mp,base:100+id,worn,suitable:true})
 }
 add(7,8,true);add(7,15,false,2);add(14,10,false,5);add(8,9,false,0,50)
 add(4,5,true);add(5,1+i%7,true);add(4,6);add(4,5);add(1,7);add(1,4)
 if(i%3===0)add(15,20,true)
 else {add(10,8,true);add(11,9,true)}
 add(10,10+i%5);if(i%4!==0)add(11,10)
 if(i%5!==0)add(15,15+i%11)
 const bag=items.map(x=>({...x,fetchSlot:()=>x.slot,fetchEquipped:()=>x.worn,fetchId:()=>x.instance,
  fetchPrice:()=>x.base,fetchKind:()=>x.slot<=5?'Armor.Jewel':'Armor.Heavy',isWeapon:()=>[7,14].includes(x.slot),
  fetchPAtk:()=>x.pAtk,fetchMAtk:()=>x.mAtk,fetchPDef:()=>x.pDef,fetchMDef:()=>x.mDef,fetchBonusMp:()=>x.mp}))
 const backpack={fetchItems:()=>bag,fetchEquippedWeapon:()=>bag.find(x=>x.worn&&x.isWeapon()),
  fetchPaperdollId:slot=>slot,fetchItemRaw:slot=>bag.find(x=>x.worn&&x.slot===slot)}
 const changes=find({actor:{role:caster?'mage':'fighter',backpack,fetchClassId:()=>0}}).map(x=>({slot:x.slot,instance:x.item.instance,item:x.item.id}))
 const required=[1,3,10,200][i%4],held=i%6,ore=[0,2,8,300][Math.floor(i/4)%4]
 const recipe=(id,input,n,productCount)=>({recipeId:id,productId:id,productCount,materials:[{selfId:input,amount:n}]})
 const recipes={100:recipe(100,101,required,1),101:recipe(101,102,2,2)}
 const state={recipes,inventory:{101:{amount:held},102:{amount:ore}},stats:{equipmentPlan:{recipeId:100,target:{selfId:100}}}}
 const ready=readyRecipeFor(state,recipes[100])
 const stacks=[{selfId:101,id:1,amount:held},{selfId:102,id:2,amount:ore},{selfId:102,id:2,amount:300},{selfId:102,id:3,protected:true,amount:50}]
 const batches=ready?Profit.craftableBatches(stacks,ready,Math.min(64,requiredCraftCount(recipes[100],ready,state))):0
 rows.push({caster,items,changes,required,held,ore,product:ready?.productId||0,batches})
}
require('node:fs').writeFileSync('testdata/equipment.jsonl',rows.map(x=>JSON.stringify(x)).join('\n')+'\n')
