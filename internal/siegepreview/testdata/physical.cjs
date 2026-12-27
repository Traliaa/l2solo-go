// Run in internal/siegepreview. Read only the pinned Apache-2.0 L2Solo revision.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const {writeFileSync}=require('node:fs')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const deps={}
function original(name,extra=''){
 const src=execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const mod={exports:{}}
 runInNewContext(src+'\n'+extra,{module:mod,require:()=>({classes:{},rules:{}}),utils:{sqrt:Math.sqrt},invoke:n=>deps[n.split('/').pop()]})
 return mod.exports
}
const f=deps.Formulas=original('Formulas')
const r=deps.C4SkillRules=original('Skills/C4SkillRules','module.exports.table=RULES')
const h=original('Combat/HitRules')
const passives={}
for(const id of [113,137,141,144,153,193,198,205,208,209,210,216,217,231,232,233,234,235,236,249,250,251,257,293,316]){
 const rule=r.table[id]
 const {requires,stats,statsByLevel}=rule
 passives[id]={requires,stats,statsByLevel}
}
const write=(path,list)=>writeFileSync(path,list.join('\n')+'\n')
write('passives.json',['{',Object.entries(passives).map(([id,r])=>'  "'+id+'": '+JSON.stringify(r)).join(',\n'),'}'])
const cases=[]
for(const dex of [19,30,39,52])for(const angle of [0,90,180])for(const skill of [0,16,30,347])for(const roll of [0.04,0.27,0.83]){
 const behind=angle===180,front=angle===0,bow=dex===39
 const a={pAtk:620,pAtkRnd:10,critRate:235,critDamageMul:1.3,critDamageAdd:32}
 const d={pDef:430,shieldPDef:130,shieldRate:22,dex}
 const ctx={facing:front,bow,soulshot:roll<.5,power:skill?240:0,blow:skill===16||skill===30,
 skillCritRate:h.physicalSkillCritRate(r.table[skill],40),spreadRng:()=>roll}
 const hit=f.hitChance(90,60+dex,{behind,front,night:bow},dex*5-160)
 const blow=h.blowLandChance(r.table[skill],{dex,behind,front})
 const miss=skill===0?roll>hit:!h.blowLands(r.table[skill],{dex,behind,front},()=>roll)
 const result=miss?{}:skill?h.physicalSkill(a,d,ctx,()=>roll):h.melee(a,d,ctx,()=>roll)
 cases.push(JSON.stringify({dex,angle,skill,roll,hit,blow,miss,...result}))
}
write('testdata/physical.jsonl',cases)
