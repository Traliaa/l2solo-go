<script lang="ts">
 import {onMount} from 'svelte'
 type Character={object_id:number,name:string,owner_name:string,enabled:boolean,disabled:boolean,revision:number}
 type Decision={character_name:string,owner_name:string,actor:string,created_at:string,enabled:boolean}
 type Results={characters:Character[],history:Decision[],next:number}
 let {en,initial}:{en:boolean,initial:string}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 let query=$state(''),onlyGM=$state(false),busy=$state(false),error=$state(0),notice=$state('')
 let data=$state<Results>(),selected=$state<Character>()
 let cursor=$state(0),filter=$state({q:'',gm:'',account:''})
 const controller=new AbortController()
 async function refresh(after=0,params={q:query.trim(),gm:onlyGM?'1':'',account:''},change?:Character){
  if(busy)return
  busy=true;error=0;notice='';selected=undefined
  try{
   if(change){
    const {object_id,owner_name,revision,enabled}=change
    const response=await fetch('/api/directory/gm',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({object_id,owner_name,revision,enabled:!enabled}),signal:controller.signal})
    if(!response.ok){
     error=response.status
     if(error!==409)return
    }else notice=change.name+' · '+(enabled?t('Права GM отозваны','GM access revoked'):t('Права GM выданы','GM access granted'))
    data=undefined
   }
   const response=await fetch('/api/directory/gm?'+new URLSearchParams({...params,after:String(after)}),{signal:controller.signal})
   if(!response.ok){error=response.status;return}
   data=await response.json();cursor=after;filter=params
  }catch{if(!controller.signal.aborted)error=503}
  finally{busy=false}
 }
 onMount(()=>{query=initial;void refresh(0,{q:initial,gm:'',account:initial});return ()=>controller.abort()})
</script>
<div class="hero"><h1>{t('Игровые администраторы','Game masters')}</h1>
 <button disabled={busy} onclick={()=>refresh(cursor,filter)}>{t('Обновить','Refresh')}</button>
</div>
<p>{t('Права действуют только для выбранного персонажа. В игре введите','Access applies to the selected character only. In game, enter')} <code>//admin</code> {t('для просмотра состояния мира и своих координат.','to view world status and your position.')}</p>
{#if notice}<p role="status">{notice}</p>{/if}
{#if error}
 <p role="alert">{error===409?t('Данные изменились. Проверьте владельца и статус аккаунта.','Record changed. Check the owner and account status.'):t('Не удалось подтвердить состояние прав. Обновите список.','Could not verify access. Refresh the list.')} · {error}</p>
{/if}
<div class="overview">
 <article>
  <h2>{t('Персонажи','Characters')}</h2>
  <form onsubmit={e=>{e.preventDefault();void refresh()}}>
   <input type="search" aria-label={t('Поиск персонажа','Find character')} placeholder={t('Имя, логин или ID','Name, login or ID')} bind:value={query} maxlength="32" pattern="[a-zA-Z0-9_]*" disabled={busy}/>
   <label><input type="checkbox" bind:checked={onlyGM} disabled={busy}/> {t('Только GM','GM only')}</label>
   <button class="primary" disabled={busy}>{t('Найти','Search')}</button>
  </form>
  {#if data}
   {#each data.characters as c (c.object_id)}
    <div class="row">
     <div class="person">
      <strong>{c.name}</strong>
      {#if c.enabled}<span class="badge">GM</span>{/if}
      {#if c.disabled}<span class="blocked">{t('Заблокирован','Blocked')}</span>{/if}
      <div>{c.owner_name} · ID {c.object_id}</div>
     </div>
     {#if selected?.object_id===c.object_id}
      <footer>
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
  <h2>{t('Журнал прав','Access history')}</h2>
  {#if data}
   {#each data.history as h}
    <div class="event">
     <strong>{h.character_name}</strong> · {h.enabled?t('Права GM выданы','Granted'):t('Права GM отозваны','Revoked')}
     <div>{h.owner_name} · {new Date(h.created_at).toLocaleString(en?'en-GB':'ru-RU')}</div>
     <div>{t('Администратор','Administrator')} · {h.actor}</div>
    </div>
   {:else}<p>{t('Изменений пока нет','No changes yet')}</p>{/each}
  {/if}
 </article>
</div>
<style>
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
