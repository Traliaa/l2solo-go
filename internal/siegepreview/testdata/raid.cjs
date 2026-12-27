const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const fs=require('node:fs'), path=require('node:path')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const source=execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/Skills/C4SkillRules.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
const data=name=>JSON.parse(fs.readFileSync(path.join(process.env.SIEGE_DATA,name+'.json'),'utf8'))
const rules=runInNewContext(source+'\n;module.exports',{module:{exports:{}},require:()=>({rules:{}})})
const grand=data('RaidBoss/c4_grand_bosses')
const sources=['c4_raid_bosses','c4_low_level_raid_bosses','c4_raid_boss_minions']
const templates=[...data('Npcs/Skills/active'),...data('Skills/Passive/passive'),...sources.flatMap(x=>data('Npcs/Skills/'+x+'_templates')),...grand.skillTemplates]
const ranks=[...sources.flatMap(x=>data('Npcs/Skills/'+x)),...grand.skillRows]
const all={}
for(const row of ranks){
 const t=templates.find(x=>x.selfId===row.skillId)
 if(!t)continue
 const l=t.levels.find(x=>x.level===row.level)
 if(!l&&t.template.passive){all[t.selfId]??={};all[t.selfId][row.level]=rules.resolve({...t.template,level:row.level,selfId:t.selfId});continue}
 if(!l)throw Error(JSON.stringify(row))
 const r=rules.resolve({...t.template,...t.time,...l,selfId:t.selfId})
 if(t.template.passive&&r.skillType!=='passive')continue
 all[t.selfId]??={}
 all[t.selfId][l.level]=r
}
// Export only the derived combat parameters. Ranks and templates stay in the operator pack.
const table=[]
for(const [id,levels] of Object.entries(all))for(const [level,r] of Object.entries(levels)){
 const stats=r.stats||{}
 if(r.skillType==='passive'&&!Object.keys(stats).length)continue
 const record={id:+id,level:+level,kind:r.skillType,effect:r.effect,area:r.sourceTarget,radius:r.radius,
 chance:r.baseLandRate,magic:r.isMagic??(r.trait==='magic'),duration:r.durationMs,
 cast:r.hitTime,reuse:r.reuseTime,cost:r.mpConsume,power:r.power??r.healPower,
 range:r.castRange,stats:Object.keys(stats).length?stats:undefined,
 period:r.dot?.intervalMs??r.hot?.intervalMs,tick:r.dot?.damageByLevel?.[level-1]??r.hot?.heal}
 table.push(Object.fromEntries(Object.entries(record).filter(([,v])=>v!=null&&v!==false&&v!==0)))
}
fs.writeFileSync('raid_rules.json','[\n'+table.map(t=>JSON.stringify(t)).join(',\n')+'\n]\n')
console.log(table.length,new Set(table.filter(x=>x.kind!=='passive').map(x=>x.id)).size)
console.log(table.filter(x=>x.kind==='passive').map(x=>x.id).join(','))
