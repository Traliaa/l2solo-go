// Run from internal/bots/population, using the pinned local checkout only.
const {execFileSync}=require('node:child_process')
const {runInNewContext}=require('node:vm')
const rev='a09aef1a989f8f2cf1bd07b27a980dcf048d7b5e'
const deps={
 Rules:{GLUDIO:{id:1},CASTLES:[{id:2,town:'dion_town'}],SEAL:246},
 BotSiegeProfiles:{profileFor:()=>({approaches:[{door:1}],steps:[{seal:true}]})},
 BotRoles:{isRanged:m=>m.Ranged,isHealer:m=>m.Healer,isTank:m=>m.Tank,canBuff:m=>m.CanBuff,
 inferRole:m=>m.Role,usesCasterWeaponCombat:m=>m.Caster},
 ColdCombatProfile:{skillsFor:m=>m.skills},
 GearGradeRule:{rankOf:r=>r==='b'?3:r,gradeForLevel:()=>3},
 GearAcquisitionPlanner:{equippedSlotsFor:m=>m.slots},
 ItemTemplateIndex:{findLast:(_,r)=>({etc:{rank:r}})},
 C4SkillRules:{HEAL:'heal',resolveCached:s=>({skillType:'other',...s})},
 DataCache:{skills:[{selfId:246,time:{hitTime:180000}}]}
}
function load(name){
 const module={exports:{}}
 const src=execFileSync('git',['-C','../../../../L2Solo','show',rev+':src/GameServer/Siege/'+name+'.js'],
 {encoding:'utf8',env:{...process.env,GIT_NO_LAZY_FETCH:'1',GIT_ALLOW_PROTOCOL:'file'}})
 const resolve=p=>deps[p.split('/').pop()]||{}
 runInNewContext(src,{module,require:resolve,invoke:resolve})
 return deps[name]=module.exports
}
load('BotAttackPlan')
const ready=load('BotSiegeReadiness')
const finance=load('CastleFinance')
for(let i=0;i<72;i++){
 const n=21+i%20, id=i%3===0?2:1
 const members=Array.from({length:n},(_,j)=>{
 const rank=(j+i)%5===0?2:3
 const m={ID:j+1,Bot:true,Level:65+i%6,Weapon:rank,Expertise:i%13===0?2:3,Armor:Array(4).fill(rank),
 Tank:j===1,Taunt:j===1,Healer:j===2,Heal:j===2&&i%11!==0,Buff:j%9===0&&(i%4!==0||j<27),
 Recharge:j%9===3,Role:j%5===4?'archer':'',Ranged:j%5===4,EngineSkill:j===5&&i%2?13:0}
 m.CanBuff=m.Buff
 return m
 })
 const states=members.map(m=>({...m,characterId:m.ID,level:m.Level,
 inventory:[{selfId:m.Weapon,slots:[7,6,9,10,11],equipped:true,amount:1}],
 skills:[{selfId:239,level:m.Expertise},m.Taunt&&{selfId:28},m.Heal&&{skillType:'heal',target:'ally'},
 m.Buff&&{effectType:'buff',target:'party'},m.Recharge&&{selfId:1013},m.EngineSkill&&{selfId:m.EngineSkill}].filter(Boolean)}))
 const plan=ready.planRoster({id,doors:[{id:1,hp:500000}]},states,1,7200000)
 const residence={tax:i%25,treasury:0}
 deps.Runtime={battlefield:()=>({definition:{id:5},state:{owner:2,residence:{tax:15}}})}
 const siege={definition:{id:1},state:{residence}}
 const price=10317+i*731
 const tax=finance.taxQuote(siege,price)
 const {income}=finance.distributeTax(siege,residence,tax)
 console.log(JSON.stringify({id,members,plan,price,rate:residence.tax,tax,local:residence.treasury,tribute:income.find(([id])=>id===5)?.[1]||0}))
}
