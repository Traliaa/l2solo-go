<script lang="ts">
 import {onMount} from 'svelte'

 type Player={username:string,disabled:boolean,revision:number}
 type Directory={
   players:Player[], next:string,
   servers:{id:number,name:string,address:string,port:number,online:boolean}[],
   events:{action:string,target:string,created_at:string}[]
 }
 let {admin,en}:{admin:boolean,en:boolean}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 let data=$state<Directory>(),busy=$state(false),error=$state(0)
 let cursor=$state(''),creating=$state(''),selected=$state<Player>()
 let query=$state(''),status=$state('')
 let applied=$state({q:'',status:''})
 const controller=new AbortController()
 const eventLabel=(key:string)=>({
   create:t('Создан аккаунт','Account created'), block:t('Заблокирован','Blocked'),
   unblock:t('Разблокирован','Unblocked'),server:t('Добавлен сервер','Server added')
 }[key]??key)

 async function load(after:string,filter=applied){
   const r=await fetch('/api/directory?after='+encodeURIComponent(after)+'&'+new URLSearchParams(filter),{signal:controller.signal})
   if(!r.ok){error=r.status;return}
   data=await r.json()
   cursor=after
   applied=filter
   selected=undefined
 }
 async function run(after:string,path?:string,body?:object,filter=applied){
   if(busy)return
   busy=true
   error=0
   try{
     if(path){
       const r=await fetch('/api/directory/'+path,{
         method:path==='block'?'PUT':'POST',headers:{'Content-Type':'application/json'},
         body:JSON.stringify(body),signal:controller.signal
       })
       if(!r.ok){
         error=r.status
         if(r.status===409&&path==='block'){selected=undefined;await load(after)}
         return
       }
       creating=''
       selected=undefined
     }
     await load(after,filter)
   }catch{if(!controller.signal.aborted)error=503}
   finally{busy=false}
 }
 function search(){
   void run('',undefined,undefined,{q:query,status})
 }
 onMount(()=>{void run('');return ()=>controller.abort()})
</script>
<div class="toolbar">
 <h1>{t('Игровые аккаунты','Player accounts')}</h1>
 <button disabled={busy} onclick={()=>run(cursor)}>{t('Обновить','Refresh')}</button>
</div>
{#if error}
 <p role="alert">{error===409?t('Запись уже существует или изменилась. Проверьте список.','Duplicate or outdated record. Check the list.'):error===400?t('Проверьте поля формы.','Check the form fields.'):t('Не удалось выполнить запрос.','Request failed.')} · {error}</p>
{/if}
{#if data}
 <div class="columns">
  <article>
   <div class="toolbar">
    <h2>{t('Игроки','Players')}</h2>
    {#if admin}<button class="primary" disabled={busy} onclick={()=>{creating='player';selected=undefined}}>{t('+ Аккаунт','+ Account')}</button>{/if}
   </div>
   <form role="search" onsubmit={e=>{
     e.preventDefault()
     search()
   }}>
    <label>{t('Поиск по логину','Search by login')}
     <input type="search" bind:value={query} disabled={busy} maxlength="32" pattern={'[A-Za-z0-9_]*'} placeholder={t('Часть логина','Part of login')}/>
    </label>
    <label>{t('Доступ','Access')}
     <select bind:value={status} disabled={busy}>
      <option value="">{t('Все','All')}</option>
      <option value="active">{t('Активные','Active')}</option>
      <option value="blocked">{t('Заблокированные','Blocked')}</option>
     </select>
    </label>
    <footer>
     <button disabled={busy}>{t('Найти','Search')}</button>
     <button type="button" disabled={busy} onclick={()=>{
       query='';status=''
       search()
     }}>{t('Сбросить','Reset')}</button>
    </footer>
   </form>
   {#if query!==applied.q||status!==applied.status}
    <p>{t('Нажмите «Найти», чтобы обновить список.','Press Search to update results.')}</p>
   {/if}
   {#if creating==='player'}
    <form onsubmit={e=>{
      e.preventDefault()
      const fields=new FormData(e.currentTarget)
      const password=String(fields.get('password'))
      e.currentTarget.reset()
      void run('','players',{username:fields.get('username'),password})
    }}>
     <label>{t('Логин · 3–32 символа A–Z, a–z, 0–9, _','Login · 3–32 characters A–Z, a–z, 0–9, _')}<input name="username" required pattern={'[A-Za-z0-9_]{3,32}'} autocomplete="off"/></label>
     <label>{t('Игровой пароль · 8–72 байта','Player password · 8–72 bytes')}<input type="password" name="password" required autocomplete="new-password" maxlength="72"/></label>
     <footer><button disabled={busy} class="primary">{t('Создать','Create')}</button><button type="button" disabled={busy} onclick={()=>creating=''}>{t('Отмена','Cancel')}</button></footer>
    </form>
   {/if}
   {#each data.players as p (p.username)}
    <div class="row">
     <div><strong>{p.username}</strong><br/><small>{p.disabled?t('Заблокирован','Blocked'):t('Активен','Active')}</small></div>
     {#if admin}
      {#if selected?.username===p.username&&selected?.revision===p.revision}
       <footer>
        <button disabled={busy} onclick={()=>run(cursor,'block',{...p,disabled:!p.disabled})}>{p.disabled?t('Открыть доступ?','Unblock?'):t('Закрыть доступ?','Block?')}</button>
        <button disabled={busy} onclick={()=>selected=undefined}>{t('Нет','No')}</button>
       </footer>
      {:else}
       <button disabled={busy} onclick={()=>{selected=p;creating=''}}>{p.disabled?t('Разблокировать','Unblock'):t('Блокировать','Block')}</button>
      {/if}
     {/if}
    </div>
   {:else}<p>{cursor||applied.q||applied.status?t('Нет совпадений','No matches'):t('Аккаунтов пока нет','No accounts yet')}</p>{/each}
   {#if cursor}<button disabled={busy} onclick={()=>run('')}>{t('В начало','First page')}</button>{/if}
   {#if data.next}<button disabled={busy} onclick={()=>run(data?.next??'')}>{t('Далее','Next')}</button>{/if}
  </article>
  <article>
   <div class="toolbar">
    <h2>{t('Серверы','Servers')}</h2>
    {#if admin}<button class="primary" disabled={busy} onclick={()=>{creating='server';selected=undefined}}>{t('+ Сервер','+ Server')}</button>{/if}
   </div>
   {#if creating==='server'}
    <form onsubmit={e=>{
      e.preventDefault()
      const f=new FormData(e.currentTarget)
      void run('','servers',{id:Number(f.get('id')),name:f.get('name'),endpoint:f.get('endpoint')})
    }}>
     <label>ID<input name="id" type="number" min="1" max="2147483647" required/></label>
     <label>{t('Название','Name')}<input name="name" maxlength="64" required/></label>
     <label>{t('IPv4 и порт','IPv4 and port')}<input name="endpoint" placeholder="192.0.2.1:9000" required/></label>
     <footer><button class="primary" disabled={busy}>{t('Добавить','Add')}</button><button type="button" disabled={busy} onclick={()=>creating=''}>{t('Отмена','Cancel')}</button></footer>
    </form>
   {/if}
   {#each data.servers as s}
    <div class="row"><div><strong>#{s.id} · {s.name}</strong><br/><small>{s.address}:{s.port}</small></div><small>{s.online?'ONLINE':'OFFLINE'}</small></div>
   {:else}<p>{t('Каталог пуст','No servers yet')}</p>{/each}
   <p>{t('Добавление записи не запускает игровой сервер. Вход из клиента C6 пока недоступен.','Adding an entry does not start a game server. C6 sign-in is unavailable.')}</p>
  </article>
 </div>
 <article>
  <h2>{t('Последние действия','Recent actions')}</h2>
  {#each data.events as event}
   <div class="row"><span>{eventLabel(event.action)} · {event.target}</span><small>{new Date(event.created_at).toLocaleString()}</small></div>
  {:else}{t('Действий пока нет','No activity yet')}{/each}
 </article>
{/if}
<style>
 .toolbar{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:20px}
 .toolbar h1,.toolbar h2{margin:0}
 form{padding:16px;margin:12px 0;background:var(--bg)}
 select{margin-top:10px;width:100%;min-width:0;background:var(--card);border:1px solid var(--edge);border-radius:12px;padding:12px;color:inherit;font:inherit}
 .row,footer{flex-wrap:wrap;gap:8px;overflow-wrap:anywhere}
 article{min-width:0}
 p{color:var(--muted);line-height:1.55}
</style>
