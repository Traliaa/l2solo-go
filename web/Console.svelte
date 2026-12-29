<script lang="ts">
 import GMAccess from './GMAccess.svelte'
 import Directory from './Directory.svelte'
 import Settings from './Settings.svelte'
 const worldURL=location.origin==='https://l2-admin.etk3.xyz'?'https://l2-world.etk3.xyz/':'/world/'
 if(location.hash==='#observer')location.replace(worldURL)
 const sprite=new URL('./world-icons.svg',import.meta.url).href
 let page=$state((['players','gm','bots','settings'].includes(location.hash.slice(1))?location.hash.slice(1):'home'))
 let account=$state(''),gmServer=$state(0),gmCharacter=$state(0)
 let edited=$state(false)
 function leave(){return !edited||confirm(t('Отменить несохранённые изменения?','Discard unsaved changes?'))}
 function openPage(next:string){if(next!==page&&leave()){edited=false;page=next
 if(next!=='gm'){account='';gmServer=0;gmCharacter=0}
 window.scrollTo(0,0)
 history.replaceState(null,'',location.pathname+(next==='home'?'':'#'+next))}}
type Config = { agents: number; paused: boolean; revision: number };
type State = {
  admin: boolean;
  enabled: boolean;
  settings: Config;
  simulation: {
    Active: number;
    TickUS: number;
    Delivered: number;
    Revision: number;
  };
  history: (Config & { changed_at: string })[];
  uptime: number;
  goroutines: number;
  version: string;
};
 let en=$state(localStorage.getItem('world.lang')==='en')
 let theme=$state(localStorage.getItem('world.theme')==='dark'?'dark':'light')
 $effect(()=>{
  document.documentElement.dataset.theme=theme
  document.documentElement.lang=en?'en':'ru'
  localStorage.setItem('world.lang',en?'en':'ru')
  localStorage.setItem('world.theme',theme)
 })
 const t=(ru:string,eng:string)=>en?eng:ru
 const reason=new URLSearchParams(location.search).get('login')
 let localDev=$state(false)
 let signedOut=$state(false)
 let data=$state<State>(), draft=$state<Config>()
 let error=$state(0), saving=$state(false), generation=$state(0)
 let c=$derived(draft??data?.settings)
 const menu=$derived([
  ['home','castle',t('Обзор','Overview')],
  ['portal','globe',t('Сайт для игроков','Player website')],
  ['world','map',t('Обзор мира','World observer')],
  ['players','users',t('Игроки и серверы','Players and servers')],
  ...(data?.admin?[['gm','shield',t('Права GM','GM access')],['bots','robot',t('Боты','Bots')],['settings','settings',t('Настройки сервера','Server settings')]]:[])
 ])
 async function logout(){
   if(!leave())return
   saving=true
   try{
    const r=await fetch('/api/logout',{method:'POST'})
    if(!r.ok){error=r.status;return}
    location.replace('/')
   }catch{error=503}
   finally{saving=false}
 }
 $effect(()=>{
   if(signedOut)return
   void generation
   const abort=new AbortController()
   let timer:number
   async function poll(){
     try{
       const r=await fetch('/api/status',{signal:abort.signal})
       if(abort.signal.aborted)return
       if(r.status===401){edited=false;page="home";signedOut=true;data=undefined;draft=undefined;error=0;return}
       if(!r.ok)error=r.status
       else {
         const result=await r.json()
         if(abort.signal.aborted)return
         localDev=r.headers.get("X-Solo-Local")==="1"
         data=result
         if(!draft)error=0
       }
     }catch{if(!abort.signal.aborted)error=503}
     if(!abort.signal.aborted)timer=window.setTimeout(poll,2000)
   }
   void poll()
   return ()=>{abort.abort();clearTimeout(timer)}
 })
 async function save(){
   if(!draft||saving)return
   saving=true
   try{
     const r=await fetch('/api/settings',{method:'PUT',headers:{
       'Content-Type':'application/json'
     },body:JSON.stringify(draft)})
     if(r.ok){draft=undefined;error=0}
     else error=r.status
   }catch{error=503}
   finally{saving=false;generation++}
 }
</script>

{#snippet symbol(id:string)}<svg aria-hidden="true"><use href={sprite+'#'+id}/></svg>{/snippet}

<aside class="app-navigation">
 <a class="app-brand" href="#home" onclick={e=>{e.preventDefault();openPage('home')}}>
  {@render symbol('castle')}<div><strong>Server Console</strong><small>LINEAGE II · INTERLUDE</small></div>
 </a>
 {#if data}
 <p class="app-nav-label">{t('Управление','Administration')}</p>
 <nav>
  {#each menu as [id,icon,label]}
   {#if id==='portal'}
    <a href="https://l2.etk3.xyz/" target="_blank" rel="noopener noreferrer">{@render symbol(icon)}{label}<span aria-hidden="true">↗</span></a>
   {:else if id==='world'}
    <a href={worldURL} target="_blank" rel="noopener">{@render symbol(icon)}{label}<span aria-hidden="true">↗</span></a>
   {:else}
    <a href={'#'+id} aria-current={page===id?'page':undefined} onclick={e=>{e.preventDefault();openPage(id)}}>{@render symbol(icon)}{label}</a>
   {/if}
  {/each}
 </nav>
 {/if}
 <div class="app-nav-footer">
  <label for="theme">{t('Оформление','Appearance')}</label>
  <select id="theme" aria-label={t('Оформление','Appearance')} bind:value={theme}><option value="light">{t('Светлое','Light')}</option><option value="dark">{t('Тёмное','Dark')}</option></select>
  <label for="language">{t('Язык','Language')}</label>
  <select id="language" aria-label={t('Язык','Language')} bind:value={en}><option value={false}>Русский</option><option value={true}>English</option></select>
  {#if data}<span>V{data.version} · {data.admin?'ADMIN':'OBSERVER'}</span>{/if}
 </div>
</aside>
<header class="app-header">
 <div class="app-page-heading"><span>Server Console</span><strong>{data?menu.find(v=>v[0]===page)?.[2]??menu[0][2]:t('Вход','Sign in')}</strong></div>
 {#if data}
  <span class="app-connection" class:is-disconnected={!!error}><i></i>{error?t('Ошибка','Error'):localDev?t('Локальный стенд','Local server'):t('Панель подключена','Console connected')}</span>
  {#if !localDev}<button disabled={saving} onclick={logout}>{t('Выйти','Sign out')}</button>{/if}
 {/if}
</header>
<main>
 <div class="wrap">
  {#if error}
   <p role="alert">{error===409?t('Настройки изменились. Сбросьте правки.','Settings changed. Reset edits.'):t('Ошибка подключения или записи','Connection or write error')} · {error}</p>
  {/if}
  {#if signedOut}
   <form class="signin" action="/auth/login" method="GET">
    <small>SOLO / SSO</small>
    <h1>{t('Управление сервером','Server console')}</h1>
    {#if reason}
     <p role="alert">{reason==='denied'?t('У этой учётной записи нет доступа.','This account has no access.'):reason==='offline'?t('Keycloak временно недоступен.','Keycloak is temporarily unavailable.'):t('Не удалось завершить вход. Повторите попытку.','Sign-in failed. Please try again.')}</p>
    {/if}
    <button class="primary">{t('Войти через Keycloak →','Sign in with Keycloak →')}</button>
   </form>
  {:else if data && c}
   {#if page==='bots' && data.admin}
    <Settings {en} bots bind:edited/>
   {:else if page==='settings' && data.admin}
    <Settings {en} bind:edited/>
   {:else if page==='players'}
    <Directory admin={data.admin} {en} manage={(name,server,id)=>{account=name;gmServer=server;gmCharacter=id;openPage('gm')}}/>
   {:else if page==='gm' && data.admin}
    <GMAccess {en} initial={account} initialServer={gmServer} initialCharacter={gmCharacter}/>
   {:else}
   <h1>{t('Состояние сервера','Server status')}</h1>
   <section class="summary">
    {#each [[t('Аптайм, с','Uptime, s'),data.uptime],['Goroutines',data.goroutines],[t('Агенты теста','Test agents'),data.simulation.Active],[t('Такт, мкс','Tick, µs'),data.simulation.TickUS]] as metric}
     <article>{metric[0]}<strong>{metric[1]}</strong></article>
    {/each}
   </section>
   <div class="columns">
    <article>
     <small>#{data.settings.revision} / {t('Применено','Applied')} #{data.simulation.Revision}</small>
     <h2>{t('Тестовая нагрузка','Synthetic load')}</h2>
     {#if !data.enabled}<p>{t('В режиме admin тест отключён.','Test disabled in admin mode.')}</p>{/if}
     <fieldset disabled={!data.admin||saving}>
      <label>{t('Количество агентов','Agent count')} · 0–3000
       <input type="number" min="0" max="3000" value={Number.isNaN(c.agents)?'':c.agents}
        oninput={e=>draft={...c!,agents:e.currentTarget.valueAsNumber}}/>
      </label>
      <label><input type="checkbox" checked={c.paused} onchange={e=>draft={...c!,paused:e.currentTarget.checked}}/> {t('Пауза','Pause')}</label>
      <footer>
       <button class="primary" disabled={!draft||!Number.isInteger(c.agents)||c.agents<0||c.agents>3000} onclick={save}>{t('Применить','Apply')}</button>
       <button onclick={()=>{draft=undefined;error=0}}>{t('Сбросить','Reset')}</button>
      </footer>
     </fieldset>
    </article>
    <article>
     <small>ADMIN / 10</small>
     <h2>{t('История изменений','Recent changes')}</h2>
     {#each data.history as h (h.revision)}
      <div class="row"><span>#{h.revision} · {new Date(h.changed_at).toLocaleTimeString()}</span><strong>{h.agents}　{h.paused?'Ⅱ':'▶'}</strong></div>
     {:else}
      {t('Изменений пока нет','No changes yet')}
     {/each}
    </article>
   </div>
   <small>{t('Доставки','Deliveries')} · {data.simulation.Delivered}</small>
   {/if}
  {:else}
   <p>…</p>
  {/if}
 </div>
</main>
