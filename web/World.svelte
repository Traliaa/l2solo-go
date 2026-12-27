<script lang="ts">
 import {onMount} from 'svelte'
 import Observer from './Observer.svelte'
 const api=location.origin==='https://l2-world.etk3.xyz'?'https://l2-admin.etk3.xyz':''
 type Hero={name:string,profession:string,level:number,skills:number,equipped:number,xp:number,sp:number}
 type Row={source:string,seq:number,tag:string,code:string,name:string,props:Record<string,unknown>}
 type Result={total:number,items:Row[]}
 const categories:Record<string,string>={items:'Предметы',npcs:'NPC и монстры',raids:'Рейдовые боссы',skills:'Навыки',classes:'Классы',training:'Обучение',experience:'Опыт',recipes:'Рецепты',spawns:'Точки появления',teleports:'Телепорты',shops:'Магазины',exchange:'Обмен',zones:'Зоны',regions:'Регионы',doors:'Двери',other:'Другие справочники'}
 const menu:Record<string,string>={overview:'Сводка',map:'Карта мира',heroes:'Персонажи',ranking:'Рейтинг',database:'База знаний',raids:'Рейдовые боссы'}
 const labels:Record<string,string>={name:'Название',level:'Уровень',levels:'Уровней',id:'ID',type:'Тип',price:'Цена',weight:'Вес',crystal_type:'Грейд',icon:'Значок',race:'Раса',sex:'Пол',drop:'Добыча',spoil:'Спойл',stats:'Параметры',skillName:'Навык',skillId:'ID навыка',skillLevel:'Ранг',getLevel:'Требуемый уровень',levelUpSp:'Стоимость SP',count:'Количество',chance:'Шанс',min:'Мин.',max:'Макс.',classId:'Класс',tolevel:'Нужно опыта',ingredient:'Компоненты',production:'Результат',successRate:'Шанс успеха'}
 const fmt=(n:number)=>n.toLocaleString('ru-RU')
 let light=$state(localStorage.getItem('world.theme')==='light')
 let page=$state('overview'),kind=$state('items'),q=$state(''),number=$state(1),selected=$state(0)
 let meta=$state<Record<string,number>>(),heroes=$state<Hero[]>([]),result=$state<Result>(),failure=$state(''),signedOut=$state(false),loading=$state(false),retry=$state(0)
 let entry=$derived(result?.items[selected])
 let catalog=$derived(page==='database'||page==='raids')
 let stats=$state<{online:number,ground:number,regions:number,at:string,cells:{npcs:number,alive:number}[]}>()
 function route(){
 const [p,k]=location.hash.slice(1).split('/')
 page=Object.hasOwn(menu,p)?p:'overview'
 kind=p==='raids'?'raids':Object.hasOwn(categories,k)?k:'items'
 q='';number=1;selected=0
 }
 function jump(k:string,code=''){
 const hash='#database/'+k
 history.pushState(null,'',hash);route();q=code
 }
 onMount(()=>{route();window.addEventListener('hashchange',route);return ()=>window.removeEventListener('hashchange',route)})
 async function read(path:string,signal:AbortSignal){
 const r=await fetch(api+'/world/api/'+path,{credentials:'include',signal:AbortSignal.any([signal,AbortSignal.timeout(8500)]),cache:'no-store'})
 if(r.status===401){signedOut=true;throw Error()}
 if(!r.ok)throw Error()
 return r.json()
 }
 $effect(()=>{
  void retry
  const stop=new AbortController()
  read('meta',stop.signal).then(v=>{meta=v}).catch(()=>{if(!stop.signal.aborted)failure='Не удалось загрузить каталог'})
  return ()=>stop.abort()
 })
 $effect(()=>{
  if(!meta||signedOut)return
  void retry
  const stop=new AbortController(),s=stop.signal
  const mode=page, search=encodeURIComponent(q.trim()),url=catalog?'catalog?kind='+kind+'&page='+number+'&q='+search:'heroes?q='+search
  failure='';loading=true;selected=0;result=undefined;heroes=[]
  let timer:number
  async function load(){
   try{
    if(mode==='overview'){stats=await read('snapshot',s)}
    else if(mode!=='map'){
     const v=await read(url,s)
     if(!s.aborted){if(mode==='heroes'||mode==='ranking')heroes=v;else result=v}
    }
    if(!s.aborted)failure=''
   }catch{if(!s.aborted){failure='Данные временно недоступны';stats=undefined}}
   finally{if(!s.aborted){loading=false;if(mode==='overview')timer=window.setTimeout(load,5000)}}
  }
  timer=window.setTimeout(load,search?200:0)
  return ()=>{stop.abort();clearTimeout(timer)}
 })
 const display=(v:unknown)=>typeof v==='object'&&v?Object.entries(v).map(([k,x])=>(labels[k]??k)+' '+String(x)).join(' · '):String(v)
</script>
<main class:light>
 <aside>
  <a class="brand" href="#overview"><span>✦</span> World Observer</a>
  <small>INTERLUDE　 /　 CT0</small>
  <nav>{#each Object.entries(menu) as [id,name],i}
   <a class:current={page===id} href={'#'+id}><i>{['◫','◎','♙','♜','▤','♛'][i]}</i>{name}</a>
  {/each}</nav>
  <button onclick={()=>{light=!light;localStorage.setItem('world.theme',light?'light':'dark')}}>{light?'☾　Тёмная тема':'☼　Светлая тема'}</button>
  <a class="back" href="https://l2-admin.etk3.xyz/">Панель сервера ↗</a>
 </aside>
 <div class="content">
  <header><span>Мир　 /　 {menu[page]}</span><small>Living Worlds · 0.1.27</small></header>
  {#if signedOut}
   <h1>World Observer</h1><p>Для просмотра мира войдите через Keycloak.</p><a class="signin" href={api+'/auth/login?next='+(api?'world':'world-local')}>Войти через Keycloak →</a>
  {:else}
   {#if failure}<p role="alert">{failure} <button onclick={()=>{failure='';retry++}}>Повторить</button>{#if api} <a class="signin" href={api+'/world/'+location.hash}>Открыть через домен панели ↗</a>{/if}</p>{/if}
   {#if !meta}<p>Подключение к серверу…</p>
   {:else if page==='map'}<Observer en={false} endpoint={api+'/world/api/snapshot'}/>
   {:else if page==='overview'}
    <h1>Сводка мира</h1>
    {#if stats}
     <small>СНИМОК　{new Date(stats.at).toLocaleTimeString('ru-RU')}</small>
     <section>
      {#each [['Игроки онлайн',stats.online],['NPC в мире',stats.cells.reduce((s,c)=>s+c.npcs,0)],['Живые монстры',stats.cells.reduce((s,c)=>s+c.alive,0)],['Добыча на земле',stats.ground]] as v}
       <article>{v[0]}<b>{v[1]}</b></article>
      {/each}
     </section>
     <a class="banner" href="#map"><strong>Карта мира ↗</strong><span>{stats.cells.length} секторов с объектами · {stats.regions} регионов геоданных</span></a>
    {/if}
    <h2>Справочники Interlude</h2>
    <div class="tiles">{#each Object.entries(categories) as [id,name]}
     <a href={'#database/'+id}>{name}<strong>{fmt(meta[id]??0)}</strong></a>
    {/each}</div>
   {:else}
    <h1>{menu[page]}</h1>
    {#if page==='database'}
     <div class="categories">{#each Object.entries(categories) as [k,name]}<a href={'#database/'+k} class:current={k===kind}>{name}</a>{/each}</div>
    {/if}
    <div class="find"><input type="search" maxlength="64" placeholder={catalog?'Название, тип или ID':'Имя персонажа'} value={q} oninput={e=>{q=e.currentTarget.value;number=1}}/>
    <span>{loading?'Поиск…':catalog?'Найдено '+fmt(result?.total??0):'Топ 100 по опыту'}</span></div>
    {#if result}
     <div class="split">
      <div>
       {#each result.items as row,i}
        <button class="row" class:current={i===selected} onclick={()=>selected=i}><small>{row.code||'—'}</small><span>{row.name}</span><small>{row.tag}</small></button>
       {:else}<p>По вашему запросу ничего нет.</p>{/each}
       <div class="pager"><button disabled={number===1} onclick={()=>number--}>← Назад</button>{number} / {Math.max(1,Math.ceil(result.total/30))}<button disabled={number*30>=result.total} onclick={()=>number++}>Далее →</button></div>
      </div>
      {#if entry}<article class="detail">
       <small>{categories[kind]}　/　{entry.code}</small><h2>{entry.name}</h2>
       {#each Object.entries(entry.props) as [key,value]}
        {#if !Array.isArray(value)||value.length}
        <div class="prop"><strong>{labels[key]??key}</strong>
         {#if Array.isArray(value)}
          {#each value as v}
           {#if ['drop','spoil','ingredient','production'].includes(key)&&v.id}<button class="loot" onclick={()=>jump('items',String(v.id))}>{display(v)} ↗</button>
           {:else}<p>{display(v)}</p>{/if}
          {/each}
         {:else}<span>{display(value)}</span>{/if}
        </div>
        {/if}
       {/each}
       <p class="source">{entry.source} · № {entry.seq}</p>
      </article>{/if}
     </div>
    {:else if !catalog&&!loading}
     {#each heroes as h,i}
      <article class="hero"><small>#{i+1}</small><strong>{h.name}</strong><span>{h.profession} · ур. {h.level}</span><span>{fmt(h.xp)} XP · {fmt(h.sp)} SP</span>
      {#if page==='heroes'}<span>Изучено навыков · {h.skills}　Экипировано · {h.equipped}</span>{/if}</article>
     {:else}<p>Персонажи не найдены.</p>{/each}
    {/if}
   {/if}
  {/if}
 </div>
</main>
<style>
 main{--gold:#e6c286;--bg:#0d1718;--card:#142123;--edge:#2b413f;--accent:#77cca5;padding:0;display:grid;grid-template-columns:244px minmax(0,1fr)}
 main.light{--gold:#896421;--accent:#247455}
 aside{background:var(--card);border-right:1px solid var(--edge);padding:30px 18px;position:sticky;top:0;height:100vh;display:flex;flex-direction:column;gap:12px}
 a{color:inherit;text-decoration:none}
 .brand{font-size:21px;font-weight:650;color:var(--gold)}
 .brand span{font-size:25px;margin-right:5px}
 nav{display:grid;gap:4px;margin-bottom:auto}
 nav a,.categories a,.back{display:flex;align-items:center;font-size:14px;padding:12px;border-radius:8px;color:var(--muted)}
 i{font-style:normal;width:30px;font-size:19px}
 .current,a:hover,button:hover{color:var(--gold);background:color-mix(in srgb,var(--gold) 10%,var(--card))}
 .content{padding:0 4vw 50px;min-width:0;max-width:1520px;width:100%;margin:auto;margin-top:0}
 header,.find,.pager,.hero,.banner,.tiles a{display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap}
 header{height:68px;border-bottom:1px solid var(--edge);color:var(--muted);margin:0 0 32px;font-size:14px}
 h1{font-size:32px;margin-bottom:24px}
 h2{margin:18px 0}
 section{margin-top:14px}
 .banner,.tiles a,.signin{border:1px solid var(--edge);border-radius:12px;padding:20px;background:var(--card)}
 .banner,.signin{color:var(--gold);display:flex;margin-bottom:30px}
 .tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:10px}
 .tiles strong,.hero strong{color:var(--gold)}
 .categories{display:flex;gap:4px;flex-wrap:wrap}
 .categories a{padding:8px 10px}
 .find{margin:20px 0;color:var(--muted)}
 input{width:min(400px,100%)}
 .split{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(0,1fr);gap:18px}
 .row{width:100%;display:grid;grid-template-columns:56px 1fr auto;gap:8px;text-align:left;align-items:center;overflow-wrap:anywhere;border-radius:0;border-width:0 0 1px;padding:15px 10px;font-weight:500}
 .row small:last-child{max-width:110px}
 .detail{position:sticky;top:16px;align-self:start;max-height:90vh;overflow:auto;overflow-wrap:anywhere}
 .prop{border-top:1px solid var(--edge);padding:12px 0;display:grid;gap:6px;font-size:14px}
 .prop strong,.source,.hero span{color:var(--muted);font-size:13px;font-weight:450}
 .prop p{margin:0}
 .loot{font-size:13px;text-align:left;padding:8px}
 .pager{margin-top:18px}
 .hero{margin:10px 0}
 @media(max-width:900px){main{display:block}aside{height:auto;position:static;padding:16px;display:block}aside small{display:none}nav{display:flex;flex-wrap:wrap;margin:10px 0}nav a{padding:6px}.content{padding:0 14px 30px}.back{display:inline-flex}.split{grid-template-columns:1fr}.split>div{max-height:40vh;overflow:auto}.detail{position:static}.row small:last-child{display:none}header{margin-bottom:20px}}
</style>
