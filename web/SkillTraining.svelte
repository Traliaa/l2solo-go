<script lang="ts">
 type Group={kind:string,classId:string|null,ranks:[number,number,boolean][]}
 type Training={classes:Record<string,string>,parents:Record<string,string|null>,skills:Record<string,Group[]>}
 let {data,code,en}:{data:Training,code:string,en:boolean}=$props()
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
  {#if code==='5144'&&data.skills['445']?.length}
  <p>{t('Срабатывает от навыка Mirage · 445. Изучение основного навыка','Triggered by Mirage · 445. Parent skill training')}</p>
  {#each data.skills['445'] as parent}
   {#if parent.classId}<p>{data.classes[parent.classId]} · {t('ур.','Lv.')} {parent.ranks[0][1]}</p>{/if}
  {/each}
 {:else if special[code]}<p>{special[code]}</p>
 {:else}<p>{t('В деревьях обучения CT0 нет прямой записи.','No direct entry in the CT0 learning trees.')}</p>{/if}
 {/each}
</section>
<style>
 .training{margin:0 0 24px}
 h3{margin:0 0 10px}
 details{border-bottom:1px solid var(--line);padding:10px 0}
 summary{cursor:pointer;color:var(--gold)}
 table{width:100%;margin:12px 0;border-collapse:collapse;font:14px system-ui}
 th,td{text-align:left;padding:5px;border-bottom:1px solid var(--line)}
 p{font-size:14px;color:var(--muted)}
</style>
