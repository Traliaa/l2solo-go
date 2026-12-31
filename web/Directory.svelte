<script lang="ts">
 import {onMount} from 'svelte'

 type Player={username:string,disabled:boolean,revision:number}
 type Directory={
   players:Player[], next:string,
   characters?:Record<string,{server_id:number,id:number,name:string,gm:boolean}[]>,unavailable?:number[],
   servers:{id:number,name:string,address:string,port:number,control?:{profile_enabled:boolean,wipe_ready:boolean,paused:boolean,action:string,status:string,disconnected:number},present?:number[]|null,online:boolean,chronicle:string,wanted:boolean,command_revision:number,state:string}[],
   events:{action:string,target:string,created_at:string}[]
 }
 let {admin,en,manage}:{admin:boolean,en:boolean,manage:(name:string,server:number,id:number)=>void}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 let data=$state<Directory>(),busy=$state(false),error=$state(0)
 let cursor=$state(''),creating=$state(''),selected=$state<Player>()
 let query=$state(''),status=$state('')
 let applied=$state({q:'',status:''})
 const sprite=new URL('./world-icons.svg',import.meta.url).href
 let created=$state(''),notice=$state(''),reveal=$state(false)
 let username=$state(''),password=$state('')
 const loginPattern=/^[A-Za-z0-9_]{3,14}$/
 const passwordPattern=/^[!-~]{8,16}$/
 let validName=$derived(loginPattern.test(username))
 let validPassword=$derived(passwordPattern.test(password))
 let validQuery=$derived(/^[A-Za-z0-9_]{0,32}$/.test(query))
 let pendingSearch=$derived(query!==applied.q||status!==applied.status)
 function modal(node:HTMLDialogElement){
   node.showModal()
   return {destroy:()=>node.close()}
 }
 function closeForm(){
   if(busy)return
   openForm('')
 }
 function chooseAccess(value:string){
   if(busy||!validQuery)return
   status=value
   search()
 }
 function promptAccess(player:Player){
   openForm('access')
   selected=player
 }
 function clearDraft(){
   username=''
   password=''
   reveal=false
   invalid=''
 }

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
   clearDraft()
   notice=''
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
   if(!loginPattern.test(username)){
     invalid='username'
     e.currentTarget.querySelector<HTMLInputElement>('#account-user')?.focus()
     return
   }
   if(!passwordPattern.test(password)){
     invalid='password'
     e.currentTarget.querySelector<HTMLInputElement>('#account-password')?.focus()
     return
   }
   invalid=''
   void run('','players',{username,password},{q:username.toLowerCase(),status:''},username)
 }
 const controller=new AbortController()
 const eventLabel=(key:string)=>({
   create:t('Создан аккаунт','Account created'), block:t('Заблокирован','Blocked'),
   unblock:t('Разблокирован','Unblocked'),server:t('Добавлен сервер','Server added'),
   start:t('Запрошен запуск','Start requested'),stop:t('Запрошена остановка','Stop requested')
 }[key]??key)

 let stale=$state(false)
 const worlds=$derived(new Map(data?.servers.map(s=>[s.id,s])))
 function presence(id:number,character:number){
  const world=worlds.get(id)
  if(world?.chronicle==='hf5')return t('HF5 · без прав GM','HF5 · GM unavailable')
  if(stale||!world||world.state==='unavailable')return t('Нет данных','Unknown')
  if(!world.online)return world.state==='offline'?t('Сервер выключен','Server offline'):stateLabel(world)
  if(!world.present)return t('Статус неизвестен','Status unknown')
  return world.present.includes(character)?t('В игре','In game'):t('Вне игры','Offline')
 }
 let polling=false
 let generation=0
 async function poll(){
   if(!data||busy||polling)return
   polling=true
   const before=generation
   try{
     const r=await fetch('/api/directory/servers'+(admin?'?presence=1':''),{signal:controller.signal,cache:'no-store'})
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
   if(!r.ok){error=r.status;status=applied.status;return}
   data=await r.json()
   stale=false
   cursor=after
   applied=filter
   selected=undefined
 }
 async function run(after:string,path?:string,body?:object,filter=applied,player=''){
   if(busy)return
   notice=''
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
         if(r.status===409&&(path==='block'||path==='control')){selected=undefined;creating='';await load(after)}
         return
       }
       if(path==='players'){
         created=player.toLowerCase()
         query=created
         status=''
       }
       if(path==='block'&&selected)notice=selected.username+' · '+(selected.disabled?t('Доступ открыт','Access restored'):t('Доступ закрыт','Access blocked'))
       creating=''
       clearDraft()
       selected=undefined
     }
     await load(after,filter)
   }catch{if(!controller.signal.aborted){error=503;status=applied.status}}
   finally{busy=false}
 }
 function search(){
   if(!validQuery)return
   void run('',undefined,undefined,{q:query,status})
 }
 type Operation='logout'|'resume'|'wipe'
 const labels={logout:'Разлогинить всех',resume:'Возобновить ботов',wipe:'Вайп мира'}
 type Preview={id:number,name:string,count:number,token:string,action:Operation}
 let preview=$state<Preview>(),typed=$state('')
 async function worldAction(id:number,action:Operation,decision?:Preview){
   if(busy||!admin||stale||decision&&(decision.action!==action||decision.id!==id||action==='wipe'&&typed!==decision.name))return
   generation++
   busy=true
   error=0
   created=notice=''
   const target=data?.servers.find(s=>s.id===id)
   const title='#'+id+' · '+target?.name+' — '
   try{
    const body=decision?{id,action,step:'execute',name:action==='wipe'?typed:decision.name,token:decision.token}:{id,action,step:'preview'}
    const response=await fetch('/api/directory/world-action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal:controller.signal})
    if(!response.ok){
     const refusal:Record<string,string>={
      profile_disabled:'Профиль ботов выключен. Включите популяцию в настройках мира и подтвердите возобновление заново.',
      not_paused:'Пауза уже снята.',
      stop_unconfirmed:'Остановка мира не подтверждена. Проверьте состояние сервера и незавершённые команды.',
      pending:'Предыдущая команда ещё не завершена. Проверьте состояние мира.'
     }
     if(response.status===409){
      const reason=(await response.json().catch(()=>null))?.reason
      if(Object.hasOwn(refusal,reason)){notice=title+refusal[reason];return}
     }
     notice=title+(response.status===401||response.status===403?'Нужны права администратора.':decision?'Результат не подтверждён. Проверьте состояние мира и ботов. Для повтора откройте новый предпросмотр.':'Действие недоступно. Проверьте состояние мира и обновите список.')
     return
    }
    if(!decision){
     const result:Preview=await response.json()
     if(result.id!==id||result.name!==target?.name||!result.token)throw new Error()
     typed=''
     preview={...result,action}
    }else{
     notice=title+(action==='wipe'?'Вайп завершён. Боты на паузе.':'Команда принята. Следите за результатом в карточке мира.')
     await load(cursor)
    }
   }catch{
    notice=title+'Нет подтверждения от сервера. Проверьте состояние мира перед новой попыткой.'
   }finally{
    if(decision){preview=undefined;typed=''}
    busy=false
   }
 }
 onMount(()=>{void run('');const timer=setInterval(poll,3000);return ()=>{clearInterval(timer);controller.abort()}})
</script>
{#snippet icon(id:string)}
 <svg aria-hidden="true"><use href={sprite+'#'+id}/></svg>
{/snippet}
<div class="directory">
 <div class="heading">
  <div>
   <h1>{t('Игровые аккаунты','Player accounts')}</h1>
   <p>{t('Один логин для всех серверов. У каждого мира свои персонажи и инвентарь.','One login for every server. Characters and inventory are separate for each world.')}</p>
  </div>
  <div class="actions">
   <button disabled={busy} onclick={()=>run(cursor)}>{t('Обновить','Refresh')}</button>
   {#if admin && data}<button class="create" disabled={busy} onclick={()=>openForm('player')}><span aria-hidden="true">＋</span>{t('Создать аккаунт','New account')}</button>{/if}
  </div>
 </div>
 {#if error&&!creating}
  <p role="alert">{error===409?t('Данные уже изменились. Проверьте обновлённый список.','Record changed. Check the refreshed list.'):t('Не удалось выполнить запрос. Попробуйте обновить список.','Request failed. Try refreshing the list.')} · {error}</p>
 {/if}
 {#if created||notice}
  <div class="flash" role="status">{created?t('Создан аккаунт','Account created')+' · '+created:notice}
   <button aria-label={t('Закрыть','Close')} onclick={()=>{created='';notice=''}}>{@render icon('close')}</button>
  </div>
 {/if}
 {#if data}
 <div class="workspace">
  <article class="accounts">
   <div class="tools">
    <div class="filters" role="group" aria-label={t('Доступ','Access')}>
     {#each [['',t('Все','All')],['active',t('Активные','Active')],['blocked',t('Заблокированные','Blocked')]] as [key,title]}
      <button aria-pressed={status===key} disabled={busy||!validQuery} onclick={()=>chooseAccess(key)}>{title}</button>
     {/each}
    </div>
    <form role="search" onsubmit={e=>{e.preventDefault();search()}}>
     {@render icon('search')}
     <input type="search" aria-label={t('Поиск по логину','Search by login')} bind:value={query} disabled={busy} maxlength="32" pattern={'[A-Za-z0-9_]*'} placeholder={t('Поиск по логину','Search by login')}/>
     {#if query||applied.q}<button class="reset" type="button" disabled={busy} aria-label={t('Очистить поиск','Clear search')} onclick={()=>{query='';search()}}>{@render icon('close')}</button>{/if}
     <button disabled={busy}>{t('Найти','Search')}</button>
    </form>
   </div>
   {#if pendingSearch&&!busy}
    <p class="note">{validQuery?t('Нажмите Enter для поиска.','Press Enter to search.'):t('Используйте латинские буквы, цифры и знак подчёркивания.','Use Latin letters, digits and underscores.')}</p>
   {/if}
   {#if admin&&data.unavailable?.length}
    <p class="note" role="alert">{t('Не удалось загрузить персонажей','Could not load characters')} · {data.unavailable.map(id=>worlds.get(id)?.name??'#'+id).join(', ')}</p>
   {/if}
   <div class="grid labels"><span>{t('Логин','Login')}</span><span>{t('Доступ','Access')}</span>{#if admin}<span>{t('Действия','Actions')}</span>{/if}</div>
   {#each data.players as player (player.username)}
    <div class="grid player" class:blocked={player.disabled}>
     <div class="name"><span class="seal" aria-hidden="true">{player.username[0].toUpperCase()}</span><strong>{player.username}</strong></div>
     <span class="badge">{player.disabled?t('Заблокирован','Blocked'):t('Активен','Active')}</span>
     {#if admin}
      <div class="actions">
       <button class="access" disabled={busy} onclick={()=>promptAccess(player)}>{player.disabled?t('Разблокировать везде','Unblock everywhere'):t('Блокировать везде','Block everywhere')}</button>
      </div>
      <div class="roster">
       {#each data.characters?.[player.username]??[] as c}
        {@const world=worlds.get(c.server_id)}
        {@const state=presence(c.server_id,c.id)}
        <div class="avatar">
         <span class="server">#{c.server_id} · {world?.name??'—'}</span>
         <strong>{c.name}</strong>
         {#if c.gm}<span class="rank">GM</span>{/if}
         <span class:good={state===t('В игре','In game')}>{state}</span>
         {#if world?.chronicle==='interlude'}
          <button class="gm" disabled={busy} aria-label={t('Права GM','GM access')+' · '+world.name+' · '+c.name} onclick={()=>manage(player.username,c.server_id,c.id)}>{@render icon('shield')}{t('Права GM','GM access')}</button>
         {/if}
        </div>
       {:else}
        {#if !data.unavailable?.length}<span>{t('Нет персонажей ни на одном сервере','No characters on any server')}</span>{/if}
       {/each}
      </div>
     {/if}
    </div>
   {:else}
    <div class="empty">
     {@render icon('users')}
     <h2>{cursor||applied.q||applied.status?t('Нет совпадений','No matches'):t('Аккаунтов пока нет','No accounts yet')}</h2>
     {#if cursor||applied.q||applied.status}<button disabled={busy} onclick={()=>{query='';chooseAccess('')}}>{t('Сбросить фильтры','Clear filters')}</button>{/if}
    </div>
   {/each}
   <footer class="pages">
    <span>{t('На странице','On this page')} · {data.players.length}</span>
    {#if cursor||applied.q||applied.status}<button disabled={busy} onclick={()=>{query='';chooseAccess('')}}>{t('Показать все','Show all')}</button>{/if}
    {#if cursor}<button disabled={busy} onclick={()=>run('')}>{t('В начало','First page')}</button>{/if}
    {#if data.next}<button disabled={busy||pendingSearch} onclick={()=>run(data?.next??'')}>{t('Далее','Next')} →</button>{/if}
   </footer>
  </article>
  <div class="rail">
   <article class="realms">
    <div class="heading">
     <h2>{@render icon('castle')}{t('Серверы','Servers')}</h2>
     {#if admin}<button disabled={busy||stale||!ilPorts.length&&!hfPorts.length} onclick={()=>openForm('server')}>{t('+ Сервер','+ Server')}</button>{/if}
    </div>
   {#each data.servers as s (s.id)}
    <div class="realm"><div><strong>#{s.id} · {s.name}</strong> · {s.chronicle==='hf5'?'High Five 5':'Interlude'}<br/><small>{s.address}:{s.port}</small></div><div class="world-actions">
     <span class="state" class:live={stateLabel(s)==='ONLINE'}>{stateLabel(s)}</span>
     {#if admin && s.chronicle==='interlude' && s.id<=255}
      {#if !s.wanted || s.state==='failed'}
       <button class="launch" disabled={busy||stale||s.state==='stopping'} onclick={()=>control(s,true)}>{s.wanted?t('Запустить сейчас','Start now'):t('Запустить','Start')}</button>
      {/if}
      {#if s.wanted}
       <button disabled={busy||stale} onclick={()=>control(s,false)}>{t('Остановить','Stop')}</button>
      {/if}
      {@const pending=s.control?.status==='saving'||s.control?.status==='queued'||s.control?.status==='unknown'}
      <button disabled={busy||stale||pending||!s.control||!s.wanted||!s.online||s.state!=='online'} onclick={()=>worldAction(s.id,'logout')}>Разлогинить всех</button>
      {#if s.control?.paused}
       <button disabled={busy||stale||pending||!s.control.profile_enabled||!s.wanted||!s.online||s.state!=='online'} onclick={()=>worldAction(s.id,'resume')}>Возобновить ботов</button>
      {/if}
      <button class="bad" disabled={busy||stale||!s.control?.wipe_ready||s.wanted||s.online||s.state!=='offline'} onclick={()=>worldAction(s.id,'wipe')}>Вайп мира</button>
      <small class="control-status" role="status">
       {#if !s.control}Управление сессиями недоступно.
       {:else}
        Профиль ботов {s.control.profile_enabled?'включён':'выключен'}.
        {#if s.control.paused}Боты на паузе. {/if}
        {#if s.control.paused&&!s.control.profile_enabled}Для возобновления включите популяцию в настройках мира. {/if}
        {#if !s.wanted&&s.state==='offline'&&!s.control.wipe_ready}Для вайпа требуется подтверждённая остановка мира и завершение команд. {/if}
        {#if s.control.status==='unknown'}<span class="bad">Сохранение не подтверждено. Проверьте журнал перед дальнейшими действиями.</span>
        {:else if pending}Команда выполняется…
        {:else if s.control.status==='done'&&!(s.control.paused&&s.control.action==='resume')}
         {s.control.action==='logout'?'Отключено сессий — '+s.control.disconnected+'.':'Пауза снята. Действуют настройки ботов.'}
        {:else if s.control.status==='blocked'}<span class="bad">Возобновление отклонено. При обработке команды профиль был выключен.</span>
        {:else if s.control.status==='unavailable'}<span class="bad">Запуск ботов не разрешён в процессе мира. Пауза сохранена.</span>
        {:else if s.control.status==='failed'}<span class="bad">Команда не завершена или сохранение не подтверждено. Проверьте журнал.</span>
        {:else if s.control.status==='expired'}<span class="bad">Нет подтверждения выполнения. Проверьте мир.</span>
        {/if}
       {/if}
      </small>
     {/if}
    </div></div>
   {:else}<p>{t('Каталог пуст','No servers yet')}</p>{/each}

    <details>
     <summary>Interlude · {5-ilPorts.length}/5　 HF5 · {5-hfPorts.length}/5</summary>
     <p>Interlude · TCP 7777–7781<br/>High Five 5 · TCP 7782–7786</p>
     <p>{t('Хроники после создания изменить нельзя. Сервер перезапускается после сбоя до ручной остановки.','The chronicle is permanent. Servers restart after a crash until stopped manually.')}</p>
    </details>
   {#if !ilPorts.length&&!hfPorts.length}
    <p>{t('Все 10 портов заняты.','All 10 ports are assigned.')}</p>
   {/if}
   {#if creating==='server'}
    <dialog use:modal aria-labelledby="server-title" oncancel={e=>{e.preventDefault();closeForm()}}>
    <h2 id="server-title">{t('Новый сервер','New server')}</h2>
    {#if error}<p role="alert">{t('Проверьте ID, название и адрес сервера.','Check ID, name and address.')} · {error}</p>{/if}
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
     <footer><button class="primary" disabled={busy||stale||!ports.length}>{t('Добавить','Add')}</button><button type="button" disabled={busy} onclick={closeForm}>{t('Отмена','Cancel')}</button></footer>
    </form></dialog>
   {/if}

   </article>
   <article class="history">
    <h2>{@render icon('history')}{t('Последние действия','Recent actions')}</h2>
    {#each data.events as event}
     <div class="event" class:bad={event.action==='block'||event.action==='stop'}>
      <div><strong>{event.target}</strong><span>{eventLabel(event.action)}</span></div>
      <time datetime={event.created_at} title={new Date(event.created_at).toLocaleString()}>{new Date(event.created_at).toLocaleString(en?'en-GB':'ru-RU',{day:'2-digit',month:'short',hour:'2-digit',minute:'2-digit'})}</time>
     </div>
    {:else}<p>{t('Действий пока нет','No activity yet')}</p>{/each}
   </article>
  </div>
 </div>
 {#if preview&&admin}
  {@const d=preview}
  <dialog use:modal aria-labelledby="operation-title" oncancel={e=>{e.preventDefault();if(!busy)preview=undefined}}>
   <h2 id="operation-title">{labels[d.action]} · #{d.id} · {d.name}</h2>
   {#if d.action==='wipe'}
    <p class="bad">Будут удалены все персонажи мира, включая ботов ({d.count}), и весь игровой прогресс этого мира. Отменить удаление нельзя.</p>
    <p>Аккаунты и доступы сохранятся. Мир останется остановленным. После успешного вайпа боты останутся на паузе.</p>
    <label>Введите имя мира точно как показано — <strong>{d.name}</strong>
     <input bind:value={typed} autocomplete="off" spellcheck="false" disabled={busy}/>
    </label>
   {:else if d.action==='logout'}
    <p>Игроки будут отключены с сохранением прогресса. Старые билеты входа в этот мир перестанут действовать. Игроки смогут войти снова.</p>
    <p>Боты будут приостановлены до отдельного возобновления. Настройки сохранятся.</p>
   {:else}
    <p>После вайпа обычные боты получат новых стартовых персонажей без прежнего прогресса. Пять тестовых персонажей QA запускаются только вручную.</p>
    <p>Снять паузу в этом мире? Боты будут запускаться согласно настройкам. Отключённые останутся выключенными.</p>
   {/if}
   <small>Подтверждение действует 90 секунд.</small>
   <footer>
    <button disabled={busy} onclick={()=>preview=undefined}>Отмена</button>
    <button class:bad={d.action==='wipe'} disabled={busy||stale||d.action==='wipe'&&typed!==d.name} onclick={()=>worldAction(d.id,d.action,d)}>{busy?'Ожидание…':labels[d.action]}</button>
   </footer>
  </dialog>
 {:else if creating==='player'&&admin}
  <dialog use:modal aria-labelledby="new-title" oncancel={e=>{e.preventDefault();closeForm()}}>
   <div class="heading">
    <h2 id="new-title">{@render icon('users')}{t('Новый аккаунт','New account')}</h2>
    <button class="quiet" aria-label={t('Закрыть','Close')} disabled={busy} onclick={closeForm}>{@render icon('close')}</button>
   </div>
   <p>{t('Игрок сможет войти на любой доступный сервер.','The player can sign in to any available server.')}</p>
   <form novalidate onsubmit={createPlayer} oninput={()=>{error=0;invalid=''}}>
    <label for="account-user">{t('Логин','Login')}</label>
    <input id="account-user" name="username" bind:value={username} required disabled={busy} aria-invalid={invalid==='username'&&!validName} aria-describedby="login-note" autocomplete="off" autocapitalize="none" spellcheck="false"/>
    <p id="login-note" class:bad={invalid==='username'&&!validName} class:good={validName}>{t('3–14 символов · латинские буквы, цифры и _','3–14 characters · Latin letters, digits and _')}</p>
    <label for="account-password">{t('Игровой пароль','Game password')}</label>
    <div class="secret">
     <input id="account-password" name="password" type={reveal?'text':'password'} bind:value={password} required disabled={busy} aria-invalid={invalid==='password'&&!validPassword} aria-describedby="password-note" autocomplete="new-password" spellcheck="false" autocapitalize="none"/>
     <button type="button" disabled={busy} aria-pressed={reveal} onclick={()=>reveal=!reveal}>{reveal?t('Скрыть','Hide'):t('Показать','Show')}</button>
    </div>
    <p id="password-note" class:bad={invalid==='password'&&!validPassword} class:good={validPassword}>{t('8–16 символов · латинские буквы, цифры и знаки без пробелов. Используйте отдельный пароль для игры.','8–16 printable ASCII characters without spaces. Use a separate game password.')}</p>
     {#if invalid==='username'&&!validName}
      <p role="alert">{t('Проверьте длину и символы логина.','Check login length and characters.')}</p>
     {:else if invalid==='password'&&!validPassword}
      <p role="alert">{t('Пароль не соответствует требованиям.','Password does not meet the requirements.')}</p>
     {:else if error}
      <p role="alert">
       {error===409?t('Этот логин уже занят.','Login already taken.'):
        error===401||error===403?t('Войдите снова с правами администратора.','Sign in again as an administrator.'):
        error===429?t('Слишком много запросов. Повторите позже.','Too many requests. Try again later.'):
        error===400?t('Сервер отклонил логин или пароль.','Server rejected the login or password.'):
        t('Не удалось подтвердить создание. Проверьте список аккаунтов.','Could not confirm creation. Check the account list.')} · {error}
      </p>
     {/if}

    <footer><button type="button" disabled={busy} onclick={closeForm}>{t('Отмена','Cancel')}</button><button class="create" disabled={busy}>{busy?t('Создание…','Creating…'):t('Создать','Create')}</button></footer>
   </form>
  </dialog>
 {:else if creating==='access'&&selected&&admin}
  {@const person=selected}
  <dialog use:modal aria-labelledby="access-title" oncancel={e=>{e.preventDefault();closeForm()}}>
   <h2 id="access-title">{@render icon('shield')}{person.disabled?t('Разблокировать аккаунт?','Unblock account?'):t('Заблокировать аккаунт?','Block account?')}</h2>
   <p><strong>{person.username}</strong> · {person.disabled?t('Игрок снова сможет входить на серверы.','The player can sign in again.'):t('Вход будет закрыт на всех серверах. Персонажи и вещи сохранятся.','Access will be blocked on all servers. Characters and items will be kept.')}</p>
   {#if error}<p role="alert">{t('Не удалось изменить доступ. Обновите список.','Access update failed. Refresh the list.')} · {error}</p>{/if}
   <footer><button disabled={busy} onclick={closeForm}>{t('Отмена','Cancel')}</button><button class:danger={!person.disabled} class:create={person.disabled} disabled={busy} onclick={()=>run(cursor,'block',{...person,disabled:!person.disabled})}>{person.disabled?t('Разблокировать','Unblock'):t('Заблокировать','Block')}</button></footer>
  </dialog>
 {/if}
{:else if busy}<p role="status">{t('Загружаем аккаунты…','Loading accounts…')}</p>{/if}
</div>
<style>
 /* Palette and button treatment based on L2Solo C4 launcher/renderer/styles.css. */
 .directory{
  --paper:#101c1e;--soft:#132223;--rim:#bdb28732;--wash:#22342c;--brass:#d8b96d;
  --panel:radial-gradient(ellipse at 94% 10%,#a98b3f22,transparent 65%),linear-gradient(125deg,#172925,#12211d 60%,#1c281f);
  max-width:1300px;margin:auto;font-size:13px;line-height:1.5
 }
 :global([data-theme=light]) .directory{
  --paper:#fffefa;--soft:#f4f5ee;--rim:#d2d9cc;--wash:#f4eddc;--brass:#896421;
  --panel:linear-gradient(120deg,#fffefa,#eef1e6)
 }
 svg{width:17px;height:17px;flex-shrink:0;color:var(--brass)}
 h1,h2,p{margin:0}
 h1{font-size:25px;letter-spacing:-.04em;font-weight:620}
 h2{display:flex;align-items:center;gap:9px;font-size:15px;font-weight:610}
 p{font-size:12px;margin:9px 0;line-height:1.55}
 .heading,.actions,.tools,.filters,.name,.flash,.world-actions,.event,form[role=search]{display:flex;align-items:center;gap:10px}
 .heading,.tools,.event,.flash{justify-content:space-between}
 .heading,.actions,.tools,.world-actions{flex-wrap:wrap}
 .directory>.heading{margin:4px 0 22px}
 .heading p{margin:6px 0 0}
 .workspace{display:grid;grid-template-columns:minmax(0,1fr) clamp(315px,30%,380px);gap:20px;align-items:start}
 .rail{display:grid;gap:16px;min-width:0}
 article,dialog{border:1px solid var(--rim);border-radius:11px;background:var(--paper);box-shadow:none;padding:18px 20px}
 button{display:inline-flex;align-items:center;justify-content:center;gap:6px;min-height:34px;padding:6px 12px;border-radius:6px;color:var(--text);background:var(--paper);border:1px solid var(--rim);font-weight:500;white-space:nowrap;transition:background .16s,border-color .16s}
 button:hover:enabled,button[aria-pressed=true]{color:var(--brass);background:var(--wash);border-color:color-mix(in srgb,var(--brass) 50%,transparent)}
 button.create{background:linear-gradient(120deg,#dfc88c,#b49b60);border-color:#b49b60;color:#22291c;font-weight:650;padding:7px 17px;box-shadow:0 3px 12px #b49b601c}
 .create span{font-size:16px;line-height:1}
 button.create:hover:enabled{background:linear-gradient(120deg,#eddaa8,#c5af78);color:#22291c}
 .directory>.heading button{min-height:39px}
 .accounts{padding:0;overflow:hidden}
 .tools{padding:16px;gap:12px}
 .filters{gap:2px;max-width:100%;flex-wrap:wrap}
 .filters button,.quiet,.gm,.reset,.flash button{background:transparent;border-color:transparent;color:var(--muted);padding:6px 9px}
 .filters button[aria-pressed=true]{color:var(--brass);background:var(--wash);font-weight:620;border-color:color-mix(in srgb,var(--brass) 23%,transparent)}
 form[role=search]{flex:1;min-width:min(100%,215px);max-width:370px;padding-left:10px;gap:4px;border-radius:7px}
 form[role=search] input{min-width:0;flex:1;background:transparent;border:0;margin:0;padding:8px 4px;color:var(--text)}
 form[role=search] button{border-width:0 0 0 1px;border-radius:0 6px 6px 0;background:var(--soft);color:var(--brass)}
 form[role=search] .reset{border:none;background:none;padding:4px}
 input[type=search]::-webkit-search-cancel-button{display:none}
 .grid{display:grid;grid-template-columns:minmax(130px,1fr) minmax(124px,.75fr) minmax(216px,auto);align-items:center;gap:10px;padding:13px 20px;border-top:1px solid var(--line-soft)}
 .roster{grid-column:1/-1;display:grid;gap:6px;color:var(--muted);font-size:12px}
 .avatar{display:flex;gap:8px 14px;align-items:center;flex-wrap:wrap;border-radius:8px;padding:7px 10px;background:var(--soft);overflow-wrap:anywhere}
 .avatar strong{color:var(--text)}
 .server,.rank{color:var(--brass);font-weight:600}
 .avatar button{margin-left:auto}
 .grid .actions{justify-content:flex-end;gap:5px}
 .labels,.pages{padding:11px 20px;color:var(--muted);font-size:11px;background:var(--soft)}
 .labels{letter-spacing:.065em;text-transform:uppercase;font-size:10px;font-weight:600}
 .labels span:nth-child(3){text-align:right}
 .player:hover{background:color-mix(in srgb,var(--soft) 60%,transparent)}
 .name,.event div,.realm{min-width:0;overflow-wrap:anywhere}
 .name strong{font-weight:600;font-size:14px}
 .seal{display:grid;place-items:center;flex:0 0 34px;height:36px;color:var(--brass);background:var(--wash);font:600 17px Georgia,serif;clip-path:polygon(50% 0,97% 16%,90% 74%,50% 100%,10% 74%,3% 16%)}
 .blocked .seal{background:var(--soft);color:var(--muted)}
 .badge,.state{font-size:11px;color:var(--green);display:inline-flex;align-items:center;gap:7px}
 .badge:before,.state:before,.event:before{content:'';flex:none;width:6px;height:6px;border-radius:50%;background:currentColor}
 .blocked .badge,.bad,.access{color:var(--red)}
 .blocked .access,.good,.launch{color:var(--green)}
 .access{min-width:124px}
 button.danger,.player:not(.blocked) button.access:hover:enabled{color:var(--red);background:color-mix(in srgb,var(--red) 12%,var(--paper));border-color:var(--red)}
 .pages{border-top:1px solid var(--line-soft)}
 .pages span{margin-right:auto}
 .pages button{min-height:28px;padding:3px 8px}
 .empty{text-align:center;padding:44px 12px}
 .empty svg{width:28px;height:28px}
 .empty h2{justify-content:center;margin:10px 0}
 .realms{background:var(--panel)}
 .realm{padding:15px 0;border-bottom:1px solid var(--rim)}
 .realm strong{font-size:14px;margin-right:3px}
 .realm small{font:12px ui-monospace,monospace;text-transform:none;color:var(--muted);letter-spacing:0}
 .state{color:var(--muted);margin-right:auto}
 .state.live{color:var(--green)}
 .control-status{flex-basis:100%}
 .world-actions{margin-top:8px}
 .world-actions button,.realms .heading button{min-height:29px;font-size:11px;padding:5px 9px}
 .realms details{margin-top:13px}
 summary{font-size:12px}
 .history h2{margin-bottom:8px}
 .event{padding:10px 0;color:var(--green)}
 .event+.event{border-top:1px solid var(--line-soft)}
 .event.bad{color:var(--red)}
 .event div{flex:1}
 .event strong,.event span{display:block;font-size:12px;color:var(--text)}
 .event span,time{color:var(--muted);font-size:11px}
 time{font-variant-numeric:tabular-nums;max-width:88px;text-align:right}
 .note,.flash{margin:0 16px 14px}
 .flash{margin-inline:0;padding:6px 12px;border:1px solid var(--line);border-radius:8px;background:var(--paper)}
 dialog{width:min(440px,92vw);max-height:90dvh;color:var(--text);padding:24px;box-shadow:0 25px 100px #0005}
 dialog::backdrop{background:#07131288;backdrop-filter:blur(4px)}
 dialog h2{font-size:19px}
 dialog h2 svg{width:22px;height:22px}
 .directory dialog form{border:0;margin:20px 0 0}
 .directory dialog form label{display:block;font-weight:560;color:var(--text);margin:14px 0 0}
 dialog input,dialog select{width:100%;padding:11px 12px;background:var(--bg);font-size:14px;margin:7px 0 0}
 dialog input[aria-invalid=true]{border-color:var(--red)}
 dialog footer{margin-top:22px;padding-top:16px;border-top:1px solid var(--rim);justify-content:flex-end}
 .secret{position:relative}
 .secret input{padding-right:98px}
 .secret button{position:absolute;right:5px;bottom:4px;min-height:32px;border:0;background:transparent;color:var(--brass)}
 @media(max-width:1180px){.workspace{grid-template-columns:1fr}.rail{grid-template-columns:repeat(2,minmax(0,1fr));align-items:start}.history{grid-column:2;grid-row:1 / span 2}}
 @media(max-width:720px){
  .workspace,.rail{grid-template-columns:minmax(0,1fr)}.history{grid-area:auto}
  .directory>.heading{margin-bottom:14px}.tools{padding:12px}
  form[role=search]{max-width:none;flex-basis:100%}
  .filters button{font-size:11px;padding:6px 7px}
  .labels{display:none}.grid.player{grid-template-columns:minmax(0,1fr) auto;padding:14px}
  .grid .actions{grid-column:1/-1;justify-content:space-between}
  .seal{flex-basis:28px;height:30px}
  .access{min-width:0}.pages{padding:12px}.pages span{width:100%}
  dialog{padding:18px}
 }
</style>
