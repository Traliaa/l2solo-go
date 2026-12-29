<script lang="ts">
 import {onMount} from 'svelte'
 let {en,edited=$bindable(false)}:{en:boolean,edited:boolean}=$props()
 type Values=Record<string,string>
 type Field={tab:string,id:string,type:string,label?:string,group:string,ru?:string,description?:string,options?:string[],featured:boolean,value:string}
 type Profile={postgres:{database:string,version:string,canUpdate:boolean},revision:number,values:Values,hasKey:boolean,vault:boolean,endpoints:string[],fields:Field[]}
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
 const title=(f:Field)=>{const k=f.id.split('.')[1];return (!en&&labels[k])||f.label||words(k)}
 const active=new Set(['General.expRate','General.spRate','General.adenaRate','General.dropChanceRate','AI.apiUrl','AI.model','AI.partyRouterModel','AI.npcModel','AI.temperature','AI.reasoningEffort','AI.strictSchema','AI.maxConcurrentRequests','AI.timeoutMs','AI.requestsPerMinute','AI.maxTokens'])
 const options:Values={off:'Отключено',low:'Низкая',medium:'Средняя',high:'Высокая'}
 const category=(id:string)=>en?(id==='Quick'?'Quick setup':words(id)):names[id]
 let p=$state<Profile>(),v=$state<Values>({}),tab=$state('AI'),search=$state(''),key=$state(''),clear=$state(false),busy=$state(false),error=$state(''),notice=$state(''),bad=$state('')
 let changed=$derived(p?Object.keys(v).filter(k=>p!.values[k]!==v[k]).length+Number(!!key||clear):0)
 $effect(()=>{edited=changed>0})
 let rows=$derived((p?.fields??[]).filter(f=>active.has(f.id)).filter(f=>search.trim()?[f.id,f.id===endpoint?"API key ключ":"",title(f),category(f.tab),f.ru,f.description,f.group,groups[f.group]].join(' ').toLowerCase().includes(search.trim().toLowerCase()):tab===f.tab))
 const profiles=['lineage2-user:latest','lineage2-user:fast','lineage2-npc:latest']
 const modelKeys=['AI.model','AI.partyRouterModel','AI.npcModel']
 const endpoint='AI.apiUrl'
 const controller=new AbortController()
 onMount(()=>{void load();return ()=>controller.abort()})
 function reset(){results={};v={...p?.values};key='';clear=false;error='';notice='';bad=''}
 async function load(){
 busy=true
 try{const r=await fetch('/api/bots',{cache:'no-store',signal:controller.signal});if(!r.ok)throw Error();const data:Profile=await r.json()
 if(!data.postgres||data.fields.some(f=>active.has(f.id)&&(!f.ru||!groups[f.group]||!labels[f.id.split('.')[1]])))throw Error()
 p=data;reset()}
 catch{error=t('Не удалось получить актуальные настройки. Обновите страницу и повторите попытку.','Cannot load profile. Check migration 010.')}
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
 if(!p||busy)return
 busy=true;notice='';error='';bad=''
 const role=npc?modelKeys[2]:party?modelKeys[1]:modelKeys[0]
 if(test){checking=role;delete results[role]}
 try{
 const r=await fetch(test?'/api/bots/test':'/api/bots',{method:test?'POST':'PUT',headers:{'Content-Type':'application/json'},signal:controller.signal,body:JSON.stringify({revision:p.revision,values:v,key,clear,party,npc})})
 if(r.status===400){bad=(await r.json()).field;tab=p.fields.find(f=>f.id===bad)?.tab??'AI';search='';error=t('Проверьте значение','Check value')+' · '+(p.fields.find(f=>f.id===bad)?title(p.fields.find(f=>f.id===bad)!):bad);return}
 if(!r.ok){error=({409:t('Профиль изменён другим администратором. Перезагрузите его.','Profile changed. Reload it.'),429:t('Лимит запросов. Повторите позже.','Rate limit. Retry later.'),502:t('Модель не подтвердила JSON. Проверьте адрес, ключ, модель и тайм-аут.','No valid JSON response. Check model, endpoint, key and timeout.')} as Record<number,string>)[r.status]??t('Ошибка запроса','Request failed')+' · '+r.status;return}
 const a=await r.json()
 if(test){results[role]=(v[role]||v['AI.model'])+' · '+a.ms+' '+t('мс','ms')+' · '+a.tokens+' '+t('токенов','tokens');notice=t('Ответ получен','Response received')+' · '+results[role]}
 else{p={...p,revision:a.revision,hasKey:a.hasKey,values:{...v}};reset();notice=t('Профиль сохранён','Saved')+' · #'+a.revision}
 }catch{error=t('Ошибка соединения','Connection failed')}finally{busy=false;checking=''}
 }
</script>
<svelte:window onbeforeunload={e=>{if(changed){e.preventDefault();e.returnValue=true}}}/>
<div class="bar">
 <h1>{t('Настройки сервера','Server settings')}</h1>
 <button disabled={busy} onclick={()=>{if(!changed||confirm(t('Сбросить правки?','Discard edits?')))void load()}}>{t('Обновить','Reload')}</button>
 <button class="primary" disabled={!p?.revision||!p.postgres.canUpdate||!changed||busy} onclick={()=>apply()}>{busy?'…':t('Сохранить','Save')}{changed?' · '+changed:''}</button>
</div>
{#if error}<p role="alert">{error}</p>{/if}
{#if notice}<p role="status">{notice}</p>{/if}
{#if p}
<div class="layout">
 <aside>
  <input type="search" placeholder={t('Найти настройку…','Find a setting…')} bind:value={search}/>
  {#each ['AI','General'] as id}
   <button class:active={!search&&tab===id} onclick={()=>{search='';tab=id}}>{category(id)}</button>
  {/each}
  <section class="storage">
   <strong>PostgreSQL · {p.postgres.version}</strong>
   <em>{t('База','Database')} · {p.postgres.database}</em>
   <em>{p.postgres.canUpdate?t('Запись настроек доступна','Settings writable'):t('Только чтение','Read only')}</em>
   <em>{t('Версия настроек','Revision')} · {p.revision}</em>
  </section>
 </aside>
 <fieldset disabled={busy}>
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
 <p class="hint">{t('Настройки используются при проверке моделей в панели. Боты и игровой чат отключены.','Settings apply to panel probes. In-game bots and chat integration are off.')}</p>
 {/if}
 <datalist id="home-models">{#each profiles as name}<option value={name}></option>{/each}</datalist>
 <article>
 {#each rows as f,i (f.id)}
 {#if !i||rows[i-1].tab!==f.tab||rows[i-1].group!==f.group}<h3>{category(f.tab)}　/　{en?f.group:groups[f.group]}</h3>{/if}
 <label class:bad={bad===f.id} class:dirty={v[f.id]!==p.values[f.id]}>
 <span>{title(f)}<em>{en?f.description:f.ru}</em></span>
 {#if f.type==='boolean'}
 <input type="checkbox" checked={v[f.id]==='true'} onchange={e=>set(f.id,String(e.currentTarget.checked))}/>
 {:else if f.id===endpoint}
 <strong>{v[endpoint]==='http://127.0.0.1:11435/v1/chat/completions'?'Ollama · 501':v[endpoint]}</strong>
 {:else if f.options}
 <select value={v[f.id]} onchange={e=>set(f.id,e.currentTarget.value)}>{#each f.options as opt}<option value={opt}>{(!en&&options[opt])||opt||'—'}</option>{/each}</select>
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
h1{font-size:28px;margin:0 auto 0 0}
.layout{display:grid;grid-template-columns:212px minmax(0,1fr);gap:24px}
aside{display:flex;flex-direction:column;gap:3px;position:sticky;top:158px;align-self:start;max-height:calc(100vh - 180px);overflow:auto}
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
