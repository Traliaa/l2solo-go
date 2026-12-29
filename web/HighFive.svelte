<script lang="ts">
 type Group={kind:string,total:number}
 type Row={code:number,name:string,subtype:string,total:number}
 type Entry=Omit<Row,'total'>&{source:string,properties:Record<string,string>,definition:string}
 let {read,en,categories,label}:{read:(path:string,signal:AbortSignal)=>Promise<any>,en:boolean,categories:Record<string,string>,label:(key:string)=>string}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 const names=$derived<Record<string,string>>({...categories,sets:t('Комплекты','Armor sets'),options:t('Опции','Options'),pets:t('Питомцы','Pets'),transformations:t('Трансформации','Transformations')})
 const order=['items','npcs','raids','skills','recipes','classes','sets','pets','transformations','doors','options']
 let groups=$state<Group[]>([]),kind=$state('items'),page=$state(1),query=$state(''),retry=$state(0)
 let rows=$state<Row[]>([]),id=$state<number>(),entry=$state<Entry>()
 let groupError=$state(false),pageError=$state(false),entryError=$state(false),busy=$state(true)
 const total=$derived(rows[0]?.total??0)
 const fmt=(n:number)=>n.toLocaleString(en?'en-US':'ru-RU')
 const title=(row:Row|Entry)=>row.name||row.subtype+' #'+row.code
 const failed=$derived(groupError||pageError||entryError)
 let searchBox=$state<HTMLInputElement>()
 function keys(e:KeyboardEvent){
  if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='k'){e.preventDefault();searchBox?.focus()}
 }
 $effect(()=>{
  void retry
  const stop=new AbortController(),s=stop.signal
  groupError=false
  read('hf5',s).then((list:Group[])=>{
   if(!s.aborted)groups=list.sort((a,b)=>order.indexOf(a.kind)-order.indexOf(b.kind))
  }).catch(()=>{if(!s.aborted)groupError=true})
  return ()=>stop.abort()
 })
 $effect(()=>{
  if(!groups.length)return
  const stop=new AbortController(),s=stop.signal
  const path='hf5?kind='+kind+'&page='+page+'&q='+encodeURIComponent(query.trim())
  busy=true;pageError=false;rows=[];id=undefined
  const timer=window.setTimeout(async()=>{
   try{
    const list:Row[]=await read(path,s)
    if(!s.aborted){rows=list;id=list[0]?.code}
   }catch{if(!s.aborted)pageError=true}
   finally{if(!s.aborted)busy=false}
  },query?220:0)
  return ()=>{stop.abort();clearTimeout(timer)}
 })
 $effect(()=>{
  entry=undefined;entryError=false
  if(id===undefined)return
  const stop=new AbortController(),s=stop.signal
  read('hf5?kind='+kind+'&id='+id,s).then(v=>{if(!s.aborted)entry=v}).catch(()=>{if(!s.aborted)entryError=true})
  return ()=>stop.abort()
 })
</script>
<svelte:window onkeydown={keys}/>
<small>Lineage II · High Five</small>
<h1>{t('База знаний','Knowledge base')}</h1>
<p>{t('Общий справочник всех серверов High Five. Карта и персонажи появятся после запуска игрового модуля.','Shared by all High Five servers. Live maps and characters require the game engine.')}</p>
{#if failed}
 <p role="alert">{t('Не удалось загрузить данные High Five.','High Five data unavailable.')} <button onclick={()=>retry++}>{t('Повторить','Retry')}</button></p>
{/if}
{#if !groups.length&&!groupError}<p>{t('Загрузка…','Loading…')}</p>{/if}
{#if groups.length}
 <div class="groups">
  {#each groups as g}
   <button aria-pressed={kind===g.kind} onclick={()=>{kind=g.kind;query='';page=1}}>{names[g.kind]} <span>{fmt(g.total)}</span></button>
  {/each}
 </div>
 <div class="split">
  <article>
   <div class="tools">
    <input type="search" bind:this={searchBox} placeholder={t('Название или ID','Name or ID')} aria-label={t('Поиск в High Five','Search High Five')} maxlength="64" bind:value={query} oninput={()=>page=1}/>
    <span aria-live="polite">{busy?'…':fmt(total)}</span>
   </div>
   {#each rows as row (row.code)}
    <button class="result" aria-pressed={id===row.code} onclick={()=>id=row.code}>
     <span>#{row.code}</span> {title(row)}
    </button>
   {:else}{#if !busy&&!pageError}<p>{t('Ничего не найдено','No results')}</p>{/if}{/each}
   {#if total>30}
    <div class="pages"><button disabled={page===1} onclick={()=>page--}>← {t('Назад','Back')}</button>
     {page} / {Math.ceil(total/30)}
     <button disabled={page*30>=total} onclick={()=>page++}>{t('Далее','Next')} →</button></div>
   {/if}
  </article>
  {#if entry}
   {#key entry.code}
    <article class="card">
     <small>{names[kind]} · #{entry.code}</small>
     <h2>{title(entry)}</h2>
     <p>{entry.subtype} · {entry.source}</p>
     <dl>
      {#each Object.entries(entry.properties) as [key,value]}
       <dt>{label(key)}</dt><dd>{value}</dd>
      {/each}
     </dl>
     <details><summary>{t('Определение XML','XML definition')}</summary><pre>{entry.definition}</pre></details>
    </article>
   {/key}
  {/if}
 </div>
{/if}
<style>
 .groups,.tools,.pages{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
 .groups{margin:22px 0 16px}
 .groups span{margin-left:5px}
 span,dt,p{color:var(--muted)}
 .split{display:grid;grid-template-columns:minmax(290px,2fr) minmax(0,3fr);gap:18px;align-items:start}
 .tools,.pages{justify-content:space-between;padding:8px 0}
 .tools input{flex:1;min-width:0}
 .result{display:grid;grid-template-columns:58px 1fr;width:100%;text-align:left;line-height:1.55;border:none;overflow-wrap:anywhere}
 .result span{font-variant-numeric:tabular-nums}
 .card{position:sticky;top:94px;max-height:calc(100vh - 112px);overflow:auto;overflow-wrap:anywhere}
 h2{margin:10px 0;font-size:23px}
 dl{display:grid;grid-template-columns:minmax(0,2fr) minmax(0,3fr)}
 dt,dd{margin:0;padding:9px 0;border-bottom:1px solid var(--line-soft)}
 dd{text-align:right}
 summary{cursor:pointer;color:var(--gold)}
 pre{white-space:pre-wrap;font-size:12px;line-height:1.55}
 @media(max-width:820px){
  .split{grid-template-columns:1fr}
  .split>article:first-child{max-height:36vh;overflow:auto}
  .card{position:static;max-height:none}
 }
</style>
