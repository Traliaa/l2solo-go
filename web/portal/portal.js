'use strict'
const el = id => document.getElementById(id)
const account = el('account'), form = el('signup')
const standalone = location.pathname === '/observer'
let profile = {}, selected = standalone ? Number(new URLSearchParams(location.search).get('server')) : 0, worlds = []
if (standalone) {
  document.body.classList.add('standalone')
  document.title='L2Solo · World Observer'
}
async function load(path) {
  const res = await fetch('/api/' + path, {signal: AbortSignal.timeout(7000)})
  if (!res.ok) throw Error()
  return res.json()
}
function locationChanged() {
  if (location.hash === '#account' && !account.open) account.showModal()
  if (location.hash !== '#account' && account.open) account.close()
}
window.addEventListener('hashchange', locationChanged)
el('close').onclick = () => account.close()
account.onclose = () => {
  form.reset()
  el('message').textContent = ''
  if (location.hash === '#account') history.replaceState(null, '', location.pathname+location.search)
}
const error = new URLSearchParams(location.search).get('login')
if (error) {
  el('message').textContent = ({offline:'Регистрация временно недоступна. Попробуйте позже.'})[error] || 'Вход не выполнен. Попробуйте ещё раз.'
  history.replaceState(null, '', '/#account')
}
locationChanged()
function renderProfile() {
  el('guest').hidden = !!profile.signedIn
  el('logout').hidden = !profile.signedIn
  form.hidden = !profile.signedIn || !!profile.username
  el('ready').hidden = !profile.username
  el('username').textContent = profile.username || ''
  el('heading').textContent = profile.username ? 'Ваш профиль' : profile.signedIn ? 'Игровой аккаунт' : 'Создать аккаунт'
  el('profile').textContent = profile.signedIn ? 'Профиль' : 'Регистрация'
  if (profile.signedIn) el('start').textContent = profile.username ? 'Мой профиль →' : 'Завершить регистрацию →'
}
async function me() {
  try { profile = await load('me'); renderProfile() }
  catch { el('message').textContent = 'Не удалось загрузить профиль. Обновите страницу.' }
}
me()
el('logout').onclick = async () => {
  try {
    if ((await fetch('/api/logout',{method:'POST'})).ok) {location.replace('/');return}
  } catch {}
  el('message').textContent='Не удалось завершить сеанс.'
}
form.onsubmit = async e => {
  e.preventDefault()
  const msg = el('message'), button = form.querySelector('button')
  if (button.disabled) return
  const {username, password, repeat} = Object.fromEntries(new FormData(form))
  if (password !== repeat) {msg.textContent='Пароли не совпадают.';return}
  button.disabled=true
  msg.textContent='Создаём игровой аккаунт…'
  try {
    const res = await fetch('/api/register',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username,password}),signal:AbortSignal.timeout(8000)})
    if (res.status===201) {
      form.reset()
      msg.textContent='Аккаунт создан.'
      profile.username = username.toLowerCase()
      renderProfile()
    } else {
      msg.textContent=({400:'Проверьте логин и пароль.',401:'Войдите в профиль ещё раз.',409:'Логин занят или профиль уже связан с аккаунтом.',429:'Подождите немного и повторите попытку.'})[res.status] || 'Сервис временно недоступен.'
      if ([401,409].includes(res.status)) await me()
    }
  } catch {msg.textContent='Не удалось получить ответ. Проверьте профиль перед повтором.';await me()}
  finally {button.disabled=false}
}
load('releases').then(files => {
  for (const [edition,client,info] of [['Interlude','Interlude-C6','ilInfo'],['HighFive','HighFive-5','hfInfo']]) {
    const ready=files['Patch-'+edition+'.zip'] && files['Patch-'+edition+'.json']
    const bundle=ready && files[client+'.zip']
    const launcher=ready && files['Solo-'+edition+'.zip']
    for (const [name,available] of [[client,bundle],['Solo-'+edition,launcher]]) {
      const a=document.querySelector('[data-file="'+name+'.zip"]')
      if (available) {
        a.href='/download/'+name+'.zip'
        a.removeAttribute('aria-disabled')
      } else a.title='Загрузка пока недоступна'
    }
    const note=!launcher?'Готовим обновление для этой версии.':!bundle?'Полный клиент готовится. Лаунчер доступен для установленной игры.':'Для новой установки выберите комплект. Если игра уже есть, скачайте только лаунчер.'
    el(info).textContent=note+(edition==='HighFive'?' Игровой мир HF5 ещё не запущен.':'')
  }
  if (files['Interlude-Mac.zip']) {
    const mac=document.querySelector('[data-file="Interlude-Mac.zip"]')
    mac.href='/download/Interlude-Mac.zip'
    mac.hidden=false
  }
}).catch(()=>{el('ilInfo').textContent=el('hfInfo').textContent='Не удалось проверить загрузки.'})
function renderWorld() {
  const world = worlds.find(w=>w.id===selected)
  const snap = world?.snapshot
  el('realm').textContent = world ? 'Interlude · '+world.name : 'Interlude'
  for (const tab of el('worlds').children) tab.setAttribute('aria-pressed',String(+tab.value===selected))
  el('stats').replaceChildren()
  el('empty').hidden=!!snap
  if (!snap) {
    el('fresh').textContent='Нет свежих данных'
    el('empty').textContent='Сводка временно недоступна. Обновляем автоматически.'
    return
  }
  el('fresh').textContent='В эфире · '+new Date(snap.at).toLocaleTimeString('ru-RU')
  for (const [label,key] of [['В игре','players'],['NPC','npcs'],['Живые монстры','alive'],['До возрождения','dead'],['Добыча на земле','ground']]) {
    const div=document.createElement('div'),b=document.createElement('b')
    b.textContent=snap[key].toLocaleString('ru-RU')
    div.append(b,label)
    el('stats').append(div)
  }
}
async function refresh() {
  try { worlds = await load('worlds') } catch { worlds=[] }
  const tabs=el('worlds')
  const signature=JSON.stringify(worlds.map(w=>[w.id,w.name,!!w.snapshot]))
  if (tabs.dataset.key!==signature) {
    tabs.dataset.key=signature
    tabs.replaceChildren()
    if (worlds.length&&!worlds.some(w=>w.id===selected)) selected=worlds[0].id
    for (const world of worlds) {
      const tab=document.createElement('button')
      tab.value=world.id
      if (world.snapshot) tab.append(document.createElement('i'))
      tab.append('#'+world.id+' · '+world.name)
      tab.onclick=()=>{selected=world.id
        if(standalone) history.replaceState(null,'','/observer?server='+selected)
        renderWorld()}
      tabs.append(tab)
    }
  }
  renderWorld()
  setTimeout(refresh,5000)
}
refresh()
