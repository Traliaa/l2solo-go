// Run inside internal/siegepreview. Original functions are read only from the pinned checkout.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const deps={C4SkillRules:{}}
function source(name){
 return execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
}
function load(name){
 const mod={exports:{}}
 runInNewContext(source(name),{module:mod,require:()=>({classes:{}}),invoke:n=>deps[n.split('/').pop()]})
 return mod.exports
}
const f=deps.Formulas=load('Formulas'),h=load('Combat/HitRules'),a=load('Social/PvpAggression')
const effects=source('Skills/C4SkillEffects')
function removal(name){
 const start=effects.indexOf('function '+name+'(')
 if(start<0)throw Error(name)
 return runInNewContext('('+effects.slice(start,effects.indexOf('\n}',start)+2)+')',{
  EffectStore:{list:t=>[t],remove:()=>true},cleanupRemovedState(){},hasStats:()=>false,refreshEffects(){}
 })
}
const cancel=removal('applyCancel'),bane=removal('applyBane')
for(const aggression of [0,.25,.5,.75,1])for(const target of [68,76,78,79,84,85])for(const level of [1,2,3,5,12]){
 const damage=target*level+7,reflect=level*10,absorb=6+level,roll=(damage%100)/100
 const melee=h.meleeReflection(damage,reflect,250,false)
 const heal=h.absorbedHp(absorb,melee.damage,81,160)
 const chance=f.calcLethalStrikeChance(76,target,76)
 const hp=a.retreatHp(.15,aggression),escape=a.retreatChance(.15+.45*.7+.25*(1-.4),aggression)
 const buff={level,stackFamily:'mAtk'}
 const cancelled=cancel(null,buff,{},()=>roll).length>0
 const removed=bane(null,buff,{baneStackFamilies:['mAtk']},()=>roll).length>0
 console.log(JSON.stringify({aggression,target,level,damage,reflect,absorb,roll,dealt:melee.damage,reflected:melee.reflected,heal,chance,hp,escape,cancelled,removed}))
}
