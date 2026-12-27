// Run in internal/siegepreview. Only local pinned original JS is read.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const roles=['healer','buffer','mage','tank','archer','fighter']
const classes=[16,17,12,5,9,2]
const deps={
 BotRoles:{classIdOf:a=>a.base,inferRole:a=>a.role,isSummoner:()=>false},
 ClassProgression:{learningLevels:()=>new Map(classes.map(id=>[id,new Map()])),getThirdClass:()=>null},
 BotEquipmentCompatibility:{profileFor:()=>({})},EffectRestrictions:{canCast:()=>true}
}
function load(name){
 const js=execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+(name==='Formulas'?'':'Bot/AI/')+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const mod={exports:{}}
 const resolve=p=>deps[p.split('/').pop()]||{classes:{}}
 runInNewContext(js,{module:mod,require:resolve,invoke:resolve})
 return mod.exports
}
const formulas=load('Formulas')
const policy=load('BotClassPolicy'), intent=load('BotSkillIntent')
for(const [i,role] of roles.entries())for(const pvp of [false,true])for(const mp of [9,10,19,20,29,30,39,40,54,55,70,100]){
 const actor={role,base:classes[i],fetchHp:()=>100,fetchMp:()=>mp,fetchMaxMp:()=>100}
 const profile=policy.profileFor(actor,{pvp,party:true})
 const reserve=policy.offensiveMpReserve(profile,role,pvp)
 const can=intent.usable(actor,{fetchConsumedMp:()=>10},reserve)
 const might=policy.buffUseful(actor,'might'),empower=policy.buffUseful(actor,'empower')
 const attackerLevel=55+i*4,targetLevel=mp,magicLevel=pvp?23:0,resistModifier=i/4
 const chance=formulas.calcSkillEffectSuccessRate({magic:pvp,baseChance:80,attackerLevel,targetLevel,magicLevel,mAtk:600,mDef:350,resistModifier})
 console.log(JSON.stringify({role,base:actor.base,pvp,mp,reserve,can,might,empower,attackerLevel,targetLevel,magicLevel,resistModifier,chance}))
}
