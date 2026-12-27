// Run from internal/siegepreview with the same local checkout as magic.cjs.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
function original(name){
 const src=execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const mod={exports:{}}
 runInNewContext(src,{module:mod,require:()=>({classes:{}}),utils:{sqrt:Math.sqrt}})
 return mod.exports
}
const f=original('Formulas'),p=original('ClassProgression')
const lineage=Array.from({length:119},(_,i)=>p.lineage(i))
const samples=[]
for(const shot of [0,1,2])for(const wit of [0,12,20,26,35,50])for(const add of [-25,0,30,400]){
 const options={spiritshot:shot>0,blessedSpiritshot:shot===2,magic:true,magicCritical:add>0}
 samples.push({shot,wit,add,rate:f.magicCriticalRate({wit,weapon:true,multiplier:1.5,add}),
 damage:f.calcMagicDamage(600,55,350,options),heal:f.calcHealAmount(200,options),
 time:f.calcSkillHitTime(1800,440,options),
 chance:f.calcSkillEffectSuccessRate({...options,baseChance:wit+10,attackerLevel:72,targetLevel:71,mAtk:600,mDef:350})})
}
console.log(JSON.stringify({lineage,samples},null,1))
