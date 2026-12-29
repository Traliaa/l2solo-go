<script lang="ts">
 import {onMount} from 'svelte'
 type Character={object_id:number,name:string,owner_name:string,enabled:boolean,disabled:boolean,revision:number}
 type Decision={character_name:string,owner_name:string,actor:string,created_at:string,enabled:boolean}
 type Results={server_id:number,characters:Character[],history:Decision[],next:number}
 let {en,initial,initialServer,initialCharacter}:{en:boolean,initial:string,initialServer:number,initialCharacter:number}=$props()
 type Server={id:number,name:string,chronicle:string,online:boolean}
 let servers=$state<Server[]>([]),server=$state(0),account=$state('')
 const world=$derived(servers.find(s=>s.id===server))
 const title=$derived(world?'#'+world.id+' · '+world.name:'')
 const t=(ru:string,eng:string)=>en?eng:ru
 let query=$state(''),onlyGM=$state(false),busy=$state(false),error=$state(0),notice=$state('')
 let data=$state<Results>(),selected=$state<Character>()
 let cursor=$state(0),filter=$state({q:'',gm:'',account:''})
 const controller=new AbortController()
 async function refresh(after=0,params={q:query.trim(),gm:onlyGM?'1':'',account},change?:Character){
  if(busy||!world||change&&data?.server_id!==server)return
  const server_id=server
  busy=true;error=0;notice='';selected=undefined
  try{
   if(change){
    const {object_id,owner_name,revision,enabled}=change
    const response=await fetch('/api/directory/gm',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({server_id,object_id,owner_name,revision,enabled:!enabled}),signal:controller.signal})
    if(!response.ok){
     error=response.status
     if(error!==409)return
    }else notice=title+' · '+change.name+' · '+(enabled?t('Права GM отозваны','GM access revoked'):t('Права GM выданы','GM access granted'))
    data=undefined
   }
   const response=await fetch('/api/directory/gm?'+new URLSearchParams({...params,after:String(after),server_id:String(server_id)}),{signal:controller.signal})
   if(!response.ok){error=response.status;return}
   const value:Results=await response.json()
   if(value.server_id!==server_id){data=undefined;error=503;return}
   data=value;cursor=after;filter=params
  }catch{if(!controller.signal.aborted)error=503}
  finally{busy=false}
 }
 function switchServer(id:number){
  if(busy)return
  data=undefined;selected=undefined;cursor=0;notice='';error=0
  server=id
  void refresh()
 }
 async function loadServers(){
  if(busy)return
  busy=true;error=0
  try{
   const r=await fetch('/api/directory/servers',{signal:controller.signal,cache:'no-store'})
   if(!r.ok){error=r.status;return}
   const list:Server[]=await r.json()
   servers=list.filter(s=>s.chronicle==='interlude')
  }catch{if(!controller.signal.aborted)error=503}
  finally{busy=false}
  if(!controller.signal.aborted&&initialServer&&servers.some(s=>s.id===initialServer))switchServer(initialServer)
 }
 onMount(()=>{account=initial;void loadServers();return ()=>controller.abort()})
</script>
<div class="hero"><h1>{t('Игровые администраторы','Game masters')}</h1>
 <button disabled={busy} onclick={()=>world?refresh(cursor,filter):loadServers()}>{t('Обновить','Refresh')}</button>
</div>
<div class="scope">
 <label>{t('Сервер для прав GM','GM server')}
  <select value={server} disabled={busy} onchange={e=>switchServer(Number(e.currentTarget.value))}>
   <option value={0} disabled>{t('Выберите сервер','Choose a server')}</option>
   {#each servers as s}
    <option value={s.id}>#{s.id} · {s.name} · Interlude</option>
   {/each}
  </select>
 </label>
 {#if account}<button disabled={busy} onclick={()=>{account='';query='';void refresh()}}>{t('Аккаунт','Account')} · {account} ×</button>{/if}
</div>
<p>{t('Права действуют только для выбранного персонажа. В игре введите','Access applies to the selected character only. In game, enter')} <code>//admin</code> {t('для просмотра состояния мира и своих координат.','to view world status and your position.')}</p>
{#if notice}<p role="status">{notice}</p>{/if}
{#if error}
 <p role="alert">{error===409?t('Данные изменились. Проверьте владельца и статус аккаунта.','Record changed. Check the owner and account status.'):t('Не удалось подтвердить состояние прав. Обновите список.','Could not verify access. Refresh the list.')} · {error}</p>
{/if}
{#if world}
<div class="overview">
 <article>
  <h2>{t('Персонажи','Characters')} · {title}</h2>
  <form onsubmit={e=>{e.preventDefault();void refresh()}}>
   <input type="search" aria-label={t('Поиск персонажа','Find character')} placeholder={t('Имя, логин или ID','Name, login or ID')} bind:value={query} maxlength="32" pattern="[a-zA-Z0-9_]*" disabled={busy}/>
   <label><input type="checkbox" bind:checked={onlyGM} disabled={busy}/> {t('Только GM','GM only')}</label>
   <button class="primary" disabled={busy}>{t('Найти','Search')}</button>
  </form>
  {#if data}
   {#each data.characters as c (c.object_id)}
    <div class="row" class:target={server===initialServer&&account===initial&&initialCharacter===c.object_id}>
     <div class="person">
      <strong>{c.name}</strong>
      {#if c.enabled}<span class="badge">GM</span>{/if}
      {#if c.disabled}<span class="blocked">{t('Заблокирован','Blocked')}</span>{/if}
      <div>{title} · {c.owner_name} · ID {c.object_id}</div>
     </div>
     {#if selected?.object_id===c.object_id}
      <footer>
       <strong>{title} · {c.name} ({c.owner_name})</strong>
       <button class="primary" disabled={busy} onclick={()=>refresh(cursor,filter,c)}>{c.enabled?t('Подтвердить отзыв','Confirm revocation'):t('Подтвердить выдачу','Confirm grant')}</button>
       <button disabled={busy} onclick={()=>selected=undefined}>{t('Отмена','Cancel')}</button>
      </footer>
     {:else}
      <button disabled={busy||c.disabled&&!c.enabled} onclick={()=>{selected=c;notice=''}}>{c.enabled?t('Отозвать GM','Revoke GM'):t('Выдать GM','Grant GM')}</button>
     {/if}
    </div>
   {:else}<p>{t('Персонажи не найдены','No characters found')}</p>{/each}
   <footer>
    {#if cursor}<button disabled={busy} onclick={()=>refresh(0,filter)}>{t('В начало','First page')}</button>{/if}
    {#if data.next}<button disabled={busy} onclick={()=>refresh(data?.next,filter)}>{t('Далее','Next')}</button>{/if}
   </footer>
  {:else if busy}<p>{t('Загрузка…','Loading…')}</p>{/if}
 </article>
 <article>
  <h2>{t('Журнал прав','Access history')} · {title}</h2>
  {#if data}
   {#each data.history as h}
    <div class="event">
     <div>{title}</div>
     <strong>{h.character_name}</strong> · {h.enabled?t('Права GM выданы','Granted'):t('Права GM отозваны','Revoked')}
     <div>{h.owner_name} · {new Date(h.created_at).toLocaleString(en?'en-GB':'ru-RU')}</div>
     <div>{t('Администратор','Administrator')} · {h.actor}</div>
    </div>
   {:else}<p>{t('Изменений пока нет','No changes yet')}</p>{/each}
  {/if}
 </article>
</div>
{:else if !busy&&!error}
 <p>{servers.length?t('Выберите сервер, чтобы увидеть его персонажей и журнал прав.','Select a server to see its characters and access history.'):t('Нет серверов Interlude','No Interlude servers')}</p>
{/if}
<style>
 .scope{display:flex;align-items:center;gap:12px;flex-wrap:wrap;padding:16px;background:var(--surface);border:1px solid var(--line);border-radius:12px}
 .scope label{display:flex;align-items:center;gap:12px;flex-wrap:wrap;min-width:0}
 .scope select{color:var(--gold);max-width:100%;font-weight:600}
 .row{flex-wrap:wrap;gap:10px;overflow-wrap:anywhere}
 .target{border-left:3px solid var(--gold);padding-left:12px}
 footer{display:flex;align-items:center;flex-wrap:wrap;gap:8px}
 footer strong{flex-basis:100%;color:var(--gold)}
 h2{overflow-wrap:anywhere}
 form{display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin-bottom:16px}
 form input[type=search]{flex:1;min-width:145px;margin:0}
 label{white-space:nowrap;color:var(--muted)}
 .person strong{font:18px Georgia,serif}
 .person div,.event div{font-size:12px;color:var(--muted);margin-top:5px}
 .event{padding:14px 0;border-top:1px solid var(--line-soft);overflow-wrap:anywhere}
 .badge,.blocked{margin-left:7px;font:600 11px system-ui;color:var(--gold)}
 .blocked{color:var(--red)}
 .badge{background:var(--accent-bg);padding:3px 6px;border-radius:4px}
</style>
