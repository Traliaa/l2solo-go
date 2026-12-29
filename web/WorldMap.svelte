<script lang="ts">
 import {onMount} from 'svelte'
 type Point={x:number,y:number}
 type Actor=Point&{id:number,name:string,level:number,kind:string,template?:number,role?:string,z:number,hp?:number,maxHP?:number,revive?:number}
 type Group=Point&{items:Actor[]}
 let {server,en,read,media,towns,jump,query='',failed=$bindable(false)}:{server:number,failed:boolean,en:boolean,read:(path:string,s:AbortSignal)=>Promise<any>,media:(name:string)=>string,towns:(Point&{name:string})[],jump:(k:string,c:string)=>void,query?:string}=$props()
 const t=(ru:string,eng:string)=>en?eng:ru
 const names:Record<string,string>={'Aden Castle Town':'Аден','Giran Castle Town':'Гиран','Gludio Castle Town':'Глудио','Gludin Castle Town':'Глудин','Dion Castle Town':'Дион','Heine Town':'Хейн','Hunters Village':'Деревня охотников','Oren Castle Town':'Орен','Goddard Town':'Годдард','Rune Town':'Руна','Elven Town':'Деревня эльфов','Darkelven Town':'Деревня тёмных эльфов','Dwarven Town':'Деревня гномов','Orc Town':'Деревня орков','Town of Schuttgart':'Шутгарт','Talking Island Town':'Говорящий остров'}
 const town=(name:string)=>en?name:names[name]??name
 const colors:Record<string,string>={player:'#62ecc0',bot:'#ffda56',npc:'#87b8ff',mob:'#ff9767',dead:'#b3a5cc'}
 let types=$derived<Record<string,string>>({player:t('Игроки','Players'),bot:t('Боты','Bots'),npc:'NPC',mob:t('Монстры','Monsters'),dead:t('До возрождения','Respawning')})
 const character=(a:Actor)=>a.kind==='player'||a.kind==='bot'
 const priority=(a:Actor)=>a.kind==='bot'?2:a.kind==='player'?1:0
 let actors=$state.raw<Actor[]>([]),stamp=$state(''),base=$state(''),layer=$state('tiles'),tiles=$state.raw<Record<string,string>>({}),labels=$state(true)
 let paper=$derived(layer==='paper')
 let active=$state(Object.keys(colors)),term=$state(''),chosen=$state(-1),follow=$state(false),cluster=$state<number[]>([])
 let width=$state(0),height=$state(0),cx=$state(58000),cy=$state(80000),zoom=$state(1)
 let scale=$derived(Math.max(.0001,Math.min(width/215000,height/245000)*zoom))
 let selected=$derived(actors.find(a=>a.id===chosen))
 let visible=$derived(actors.filter(a=>active.includes(a.kind)&&(!term.trim()||[a.name,a.role,a.template,a.id].join(' ').toLowerCase().includes(term.trim().toLowerCase()))))
 let listed=$derived(cluster.length?visible.filter(a=>cluster.includes(a.id)):visible)
 let size=$state(30)
 let screen=(p:Point)=>({x:(p.x-cx)*scale+width/2,y:(p.y-cy)*scale+height/2})
 let groups=$derived.by(()=>{
  const bins=new Map<string,Group>()
  for(const a of visible){
   const {x,y}=screen(a)
   if(x<0||x>width||y<0||y>height)continue
   const step=zoom>25?24:44
   const key=(a.id===chosen||character(a))?'id'+a.id:Math.floor(x/step)+':'+Math.floor(y/step)
   let g=bins.get(key)
   if(!g){g={x:0,y:0,items:[]};bins.set(key,g)}
   g.items.push(a);g.x+=(x-g.x)/g.items.length;g.y+=(y-g.y)/g.items.length
  }
  // Merge near neighbours on opposite sides of a grid boundary.
  const groups:Group[]=[]
  for(const g of [...bins.values()].sort((a,b)=>Number(b.items[0].id===chosen)-Number(a.items[0].id===chosen))){
   const near=groups.find(p=>(p.items[0].kind==='bot')===(g.items[0].kind==='bot')&&Math.hypot(p.x-g.x,p.y-g.y)<34)
   if(near)near.items.push(...g.items)
   else groups.push(g)
  }
  return groups
 })
 function center(p:Point){cx=p.x;cy=p.y}
 function reset(){zoom=Math.min(width/360448,height/524288)/Math.min(width/215000,height/245000);cx=49152;cy=0;follow=false;cluster=[]}
 function focus(a:Actor){center(a);zoom=Math.max(zoom,a.kind==='mob'?95:36);chosen=a.id;follow=false;cluster=[]}
 function locateBots(){
  const bots=actors.filter(a=>a.kind==='bot')
  if(!bots.length)return
  active=['bot'];term='';cluster=[];size=30;follow=false;chosen=-1
  const xs=bots.map(a=>a.x),ys=bots.map(a=>a.y)
  const left=Math.min(...xs),right=Math.max(...xs),top=Math.min(...ys),bottom=Math.max(...ys)
  center({x:(left+right)/2,y:(top+bottom)/2})
  const fit=Math.min(width*.75/Math.max(1,right-left),height*.75/Math.max(1,bottom-top))
  zoom=Math.max(.3,Math.min(120,fit/Math.max(.0001,Math.min(width/215000,height/245000))))
 }
 function select(g:Group){
  if(g.items.length===1){focus(g.items[0]);return}
  cx+=(g.x-width/2)/scale;cy+=(g.y-height/2)/scale;zoom=Math.min(180,zoom*2.7)
  cluster=g.items.map(a=>a.id);chosen=-1;follow=false;size=30
 }
 function magnify(r:number,x=0,y=0){
  const next=Math.max(.3,Math.min(180,zoom*r))
  cx+=x/scale*(1-zoom/next);cy+=y/scale*(1-zoom/next);zoom=next;follow=false
 }
 function wheel(e:WheelEvent){
  e.preventDefault()
  const b=(e.currentTarget as HTMLElement).getBoundingClientRect()
  magnify(e.deltaY>0?.78:1.28,e.clientX-b.left-width/2,e.clientY-b.top-height/2)
 }
 let drag:{x:number,y:number}|undefined
 function down(e:PointerEvent){
  if((e.target as HTMLElement).closest('button')||e.button!==0)return
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  drag={x:e.clientX,y:e.clientY};follow=false
 }
 function move(e:PointerEvent){
  if(!drag)return
  cx=Math.min(229376,Math.max(-131072,cx-(e.clientX-drag.x)/scale))
  cy=Math.min(262144,Math.max(-262144,cy-(e.clientY-drag.y)/scale))
  drag={x:e.clientX,y:e.clientY}
 }
 function toggle(k:string){
  active=active.includes(k)?active.filter(v=>v!==k):[...active,k]
  cluster=[];chosen=-1;follow=false;size=30
 }
 $effect(()=>{term=query;cluster=[];size=30})
 $effect(()=>{if(follow&&selected)center(selected)})
 $effect(()=>{
  const ctrl=new AbortController()
  let url=''
  base=''
  if(layer==='tiles'){
   if(!Object.keys(tiles).length)read('media?file=tiles.json',ctrl.signal).then(v=>{if(!ctrl.signal.aborted)tiles=v}).catch(()=>{if(!ctrl.signal.aborted)base='error'})
   return ()=>ctrl.abort()
  }
  fetch(media(paper?'atlas.png':'relief.jpg'),{credentials:location.origin==='https://l2-world.etk3.xyz'?'omit':'same-origin',signal:AbortSignal.any([ctrl.signal,AbortSignal.timeout(35000)])}).then(r=>{if(!r.ok)throw Error();return r.blob()}).then(b=>{if(!ctrl.signal.aborted)base=url=URL.createObjectURL(b)}).catch(()=>{if(!ctrl.signal.aborted)base='error'})
  return ()=>{ctrl.abort();if(url)URL.revokeObjectURL(url)}
 })
 onMount(()=>{
  const ctrl=new AbortController()
  let timer:number
  async function poll(){
   try{
    const v=await read('actors?server_id='+server,ctrl.signal)
    if(ctrl.signal.aborted)return
    if(v.server!==server)throw Error()
    actors=v.actors.sort((a:Actor,b:Actor)=>priority(b)-priority(a)||a.name.localeCompare(b.name)||a.id-b.id)
    stamp=new Date(v.at).toLocaleTimeString();failed=false
    if(!actors.some(a=>a.id===chosen)){chosen=-1;follow=false}
   }catch{if(!ctrl.signal.aborted){actors=[];chosen=-1;cluster=[];follow=false;stamp='';failed=true}}
   finally{if(!ctrl.signal.aborted)timer=window.setTimeout(poll,failed?4000:1500)}
  }
  void poll()
  return ()=>{ctrl.abort();clearTimeout(timer)}
 })
 const classes:Record<number,string>={0:'Human Fighter',10:'Human Mystic',18:'Elven Fighter',25:'Elven Mystic',31:'Dark Fighter',38:'Dark Mystic',44:'Orc Fighter',49:'Orc Mystic',53:'Dwarven Fighter'}
</script>
<div class="layout">
 <div class="left">
  <div class="filters">
   {#each Object.keys(colors) as k}
    <button aria-pressed={active.includes(k)} onclick={()=>toggle(k)}><i style:background={colors[k]}></i>{types[k]} <b>{actors.filter(a=>a.kind===k).length}</b></button>
   {/each}
  </div>
  <input type="search" placeholder={t('Имя, тип или ID объекта…','Search name, type or ID…')} bind:value={term} oninput={()=>{cluster=[];size=30;chosen=-1;follow=false}}/>
  <div class="filters">
   <select aria-label={t('Город','Town')} onchange={e=>{const p=towns[Number(e.currentTarget.value)];if(p){center(p);zoom=8;follow=false;cluster=[];chosen=-1}e.currentTarget.value='-1'}}>
    <option value="-1">{t('Перейти в город','Go to town')}</option>
    {#each towns as p,i}<option value={i}>{town(p.name)}</option>{/each}
   </select>
   <button onclick={()=>{reset();active=Object.keys(colors);chosen=-1;term=''}}>{t('Весь мир','Whole world')}</button>
   <button onclick={locateBots} disabled={!actors.some(a=>a.kind==='bot')}>{t('Найти ботов','Locate bots')}</button>
   <button aria-pressed={labels} onclick={()=>labels=!labels}>{t('Города','Places')}</button>
   <select aria-label={t('Слой','Layer')} bind:value={layer}><option value="tiles">L2Solo</option><option value="terrain">{t('Рельеф C6','C6 terrain')}</option><option value="paper">{t('Атлас C6','C6 atlas')}</option></select>
  </div>
  <div class="stage" role="group" aria-label={t('Карта мира','World map')} bind:clientWidth={width} bind:clientHeight={height} onwheel={wheel} onpointerdown={down} onpointermove={move} onlostpointercapture={()=>drag=undefined} onpointerup={()=>drag=undefined}>
   {#if layer==='tiles' && Object.keys(tiles).length}
   {#each Object.entries(tiles) as [key,data]}
    {@const xy=key.split('_').map(Number)}
    {@const pos=screen({x:(xy[0]-20)*32768,y:(xy[1]-18)*32768})}
    {@const edge=32768*scale}
    {#if pos.x+edge>0&&pos.y+edge>0&&pos.x<width&&pos.y<height}
     <img alt="" draggable="false" src={'data:image/webp;base64,'+data} style:left={pos.x+'px'} style:top={pos.y+'px'} style:width={edge+0.6+'px'} style:height={edge+0.6+'px'}/>
    {/if}
   {/each}
   {:else if base && base!=='error'}
    <img alt="" draggable="false" src={base} style:left={width/2-(cx+(paper?130000:131072))*scale+'px'} style:top={height/2-(cy+(paper?260000:262144))*scale+'px'} style:width={(paper?362400:360448)*scale+'px'} style:height={(paper?524000:524288)*scale+'px'}/>
   {:else}<span class="notice">{base?t('Слой недоступен','Layer unavailable'):t('Загрузка карты…','Loading map…')}</span>{/if}
   {#if labels&&!paper}{#each towns as p}
    <span class="town" style:left={screen(p).x+'px'} style:top={screen(p).y+'px'}>{town(p.name)}</span>
   {/each}{/if}
   {#each groups as g}
    {@const first=g.items[0]}
    <button class="pin" class:bot={first.kind==='bot'} class:multi={g.items.length>1} class:chosen={g.items.some(a=>a.id===chosen)} style:left={g.x+'px'} style:top={g.y+'px'} style:background={colors[first.kind]} title={types[first.kind]+' · '+first.name+' · '+g.items.length} aria-label={g.items.length>1?t('Группа ','Group ')+g.items.length:first.name+' #'+first.id} onclick={()=>select(g)}>{g.items.length>1?g.items.length:''}</button>
   {/each}
   <div class="zoom"><button aria-label={t('Приблизить','Zoom in')} onclick={()=>magnify(1.7)}>+</button><button aria-label={t('Отдалить','Zoom out')} onclick={()=>magnify(1/1.7)}>−</button></div>
   <span class="stamp">{failed?t('Нет связи с сервером','Server unavailable'):t('Снимок','Snapshot')} {stamp}</span>
  </div>
 </div>
 <div class="right">
  {#if selected}
   <article class="card">
    <button class="close" aria-label={t('Закрыть','Close')} onclick={()=>{chosen=-1;follow=false}}>×</button>
    <small>{t('Выбранный объект','Selection')} · #{selected.id}</small>
    <h2>{selected.name}{#if selected.kind==='bot'} <span>· {t('Бот','Bot')}</span>{/if}</h2>
    <p>{character(selected)?classes[selected.template??0]??selected.template:selected.role} · {t('Ур.','Lv.')} {selected.level}</p>
    {#if selected.maxHP}<progress value={selected.hp??0} max={selected.maxHP}></progress>{selected.hp??0} / {selected.maxHP} HP{/if}
    {#if selected.revive}<p>{t('Возрождение','Respawn')} {new Date(selected.revive).toLocaleTimeString()}</p>{/if}
    <p class="coords">X {selected.x}　Y {selected.y}　Z {selected.z}</p>
    <div class="filters">
     <button aria-pressed={follow} onclick={()=>follow=!follow}>{t('Следить','Follow')}</button>
     {#if !character(selected)}<button onclick={()=>jump('npcs',String(selected?.template))}>{t('Справочник','Database')} ↗</button>{/if}
    </div>
   </article>
  {:else}
   <article><small>{t('Население мира','World population')}</small><h2>{actors.length.toLocaleString()} <span>{t('объектов','actors')}</span></h2>
    {#each Object.keys(colors) as k}<div class="bar"><span>{types[k]}</span><div><b style:width={100*actors.filter(a=>a.kind===k).length/Math.max(1,actors.length)+'%'} style:background={colors[k]}></b></div></div>{/each}
   </article>
  {/if}
  <article class="list">
   <strong>{cluster.length?t('В группе','Cluster'):t('Объекты','Actors')} · {listed.length}</strong>
   {#if cluster.length}<button onclick={()=>cluster=[]}>{t('Все','All')}</button>{/if}
   {#each listed.slice(0,size) as a (a.id)}
    <button class="actor" class:current={a.id===chosen} onclick={()=>focus(a)}><i style:background={colors[a.kind]}></i><span><b>{a.name}</b><br/>{a.kind==='bot'?t('Бот','Bot'):a.role??t('Игрок','Player')} · {t('ур.','Lv.')} {a.level}</span><em>#{a.id}</em></button>
   {:else}<p>{t('Нет объектов по фильтру','No results')}</p>{/each}
   {#if listed.length>size}<button onclick={()=>size+=30}>{t('Показать ещё','Load more')}</button>{/if}
  </article>
 </div>
</div>
<style>
.layout{display:grid;grid-template-columns:minmax(0,1fr) clamp(270px,25%,390px);gap:18px}
.left,.right{min-width:0;display:flex;flex-direction:column;gap:12px}
.filters{display:flex;gap:7px;flex-wrap:wrap}
.filters button,.filters select{padding:8px;font-size:12px}
i{display:inline-block;width:8px;height:8px;border-radius:50%;margin-right:6px;box-shadow:0 0 0 1px #0002}
.stage{position:relative;overflow:hidden;background:#426e82;border-radius:13px;flex:1;min-height:480px;touch-action:none;cursor:grab;user-select:none;isolation:isolate}
.stage:active{cursor:grabbing}
.stage img,.town{position:absolute;pointer-events:none}
.town{font-weight:700;color:white;font-size:11px;text-shadow:0 1px 3px #000,0 0 4px #000;white-space:nowrap;transform:translate(-50%,17px);z-index:2}
.pin{position:absolute;transform:translate(-50%,-50%);border:2px solid #152e34;box-shadow:0 0 0 2px #ffffff90;border-radius:50%;width:15px;height:15px;padding:0;color:#112630;font-size:11px;font-weight:800}
.pin.bot{z-index:2;width:20px;height:20px;box-shadow:0 0 0 2px #fff3bd,0 0 12px 4px #ffc22195}
.pin.multi{width:32px;height:32px}
.pin:hover,.pin.chosen{box-shadow:0 0 0 4px #fff;z-index:3}
.zoom,.stamp,.notice{position:absolute;z-index:4;border-radius:7px;overflow:hidden;box-shadow:var(--shadow)}
.zoom{top:14px;left:14px;display:grid}
.zoom button{border-radius:0;font-size:18px;padding:6px 12px}
.stamp,.notice{background:#102326e8;color:white;padding:8px 12px;bottom:12px;right:12px;font-size:11px}
.notice{bottom:50%;right:35%}
article{padding:18px}
h2{font-size:30px;margin:12px 0}
h2 span,em,.actor span,.bar{font:12px system-ui;color:var(--muted)}
.bar{display:flex;align-items:center;justify-content:space-between;margin:9px 0}
.bar div{width:50%;background:var(--bar-track);border-radius:6px;overflow:hidden}
.bar b{display:block;height:6px}
.card h2{font-size:25px;overflow-wrap:anywhere}
.close{float:right;padding:1px 7px;font-size:18px}
progress{width:100%;accent-color:var(--green)}
.coords{font:12px monospace}
.list{overflow:auto;height:clamp(300px,calc(100vh - 350px),720px)}
.actor{width:100%;border:0;display:flex;text-align:left;align-items:center;gap:5px;padding:11px 0;background:none}
.actor b{color:var(--text);line-height:1.8}
.actor em{margin-left:auto;font-size:10px}
@media(max-width:1100px){.layout{grid-template-columns:1fr}.stage{height:60vh;flex:auto}.right{display:grid;grid-template-columns:1fr 1fr}.list{height:300px}}
@media(max-width:620px){.right{display:flex}.stage{min-height:360px}.filters select{max-width:145px}}
</style>
