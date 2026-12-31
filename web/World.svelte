<script lang="ts">
 import {onMount} from 'svelte'
 import SkillTraining from './SkillTraining.svelte'
 import NpcSkillUsers from './NpcSkillUsers.svelte'
 import {symbols,npcSymbol} from './skillArt'
 import type {ComponentProps} from 'svelte'
 import HighFive from './HighFive.svelte'
 import WorldMap from './WorldMap.svelte'
 const sprite=new URL('./world-icons.svg',import.meta.url).href
 let en=$state(localStorage.getItem('world.lang')==='en')
 const t=(ru:string,eng:string)=>en?eng:ru
 const media=(name:string)=>'/world/api/media?file='+name
 const glyph=['history','map','users','trophy','search','skull']
 let mapOffline=$state(false)
 let preview=$state(''),logo=$state(''),towns=$state.raw<{name:string,x:number,y:number}[]>([])
 let bank=$state.raw<{images:string[],ids:Record<string,number>,names:Record<string,number>,skillArt?:Record<string,{index:number,level?:number,items?:string[]}>}>()
 let training=$state.raw<ComponentProps<typeof SkillTraining>['data'] & {summaries:Record<string,string>,npc?:ComponentProps<typeof NpcSkillUsers>['index']}>()
 let trainingError=$state(false),descriptionError=$state(false)
 type LocalText={name:string,en:string[],ru:string[]}
 let localText=$state.raw<LocalText>()
 let descriptions=$state.raw<string[]>([])
 let detail=$state(false),search=$state(''),globalSearch=$state(''),searchOpen=$state(false)
 type Source={id:number,name:string,level:number,raid:boolean,kind:string,chance:number,javaChance?:number,rollThreshold?:number,low:number,high:number}
 let extra=$state.raw<{stats:Record<string,string>,sources:Source[]}>(),extraError=$state(false)
 let theme=$state(localStorage.getItem('world.theme')??'light')
 $effect(()=>{document.documentElement.dataset.theme=theme;document.documentElement.lang=en?'en':'ru';localStorage.setItem('world.lang',en?'en':'ru');localStorage.setItem('world.theme',theme)})

 const guest=location.origin==='https://l2-world.etk3.xyz'
 type Hero={name:string,profession:string,level:number,skills:number,equipped:number,xp:number,sp:number}
 type Odds={javaChance?:string,group?:number,groupChance?:string,baseChance?:string}
 const decimal=(n:string|number)=>Number(n).toLocaleString(en?'en-US':'ru-RU',{maximumFractionDigits:12})
 const percent=(n:string|number)=>decimal(n)+'%'
 const thresholdLabel=(n:string|number)=>t('Порог броска','Roll threshold')+' '+decimal(n)
 type Row={role?:string,loot?:Record<string,Odds[]>,source:string,seq:number,tag:string,code:string,name:string,props:Record<string,unknown>,stats?:Record<string,string>}
 type Result={total:number,items:Row[],groups?:Record<string,Record<string,number>>}
 const grades=['NG','D','C','B','A','S']
 const graded=['weapons','armor','jewelry']
 let sections=$derived([
  ['weapons',t('Оружие','Weapons'),t('Мечи, луки, магическое и особое оружие','Swords, bows, magic weapons and specialist arms')],
  ['armor',t('Броня','Armor'),t('Шлемы, доспехи, перчатки, сапоги и щиты','Head, chest, legs, gloves, boots and shields')],
  ['jewelry',t('Бижутерия','Jewelry'),t('Кольца, серьги и ожерелья','Rings, earrings and necklaces')],
  ['consumables',t('Расходники','Consumables'),t('Заряды, зелья, свитки и стрелы','Shots, potions, scrolls and arrows')],
  ['recipes',t('Рецепты','Recipes'),t('Рецепты экипировки и расходников','Crafting recipes for equipment and supplies')],
  ['materials',t('Материалы','Materials'),t('Компоненты для создания и улучшения предметов','Crafting ingredients and upgrade materials')],
  ['quest',t('Квестовые предметы','Quest items'),t('Предметы для заданий и событий','Quest and event items')],
  ['other',t('Прочие предметы','Other items'),t('Остальные предметы сервера','Miscellaneous items from the server datapack')]
 ])
 let skillRole=$state('')
 const skillRoles=$derived<Record<string,string>>({
  player:t('Игроки','Players'),npc:'NPC',pet:t('Питомцы и призывы','Pets and summons'),
  item:t('Эффекты предметов','Item effects'),effect:t('Эффекты навыков','Skill effects'),
  unconfirmed:t('Получение не подтверждено','Acquisition unconfirmed'),service:t('Служебные','Service')
 })
 let section=$state(''),grade=$state('')
 let sectionTitle=$derived(sections.find(row=>row[0]===section)?.[1]??t('Все предметы','All items'))
 let categories=$derived<Record<string,string>>(en?{items:'Items',npcs:'NPCs and monsters',raids:'Raid bosses',skills:'Skills',classes:'Classes',training:'Training',experience:'Experience',recipes:'Recipes',spawns:'Spawns',teleports:'Teleports',shops:'Shops',exchange:'Exchange',zones:'Zones',regions:'Regions',doors:'Doors',other:'Other'}:{items:'Предметы',npcs:'NPC и монстры',raids:'Рейдовые боссы',skills:'Навыки',classes:'Классы',training:'Обучение',experience:'Опыт',recipes:'Рецепты',spawns:'Точки появления',teleports:'Телепорты',shops:'Магазины',exchange:'Обмен',zones:'Зоны',regions:'Регионы',doors:'Двери',other:'Другие справочники'})
 let menu=$derived<Record<string,string>>(en?{overview:'Overview',map:'World map',heroes:'Characters',ranking:'Rankings',database:'Database',raids:'Raid bosses'}:{overview:'Сводка',map:'Карта мира',heroes:'Персонажи',ranking:'Рейтинг',database:'База знаний',raids:'Рейдовые боссы'})
 const labels:Record<string,string>={weapon_type:'Тип оружия',crystal_count:'Кристаллы',soulshots:'Заряды души',spiritshots:'Заряды духа',material:'Материал',bodypart:'Слот',pAtk:'Физ. атака',mAtk:'Маг. атака',pDef:'Физ. защита',mDef:'Маг. защита',pAtkSpd:'Скорость атаки',critRate:'Крит. удар',accCombat:'Точность',randomDamage:'Разброс урона',pAtkRange:'Дальность',name:'Название',level:'Уровень',levels:'Уровней',id:'ID',type:'Тип',price:'Цена',weight:'Вес',crystal_type:'Грейд',icon:'Значок',race:'Раса',sex:'Пол',drop:'Добыча',spoil:'Спойл',stats:'Параметры',skillName:'Навык',skillId:'ID навыка',skillLevel:'Ранг',getLevel:'Требуемый уровень',levelUpSp:'Стоимость SP',count:'Количество',chance:'Шанс',min:'Мин.',max:'Макс.',classId:'Класс',tolevel:'Нужно опыта',ingredient:'Компоненты',production:'Результат',successRate:'Шанс успеха'}
 const fmt=(n:number)=>n.toLocaleString(en?'en-US':'ru-RU')

 let page=$state(location.hash==='#hf5'?'hf5':'overview'),kind=$state('items'),q=$state(''),number=$state(1),selected=$state(0)
 let meta=$state<Record<string,number>>(),heroes=$state<Hero[]>([]),result=$state<Result>(),failure=$state(''),signedOut=$state(false),loading=$state(false),retry=$state(0)
 const highFive=$derived(page==='hf5')
 $effect(()=>{document.title=highFive?'World Observer · High Five':'World Observer · Interlude'})
 type World={id:number,name:string,online:boolean}
 let worlds=$state<World[]>(),worldID=$state(0),directoryError=$state(false)
 const current=$derived(worlds?.find(w=>w.id===worldID))
 const liveID=$derived(!directoryError&&current?.online?current.id:0)
 const disconnected=$derived(!liveID||!!failure||(page==='map'&&mapOffline))
 function choose(id:number){
  worldID=id
  sessionStorage.setItem('world.server',String(id))
 }
 $effect(()=>{
  if(signedOut||highFive)return
  void retry
  const stop=new AbortController()
  let timer:number
  async function refresh(){
   try{
    const list:World[]=await read('servers',stop.signal)
    if(stop.signal.aborted)return
    worlds=list
    directoryError=false
    if(!worldID&&list.length){
     const saved=Number(sessionStorage.getItem('world.server'))
     choose((list.find(w=>w.id===saved)??list.find(w=>w.online)??list[0]).id)
    }
   }catch{if(!stop.signal.aborted)directoryError=true}
   finally{if(!stop.signal.aborted)timer=window.setTimeout(refresh,10000)}
  }
  void refresh()
  return ()=>{stop.abort();clearTimeout(timer)}
 })

 let entry=$derived(result?.items[selected])
 let compareRolls=$state(false)
 let hasGroups=$derived(!!entry?.loot?.drop?.some(r=>r.javaChance!==undefined)||!!extra?.sources?.some(r=>r.javaChance!==undefined))
 let itemStats=$derived(kind==='items'?entry?.stats??extra?.stats:undefined)
 let catalog=$derived(page==='database'||page==='raids')
 let stats=$state<{online:number,bots?:number,ground:number,regions:number,at:string,cells:{npcs:number,alive:number}[]}>()
 let compare=$state(false)
 let itemBase=$derived('#database/items'+(compare?'/interlude':''))
 let overview=$derived(page==='database'&&kind==='items'&&!section&&!q.trim())
 function route(){
 const [p,k,...parts]=location.hash.slice(1).split('/')
 page=(p==='hf5'||Object.hasOwn(menu,p))?p:'overview'
 kind=p==='raids'?'raids':Object.hasOwn(categories,k)?k:'items'
 compare=p==='database'&&k==='items'&&parts[0]==='interlude'
 if(compare)parts.shift()
 section=p==='database'&&k==='items'&&(parts[0]==='all'||sections.some(row=>row[0]===parts[0]))?parts[0]:''
 grade=graded.includes(section)&&grades.includes(parts[1])?parts[1]:''
 skillRole='';q='';number=1;selected=0;detail=false;search='';searchOpen=false
 }
 function jump(k:string,code=''){
 const hash='#database/'+k
 history.pushState(null,'',hash);route();q=code
 }
 onMount(()=>{route();window.addEventListener('hashchange',route);return ()=>window.removeEventListener('hashchange',route)})
 async function read(path:string,signal:AbortSignal){
 const r=await fetch('/world/api/'+path,{credentials:guest?'omit':'same-origin',signal:AbortSignal.any([signal,AbortSignal.timeout(path.startsWith('media?')?35000:8500)]),cache:'no-store'})
 if(signal.aborted)throw Error()
 if(!guest&&r.status===401){signedOut=true;throw Error()}
 if(!r.ok)throw Error()
 return r.json()
 }
 $effect(()=>{
  void retry
  if(highFive)return
  const stop=new AbortController()
  read('meta',stop.signal).then(v=>{meta=v}).catch(()=>{if(!stop.signal.aborted)failure=t('Не удалось загрузить каталог','Catalog unavailable')})
  return ()=>stop.abort()
 })
 $effect(()=>{
  if(!meta||signedOut||highFive)return
  void retry
  const stop=new AbortController(),s=stop.signal
  const id=catalog?0:liveID
  stats=undefined;mapOffline=false;failure='';heroes=[]
  if(!catalog&&!id){loading=false;return}
  const mode=page, search=encodeURIComponent(q.trim()),url=catalog?'catalog?kind='+kind+'&page='+number+'&q='+search+(compare?'&compare=c4':'')
   +(kind==='skills'&&skillRole?'&category='+skillRole:overview?'&category=groups':section&&section!=='all'?'&category='+section+(grade?'&grade='+grade:''):''):'heroes?server_id='+id+'&q='+search
  loading=true;selected=0;detail=false;result=undefined
  let timer:number
  async function load(){
   try{
    if(mode==='overview'){const data=await read('snapshot?server_id='+id,s);if(!s.aborted)stats=data}
    else if(mode!=='map'){
     const v=await read(url,s)
     if(!s.aborted){if(mode==='heroes'||mode==='ranking')heroes=v;else {result=v;detail=!!q&&v.items[0]?.code===q}}
    }
    if(!s.aborted)failure=''
   }catch{if(!s.aborted){failure=t('Данные временно недоступны','Data unavailable');stats=undefined}}
   finally{if(!s.aborted){loading=false;if(mode==='overview')timer=window.setTimeout(load,5000)}}
  }
  timer=window.setTimeout(load,search?200:0)
  return ()=>{stop.abort();clearTimeout(timer)}
 })
 function label(key:string){return en?key.replaceAll('_',' '):labels[key]??key}
 function display(v:unknown){return typeof v==='object'&&v?Object.entries(v).map(([k,x])=>label(k)+' '+String(x)).join(' · '):String(v)}
 function titleFor(r:Row){
  if(kind==='skills'&&!r.name)return t('Навык без названия','Unnamed skill')+' · '+r.code
  return r.name
 }
 function previewLabel(r:Row,full=false){
  if(kind==='skills'&&icon(r).startsWith('data:image/svg+xml'))return t('Значок Observer','Observer symbol')
  const art=kind==='skills'?bank?.skillArt?.[r.code]:undefined
  if(art?.level)return t('Иконка уровня ','Icon for level ')+art.level
  if(art?.items?.length){
   if(!full)return t('Иконка предмета','Item icon')
   return t('Иконка связанных предметов','Linked item icon')+' · '+art.items.join(', ')
  }
  return ''
 }
 function icon(r:Row){
  if(!bank||!['items','skills'].includes(kind))return ''
  const ref=String(r.props.icon??'').toLowerCase().replace(/^icon\./,'')
  const alias=/^skill[0-9]+$/.test(ref)&&Number(ref.slice(5))>0?bank.ids['skill'+Number(ref.slice(5))]:undefined
  const idx=kind==='skills'?bank.ids['skill'+Number(r.code)]??bank.skillArt?.[r.code]?.index??alias??(ref==='skill0000'?undefined:bank.names[ref]):bank.names[ref]??bank.ids[r.code]
  const data=bank.images[idx]
  return data?'data:image/'+(data.startsWith('/9j')?'jpeg':'png')+';base64,'+data:kind==='skills'?(r.role==='npc'?npcSymbol(r.name,training?.npc?.effects[r.code]??[]):symbols[r.code]??''):''
 }
 $effect(()=>{
  if(!meta)return
  const stop=new AbortController(),s=stop.signal
  read('media?file=places.json',s).then(r=>towns=r.towns).catch(()=>{})
  read('media?file=overview.json',s).then(r=>preview='data:image/webp;base64,'+r).catch(()=>{})
  fetch(media('logo.png'),{credentials:guest?'omit':'same-origin',signal:s}).then(r=>r.ok?r.blob():Promise.reject()).then(b=>{if(!s.aborted)logo=URL.createObjectURL(b)}).catch(()=>{})
  return ()=>{stop.abort();if(logo)URL.revokeObjectURL(logo)}
 })
 $effect(()=>{
  if(!meta||bank||!catalog)return
  const stop=new AbortController()
  read('media?file=icons.json',stop.signal).then(r=>bank=r).catch(()=>{})
  return ()=>stop.abort()
 })
 $effect(()=>{
  if(highFive||!meta||kind!=='skills'||training)return
  void retry
  const stop=new AbortController()
  trainingError=false
  read('media?file=training.json',stop.signal).then(r=>{if(!stop.signal.aborted)training=r})
   .catch(()=>{if(!stop.signal.aborted)trainingError=true})
  return ()=>stop.abort()
 })
 $effect(()=>{
  localText=undefined
  if(!detail||!entry||(kind!=='items'&&kind!=='skills'))return
  const stop=new AbortController()
  const {code,name}=entry
  read('media?file=text-'+kind+'-'+Math.floor(Number(code)/100)+'.json',stop.signal)
   .then((rows:Record<string,LocalText>)=>{
    const row=rows[code]
    if(!stop.signal.aborted&&row?.name===name&&Array.isArray(row.ru)&&Array.isArray(row.en))localText=row
   }).catch(()=>{/* Optional translations may be absent on older servers. */})
  return ()=>stop.abort()
 })
 $effect(()=>{
  extra=undefined;extraError=false;descriptions=[];descriptionError=false
  if(detail&&entry&&kind==='skills'){
   const stop=new AbortController()
   read('media?file=skill'+entry.code+'.json',stop.signal).then(r=>{if(!stop.signal.aborted)descriptions=r}).catch(()=>{if(!stop.signal.aborted)descriptionError=true})
   return ()=>stop.abort()
  }
  if(!detail||!entry||kind!=='items')return
  const stop=new AbortController()
  read('media?file=item'+entry.code+'.json',stop.signal).then(r=>{if(!stop.signal.aborted)extra=r}).catch(()=>{if(!stop.signal.aborted)extraError=true})
  return ()=>stop.abort()
 })
 function go(id:string){
  const v=globalSearch.trim()
  if(id==='map'||id==='heroes'){history.pushState(null,'','#'+id);route();if(id==='map')search=v;else q=v}
  else jump(id,v)
 }
 function keys(e:KeyboardEvent){
  if(highFive)return
  if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='k'){e.preventDefault();searchOpen=true}
  if(e.key==='Escape'){searchOpen=false;detail=false}
 }
</script>
<svelte:window onkeydown={keys}/>
{#snippet symbol(id:string)}<svg aria-hidden="true"><use href={sprite+'#'+id}/></svg>{/snippet}
<aside class="app-navigation">
 <a class="app-brand" href="#overview">{#if logo&&!highFive}<img src={logo} width="39" height="39" alt=""/>{/if}<div><strong>World Observer</strong><small>LINEAGE II · {highFive?'HIGH FIVE':'INTERLUDE'}</small></div></a>
 <p class="app-nav-label">{t('Исследуйте мир','Explore your world')}</p>
 <nav><a aria-current={highFive?'page':undefined} href="#hf5">{@render symbol('search')}High Five · HF5</a>
 <span class="edition">Interlude</span>
 {#each Object.entries(menu) as [id,name],i}
  <a aria-current={page===id?'page':undefined} href={'#'+id}>{@render symbol(glyph[i])}{name}</a>
 {/each}</nav>
 <div class="app-nav-footer">
  <label for="theme">{t('Оформление','Appearance')}</label>
  <select id="theme" bind:value={theme}><option value="light">{t('Светлое','Light')}</option><option value="dark">{t('Тёмное','Dark')}</option></select>
  <label for="language">{t('Язык','Language')}</label>
  <select id="language" bind:value={en}><option value={false}>Русский</option><option value={true}>English</option></select>
  <span>{#if guest}<a href="https://l2.etk3.xyz/">{t('Сайт игроков','Player website')} ↗</a>{:else}<a href="/">{t('Панель сервера','Server console')} ↗</a>{/if}</span>
 </div>
</aside>
<header class="app-header">
 <div class="app-page-heading"><span>World Observer</span><strong>{highFive?'High Five':menu[page]}</strong></div>
 {#if highFive}<a class="back-il" href="#database/items">Interlude ↗</a>{:else}
 <button class="app-search-button" aria-label={t('Поиск по миру','Search the world')} onclick={()=>searchOpen=!searchOpen}>{@render symbol('search')}{t('Поиск по миру','Search the world')}<kbd>⌘ K</kbd></button>
 {#if !signedOut&&worlds?.length}
  <label class="world-picker" class:offline={disconnected}>
   <i></i>
   <select aria-label={t('Игровой сервер','Game server')} value={worldID} onchange={e=>choose(Number(e.currentTarget.value))}>
    {#if !current}<option disabled value={worldID}>#{worldID} · {t('Недоступен','Unavailable')}</option>{/if}
    {#each worlds as world (world.id)}
     <option value={world.id}>#{world.id} · {world.name} · {world.online?t('Онлайн','Online'):t('Офлайн','Offline')}</option>
    {/each}
   </select>
  </label>
 {/if}
 {#if searchOpen}
 <div class="popup">
  <input placeholder={t('Имя или ID','Name or ID')} bind:value={globalSearch} onkeydown={e=>{if(e.key==='Enter')go('items')}}/>
  {#each ['map','heroes','items','npcs','skills','raids'] as k}<button onclick={()=>go(k)}>{menu[k]??categories[k]} ↗</button>{/each}
 </div>
 {/if}
 {/if}
</header>
<main>
 {#if signedOut}
  <h1>World Observer</h1><p>{t('Для просмотра мира войдите через Keycloak.','Sign in to explore the world.')}</p>
  <a class="signin" href="/auth/login?next=world-local">{t('Войти через Keycloak','Sign in with Keycloak')} →</a>
 {:else if highFive}
  <HighFive {en} {read} {categories} {label}/>
 {:else}
  {#if failure}<p role="alert">{failure} <button onclick={()=>{failure='';retry++}}>{t('Повторить','Retry')}</button></p>{/if}
  {#if !meta}{#if !failure}<p>{t('Подключение к серверу…','Connecting…')}</p>{/if}
  {:else if !catalog&&!liveID}
   {#if directoryError}<p role="alert">{t('Список серверов недоступен','Server list unavailable')} <button onclick={()=>retry++}>{t('Повторить','Retry')}</button></p>
   {:else if !worlds}<p>{t('Загрузка серверов…','Loading servers…')}</p>
   {:else if !worlds.length}<p>{t('Нет серверов Interlude','No Interlude servers')}</p>
   {:else}<h1>{current?.name??('#'+worldID)}</h1><p role="status">{t('Сервер недоступен. Данные обновятся после запуска.','Server unavailable. Data will refresh when it starts.')}</p>{/if}
  {:else if page==='map'}
   {#key liveID}<WorldMap server={liveID} bind:failed={mapOffline} {en} {read} {media} {towns} {jump} query={search}/>{/key}
  {:else if page==='overview'}
   <small>Interlude · {current?.name}</small>
   <h1>{t('Жизнь Адена','Aden, alive.')}</h1>
   <p>{t('Игроки, города и события вашего мира.','Discover the people, places and stories in your world.')}</p>
   {#if stats}
    <section class="summary">
     {#each [[t('Игроки онлайн','Online players'),stats.online],[t('Боты','Bots'),stats.bots??0],['NPC',stats.cells.reduce((n,c)=>n+c.npcs,0)],[t('Живые монстры','Live monsters'),stats.cells.reduce((n,c)=>n+c.alive,0)],[t('Добыча на земле','Ground drops'),stats.ground]] as pair}
      <article>{pair[0]}<strong>{fmt(Number(pair[1]))}</strong><span>{t('Снимок','Snapshot')} · {new Date(stats.at).toLocaleTimeString()}</span></article>
     {/each}
    </section>
   {/if}
   <div class="overview">
    <article><h2><a href="#map">{t('Открыть карту','Open world map')} ↗</a>{t('Исследуйте Аден','Find your next adventure')}</h2>
     <a href="#map">{#if preview}<img class="preview" alt={t('Карта Адена','Aden world map')} src={preview}/>{/if}</a>
     {#if stats}<p>{stats.cells.length} {t('секторов с объектами','populated sectors')} · {stats.regions} {t('регионов геоданных','terrain regions')}</p>{/if}
    </article>
    <article><h2>{menu.database}</h2>
     {#each Object.entries(categories) as [id,name]}<a class="stat" href={'#database/'+id}>{name}<b>{fmt(meta[id]??0)} ›</b></a>{/each}
    </article>
   </div>
  {:else}
   {#if catalog}
    <div class="intro">
     <div><small>INTERLUDE · {t('Этот сервер','This server')}</small><h1>{page==='raids'?menu.raids:t('Архивы Адена','Aden Archives')}</h1>
     <p>{t('Предметы, существа, добыча и места появления из данных Living Worlds.','Items, creatures, drops and spawn locations from Living Worlds.')}</p></div>
     {#each ['items','npcs','spawns'] as k}<div class="metric">{fmt(meta[k])}<span>{categories[k]}</span></div>{/each}
    </div>
    {#if page==='database'}
     <div class="tabs">{#each ['items','npcs','skills','recipes'] as k}<a href={'#database/'+k} class:active={k===kind}>{categories[k]}</a>{/each}
      <select aria-label={t('Другие разделы','Other categories')} value={kind} onchange={e=>location.hash='database/'+e.currentTarget.value}>
      {#each Object.entries(categories) as [k,name]}<option value={k}>{name}</option>{/each}</select>
     </div>
    {/if}
   {:else}<h1>{menu[page]}</h1>{/if}
   {#if !detail}
    {#if page==='database'&&kind==='items'}
     <div class="comparison">
      {#if section}
       <a href={itemBase}>← {t('Категории','Categories')}</a>
       <strong>{sectionTitle}{grade?' · '+grade:''}</strong>
      {:else}
       <a href={itemBase+'/all'}>{t('Все предметы','All items')}</a>
      {/if}
      <a href={compare?'#database/items':'#database/items/interlude'}>{compare?t('← Все предметы','← All items'):t('Нет в C4 →','Absent from C4 →')}</a>
      {#if compare}<span>{t('Стандартные предметы Interlude, ID которых нет в справочнике L2Solo C4. Включает дополнения C5.','Standard Interlude items missing by ID from the L2Solo C4 catalog. Includes C5 additions.')}</span>{/if}
     </div>
    {/if}
    {#if page==='database'&&kind==='skills'}
     <label class="skill-filter">{t('Назначение','Role')}
      <select value={skillRole} onchange={e=>{skillRole=e.currentTarget.value;number=1}}>
       <option value="">{t('Без служебных и неподтверждённых','Exclude service and unconfirmed')}</option>
       {#each Object.entries(skillRoles) as [key,label]}<option value={key}>{label}</option>{/each}
       <option value="all">{t('Все, включая скрытые','All including hidden')}</option>
      </select>
     </label>
    {/if}
    <div class="find"><input type="search" maxlength="64" placeholder={catalog?t('Название, тип или ID','Name, type or ID'):t('Имя персонажа','Character name')} value={q} oninput={e=>{q=e.currentTarget.value;number=1}}/>
     <span>{loading?t('Поиск…','Searching…'):catalog?t('Найдено ','Found ')+fmt(result?.total??0):t('Топ 100 по опыту','Top 100 by XP')}</span></div>
   {/if}
   {#if result}
    {#if detail&&entry}
     <button class="back" onclick={()=>{detail=false;if(q===entry?.code)q=''}}>← {categories[kind]}</button>
     <div class="identity">
      {#if icon(entry)}<img width="96" height="96" alt={titleFor(entry)} src={icon(entry)}/>{/if}
      <div><code>{skillRoles[entry.role??'']??entry.tag} · {entry.code}</code><h2>{titleFor(entry)}</h2>
       {#if previewLabel(entry)}<p>{previewLabel(entry,true)}</p>{/if}
       {#if kind==='skills'&&!entry.props.name}<p>{t('В игровых данных нет названия. Навык можно найти по ID.','No name in the game data. Search by skill ID.')}</p>{/if}
       {#if (kind==='skills'||kind==='items')&&bank&&!icon(entry)}<p>{t('Иконка отсутствует в медиатеке Observer','No icon in the Observer library')}</p>{/if}<span>{[entry.props.weapon_type,entry.props.crystal_type,entry.props.level].filter(Boolean).join(' · ')}</span></div>
     </div>
     <div class="columns">
      <div>
       <small>{t('Свойства','Properties')}</small>
       <dl>{#each Object.entries(entry.props) as [key,value]}
        {#if !Array.isArray(value)&&!['id','name','icon'].includes(key)&&(!['items'].includes(kind)||['weapon_type','crystal_type','weight','price','material','crystal_count','soulshots','spiritshots','bodypart','type','etcitem_type','armor_type'].includes(key))}
        <div><dt>{label(key)}</dt><dd>{typeof value==='string'&&/^\d+$/.test(value)?fmt(Number(value)):display(value)}{key==='price'?' Adena':''}</dd></div>
        {/if}
       {/each}</dl>
       {#if itemStats&&Object.keys(itemStats).length}<small>{t('Боевые характеристики','Combat stats')}</small><dl>
        {#each Object.entries(itemStats) as [key,v]}<div><dt>{label(key)}</dt><dd>{v}</dd></div>{/each}
       </dl>{/if}
       <details><summary>{t('Все параметры','All fields')}</summary>{#each Object.entries(entry.props) as [key,v]}{#if !Array.isArray(v)}<p>{label(key)} · {display(v)}</p>{/if}{/each}<code>{entry.source}.json</code></details>
      </div>
      <div>
       {#if hasGroups}
        <section class="roll-mode">
         <label><input type="checkbox" bind:checked={compareRolls}/> {t('Сравнить с Java 0.1.27 при ×1','Compare with Java 0.1.27 at ×1')}</label>
         <p>{t('Go проверяет каждый предмет независимо.','Go rolls each item independently.')}</p>
         {#if compareRolls}
          <p>{t('Java идёт от меньшего шанса к большему, складывает пороги и делает новый бросок до первого успеха. Показан шанс выбора в группе до штрафа уровня и общего лимита выдачи (2 для монстров, 7 для рейдов).','Java starts with the lowest chance, accumulates thresholds and rolls again until the first success. Group selection is shown before level penalties and the overall drop limit (2 for monsters, 7 for raids).')}</p>
         {/if}
        </section>
       {/if}
       {#if kind==='skills'}
        {#if entry.role==='npc'}
         {#if training?.npc}
          {#key entry.code}<NpcSkillUsers index={training.npc} code={entry.code} {en} open={jump}/>{/key}
         {:else if trainingError||training}<p>{t('Справочник NPC недоступен','NPC index unavailable')}</p>
         {:else}<p>{t('Загрузка NPC…','Loading NPCs…')}</p>{/if}
        {:else if training}
         {#key entry.code}<SkillTraining openSkill={id=>jump('skills',id)} data={training} code={entry.code} {en}/>{/key}
        {:else if trainingError}<p>{t('Деревья обучения недоступны','Learning trees unavailable')}</p>
        {:else}<p>{t('Загрузка обучения…','Loading training…')}</p>{/if}
        <small>{training?.summaries[entry.code]?t('Описание по данным CT0','Summary from CT0 data'):t('Описание CT0','CT0 description')}</small>
        {#if !en&&training?.summaries[entry.code]}<p>{training.summaries[entry.code]}</p>
        {:else if !en&&localText?.ru.length}
         {#each localText.ru as line}<p>{line}</p>{/each}
        {:else if descriptionError}<p>{t('Описание недоступно','Description unavailable')}</p>
        {:else}{#each descriptions as desc}<p>{desc.replace(/^Level /,t('Уровень ','Level '))}</p>{/each}{/if}
        <p><a target="_blank" rel="noopener noreferrer" href="https://l2db.ru/skills/tree/_/interlude">{t('Дерево навыков Interlude','Interlude skill tree')} · L2DB ↗</a></p>
       {/if}
       {#if kind==='items'}
        {#if localText}
         <small>{t('Описание','Description')}</small>
         {#each (en?localText.en:localText.ru) as line}<p>{line}</p>{/each}
        {/if}
        {#if extra}{#each ['drop','spoil'] as method}
         <small>{method==='drop'?t('Добыча','Dropped by'):t('Спойл','Spoiled from')} · {t('Базовый шанс за один розыгрыш','Base chance per roll')}</small>
         <div class="sources">{#each extra.sources.filter(r=>r.kind===method) as r}
          {@const threshold=r.rollThreshold??r.chance}
          <button class="source" onclick={()=>jump(r.raid?'raids':'npcs',String(r.id))}>
           <i>{r.level}</i><span>{r.name}<em>ID {r.id}</em>{#if threshold>100}<em>{thresholdLabel(threshold)}</em>{/if}</span>
           <b>{#if compareRolls&&r.javaChance!==undefined}Go {percent(r.chance)}<br/>Java {percent(r.javaChance)}{:else}{percent(Math.min(100,r.chance))}{/if}</b><span>× {r.low}{r.high!==r.low?'–'+r.high:''}</span>›
          </button>
         {:else}<p>{t('Источники не указаны.','No known sources.')}</p>{/each}</div>
        {/each}{:else}<p>{extraError?t('Источники добычи недоступны','Loot sources unavailable'):t('Загрузка…','Loading…')}</p>{/if}
       {/if}
       {#each Object.entries(entry.props) as [key,v]}
        {#if Array.isArray(v)&&v.length}
         <small>{label(key)}</small>
         {#if (kind==='npcs'||kind==='raids')&&(key==='drop'||key==='spoil')}
          <p class="loot-note">{t('Базовый шанс для каждой строки до поправок уровня и серверных множителей.','Base chance per row before level adjustments and server multipliers.')}</p>
          {#each v as value,i}
           {@const odds=entry.loot?.[key]?.[i]}
           <button class="stat loot" onclick={()=>jump('items',String(value.id))}>
            <span>ID {value.id} · ×{value.min}{value.max!==value.min?'–'+value.max:''}
             {#if odds?.group}
              <span>{t('Группа','Group')} №{odds.group} · {odds.groupChance&&Number(odds.groupChance)<=100?percent(odds.groupChance):'—'} ·
               {#if Number(value.chance)>100}
                {thresholdLabel(value.chance)}
               {:else if odds.baseChance===undefined}
                {t('исходное значение','source value')} {value.chance??'—'}
               {:else}
                {t('внутри группы','within group')} {percent(value.chance)}
               {/if}
              </span>
              {#if Number(value.chance)>100&&odds.baseChance==='100'}
               <span>{t('Один бросок при ×1. Количество не удваивается.','One roll at ×1. Quantity is not doubled.')}</span>
              {/if}
             {:else if odds?.baseChance===undefined}
              <span>{t('Исходное значение строки','Original row value')} · {value.chance??'—'}</span>
             {/if}
            </span>
            <b>{#if compareRolls&&odds?.javaChance!==undefined&&odds.baseChance!==undefined}
              Go {percent(odds.baseChance)}<br/>Java {percent(odds.javaChance)}
             {:else}{odds?.baseChance!==undefined?percent(odds.baseChance):t('Шанс неизвестен','Chance unknown')}{/if} ↗</b>
           </button>
          {/each}
         {:else}
          {#each v as value}
           {#if ['drop','spoil','ingredient','production'].includes(key)&&value.id}<button class="stat" onclick={()=>jump('items',String(value.id))}>{display(value)} ↗</button>
           {:else}<p>{display(value)}</p>{/if}
          {/each}
         {/if}
        {/if}
       {/each}
      </div>
     </div>
    {:else}
     {#if overview}
      {#each sections as [key,title,description],i}
       {@const counts=result.groups?.[key]??{}}
       {@const total=Object.values(counts).reduce((a,b)=>a+b,0)}
       {@const target=itemBase+'/'+key}
       <div class="item-section">
        <a class="section-title" href={target}>
         <code>0{i+1}</code>
         <span>{title}<small>{description}</small></span>
         <b>{fmt(total)}<small>{t('позиций','items')}</small></b>
        </a>
        <div class="grades">
         {#each graded.includes(key)?['',...grades]:[''] as rank}
          {@const count=rank?(counts[rank]??0):total}
          <a href={target+(rank?'/'+rank:'')} aria-label={title+' · '+(rank||t('Все','All'))+' · '+fmt(count)}>
           {rank||t('Все','All')}<small>{fmt(count)}</small>
          </a>
         {/each}
        </div>
       </div>
      {/each}
     {:else}
     {#each result.items as row,i}
      <button class="record" onclick={()=>{selected=i;detail=true;window.scrollTo(0,0)}}>
       {#if icon(row)}<img src={icon(row)} alt="" width="34" height="34"/>
       {:else if kind==='items'||kind==='skills'}<i class="no-icon" title={t('Нет иконки в Observer','No Observer icon')} aria-hidden="true">—</i>{/if}
       <span>{titleFor(row)}{#if previewLabel(row)}<small class="preview-label">{previewLabel(row)}</small>{/if}</span><code>{row.code}</code><em>{skillRoles[row.role??'']??row.tag}</em> ›
      </button>
     {:else}<p>{t('Ничего не найдено.','No results.')}</p>{/each}
     <div class="pager"><button disabled={number===1} onclick={()=>number--}>← {t('Назад','Back')}</button>{number} / {Math.max(1,Math.ceil(result.total/30))}<button disabled={number*30>=result.total} onclick={()=>number++}>{t('Далее','Next')} →</button></div>
     {/if}
    {/if}
   {:else if !catalog&&!loading}
    {#each heroes as h,i}
     <article class="hero"><b>#{i+1}　{h.name}</b><span>{h.profession} · {t('ур.','Lv.')} {h.level}</span><span>{fmt(h.xp)} XP · {fmt(h.sp)} SP</span>
      {#if page==='heroes'}<span>{t('Навыки','Skills')} · {h.skills}　{t('Экипировка','Equipment')} · {h.equipped}</span>{/if}</article>
    {:else}<p>{t('Персонажи не найдены.','No characters found.')}</p>{/each}
   {/if}
  {/if}
 {/if}
</main>

<style>
 .skill-filter{display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin:16px 0;color:var(--muted)}
 .skill-filter select{max-width:100%;font:inherit;background:var(--bg);color:var(--text);border:1px solid var(--line);border-radius:6px;padding:7px}
 .preview-label{display:block;color:var(--muted);font-size:12px;overflow-wrap:anywhere}
 .no-icon{display:grid;place-items:center;width:34px;height:34px;border:1px dashed var(--line);font-style:normal;color:var(--muted);flex-shrink:0}
 .roll-mode{border:1px solid var(--line);padding:14px;margin-bottom:20px}
 .roll-mode label{display:flex;align-items:center;gap:8px;cursor:pointer}
 .roll-mode input{width:16px;height:16px;accent-color:var(--gold)}
 .roll-mode p,.identity p{font-size:13px;line-height:1.55;color:var(--muted);margin:7px 0 0}
 .source b{text-align:right;overflow-wrap:normal}
 @media(max-width:620px){.source{flex-wrap:wrap;gap:8px}.source b{font-size:13px}.source span:first-of-type{min-width:110px}}
 .loot-note,.loot span span{font-size:13px;color:var(--muted);line-height:1.5}
 .loot span span{display:block;margin-top:4px}
 .loot>span{color:var(--text)}
 .loot b{text-align:right}
 .loot:hover>span{color:var(--gold)}
 @media(max-width:520px){.loot{flex-wrap:wrap;gap:4px}}
 .comparison{display:flex;align-items:baseline;gap:1rem;margin-top:1rem;font-size:13px;flex-wrap:wrap}
 .comparison a{color:inherit;text-decoration:underline;text-underline-offset:4px}
.item-section,.section-title,.grades{display:flex;align-items:center}
 .item-section{border-top:1px solid var(--line);gap:clamp(16px,2vw,56px);min-height:106px}
 .item-section:last-child{border-bottom:1px solid var(--line)}
 .section-title{flex:1;gap:clamp(14px,2vw,56px);color:var(--text);padding:20px 0;font:22px Georgia,serif}
 .section-title b{margin-left:auto;text-align:right;font:20px Georgia,serif}
 .section-title small{display:block;color:var(--muted);font:12px/1.5 system-ui;margin-top:5px}
 .section-title b small{font-size:9px;text-transform:uppercase;letter-spacing:1px}
 .grades{justify-content:flex-end;gap:6px;flex-basis:390px}
 .grades a{color:var(--text);text-align:center;font:15px Georgia,serif;padding:9px 0;width:48px;border:1px solid var(--line)}
 .grades a:first-child{width:58px}
 .grades small{display:block;color:var(--muted);font:10px system-ui;margin-top:3px}
 .section-title:hover,.grades a:hover{color:var(--gold);border-color:var(--gold)}
 .grades a:hover{background:var(--accent-bg)}
 @media(max-width:1100px){
  .item-section{display:block;padding-bottom:16px}
  .grades{justify-content:flex-start;gap:4px}
  .section-title{font-size:19px;padding:15px 0}
 }
</style>
