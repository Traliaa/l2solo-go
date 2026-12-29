<script lang="ts">
 import {onMount} from 'svelte'

 type Player={username:string,disabled:boolean,revision:number}
 type Directory={
   players:Player[], next:string,
   servers:{id:number,name:string,address:string,port:number,online:boolean,chronicle:string,wanted:boolean,command_revision:number,state:string}[],
   events:{action:string,target:string,created_at:string}[]
 }
 let {admin,en,manage}:{admin:boolean,en:boolean,manage:(name:string)=>void}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 let data=$state<Directory>(),busy=$state(false),error=$state(0)
 let cursor=$state(''),creating=$state(''),selected=$state<Player>()
 let query=$state(''),status=$state('')
 let applied=$state({q:'',status:''})
 let created=$state('')
 let invalid=$state('')
 let edition=$state('interlude')
 const freePorts=(first:number)=>Array.from({length:5},(_,i)=>first+i)
   .filter(port=>!data?.servers.some(s=>s.port===port))
 let ilPorts=$derived(freePorts(7777))
 let hfPorts=$derived(freePorts(7782))
 let ports=$derived(edition==='interlude'?ilPorts:hfPorts)
 function openForm(kind:string){
   if(kind==='server')edition=ilPorts.length?'interlude':'hf5'
   error=0
   invalid=''
   created=''
   creating=kind
   selected=undefined
 }
 function createPlayer(e:SubmitEvent & {currentTarget:HTMLFormElement}){
   e.preventDefault()
   if(busy)return
   const fields=new FormData(e.currentTarget)
   const username=String(fields.get('username')??'')
   const password=String(fields.get('password')??'')
   error=0
   if(!/^[A-Za-z0-9_]{3,14}$/.test(username)){
     invalid='username'
     return
   }
   if(!/^[!-~]{8,16}$/.test(password)){
     invalid='password'
     return
   }
   invalid=''
   void run('','players',{username,password},{q:'',status:''},username)
 }
 const controller=new AbortController()
 const eventLabel=(key:string)=>({
   create:t('Создан аккаунт','Account created'), block:t('Заблокирован','Blocked'),
   unblock:t('Разблокирован','Unblocked'),server:t('Добавлен сервер','Server added'),
   start:t('Запрошен запуск','Start requested'),stop:t('Запрошена остановка','Stop requested')
 }[key]??key)

 let stale=$state(false)
 let polling=false
 let generation=0
 async function poll(){
   if(!data||busy||polling)return
   polling=true
   const before=generation
   try{
     const r=await fetch('/api/directory/servers',{signal:controller.signal,cache:'no-store'})
     if(!r.ok)throw new Error()
     const rows:Directory['servers']=await r.json()
     if(before===generation && data){data.servers=rows;stale=false}
   }catch{if(before===generation)stale=true}
   finally{polling=false}
 }
 function stateLabel(s:Directory['servers'][number]){
   if(s.chronicle==='hf5')return t('Нет игрового модуля','Engine unavailable')
   if(stale||s.state==='unavailable')return t('Нет связи','No heartbeat')
   if(!s.wanted && s.state!=='offline')return t('Остановка…','Stopping…')
   if(s.wanted && s.state==='offline')return t('Ожидает запуска','Start queued')
   return ({online:'ONLINE',offline:'OFFLINE',starting:t('Запуск…','Starting…'),stopping:t('Остановка…','Stopping…'),failed:t('Сбой · ожидает перезапуска','Failed · restart pending')}[s.state]??'—')
 }
 function control(s:Directory['servers'][number],running:boolean){
   if(!running && !confirm(t('Остановить сервер и отключить игроков?','Stop server and disconnect players?')+' #'+s.id+' · '+s.name))return
   void run(cursor,'control',{id:s.id,running,revision:s.command_revision})
 }
 async function load(after:string,filter=applied){
   const r=await fetch('/api/directory?after='+encodeURIComponent(after)+'&'+new URLSearchParams(filter),{signal:controller.signal})
   if(!r.ok){error=r.status;return}
   data=await r.json()
   stale=false
   cursor=after
   applied=filter
   selected=undefined
 }
 async function run(after:string,path?:string,body?:object,filter=applied,player=''){
   if(busy)return
   created=''
   generation++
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
         if(r.status===409&&(path==='block'||path==='control')){selected=undefined;await load(after)}
         return
       }
       if(path==='players'){
         created=player.toLowerCase()
         query=''
         status=''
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
 const archives=['Solo746-Windows.zip','Interlude-C6.zip','Interlude-Mac.zip']
 let available=$state<string[]>([])
 async function checkDownloads(){
   for(const name of archives){
     try {
       const response=await fetch('/api/downloads/'+name,{method:'HEAD',signal:controller.signal})
       if(response.ok && response.headers.get('content-type')==='application/zip') available.push(name)
     } catch { if(controller.signal.aborted)return }
   }
 }
 onMount(()=>{void run('');if(admin)void checkDownloads();const timer=setInterval(poll,3000);return ()=>{clearInterval(timer);controller.abort()}})
</script>
<div class="toolbar">
 <h1>{t('Игровые аккаунты','Player accounts')}</h1>
 <button disabled={busy} onclick={()=>run(cursor)}>{t('Обновить','Refresh')}</button>
</div>
{#if error && creating!=='player'}
 <p role="alert">{error===409?t('Запись уже существует или изменилась. Проверьте список.','Duplicate or outdated record. Check the list.'):error===400?t('Проверьте поля формы.','Check the form fields.'):t('Не удалось выполнить запрос.','Request failed.')} · {error}</p>
{/if}
{#if data}
 {#if admin && available.length}
  <article class="toolbar download">
   <div>
    <strong>Interlude C6 · 746</strong>
    {#if available.includes(archives[0])}
     <p>{t('Распакуйте ZIP в папку игры рядом с maps и запустите Solo746.exe.','Extract the ZIP beside the maps folder and run Solo746.exe.')}</p>
     <small>{t('Нужны клиент Interlude и 7 ГБ для копии. При установке загружается патч RUSaCis.','Requires Interlude and 7 GB for a copy. Setup downloads the RUSaCis patch.')}</small>
    {/if}
   </div>
   {#each available as name}
    <a class:win={name===archives[0]} href={'/api/downloads/'+name} download={name}>
     {name===archives[0]?t('Скачать для Windows 10/11 · ZIP','Download for Windows 10/11 · ZIP'):name===archives[1]?t('Скачать клиент (ZIP)','Download client (ZIP)'):t('Лаунчер для Mac (Apple Silicon)','Mac launcher (Apple Silicon)')}
    </a>
   {/each}
  </article>
 {/if}
 <div class="columns">
  <article>
   <div class="toolbar">
    <h2>{t('Игроки','Players')}</h2>
    {#if admin}<button class="primary" disabled={busy} onclick={()=>{openForm('player')}}>{t('+ Аккаунт','+ Account')}</button>{/if}
   </div>
   {#if created}
    <p role="status"><strong>{t('Аккаунт создан','Account created')} · {created}</strong></p>
   {/if}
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
    <form novalidate onsubmit={createPlayer}>
     <label>{t('Логин · 3–14 символов A–Z, a–z, 0–9, _','Login · 3–14 characters A–Z, a–z, 0–9, _')}
      <input name="username" required disabled={busy} aria-invalid={invalid==='username'} autocomplete="off" autocapitalize="none" spellcheck="false"/>
     </label>
     <label>{t('Игровой пароль · 8–16 символов','Game password · 8–16 characters')}
      <input type="password" name="password" required disabled={busy} aria-invalid={invalid==='password'} autocomplete="new-password"/>
     </label>
     <small>{t('Латинские буквы, цифры и знаки ASCII без пробелов. Используйте отдельный пароль для игры.','Use printable ASCII without spaces. Choose a separate game password.')}</small>
     {#if invalid==='username'}
      <p role="alert">{t('Введите от 3 до 14 латинских букв, цифр или знаков подчёркивания.','Use 3–14 letters A–Z, digits or underscores.')}</p>
     {:else if invalid==='password'}
      <p role="alert">{t('Проверьте пароль. Нужно от 8 до 16 символов без пробелов и кириллицы.','Use 8–16 printable ASCII characters without spaces.')}</p>
     {:else if error}
      <p role="alert">
       {error===409?t('Этот логин уже занят.','Login already taken.'):
        error===401||error===403?t('Войдите снова с правами администратора.','Sign in again as an administrator.'):
        error===429?t('Слишком много запросов. Повторите позже.','Too many requests. Try again later.'):
        error===400?t('Сервер отклонил логин или пароль.','Server rejected the login or password.'):
        t('Не удалось подтвердить создание. Проверьте список аккаунтов.','Could not confirm creation. Check the account list.')} · {error}
      </p>
     {/if}
     <footer><button disabled={busy} class="primary">{busy?t('Отправка…','Sending…'):t('Создать','Create')}</button><button type="button" disabled={busy} onclick={()=>openForm('')}>{t('Отмена','Cancel')}</button></footer>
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
       <footer><button disabled={busy} onclick={()=>manage(p.username)}>{t('Права GM','GM access')}</button>
       <button disabled={busy} onclick={()=>{selected=p;creating=''}}>{p.disabled?t('Разблокировать','Unblock'):t('Блокировать','Block')}</button></footer>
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
    {#if admin}<button class="primary" disabled={busy||stale||!ilPorts.length&&!hfPorts.length} onclick={()=>{openForm('server')}}>{t('+ Сервер','+ Server')}</button>{/if}
   </div>
   <p>Interlude · {5-ilPorts.length}/5 · TCP 7777–7781<br/>High Five 5 · {5-hfPorts.length}/5 · TCP 7782–7786</p>
   {#if !ilPorts.length&&!hfPorts.length}
    <p>{t('Все 10 портов заняты.','All 10 ports are assigned.')}</p>
   {/if}
   {#if creating==='server'}
    <form onsubmit={e=>{
      e.preventDefault()
      const f=new FormData(e.currentTarget)
      void run('','servers',{id:Number(f.get('id')),name:f.get('name'),endpoint:String(f.get('address')).trim()+':'+f.get('port'),chronicle:f.get('chronicle')})
    }}>
     <label>{t('Хроники','Chronicle')}
      <select name="chronicle" bind:value={edition} required>
       <option value="interlude" disabled={!ilPorts.length}>Interlude</option>
       <option value="hf5" disabled={!hfPorts.length}>High Five 5 · {t('только хранилище','storage only')}</option>
      </select>
     </label>
     <label>ID<input name="id" type="number" min="1" max="255" required/></label>
     <label>{t('Название','Name')}<input name="name" maxlength="64" required/></label>
     <label>IPv4<input name="address" value={data.servers[0]?.address??''} placeholder="192.0.2.1" required/></label>
     <label>{t('Свободный порт TCP','Available TCP port')}
      <select name="port" required>
       {#each ports as port (port)}<option value={port}>{port}</option>{/each}
      </select>
     </label>
     <footer><button class="primary" disabled={busy||stale||!ports.length}>{t('Добавить','Add')}</button><button type="button" disabled={busy} onclick={()=>creating=''}>{t('Отмена','Cancel')}</button></footer>
    </form>
   {/if}
   {#each data.servers as s (s.id)}
    <div class="row"><div><strong>#{s.id} · {s.name}</strong> · {s.chronicle==='hf5'?'High Five 5':'Interlude'}<br/><small>{s.address}:{s.port}</small></div><div class="world-actions">
     <small>{stateLabel(s)}</small>
     {#if admin && s.chronicle==='interlude' && s.id<=255}
      {#if !s.wanted || s.state==='failed'}
       <button class="primary" disabled={busy||stale||s.state==='stopping'} onclick={()=>control(s,true)}>{s.wanted?t('Запустить сейчас','Start now'):t('Запустить','Start')}</button>
      {/if}
      {#if s.wanted}
       <button disabled={busy||stale} onclick={()=>control(s,false)}>{t('Остановить','Stop')}</button>
      {/if}
     {/if}
    </div></div>
   {:else}<p>{t('Каталог пуст','No servers yet')}</p>{/each}
   <p>{t('Аккаунты общие, персонажи и инвентарь у каждого сервера свои. Хроники после создания изменить нельзя. После сбоя сервер запустится автоматически. «Остановить» отменяет перезапуск.','Accounts are shared. Characters and inventory belong to one server. The chronicle cannot be changed. Servers restart automatically after a crash. Stop cancels the restart.')}</p>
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
 .download a{color:inherit;text-underline-offset:4px}
 .download p{margin:6px 0 2px;color:var(--text)}
 .download .win{display:inline-block;background:var(--accent);color:var(--bg);padding:12px 16px;font-weight:650;border-radius:12px;text-decoration:none}
 .download .win:hover{text-decoration:underline}
 .toolbar{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:20px}
 .toolbar h1,.toolbar h2{margin:0}
 form{border-radius:10px;padding:16px;margin:12px 0;background:var(--bg)}
 select{margin-top:8px;width:100%;min-width:0}
 .row,footer{flex-wrap:wrap;gap:8px;overflow-wrap:anywhere}
 article{min-width:0}
 p{color:var(--muted);line-height:1.55}
</style>
