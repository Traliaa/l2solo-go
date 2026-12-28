<script lang="ts">
 import {skillOrigin} from './skillOrigins'
 type Group={kind:string,classId:string|null,ranks:[number,number,boolean][]}
 type Training={classes:Record<string,string>,parents:Record<string,string|null>,skills:Record<string,Group[]>}
 let {data,code,en,openSkill}:{data:Training,code:string,en:boolean,openSkill:(id:string)=>void}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 const names=$derived<Record<string,string>>({
  fishingSkillTree:t('Рыбалка','Fishing'),pledgeSkillTree:t('Клан','Clan'),
  heroSkillTree:t('Герой','Hero'),nobleSkillTree:t('Дворянство','Noblesse'),
  gameMasterSkillTree:'GM',gameMasterAuraSkillTree:t('Аура GM','GM aura')
 })
 const special=$derived<Record<string,string>>({
  246:t('Осадный навык из набора SkillData.','Granted through the siege skill set.'),
  247:t('Осадный навык из набора SkillData.','Granted through the siege skill set.'),
  2099:t('Вызывается командой /unstuck.','Used by /unstuck.'),
  49900:t('Даётся предметом Gold Wyvern · 50000.','Granted by Gold Wyvern · 50000.'),
  49991:t('Выдаётся при включённой настройке ENABLE_FREE_STRIDER.','Granted when ENABLE_FREE_STRIDER is enabled.'),
  49992:t('Выдаётся при включённой настройке ENABLE_FREE_WYVERN.','Granted when ENABLE_FREE_WYVERN is enabled.'),
  100000:t('Эффект событий CtF, Deathmatch и TvT.','Event effect for CtF, Deathmatch and TvT.')
 })
 const origin=$derived(skillOrigin(code))
 const related=$derived(origin?.related??'')
 const groups=$derived(data.skills[code]??[])
 function inherited(id:string){
  const result:string[]=[]
  for(const [child,parent] of Object.entries(data.parents)){
   let current=parent
   const visited=new Set<string>()
   while(current&&!visited.has(current)){
    if(current===id){result.push(data.classes[child]);break}
    visited.add(current)
    current=data.parents[current]
   }
  }
  return result
 }
</script>
<section class="training">
 <h3>{t('Изучение навыка','Learning the skill')}</h3>
 {#each groups as group}
  {@const id=group.classId}
  {@const first=group.ranks[0]}
  {@const unit=group.kind==='pledgeSkillTree'?t('Уровень клана','Clan level'):t('Уровень персонажа','Character level')}
  <details>
   <summary>{id?data.classes[id]:names[group.kind]??group.kind}
    {#if id||group.kind==='fishingSkillTree'||group.kind==='pledgeSkillTree'}
     · {group.kind==='pledgeSkillTree'?unit:t('ур.','Lv.')} {first[1]}
    {/if}
    {#if first[0]>1} · {t('с ранга','from rank')} {first[0]}{/if}
    {#if first[2]} · {t('автоматически','automatic')}{/if}
   </summary>
   {#if id||group.kind==='fishingSkillTree'||group.kind==='pledgeSkillTree'}
    <table><thead><tr><th>{unit}</th><th>{t('Ранг навыка','Skill rank')}</th></tr></thead>
     <tbody>{#each group.ranks as [rank,level,auto]}<tr><td>{level}</td><td>{rank}{auto?t(' · авто',' · auto'):''}</td></tr>{/each}</tbody>
    </table>
   {:else}<p>{t('Особая выдача вне обучения профессии.','Granted separately from class training.')}</p>{/if}
   {#if id}
    {@const children=inherited(id)}
    {#if children.length}<p>{t('Наследуют по дереву обучения','Inherited by')} · {children.join(', ')}</p>{/if}
   {/if}
  </details>
 {:else}
  {#if origin}
   <div class="origin">
    {#if origin.kind==='channel'}
     <strong>{t('Эффект поддерживаемого навыка','Channeled skill effect')}</strong>
     <p>{t('Участник группы получает эффект, пока другие игроки поддерживают навык. Ранг зависит от числа участников, поддерживающих эффект. Отдельно не изучается.','A party member receives this effect through channeling. Its rank depends on the number of channelers. It is not learned separately.')}</p>
    {:else if origin.kind==='field'}
     <strong>{t('Эффект области','Area effect')}</strong>
     <p>{t('Основной навык создаёт объект области','The main skill creates an area object')} · {origin.point}. {t('Он периодически применяет этот эффект. Отдельно изучать его не нужно.','It applies this effect periodically. No separate training is needed.')}</p>
    {:else if origin.kind==='parallel'}
     <strong>{t('Отдельное получение не подтверждено','No confirmed acquisition')}</strong>
     <p>{t('В CT0 у заклинания свой эффект урона. Вызов этой записи через объект области не найден.','In CT0 the spell handles damage directly. No cast through the area object was found for this entry.')} · {origin.point}</p>
    {:else}
     <strong>{t('Способ получения не найден','No acquisition found')}</strong>
     <p>{t('В Living Worlds 0.1.27 нет записи об изучении или подтверждённой выдаче этого ID игроку.','No training or confirmed player grant for this ID was found in Living Worlds 0.1.27.')}</p>
    {/if}
    {#if origin.c4}<p>{t('Запись уже встречалась в C4. Обучение в C4 не подтверждено.','Listed in C4. Training in C4 is unconfirmed.')}</p>{/if}
    {#if related}
     <small>{origin.kind==='unassigned'||origin.kind==='parallel'?t('Похожий изучаемый навык','Related learnable skill'):t('Изучаемый навык','Learnable skill')}</small>
     <button class="related" onclick={()=>openSkill(related)}>{origin.name} · {related} ↗</button>
     {#each data.skills[related]??[] as parent}
      <div>{parent.classId?data.classes[parent.classId]:names[parent.kind]} · {t('ур.','Lv.')} {parent.ranks[0][1]}</div>
     {/each}
    {/if}
   </div>
  {:else if code==='5144'&&data.skills['445']?.length}

  <p>{t('Срабатывает от навыка Mirage · 445. Изучение основного навыка','Triggered by Mirage · 445. Parent skill training')}</p>
  {#each data.skills['445'] as parent}
   {#if parent.classId}<p>{data.classes[parent.classId]} · {t('ур.','Lv.')} {parent.ranks[0][1]}</p>{/if}
  {/each}
 {:else if special[code]}<p>{special[code]}</p>
 {:else}<p>{t('В деревьях обучения CT0 нет прямой записи.','No direct entry in the CT0 learning trees.')}</p>{/if}
 {/each}
</section>
<style>
 .origin{border-left:2px solid var(--gold);padding-left:14px;line-height:1.55}
 .origin small{display:block;color:var(--muted)}
 .related{display:block;color:var(--gold);background:none;border:0;text-align:left;padding:6px 0;font:inherit;cursor:pointer}
 .related:hover{text-decoration:underline}
 .training{margin:0 0 24px}
 h3{margin:0 0 10px}
 details{border-bottom:1px solid var(--line);padding:10px 0}
 summary{cursor:pointer;color:var(--gold)}
 table{width:100%;margin:12px 0;border-collapse:collapse;font:14px system-ui}
 th,td{text-align:left;padding:5px;border-bottom:1px solid var(--line)}
 p{font-size:14px;color:var(--muted)}
</style>
