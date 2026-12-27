// Generate from internal/siegepreview, with the pinned checkout beside l2solo-go.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
function source(name){
 return execFileSync('git',['-C','../../../L2Solo','show',rev+':src/GameServer/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
}
const cubic=source('Skills/CubicControl')
const ctx={invoke:()=>class{constructor(v){Object.assign(this,v)}},module:{}}
const api=runInNewContext(cubic+'\n;({CubicSkills,buildSkill,slotCount})',ctx)
const js=source('Bot/AI/SummonerTactics')
const world={npc:{spawns:[]}}
const corpse=runInNewContext(js.slice(js.indexOf('function corpseTarget('),js.indexOf('function petSkill('))+'\ncorpseTarget',{
 BotRoles:{isNecromancer:()=>true},SummonControl:{activeSummon:()=>false},corpseSummonSkill:()=>true,World:world,Date:{now:()=>20000}
})
for(let i=0;i<96;i++){
 const id=1+i%8, level=1+Math.floor(i/8),mastery=i%3
 const skill=api.buildSkill({level},api.CubicSkills[id][0])
 const age=[1000,15000,15001,19000][i%4],current=!!(i&4),dead=!!(i&8),attackable=!!(i&16)
 world.npc.spawns=[{fetchId:()=>42,fetchAttackable:()=>attackable,isDead:()=>dead}]
 const found=!!corpse({necromancerLastTargetAt:20000-age,necromancerLastTargetId:42,currentTargetId:current?42:0},{})
 const slots=api.slotCount({skillset:{fetchSkill:()=>({fetchLevel:()=>mastery})}})
 console.log(JSON.stringify({id,level,mastery,slots,age,current,dead,attackable,found,power:skill.power,buff:skill.buff}))
}
