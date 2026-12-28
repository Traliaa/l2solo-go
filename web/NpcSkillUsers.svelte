<script lang="ts">
 type Index={
  records:Record<number,[string,number,string]>
  links:Record<string,[number,number,number][]>
  effects:Record<string,string[]>
 }
 let {index,code,en,open}:{index:Index,code:string,en:boolean,open:(kind:string,id:string)=>void}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 let search=$state(''),page=$state(0)
 const size=12
 const users=$derived.by(()=>{
  const byID=new Map<number,{id:number,name:string,level:number,type:string,ranks:string[]}>()
  for(const [id,rank,source] of index.links[code]??[]){
   const [name,level,type]=index.records[id]
   if(!byID.has(id))byID.set(id,{id,name,level,type,ranks:[]})
   const labels=[source&1?t('шаблон','template'):'',source&2?t('ИИ','AI'):'',source&4?t('скрипт','script'):'',source&8?t('анимация','animation'):''].filter(Boolean)
   byID.get(id)!.ranks.push(rank+' · '+labels.join(' + '))
  }
  return [...byID.values()]
 })
 const filtered=$derived(users.filter(n=>(n.name+' '+n.id).toLowerCase().includes(search.trim().toLowerCase())))
</script>
<section class="npc-users">
 <h3>{t('NPC с этим навыком','NPCs with this skill')} · {users.length}</h3>
 {#if !users.length}
  <p>{t('В шаблонах NPC, параметрах ИИ и проверенных скриптах Living Worlds связь не найдена.','No link found in NPC templates, AI parameters or reviewed Living Worlds scripts.')}</p>
 {:else}
  <p>{t('Указан уровень NPC и ранг навыка. Связь в данных не гарантирует применение в бою.','NPC level and skill rank are shown. A data reference does not guarantee combat use.')}</p>
  {#if index.links[code]?.some(row=>row[2]&8)}
   <p>{t('Анимация означает, что NPC показывает навык в сцене. Применение эффекта этим не подтверждается.','An animation shows a skill in a scene without confirming an applied effect.')}</p>
  {/if}
  {#if users.length>size}
   <input type="search" placeholder={t('Имя или ID NPC','NPC name or ID')} bind:value={search} oninput={()=>page=0}/>
  {/if}
  {#each filtered.slice(page*size,(page+1)*size) as n (n.id)}
   <button class="user" onclick={()=>open(['RaidBoss','GrandBoss'].includes(n.type)?'raids':'npcs',String(n.id))}>
    <span>{n.name} ↗ <small>#{n.id} · {n.type}</small></span>
    <span>{t('Ур.','Lv.')} {n.level}<small>{t('Ранг','Rank')} {n.ranks.join(' / ')}</small></span>
   </button>
  {:else}
   <p>{t('Совпадений нет','No matches')}</p>
  {/each}
  {#if filtered.length>size}
   <div class="pages">
    <button disabled={page===0} onclick={()=>page--}>{t('Назад','Previous')}</button>
    <span>{page+1} / {Math.ceil(filtered.length/size)}</span>
    <button disabled={(page+1)*size>=filtered.length} onclick={()=>page++}>{t('Далее','Next')}</button>
   </div>
  {/if}
 {/if}
</section>
<style>
 .npc-users{margin-bottom:24px}
 h3{margin:0 0 8px}
 p,small{font-size:13px;color:var(--muted);line-height:1.55}
 input{width:100%;margin:6px 0;padding:9px;background:var(--bg);color:inherit;border:1px solid var(--line);border-radius:6px}
 button{background:none;color:inherit;font:inherit;border:0;padding:9px 0;cursor:pointer}
 .user,.pages{display:flex;align-items:center;justify-content:space-between;gap:12px}
 .user{width:100%;border-bottom:1px solid var(--line);text-align:left;overflow-wrap:anywhere}
 .user span+span{text-align:right}
 small{display:block;text-transform:none;letter-spacing:normal;font-weight:400}
 button:hover,.pages button{color:var(--gold)}
 button:disabled{opacity:.45;cursor:default}
</style>
