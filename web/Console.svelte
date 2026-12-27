<script lang="ts">
 import Directory from './Directory.svelte'
 import Settings from './Settings.svelte'
 import Observer from './Observer.svelte'
 let page=$state(location.hash==='#observer'||sessionStorage.getItem('returnWorld')?'world':'home')
 sessionStorage.removeItem('returnWorld')
 let edited=$state(false)
 function leave(){return !edited||confirm(t('Отменить несохранённые изменения?','Discard unsaved changes?'))}
 function openPage(next:string){if(next!==page&&leave()){edited=false;page=next
 history.replaceState(null,'',location.pathname+(next==='world'?'#observer':''))}}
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
 let en = $state(false), light = $state(false)
 const t=(ru:string,eng:string)=>en?eng:ru
 const reason=new URLSearchParams(location.search).get('login')
 let localDev=$state(false)
 let signedOut=$state(false)
 let data=$state<State>(), draft=$state<Config>()
 let error=$state(0), saving=$state(false), generation=$state(0)
 let c=$derived(draft??data?.settings)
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
       if(r.status===401){if(page==='world')sessionStorage.setItem('returnWorld','1');edited=false;page="home";signedOut=true;data=undefined;draft=undefined;error=0;return}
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

<main class:light>
 <div class="wrap">
  <header>
   <strong>◈　SOLO <small> / CONSOLE</small></strong>
   <button onclick={()=>en=!en}>{en?'RU':'EN'}</button>
   <button aria-label={t('Тема','Theme')} onclick={()=>light=!light}>◐</button>
   {#if localDev}<strong>{t("Локальная разработка","Local development")}</strong>{:else if data}<button disabled={saving} onclick={logout}>{t('Выйти','Sign out')}</button>{/if}
  </header>
  {#if error}
   <p role="alert">{error===409?t('Настройки изменились. Сбросьте правки.','Settings changed. Reset edits.'):t('Ошибка подключения или записи','Connection or write error')} · {error}</p>
  {/if}
  {#if signedOut}
   <form action="/auth/login" method="GET">
    <small>SOLO / SSO</small>
    <h1>{t('Управление сервером','Server console')}</h1>
    {#if reason}
     <p role="alert">{reason==='denied'?t('У этой учётной записи нет доступа.','This account has no access.'):reason==='offline'?t('Keycloak временно недоступен.','Keycloak is temporarily unavailable.'):t('Не удалось завершить вход. Повторите попытку.','Sign-in failed. Please try again.')}</p>
    {/if}
    <button class="primary">{t('Войти через Keycloak →','Sign in with Keycloak →')}</button>
   </form>
  {:else if data && c}
   <small>V{data.version}　 /　 {data.admin?'ADMIN':'OBSERVER'}　 /　 POSTGRESQL</small>
   <nav>
    <button aria-pressed={page==='home'} onclick={()=>openPage('home')}>{t('Обзор','Overview')}</button>
    <button aria-pressed={page==='world'} onclick={()=>openPage('world')}>{t('Обзор мира','World observer')}</button>
    <button aria-pressed={page==='players'} onclick={()=>openPage('players')}>{t('Игроки и серверы','Players and servers')}</button>
    {#if data.admin}<button aria-pressed={page==='settings'} onclick={()=>openPage('settings')}>{t('Настройки сервера','Server settings')}</button>{/if}
   </nav>
   {#if page==='settings' && data.admin}
    <Settings {en} bind:edited/>
   {:else if page==='world'}
    <a class="open-world" href={location.origin==='https://l2-admin.etk3.xyz'?'https://l2-world.etk3.xyz/':'/world/'} target="_blank" rel="noopener">{t('Открыть World Observer ↗','Open World Observer ↗')}</a>
    <Observer {en}/>
   {:else if page==='players'}
    <Directory admin={data.admin} {en}/>
   {:else}
   <h1>{t('Состояние сервера','Server status')}</h1>
   <section>
    {#each [[t('Аптайм, с','Uptime, s'),data.uptime],['Goroutines',data.goroutines],[t('Агенты теста','Test agents'),data.simulation.Active],[t('Такт, мкс','Tick, µs'),data.simulation.TickUS]] as metric}
     <article>{metric[0]}<b>{metric[1]}</b></article>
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

<style>.open-world{display:inline-block;margin-bottom:16px;color:var(--text)}</style>
