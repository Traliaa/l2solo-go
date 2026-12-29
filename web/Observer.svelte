<script lang="ts">
 import {onMount} from 'svelte'
 let {en,endpoint='/observer/api/snapshot'}:{en:boolean,endpoint?:string}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 type Cell={x:number,y:number,players:number,npcs:number,alive:number,dead:number}
 type Snapshot={at:string,server:number,minutes:number,online:number,ground:number,regions:number,rates:number[],cells:Cell[]}
 type Layer='players'|'npcs'|'alive'|'dead'
 const layers:Layer[]=['players','npcs','alive','dead']
 const colors={players:'#78efb1',npcs:'#78baff',alive:'#ffb26d',dead:'#b998e8'}
 const id=(c:Cell)=>c.x+','+c.y
 const count=(c:Cell)=>c.players+c.npcs+c.alive+c.dead
 const pad=(n:number)=>String(n).padStart(2,'0')
 let titles=$derived({players:t('Игроки','Players'),npcs:'NPC',alive:t('Монстры','Monsters'),dead:t('До возрождения','Respawning')})
 let data=$state<Snapshot>(),failed=$state(false),loading=$state(false)
 let layer=$state<Layer|'all'>('all'),selected=$state(''),query=$state('')
 let cells=$derived(data?.cells??[])
 let totals=$derived(layers.map(k=>cells.reduce((s,c)=>s+c[k],0)))
 function kind(c:Cell):Layer{return layer==='all'?layers.find(k=>c[k]>0)??'dead':layer}
 let filtered=$derived(cells.filter(c=>(layer==='all'||c[layer]>0)&&id(c).includes(query.replaceAll(' ',''))).sort((a,b)=>layer==='all'?b.players-a.players||count(b)-count(a):b[layer]-a[layer]))
 let current=$derived(filtered.find(c=>id(c)===selected)??filtered[0])
 let bounds=$derived.by(()=>{
  if(!cells.length)return {x:0,y:0,w:1,h:1}
  let l=cells[0].x,r=l,u=cells[0].y,b=u
  for(const c of cells){l=Math.min(l,c.x);r=Math.max(r,c.x);u=Math.min(u,c.y);b=Math.max(b,c.y)}
  const w=Math.max(16,r-l+8,(b-u+8)*1.6)
  return {x:(l+r-w)/2,y:(u+b-w/1.6)/2,w,h:w/1.6}
 })
 const abort=new AbortController()
 async function refresh(){
  if(loading||document.hidden)return
  loading=true
  try{
   const r=await fetch(endpoint,{credentials:'include',signal:abort.signal,cache:'no-store'})
   if(!r.ok)throw Error()
   data=await r.json();failed=false
  }catch{failed=true;data=undefined}finally{loading=false}
 }
 onMount(()=>{
  void refresh()
  const timer=setInterval(refresh,5000)
  document.addEventListener('visibilitychange',refresh)
  return ()=>{clearInterval(timer);abort.abort();document.removeEventListener('visibilitychange',refresh)}
 })
</script>
<div class="line"><h1>{t('Обзор мира','World observer')}</h1>
 {#if data}<span>●　{t('Снимок','Snapshot')} {new Date(data.at).toLocaleTimeString()} · 5 {t('с','s')}</span>{/if}
 <button onclick={refresh} disabled={loading}>{t('Обновить','Refresh')}</button>
</div>
{#if failed}
 <p role="alert">{t('Нет связи с игровым миром. Повторяем запрос каждые 5 секунд.','World unavailable. Retrying every 5 seconds.')}</p>
{:else if data}
 <section class="summary">
  <article>{t('Игроков в мире','In world')}<strong>{data.online}</strong></article>
  <article>NPC<strong>{totals[1]}</strong></article>
  <article>{t('Живые монстры','Live monsters')}<strong>{totals[2]}</strong></article>
  <article>{t('Добыча на земле','Ground drops')}<strong>{data.ground}</strong></article>
 </section>
 <div class="line filters">
  <button aria-pressed={layer==='all'} onclick={()=>layer='all'}>{t('Все','All')}</button>
  {#each layers as k,i}
   <button aria-pressed={layer===k} onclick={()=>layer=k}><i style:background={colors[k]}></i>{titles[k]} · {totals[i]}</button>
  {/each}
 </div>
 <div class="grid">
  <article class="chart">
   <div class="line"><strong>{t('Секторы мира','World sectors')} · {filtered.length}</strong><small>CT0　#{data.server}　{pad(Math.floor(data.minutes/60))}:{pad(data.minutes%60)}</small></div>
   <div class="plot">
    {#each filtered as c (id(c))}
     <button class="dot" class:chosen={current===c} style:left={100*(c.x-bounds.x)/bounds.w+'%'} style:top={100*(c.y-bounds.y)/bounds.h+'%'}
      style:background={colors[kind(c)]} aria-label={t('Сектор ','Sector ')+id(c)} title={id(c)+' · '+titles[kind(c)]+' '+c[kind(c)]} onclick={()=>selected=id(c)}></button>
    {:else}<span>{t('Нет объектов','No matching objects')}</span>{/each}
   </div>
   <p>{t('Одна точка — сектор 2048 × 2048. Цвет игрока имеет приоритет. Выберите сектор для разбивки.','Each dot covers 2048 × 2048 units. Player dots take priority. Select a sector for details.')}</p>
  </article>
  <article class="selection">
   <input type="search" bind:value={query} placeholder={t('Найти сектор по X,Y','Search sector X,Y')} aria-label={t('Поиск сектора','Sector search')}/>
   {#if current}
    <h2>{t('Сектор','Sector')} {id(current)}</h2>
    {#each layers as k}
     <div class="entry"><span><i style:background={colors[k]}></i>{titles[k]}</span><strong>{current[k]}</strong></div>
    {/each}
    <div class="list">
    {#each filtered as c (id(c))}
     <button aria-pressed={current===c} onclick={()=>selected=id(c)}><span>{id(c)}</span><strong>{layer==='all'?count(c):c[layer]}</strong></button>
    {/each}
    </div>
   {/if}
  </article>
 </div>
 <article class="line rates"><strong>{t('Действующие рейты','Active rates')}</strong>
  {#each data.rates as rate,i}<span>{['XP','SP',t('Адена','Adena'),t('Дроп','Drops')][i]} ×{rate}</span>{/each}
  <span>{t('Регионов геоданных','Geodata regions')} · {data.regions}</span>
 </article>
{:else}<p>{t('Получаем состояние мира…','Loading world…')}</p>{/if}
<style>
 .line,.entry,.list button{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
 .line{margin-bottom:18px}
 h1{font-size:30px;margin:0 auto 0 0}
 h2{font-size:20px;margin:20px 0 10px}
 .line span,p{font-size:13px;color:var(--muted)}
 .filters{gap:7px}
 button{font-size:13px;padding:9px 12px}
 button[aria-pressed=true]{border-color:var(--accent);background:color-mix(in srgb,var(--accent) 10%,var(--card))}
 i{display:inline-block;width:9px;height:9px;border-radius:50%;margin-right:7px;box-shadow:0 0 0 1px #0002}
 .grid{display:grid;grid-template-columns:minmax(0,1fr) 260px;gap:14px}
 .chart,.selection{padding:18px;min-width:0}
 .chart .line,.entry,.list button,.rates{justify-content:space-between}
 .plot{aspect-ratio:1.6;position:relative;background-color:#101c23;background-image:linear-gradient(#89b8ca15 1px,transparent 1px),linear-gradient(90deg,#89b8ca15 1px,transparent 1px);background-size:6.25% 10%;border-radius:8px;display:grid;place-items:center;color:#fff}
 .dot{position:absolute;padding:0;width:7px;height:7px;transform:translate(-50%,-50%);border:0;border-radius:50%}
 .dot:hover,.dot:focus,.chosen{z-index:2;outline:1px solid white;outline-offset:3px}
 input{width:100%;font-size:14px}
 .entry{padding:5px 0;font-size:14px}
 .list{margin-top:14px;border-top:1px solid var(--edge);max-height:190px;overflow:auto;padding-top:8px}
 .list button{width:100%;font:13px monospace;border-radius:6px;border-color:transparent}
 .rates{margin-top:14px}
 @media(max-width:800px){.grid{grid-template-columns:1fr}}
</style>
