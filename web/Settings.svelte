<script lang="ts">
 import {onMount} from 'svelte'
 let {en,bots=false,edited=$bindable(false)}:{en:boolean,bots?:boolean,edited:boolean}=$props()
 type Values=Record<string,string>
 type Field={tab:string,id:string,type:string,label?:string,group:string,ru?:string,description?:string,options?:string[],featured:boolean,value:string}
 type Server={id:number,name:string,chronicle:string,port:number}
 type Profile={server_id:number,postgres:{database:string,version:string,canUpdate:boolean},revision:number,values:Values,hasKey:boolean,vault:boolean,endpoints:string[],fields:Field[]}
 const t=(ru:string,eng:string)=>en?eng:ru
 const names:Values={Quick:'Быстрая настройка',General:'Награды за монстров',Enchant:'Заточка',BotPopulation:'Население ботов',ClanSimulation:'Симуляция кланов',ClanWars:'Войны кланов',Sieges:'Осады замков',SeasonalEvents:'Сезонные события',AI:'ИИ и модели',GameServer:'Игровой сервер',AuthServer:'Сервер входа',WorldObserver:'Обзор мира'}
 const labels:Values={npcModel:"Модель NPC",completionLimitParam:'Параметр лимита токенов',enabled:'Включено',maxLevel:'Максимальный уровень',progressionPreset:'Пресет прогрессии',expRate:'Множитель опыта',spRate:'Множитель SP',adenaRate:'Множитель адены',dropChanceRate:'Шанс выпадения',spoilRate:'Спойл',maxPlayingPopulation:'Максимум активных ботов',starterBotsPerRace:'Стартовых ботов на расу',pvpAggression:'Агрессия в PvP',speechLanguage:'Язык общения',knowledgeErrorsEnabled:'Ошибки в знаниях',apiUrl:'Адрес провайдера',model:'Модель диалогов',partyRouterModel:'Модель группы',temperature:'Температура',reasoningEffort:'Глубина рассуждений',strictSchema:'Строгая схема ответа',maxConcurrentRequests:'Одновременных запросов',requestsPerMinute:'Запросов в минуту',maxTokens:'Лимит токенов',timeoutMs:'Тайм-аут, мс',intervalDays:'Интервал осад, ч',registrationLeadMinutes:'До конца регистрации, ч',durationMinutes:'Длительность осады, мин',hostname:'Адрес',port:'Порт',autoCreate:'Автоматическая регистрация',activationRadius:'Радиус активации'}
 const groups:Values={
  "Progression": "Прогрессия",
  "Experience & skills": "Опыт и навыки",
  "Economy & drops": "Экономика и добыча",
  "Character rules & display": "Правила персонажей",
  "Weapons": "Оружие",
  "Armour": "Броня",
  "Jewellery": "Украшения",
  "Safe enchant levels": "Безопасная заточка",
  "Population & seeding": "Создание ботов",
  "Behavior & travel": "Поведение",
  "Social scenes": "Социальные сцены",
  "Logging": "Журнал",
  "Advanced": "Дополнительно",
  "Clans & recruitment": "Набор в кланы",
  "Treasury & contributions": "Казна и взносы",
  "Warehouse & market": "Склад и рынок",
  "Strategy & goals": "Стратегия и цели",
  "Equipment planning": "Экипировка",
  "Processing budgets": "Лимиты обработки",
  "Diplomacy": "Дипломатия",
  "Parties & campaigns": "Группы и походы",
  "Loss response": "Реакция на потери",
  "Participation": "Участие",
  "Schedule": "Расписание",
  "Christmas": "Рождество",
  "Provider connection": "Подключение",
  "Models": "Модели",
  "Clan AI features": "ИИ кланов",
  "Model responses": "Ответы модели",
  "Request limits": "Лимиты запросов",
  "Network": "Сеть",
  "Player storage": "Хранилище",
  "Accounts": "Аккаунты",
  "Connection": "Подключение",

}
 Object.assign(labels,{
  "epicDropChanceRate": "Шанс эпической добычи",
  "newbieRewardPolicy": "Награды новичков",
  "pkDeathDropChance": "Шанс потери предметов при смерти PK",
  "showMonsterLevel": "Показывать уровень монстров",
  "weaponChance": "Обычный свиток, %",
  "blessedWeaponChance": "Благословенный свиток, %",
  "maxWeapon": "Предел заточки",
  "armorChance": "Обычный свиток, %",
  "blessedArmorChance": "Благословенный свиток, %",
  "maxArmor": "Предел заточки",
  "accessoryChance": "Обычный свиток, %",
  "blessedAccessoryChance": "Благословенный свиток, %",
  "maxAccessory": "Предел заточки",
  "safeMax": "Безопасный уровень",
  "safeMaxFull": "Цельная броня",
  "generatedColdBatchSize": "Размер пакета создания",
  "generatedColdSeedDelayMs": "Задержка создания, мс",
  "ambientScenesEnabled": "Фоновые сцены",
  "ambientSceneCooldownMs": "Перерыв между сценами, мс",
  "ambientPairCooldownMs": "Перерыв для пары, мс",
  "ambientSceneTtlMs": "Время жизни сцены, мс",
  "devLogPlayerChat": "Журнал чата игроков",
  "backgroundResolverEnabled": "Фоновая симуляция",
  "backgroundPartyEnabled": "Фоновые группы",
  "opportunisticRaidsEnabled": "Случайные рейды",
  "maxActivationsPerScan": "Активаций за проход",
  "maxBotClans": "Лимит кланов ботов",
  "founderMinLevel": "Минимальный уровень основателя",
  "founderTopShare": "Доля кандидатов в основатели",
  "founderQuorum": "Кворум",
  "founderMinPartyHistory": "Совместная история группы",
  "existingClanSuitabilityThreshold": "Порог совместимости клана",
  "levelOneAdenaBase": "Стоимость 1-го уровня в аденах",
  "levelTwoAdenaBase": "Стоимость 2-го уровня в аденах",
  "adenaRateExponent": "Степень рейта адены",
  "personalAdenaReserveMultiplier": "Множитель личного резерва",
  "contributionMaxFraction": "Максимальная доля взноса",
  "warehouseDepositBatchSize": "Размер пакета для склада",
  "bloodMarkMaxPrice": "Предельная цена Blood Mark",
  "strategicManagementEnabled": "Стратегическое управление",
  "catastrophicFailureThreshold": "Порог неудач",
  "strategyMinHoldMs": "Минимальное время стратегии, мс",
  "strategyStallMs": "Порог застоя стратегии, мс",
  "goalReviewMs": "Пересмотр целей, мс",
  "equipmentReviewMs": "Проверка снаряжения, мс",
  "equipmentPartyStallMs": "Ожидание группы, мс",
  "equipmentHardStallMs": "Предел ожидания, мс",
  "equipmentMaxExpectedKills": "Максимум ожидаемых убийств",
  "resolveIntervalMs": "Интервал обработки, мс",
  "resolveBatchSize": "Размер пакета",
  "resolveBudgetMs": "Время обработки, мс",
  "actionPlayerBudgetMs": "Время действий при игроках, мс",
  "founderResolveBudgetMs": "Подбор основателей, мс",
  "founderPlayerBudgetMs": "Подбор при игроках, мс",
  "hostilityThreshold": "Порог враждебности",
  "minHarmEpisodes": "Минимум конфликтов",
  "quietWithdrawMs": "Выход из войны при затишье, мс",
  "redeclareCooldownMs": "Повторное объявление, мс",
  "minMembers": "Минимум участников",
  "maxMembers": "Максимум участников",
  "maxActiveOperations": "Лимит операций",
  "operationMs": "Длительность операции, мс",
  "operationCooldownMs": "Перерыв между операциями, мс",
  "lossWindowMs": "Период учёта потерь, мс",
  "counterattackCooldownMs": "Перерыв между контратаками, мс",
  "botSieges": "Автономные осады ботов",
  "christmasDecorations": "Рождественский декор",
  "christmasEvent": "Рождественское событие",
  "llmGoalManagementEnabled": "Выбор целей через ИИ",
  "llmTitleManagementEnabled": "Титулы через ИИ",
  "localCrestGenerationEnabled": "Локальная генерация гербов",
  "providerOrder": "Приоритет провайдеров",
  "providerSort": "Сортировка провайдеров",
  "allowFallbacks": "Резервные провайдеры",
  "requireParameters": "Требовать все параметры",
  "advertisedHostname": "Публичный адрес",
  "playerWarehouseSlots": "Ячейки склада"
})
 const words=(s:string)=>s.replace(/([a-z])([A-Z])/g,'$1 $2').replace(/^./,x=>x.toUpperCase())
 const title=(f:Field)=>{if(f.id==='AI.enabled')return t('Ответы ботов в чате','Bot chat replies');if(f.id==='BotPopulation.enabled')return t('Включить ботов','Enable bots');const k=f.id.split('.')[1];return (!en&&labels[k])||f.label||words(k)}
 const active=new Set(['AI.enabled','General.expRate','General.spRate','General.adenaRate','General.dropChanceRate','AI.apiUrl','AI.model','AI.partyRouterModel','AI.npcModel','AI.temperature','AI.reasoningEffort','AI.strictSchema','AI.maxConcurrentRequests','AI.timeoutMs','AI.requestsPerMinute','AI.maxTokens'])
 const options:Values={off:'Отключено',low:'Низкая',medium:'Средняя',high:'Высокая'}
 const speechLanguages:Values={ru:'Русский',en:'English',pt:'Português',fr:'Français',es:'Español'}
 const optionLabel=(f:Field,opt:string)=>f.id==='BotPopulation.speechLanguage'?(speechLanguages[opt]||opt):((!en&&options[opt])||opt||'—')
 const category=(id:string)=>id==='Controls'?t('Управление','Controls'):id==='Profile'?t('Профиль L2Solo','L2Solo profile'):en?(id==='Quick'?'Quick setup':words(id)):names[id]
 let p=$state<Profile>(),v=$state<Values>({}),tab=$state(''),search=$state(''),key=$state(''),clear=$state(false),busy=$state(false),error=$state(''),notice=$state(''),bad=$state('')
 let changed=$derived(p?Object.keys(v).filter(k=>p!.values[k]!==v[k]).length+Number(!!key||clear):0)
 $effect(()=>{edited=changed>0})
 const botHelp=(f:Field)=>{
  const help:Values={
   starterBotsPerRace:t('Число стартовых персонажей на расу в волне. Используются только подготовленные локальные персонажи.','Starters per race in a wave. Only provisioned local characters are eligible.'),
   generatedColdBatchSize:t('Размер партии. Как в C4, недостающая волна набирается целиком, даже если она больше партии.','Batch size. C4 fills a full missing cohort even when it exceeds this value.'),
   generatedColdSeedDelayMs:t('Интервал набора стартового резерва в мс, минимум 1000.','Starter reserve interval in ms, minimum 1000.'),
   pvpAggression:t('От 0 до 1. В разрешённом сервером поединке влияет на отступление при низком здоровье.','From 0 to 1. Controls low-health retreat in server-authorized matches.'),
   knowledgeErrorsEnabled:t('Личные оценки доходности целей и обучение после побед. Нужны данные об опыте для всего грейда.','Personal reward estimates and learning after kills. Requires XP data for the full grade.'),
   speechLanguage:t('Язык фоновых разговоров. Ответы ИИ на вопросы игроков остаются на русском.','Language for ambient conversations. AI replies to players remain in Russian.'),
   ambientScenesEnabled:t('Боты обмениваются короткими репликами в общем чате рядом с игроками. Подключение ИИ не требуется.','Bots exchange short lines in local chat near players. No AI connection is required.'),
   devLogPlayerChat:t('Диагностика обращений к ботам. Только канал и число слов, без текста.','Debug addressed chat by channel and word count only.'),
   backgroundResolverEnabled:t('Разрешить набор охотников без игроков рядом.','Allow autonomous recruitment without observers in the world.'),
   backgroundPartyEnabled:t('Разрешить сбор новых групп и поиск замены из резерва.','Enable new groups and replacements from the reserve.'),
   opportunisticRaidsEnabled:t('Предварительный подбор девяти кандидатов на рейд. Выход на босса пока недоступен.','Shortlist nine raid candidates. Boss pulls are unavailable.'),
   ambientSceneCooldownMs:t('Перерыв между разговорами одного бота в мс. С учётом правил общения минимум 90 000.','Conversation cooldown per bot in ms, effective minimum 90,000.'),
   ambientPairCooldownMs:t('Перерыв для пары в мс, минимум 30 000. Действует также личный перерыв.','Pair cooldown in ms, minimum 30,000. Personal cooldown also applies.'),
   ambientSceneTtlMs:t('Срок жизни диалога в мс, минимум 2500.','Conversation lifetime in ms, minimum 2500.')
  }
  return help[f.id.split('.')[1]]??(en?f.description:f.ru)
 }
 const liveKeys=['BotPopulation.enabled','BotPopulation.maxPlayingPopulation']
 const visible=(f:Field)=>bots?f.tab==='BotPopulation':active.has(f.id)
 const section=(f:Field)=>bots?(liveKeys.includes(f.id)?'Controls':'Profile'):f.tab
 type Runtime={world:number,revision:number,state:string,active:number,trio?:boolean,population?:boolean}
 let runtime=$state<Runtime[]>([]),offline=$state(false),loaded=$state(false)
 async function poll(){
  try{
   const r=await fetch('/api/bots/runtime',{cache:'no-store',signal:controller.signal})
   if(!r.ok)throw Error()
   runtime=await r.json();offline=false
  }catch{offline=true}finally{loaded=true}
 }
 let rows=$derived((p?.fields??[]).filter(visible).filter(f=>search.trim()?[f.id,f.id===endpoint?"API key ключ":"",title(f),category(f.tab),f.ru,f.description,f.group,groups[f.group]].join(' ').toLowerCase().includes(search.trim().toLowerCase()):tab===section(f)))
 const profiles=['lineage2-user:latest','lineage2-user:fast','lineage2-npc:latest']
 const modelKeys=['AI.model','AI.partyRouterModel','AI.npcModel']
 const endpoint='AI.apiUrl'
 const controller=new AbortController()
 onMount(()=>{
 tab=bots?'Controls':'General'
 void load()
 let timer:number
 async function update(){await poll();if(!controller.signal.aborted)timer=window.setTimeout(update,2000)}
 if(bots)void update()
 return ()=>{controller.abort();clearTimeout(timer)}
 })
 function reset(){results={};v={...p?.values};key='';clear=false;error='';notice='';bad=''}
 let servers=$state<Server[]>([])
 let selected=$state(0)
 const population=$derived(runtime.some(w=>w.world===selected&&w.population))
 const trio=$derived(runtime.some(w=>w.world===selected&&w.trio))
 const target=(id:number)=>'?server_id='+id
 let pending=$state<Server>()
 function requestLoad(id:number){
  if(busy)return
  if(changed){
   pending=servers.find(s=>s.id===id)
   return
  }
  void load(id)
 }
 function switchWorld(el:HTMLSelectElement){
  const next=Number(el.value)
  el.value=String(selected)
  if(next!==selected)requestLoad(next)
 }
 async function load(id=selected){
  if(busy)return
  busy=true
  pending=undefined
  if(id!==selected)search=''
  selected=id
  p=undefined
  reset()
  try{
   const opts={cache:'no-store' as const,signal:controller.signal}
   const list=await fetch('/api/directory/servers',opts)
   if(!list.ok)throw Error()
   servers=await list.json()
   const world=servers.find(s=>s.chronicle==='interlude'&&(!id||s.id===id))
   selected=world?.id??0
   if(!world){
    error=id?t('Сервер недоступен. Выберите другой.','Server unavailable. Select another.'):t('Сначала создайте сервер Interlude.','Create an Interlude server first.')
    return
   }
   const r=await fetch('/api/bots'+target(world.id),opts)
   if(!r.ok)throw Error()
   const data:Profile=await r.json()
   if(data.server_id!==world.id||!data.postgres||data.fields.some(f=>visible(f)&&(!f.ru||!groups[f.group]||!labels[f.id.split('.')[1]])))throw Error()
   p=data
   reset()
  }catch{error=t('Не удалось получить настройки. Повторите загрузку.','Cannot load settings. Please retry.')}
  finally{busy=false;checking=''}
 }
 function set(k:string,s:string){results={};v[k]=s;error='';notice='';bad='';if(k===endpoint){key='';clear=false}}
 function local(){
  set(endpoint,'http://127.0.0.1:11435/v1/chat/completions')
  modelKeys.forEach((k,i)=>set(k,profiles[i]))
  set('AI.reasoningEffort','off')
  set('AI.completionLimitParam','max_tokens')
  set('AI.maxConcurrentRequests','1')
  tab='AI';search=''
 }
 let checking=$state('')
 let results=$state<Values>({})
 async function apply(test=false,party=false,npc=false){
 if(!p||busy||p.server_id!==selected)return
 busy=true;notice='';error='';bad=''
 const role=npc?modelKeys[2]:party?modelKeys[1]:modelKeys[0]
 if(test){checking=role;delete results[role]}
 try{
 const r=await fetch((test?'/api/bots/test':'/api/bots')+target(p.server_id),{method:test?'POST':'PUT',headers:{'Content-Type':'application/json'},signal:controller.signal,body:JSON.stringify({server_id:p.server_id,revision:p.revision,values:v,key,clear,party,npc})})
 if(r.status===400){bad=(await r.json()).field;const field=p.fields.find(f=>f.id===bad);if(field&&visible(field))tab=section(field);search='';error=t('Проверьте значение','Check value')+' · '+(p.fields.find(f=>f.id===bad)?title(p.fields.find(f=>f.id===bad)!):bad);return}
 if(!r.ok){error=({409:t('Профиль изменён другим администратором. Перезагрузите его.','Profile changed. Reload it.'),429:t('Лимит запросов. Повторите позже.','Rate limit. Retry later.'),502:t('Модель не подтвердила JSON. Проверьте адрес, ключ, модель и тайм-аут.','No valid JSON response. Check model, endpoint, key and timeout.')} as Record<number,string>)[r.status]??t('Ошибка запроса','Request failed')+' · '+r.status;return}
 const a=await r.json()
 if(test){results[role]=(v[role]||v['AI.model'])+' · '+a.ms+' '+t('мс','ms')+' · '+a.tokens+' '+t('токенов','tokens');notice=t('Ответ получен','Response received')+' · '+results[role]}
 else{p={...p,revision:a.revision,hasKey:a.hasKey,values:{...v}};reset();notice=t('Профиль сохранён','Saved')+' · #'+a.revision}
 }catch{error=t('Ошибка соединения','Connection failed')}finally{busy=false;checking=''}
 }
</script>
<svelte:window onbeforeunload={e=>{if(changed){e.preventDefault();e.returnValue=true}}}/>
<div class="bar">
 <h1>{bots?t('Управление ботами','Bot management'):t('Настройки сервера','Server settings')}</h1>
 <div class="server">
  <label for="settings-server">{t('Игровой сервер','Game server')}</label>
  <select id="settings-server" disabled={busy||!!pending||!servers.length} value={selected} onchange={e=>switchWorld(e.currentTarget)}>
   {#if !selected}<option value={0} disabled>{t('Выберите сервер','Select a server')}</option>{/if}
   {#each servers as s (s.id)}
    <option value={s.id} disabled={s.chronicle!=='interlude'}>#{s.id} · {s.name} · {s.chronicle==='interlude'?'Interlude':t('HF5 (только хранилище)','HF5 (storage only)')} · {s.port}</option>
   {/each}
  </select>
 </div>
 <button disabled={busy||!!pending} onclick={()=>requestLoad(selected)}>{t('Обновить','Reload')}</button>
 <button class="primary" disabled={!p?.revision||!p.postgres.canUpdate||!changed||busy||!!pending} onclick={()=>apply()}>{busy?'…':t('Сохранить','Save')}{changed?' · '+changed:''}</button>
 {#if pending}
  <div class="discard">
   <span role="alert">{pending.id===selected?t('Сбросить правки и обновить настройки?','Discard changes and reload?'):t('Сбросить правки и перейти на','Discard changes and switch to')+' #'+pending.id+' · '+pending.name+'?'}</span>
   <button onclick={()=>pending=undefined}>{t('Остаться','Stay')}</button>
   <button onclick={()=>pending&&load(pending.id)}>{t('Сбросить правки','Discard changes')}</button>
  </div>
 {/if}
</div>
{#if error}<p role="alert">{error}</p>{/if}
{#if notice}<p role="status">{notice}</p>{/if}
{#if p}
<div class="layout">
 <aside>
  <input type="search" placeholder={t('Найти настройку…','Find a setting…')} bind:value={search}/>
  {#each (bots?['Controls','Profile']:['AI','General']) as id}
   <button class:active={!search&&tab===id} onclick={()=>{search='';tab=id}}>{category(id)}</button>
  {/each}
  <section class="storage">
   <strong>PostgreSQL · {p.postgres.version}</strong>
   <em>{t('База','Database')} · {p.postgres.database}</em>
   <em>{p.postgres.canUpdate?t('Запись настроек доступна','Settings writable'):t('Только чтение','Read only')}</em>
   <em>{t('Версия настроек','Revision')} · {p.revision}</em>
  </section>
 </aside>
 <fieldset disabled={busy||!!pending}>
 {#if bots}
 <article class="checks">
 <header><strong>{t('Игровые сессии','Game sessions')}</strong><small>{t('Профиль','Profile')} #{p.revision}</small></header>
 {#if offline}<p role="alert">{t('Статус мира недоступен','World status unavailable')}</p>
 {:else if !loaded}<p>…</p>
 {:else if !runtime.some(world=>world.world===selected)}<p>{t('Нет связи с управляемым миром. Можно сохранить профиль. Запуск требует подключения мира.','No managed world connected. You can save the profile. Starting bots requires a connected world.')}</p>
 {:else}
 {#each runtime.filter(item=>item.world===selected) as world (world.world)}
 <div class="role">
 <span>{t('Мир','World')} #{world.world}
 <em>{world.state==='running'?t('В игре','In game'):world.state==='off'?t('Остановлены','Stopped'):t('Ожидание подходящих персонажей','Waiting for compatible characters')}</em></span>
 <strong>{world.active} / {world.population?(p.values['BotPopulation.enabled']==='true'?p.values['BotPopulation.maxPlayingPopulation']:0):world.trio?3:12}</strong>
 <small>{world.revision===p.revision?'#'+world.revision:world.revision<p.revision?t('Применяется…','Applying…'):t('Обновите профиль','Reload profile')}</small>
 </div>
 {/each}
 {/if}
 </article>
 {#if population}
 <p class="hint">{t('Сохраните количество, чтобы изменить его без перезапуска. Ноль останавливает ботов. Первые трое охотятся у Седрика, с восьми заняты все шесть стартовых зон, с 18 в каждой есть группа. Для приглашения напишите в обычный чат «{leader}, пати» или подставьте имя другого лидера.','Save to resize without restarting. Zero stops all bots. The first three hunt near Cedric. Eight cover all six starting areas and 18 form six parties. In general chat, type “{leader}, пати” or use another leader’s name.').replace('{leader}',selected===2?'BrynOak1':'AldenVale')}</p>
 {:else if trio}
 <p class="hint">{t('Остров Говорящих. Для запуска включите ботов и укажите лимит 3. Любой другой лимит останавливает группу. Остальные настройки профиля доступны только на локальном стенде.','Talking Island. Enable bots and set the limit to 3 to start. Any other limit stops the party. Other profile settings apply only in the local sandbox.')}</p>
 {:else}
 {#if tab==='Controls'||search.trim()}
 <p class="hint">{t('Сохраните изменения, чтобы применить их в выбранном локальном мире. Боты выходят на охоту тройками, до четырёх групп на мир. Лимит меньше трёх останавливает группы. При смене числа групп боты перезаходят в игру.','Save to apply to the selected local world. Bots hunt in groups of three, up to four groups per world. A limit below three stops the groups. Changing the group count reconnects the bots.')}</p>
 {/if}
 {#if tab==='Profile'||search.trim()}
 <p class="hint">{t('Изменения применяются между тактами. Набор из резерва не разрывает действующие группы. Первая тройка входит целиком даже при меньшем лимите на проход.','Changes apply between ticks. Reserve settings preserve existing groups. The first trio enters together even below a three-bot scan limit.')}</p>
 {/if}
 {/if}
 {/if}
 {#if rows.some(f=>f.id===endpoint)}
 <article class="checks">
 <header><strong>{t('Домашние модели','Home models')}</strong><button onclick={local}>Ollama · 501</button></header>
 <p>{t('Кнопка «Ollama · 501» восстанавливает домашние модели. Проверка отправляет короткий запрос с текущими значениями без сохранения.','Select Ollama to load three profiles. Tests send short requests without saving. External providers may charge.')}</p>
 {#each modelKeys as k,i}
 <div class="role">
 <span><strong>{[t('Диалоги','Dialogue'),t('Группы','Party'),'NPC'][i]}</strong>
 <em>{v[k]||v['AI.model']}</em>
 {#if results[k]}<small>✓ {results[k]}</small>{/if}</span>
 <button aria-label={[t('Проверить диалог','Test dialogue'),t('Проверить группу','Test party'),t('Проверить NPC','Test NPC')][i]} onclick={()=>apply(true,i===1,i===2)}>{checking===k?t('Проверяем…','Testing…'):t('Проверить','Test')}</button>
 </div>
 {/each}
 </article>
 {/if}
 {#if rows.some(f=>f.tab==='General')}
 <p class="hint">{t('Сервер читает сохранённые множители каждые 5 секунд. Они действуют со следующего убийства после обновления. Значение 1 сохраняет обычную награду. Диапазон от 0.01 до 10000.','Kill rates refresh every 5 seconds. Use 1 for normal rewards. Range 0.01 to 10000.')}</p>
 {/if}
 {#if rows.some(f=>f.tab==='AI')}
 <p class="hint">{t('Выберите «Ollama · 501», включите ответы ботов и сохраните профиль этого мира. В общем чате обратитесь к боту по имени через запятую. В группе вопрос без имени получает лидер. Охота продолжается при недоступности модели.','Select Ollama · 501, enable bot chat and save this world’s profile. Address a bot by name followed by a comma in local chat. The leader answers party questions. Hunting continues offline.')}</p>
 {/if}
 <datalist id="home-models">{#each profiles as name}<option value={name}></option>{/each}</datalist>
 <article>
 {#each rows as f,i (f.id)}
 {#if !i||section(rows[i-1])!==section(f)||(section(f)!=='Controls'&&rows[i-1].group!==f.group)}
 <h3>{category(section(f))}{#if section(f)!=='Controls'}　/　{en?f.group:groups[f.group]}{/if}</h3>
 {/if}
 <label data-setting={f.id} class:bad={bad===f.id} class:dirty={v[f.id]!==p.values[f.id]}>
 <span>{title(f)}<em>{#if f.id==='BotPopulation.maxPlayingPopulation'}{#if population}{t('От 0 до 3000, добавление партиями до 18','0 to 3000, added in batches of up to 18')}{:else if trio}{t('Одна группа из трёх персонажей','One party of three')}{:else}{t('План для локального мира','Local target')} · {v['BotPopulation.enabled']==='true'?Math.min(4,Math.max(0,Math.floor(Number(v[f.id]) / 3)||0))*3:0} / 12{/if}{:else}{bots?botHelp(f):en?f.description:f.ru}{/if}</em></span>
 {#if f.type==='boolean'}
 <input type="checkbox" checked={v[f.id]==='true'} onchange={e=>set(f.id,String(e.currentTarget.checked))}/>
  {:else if f.id==='BotPopulation.maxPlayingPopulation'}
 <input type="number" min="0" max={population?3000:100000} step="1" value={v[f.id]} oninput={e=>set(f.id,e.currentTarget.value)}/>
 {:else if f.id===endpoint}
 <strong>{v[endpoint]==='http://127.0.0.1:11435/v1/chat/completions'?'Ollama · 501':v[endpoint]}</strong>
 {:else if f.options}
 <select value={v[f.id]} onchange={e=>set(f.id,e.currentTarget.value)}>{#each f.options as opt}<option value={opt}>{optionLabel(f,opt)}</option>{/each}</select>
 {:else}
 <input list={modelKeys.includes(f.id)&&v[endpoint]==='http://127.0.0.1:11435/v1/chat/completions'?"home-models":undefined} value={v[f.id]} oninput={e=>set(f.id,e.currentTarget.value)} maxlength="512"/>
 {/if}
 </label>
 {#if f.id===endpoint}
 {#if v[endpoint].startsWith('https:')}
 <label class:bad={bad==='AI.apiKey'}><span>{t('Ключ доступа','API key')}<em>{p.vault?t('Секрет для доступа к API провайдера. Оставьте пустым, чтобы сохранить текущий ключ.','Provider API credential. Leave blank to keep the current key.'):t('Хранилище ключей не настроено','Key storage not configured')}</em></span><input type="password" autocomplete="new-password" disabled={!p.vault||clear} bind:value={key} placeholder={p.hasKey&&p.values[endpoint]===v[endpoint]?'••••••••':''}/></label>
 {/if}
 {#if p.hasKey}
 {#if v[endpoint]!==p.values[endpoint]}<p role="alert">{t('Смена адреса удалит прежний ключ при сохранении.','Changing endpoint clears the saved key on save.')}</p>
 {:else}<label>{t('Удалить сохранённый ключ','Delete stored key')}<input type="checkbox" bind:checked={clear} disabled={!!key}/></label>{/if}
 {/if}
 {/if}
 {:else}<p>{t('Нет совпадений','No matches')}</p>{/each}
 </article>
 </fieldset>
</div>
{/if}
<style>
.storage{margin-top:14px;padding:14px 10px;border-top:1px solid var(--edge);font-size:14px;overflow-wrap:anywhere}
.bar{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.bar{margin-bottom:20px;position:sticky;top:76px;background:var(--bg);z-index:2;padding:10px 0}
.discard{width:100%;display:flex;align-items:center;gap:8px;flex-wrap:wrap;padding:12px;background:var(--surface);border:1px solid var(--line);border-radius:8px}
.discard span{margin-right:auto;overflow-wrap:anywhere;color:var(--amber)}
.server{display:grid;min-width:0;max-width:100%;gap:5px}
.server label{display:block;color:var(--muted);font-size:12px;padding:0;border:0}
.server select{background:var(--surface);padding:9px 12px;max-width:330px;font-weight:600}
@media(max-width:1150px){.bar h1{width:100%}.bar .server{margin-right:auto}}
@media(max-width:600px){.bar .server,.server select{width:100%;max-width:100%}}
h1{font-size:26px;margin:0 auto 0 0}
.layout{display:grid;grid-template-columns:212px minmax(0,1fr);gap:24px}
aside{display:flex;flex-direction:column;gap:3px;position:sticky;top:205px;align-self:start;max-height:calc(100vh - 220px);overflow:auto}
aside button{text-align:left;background:transparent;border:none;font-size:14px;font-weight:450;padding:10px}
aside input{margin-bottom:12px}
aside button.active,aside button:hover,h3,.hint{background:color-mix(in srgb,var(--accent) 12%,var(--card))}
.active{box-shadow:inset 3px 0 var(--accent)}
fieldset,input,select{min-width:0}
article{padding:0;overflow:hidden}
.hint,.checks,[role=status]{padding:16px;margin:0 0 16px;border-radius:12px;line-height:1.55;font-size:14px}
.checks header,.role{display:flex;align-items:center;justify-content:space-between;gap:12px}
 .checks header{font-size:17px;margin:0;padding:0;border:0;flex-wrap:wrap}
 .checks p{color:var(--muted);margin:10px 0}
 .role{border-top:1px solid var(--edge);padding:12px 0}
 .role:last-child{padding-bottom:0}
 .role span{min-width:0;overflow-wrap:anywhere}
 .role small{display:block;color:var(--text);margin-top:5px;letter-spacing:0}
 .role em{margin-top:0}
 em{display:block;color:var(--muted);font:13px/1.5 system-ui;margin-top:6px;overflow-wrap:anywhere}
h3{margin:0;padding:14px 18px;font-size:13px}
label{display:grid;grid-template-columns:minmax(0,1fr) 34%;align-items:center;gap:20px;border-top:1px solid var(--edge);padding:18px}
select{font:inherit;background:var(--bg);color:inherit;border:1px solid var(--edge);padding:12px;border-radius:10px;width:100%}
input[type=checkbox]{justify-self:end;width:22px;height:22px;accent-color:var(--accent)}
.dirty{box-shadow:inset 3px 0 var(--accent)}
.bad{box-shadow:inset 3px 0 tomato}
@media(max-width:980px){.bar{top:62px}}
@media(max-width:760px){.layout{grid-template-columns:1fr;gap:14px}aside{position:static;flex-flow:row wrap;max-height:none}aside input{width:100%}label{grid-template-columns:1fr;gap:8px}.bar{position:static}input[type=checkbox]{justify-self:start}}
</style>
