// Not named go or runtime at top level: those are the globals Wails puts its bindings in.
const api = window.go.main.App, rt = window.runtime
const $ = id => document.getElementById(id)
const rows = () => [...document.querySelectorAll('.body > .row')]
const svg = name => `<svg viewBox="0 0 24 24" aria-hidden="true">${ICONS[name]}</svg>`
const esc = s => String(s).replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`)
const calm = matchMedia('(prefers-reduced-motion: reduce)')

const views = {
  update: { items: null, picked: new Set(), load: () => api.Updates(), plan: ids => api.PlanUpdate(ids), run: (i, x) => api.Update(i, x) },
  remove: { items: null, picked: new Set(), load: () => api.Installed(), plan: ids => api.PlanRemove(ids), run: (i, x) => api.Remove(i, x) },
}
let mode = 'update'
let phase = 'pick' // pick, busy, done
let checking = false
let note = null // { text, err }
let plan = Promise.resolve({ extra: [], blocked: '' })
let planTurn = 0
let planBytes = 0 // the real download, once apt has worked it out
let running = []
const nodes = new Map() // row id -> its element, kept so a click never rebuilds a row or reloads an icon

const view = () => views[mode]
// In the order they were picked, so a new pick always lands at the end.
const chosen = () => [...view().picked].map(id => (view().items || []).find(i => i.id === id)).filter(Boolean)

function size(n) {
  if (!n) return ''
  if (n < 1e6) return Math.max(1, Math.round(n / 1e3)) + ' KB'
  if (n < 1e8) return (n / 1e6).toFixed(1) + ' MB'
  return n < 1e9 ? Math.round(n / 1e6) + ' MB' : (n / 1e9).toFixed(1) + ' GB'
}

// Debian's epoch ("2:") and packaging suffix ("-0ubuntu3") say nothing to a person, unless they are all that changed.
const short = v => v.replace(/^\d+:/, '').replace(/\+(dfsg|really)[^-]*/, '').replace(/-[^-]*$/, '')
function versions(i) {
  const a = short(i.from), b = short(i.to)
  return a === b ? `${i.from} → ${i.to}` : `${a} → ${b}`
}
const sources = { apt: 'apt', snap: 'Snap', flatpak: 'Flatpak' }

function sub(i) {
  if (mode === 'remove') return `${sources[i.kind]} · ${esc(short(i.from))}`
  const sec = i.security ? '<span class="sec">Security</span> · ' : ''
  return i.packages.length > 1 ? `${sec}${i.packages.length} packages` : sec + esc(versions(i))
}

const glyphs = { krb5: 'key', samba: 'share', curl: 'down', 'linux-meta': 'chip', openssl: 'shield' }

function row(i) {
  const key = JSON.stringify(i), old = nodes.get(i.id)
  if (old?.key === key) return old.el
  const el = document.createElement('button')
  el.className = 'row'
  el.dataset.id = i.id
  el.title = i.packages.join(', ')
  const icon = i.icon ? `<span class="ic"><img src="${esc(i.icon)}" alt="" draggable="false" decoding="sync"></span>`
    : `<span class="ic gl">${svg(glyphs[i.id.split(':')[1]] || 'pack')}</span>`
  el.innerHTML = `${icon}<span class="tx"><b class="cut">${esc(i.name)}</b><span class="sub num cut">${sub(i)}</span></span><span class="end num">${size(i.bytes)}</span><span class="mv">${svg('add')}${svg('tick')}<svg class="ring" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="9" pathLength="1"/></svg></span>`
  nodes.set(i.id, { key, el })
  return el
}

const empty = (title, text = '') => `<div class="none"><b>${title}</b>${text && `<span>${text}</span>`}</div>`

// Puts exactly these rows in the panel, touching nothing when they are already there.
function show(side, items, message) {
  const want = items.map(row), keep = new Set(want)
  if (want.length) {
    // Only rows that came or went are moved: re-inserting them all costs a full layout.
    for (const n of [...side.children]) if (!keep.has(n)) n.remove()
    want.forEach((n, k) => { if (side.children[k] !== n) side.insertBefore(n, side.children[k] || null) })
  } else if (side.dataset.none !== message || !side.querySelector('.none')) side.innerHTML = message
  side.dataset.none = want.length ? '' : message
}

function lists() {
  const { items, picked } = view()
  const find = $('find').value.trim().toLowerCase()
  const left = (items || []).filter(i => !picked.has(i.id) && (mode === 'update' || (i.name + ' ' + i.packages).toLowerCase().includes(find)))
  show($('left'), left, !items ? empty(mode === 'update' ? 'Looking for updates…' : 'Finding your apps…')
    : mode === 'update' ? (items.length ? empty('Everything is in this update') : empty('Everything is up to date', checking ? 'Checking for anything newer…' : ''))
    : find ? empty('No app matches', 'Try another name') : empty('Nothing left to choose'))
  show($('right'), chosen(), mode === 'update'
    ? empty('Nothing chosen', items && !items.length ? '' : 'Click an update to add it') : empty('Nothing chosen', 'Click an app to add it'))
}

function sync() {
  const list = chosen(), all = view().items || [], up = mode === 'update'
  $('win').classList.toggle('busy', phase !== 'pick')
  $('win').classList.toggle('removing', !up)
  document.querySelectorAll('#modes button').forEach(b => b.setAttribute('aria-pressed', b.dataset.mode === mode))
  $('lt').textContent = up ? 'Available' : 'Installed'
  $('rt').textContent = up ? 'This update' : 'To uninstall'
  $('all').hidden = !up || list.length === all.length
  $('findbox').hidden = up
  $('clear').hidden = !list.length
  $('refresh').classList.toggle('spin', checking)
  const bytes = size((up && list.length && planBytes) || list.reduce((n, i) => n + i.bytes, 0))
  $('count').textContent = phase === 'busy' ? 'Keep this window open' : phase === 'done' ? 'Finished' : list.length ? `${list.length} of ${all.length} chosen` : ''
  $('size').textContent = phase === 'done' || !bytes ? '' : bytes + (up ? ' to download' : ' to free')
  if ($('note').textContent !== (note?.text || '')) $('note').textContent = note?.text || ''
  $('note').hidden = !note
  $('note').classList.toggle('err', !!note?.err)
  const verb = up ? 'Update' : 'Uninstall'
  $('go').disabled = phase === 'busy' || (phase === 'pick' && !list.length)
  $('go').textContent = phase === 'busy' ? (up ? 'Updating…' : 'Uninstalling…') : phase === 'done' ? 'Done'
    : !list.length ? verb : list.length === 1 ? `${verb} ${list[0].name}` : up && list.length === all.length ? 'Update all' : `${verb} ${list.length}`
}

function draw() { lists(); sync() }

// Motion. A picked row flies to its place in the other panel and the rest close the gap.
// Every move starts from where things are on screen right now, so quick clicks never jump.
const GLIDE = 'cubic-bezier(.32,.72,0,1)'
const moving = new Map() // row id -> { anim, ghost }

function settle(id) {
  const m = moving.get(id)
  if (!m) return
  moving.delete(id)
  m.anim.cancel()
  m.ghost?.remove()
  if (m.ghost) m.row.style.visibility = ''
}

function animate(change, still) {
  if (still || calm.matches) { [...moving.keys()].forEach(settle); change(); return }
  const was = new Map()
  for (const r of rows()) {
    const id = r.dataset.id
    was.set(id, { side: r.parentNode, at: (moving.get(id)?.ghost || r).getBoundingClientRect() })
  }
  ;[...moving.keys()].forEach(settle)
  change()
  const frame = { left: $('left').getBoundingClientRect(), right: $('right').getBoundingClientRect() }
  const now = rows().map(r => [r, r.getBoundingClientRect()]) // read everything first, then write
  const seen = (b, f) => b.bottom > f.top && b.top < f.bottom
  let flights = 0
  for (const [r, to] of now) {
    const from = was.get(r.dataset.id)
    if (!from) continue
    const f = frame[r.parentNode.id]
    if (from.side !== r.parentNode) {
      if ((seen(from.at, frame[from.side.id]) || seen(to, f)) && flights++ < 12) fly(r, from.at, to, f)
    } else if (Math.abs(from.at.top - to.top) > .5 && (seen(from.at, f) || seen(to, f))) {
      const id = r.dataset.id
      const anim = r.animate([{ transform: `translateY(${from.at.top - to.top}px)` }, { transform: 'none' }], { duration: 150, easing: GLIDE })
      moving.set(id, { anim, row: r })
      anim.onfinish = () => moving.get(id)?.anim === anim && moving.delete(id)
    }
  }
}

// The panels clip what's inside them, so the flight is made by a copy above both.
function fly(r, from, to, frame) {
  const id = r.dataset.id, win = $('win').getBoundingClientRect()
  const top = Math.min(Math.max(to.top, frame.top - to.height), frame.bottom), lands = top === to.top
  const ghost = r.cloneNode(true)
  ghost.classList.add('ghost')
  ghost.classList.toggle('picked', r.parentNode.id === 'left')
  ghost.style.cssText = `left:${to.left - win.left}px;top:${top - win.top}px;width:${to.width}px`
  $('win').append(ghost)
  r.style.visibility = 'hidden'
  const timing = { duration: 170, easing: GLIDE }
  const anim = ghost.animate([{ transform: `translate(${from.left - to.left}px,${from.top - top}px)`, opacity: 1 }, { opacity: 1, offset: .6 }, { transform: 'none', opacity: lands ? 1 : 0 }], timing)
  ghost.offsetWidth
  ghost.classList.toggle('picked') // the plus turns into a cross on the way, and back
  moving.set(id, { anim, ghost, row: r })
  anim.onfinish = () => moving.get(id)?.anim === anim && settle(id)
}

const listed = names => names.length > 8 ? `${names.slice(0, 8).join(', ')} and ${names.length - 8} more` : names.join(', ')
function extraText(extra, up) {
  const adds = extra.filter(e => e.startsWith('installs ')).map(e => e.slice(9))
  const rest = extra.filter(e => !e.startsWith('installs '))
  return [rest.length && `${up ? 'Also updates or installs' : 'Also removes'} ${listed(rest)}`, adds.length && `Also installs ${listed(adds)}`].filter(Boolean).join('. ')
}

// Ask apt what else the choice would touch. `added` is the row to hand back if apt's answer is no.
function replan(added) {
  const turn = ++planTurn, v = view(), ids = [...v.picked]
  planBytes = 0
  if (!ids.length) { plan = Promise.resolve({ extra: [], blocked: '' }); return }
  plan = v.plan(ids).catch(e => ({ extra: [], blocked: String(e) }))
  plan.then(p => {
    if (turn !== planTurn || v !== view() || phase !== 'pick') return
    if (p.blocked && added) {
      const name = v.items.find(i => i.id === added)?.name
      v.picked.delete(added)
      note = { text: `${name} stays. ${p.blocked}.`, err: true }
      animate(draw)
      replan2()
      return
    }
    const text = p.blocked ? p.blocked + '.' : extraText(p.extra, mode === 'update')
    planBytes = p.bytes || 0
    if (text || !note?.err) note = text ? { text, err: !!p.blocked } : null
    sync()
  })
}
function replan2() { const keep = note; replan(); if (!view().picked.size) note = keep; sync() }

function pick(id, el) {
  if (phase !== 'pick') return
  const v = view(), add = !v.picked.has(id)
  const side = el.parentNode, at = [...side.children].indexOf(el), keyboard = el.matches(':focus-visible')
  add ? v.picked.add(id) : v.picked.delete(id)
  note = null
  animate(draw, keyboard)
  if (add) $('right').scrollTop = $('right').scrollHeight
  if (keyboard) (side.children[at] || side.lastElementChild)?.focus?.()
  replan(add ? id : null)
}

async function load(name = mode) {
  const v = views[name]
  try {
    v.items = await v.load()
    const ids = new Set(v.items.map(i => i.id))
    v.picked.forEach(id => ids.has(id) || v.picked.delete(id))
  } catch (e) {
    v.items ||= []
    if (name === mode) note = { text: String(e), err: true }
  }
  if (name === mode && phase === 'pick') { draw(); if (v.picked.size) replan() }
}

async function refresh() {
  if (checking || phase !== 'pick') return
  checking = true
  if (mode === 'update') note = null
  draw()
  let failed
  try { await api.Refresh() } catch (e) { failed = String(e) }
  checking = false
  if (failed && mode === 'update' && phase === 'pick') note = { text: failed, err: true }
  if (phase === 'pick') { await load('update'); sync() }
}

function ask(list, extra) {
  const more = extraText(extra, false)
  $('askt').textContent = list.length === 1 ? `Uninstall ${list[0].name}?` : `Uninstall ${list.length} apps?`
  $('askb').innerHTML = (list.length > 1 ? `<p><b>${esc(list.map(i => i.name).join(', '))}</b></p>` : '')
    + (more ? `<p><b>${esc(more)}.</b></p>` : '')
    + (list.some(i => i.kind !== 'snap') ? '<p>Your own files and settings stay in your home folder.</p>' : '')
    + (list.some(i => i.kind === 'snap') ? '<p>Snap apps also lose their settings. Snap normally keeps a backup of them for 31 days.</p>' : '')
  $('ask').classList.add('open')
  $('no').focus()
  return new Promise(done => {
    const end = ok => { $('ask').classList.remove('open'); removeEventListener('keydown', key, true); $('go').focus(); done(ok) }
    const key = e => {
      if (e.key === 'Escape') { e.preventDefault(); end(false) }
      if (e.key === 'Tab') { e.preventDefault(); (document.activeElement === $('no') ? $('yes') : $('no')).focus() }
    }
    addEventListener('keydown', key, true)
    $('no').onclick = () => end(false)
    $('yes').onclick = () => end(true)
    $('ask').onclick = e => e.target === $('ask') && end(false)
  })
}

async function start() {
  if (phase === 'done') return finish()
  if (phase !== 'pick') return
  const v = view(), list = chosen(), ids = list.map(i => i.id)
  if (!ids.length) return
  phase = 'busy' // holds the choice still while apt's answer comes in
  sync()
  const p = await plan
  phase = 'pick'
  if (p.blocked) { note = { text: p.blocked + '.', err: true }; return sync() }
  if (mode === 'remove') { sync(); if (!await ask(list, p.extra)) return }
  phase = 'busy'; note = null; running = list
  ;[...moving.keys()].forEach(settle)
  parts.clear()
  list.forEach(i => nodes.get(i.id)?.el.classList.add('run'))
  sync()
  try {
    await v.run(ids, p.extra)
    list.forEach(i => fill(i, 1, mode === 'update' ? 'Updated' : 'Removed', true))
    phase = 'done'
    sync()
  } catch (e) {
    phase = 'pick'
    list.forEach(i => nodes.delete(i.id))
    await load()
    note = { text: String(e).replace(/^./, c => c.toUpperCase()) + '.', err: true }
    sync()
  }
}

async function finish() {
  running.forEach(i => nodes.delete(i.id))
  view().picked.clear()
  views.update.items = views.remove.items = null
  phase = 'pick'; note = null
  draw(); replan()
  await load()
}

const parts = new Map() // row id -> how far along it is, 0 to 1

function fill(item, part, text, fin) {
  parts.set(item.id, part)
  const r = rows().find(r => r.dataset.id === item.id)
  if (!r) return
  r.style.setProperty('--p', part)
  if (text) r.querySelector('.end').textContent = text
  r.classList.toggle('fin', !!fin)
}

rt.EventsOn('progress', p => {
  if (phase !== 'busy') return
  const up = mode === 'update'
  const list = running.filter(i => p.id ? i.id === p.id : i.kind === 'apt')
  for (const i of list) {
    if (p.done) fill(i, 1, up ? 'Updated' : 'Removed', true)
    else if (p.phase === 'download') fill(i, p.percent / 100 * .7)
    else if (p.phase === 'install') fill(i, .7 + p.percent / 100 * .3, 'Installing')
    else fill(i, p.percent / 100, 'Removing')
  }
  const all = running.reduce((n, i) => n + (parts.get(i.id) || 0), 0) / running.length
  $('go').textContent = `${up ? 'Updating' : 'Uninstalling'}… ${Math.round(all * 100)}%`
  const total = planBytes || running.reduce((n, i) => n + i.bytes, 0)
  if (up) $('size').textContent = p.phase === 'download' && total ? `${size(total * p.percent / 100)} of ${size(total)}` : ''
})

$('modes').addEventListener('click', e => {
  const m = e.target.dataset.mode
  if (!m || m === mode || phase !== 'pick') return
  mode = m; note = null; $('find').value = ''
  animate(draw, true); replan()
  $('left').scrollTop = 0
  if (e.detail) for (const id of ['left', 'right']) $(id).animate([{ opacity: 0 }, { opacity: 1 }], { duration: 80, easing: 'ease-out' })
  if (!view().items) load()
})
for (const id of ['left', 'right']) $(id).addEventListener('click', e => { const r = e.target.closest('.row'); if (r) pick(r.dataset.id, r) })
$('all').onclick = () => { if (phase !== 'pick') return; view().items.forEach(i => view().picked.add(i.id)); note = null; animate(draw); replan() }
$('clear').onclick = () => { if (phase !== 'pick') return; view().picked.clear(); note = null; animate(draw); replan() }
$('go').onclick = start
$('refresh').onclick = () => { if (mode === 'remove') { views.remove.items = null; note = null; draw(); load() } else refresh() }
$('find').addEventListener('input', () => { animate(lists, true); $('left').scrollTop = 0 })
addEventListener('keydown', e => {
  if (e.ctrlKey && e.key === 'f' && mode === 'remove') { e.preventDefault(); $('find').focus() }
  if (e.key === 'Escape' && document.activeElement === $('find')) { $('find').value = ''; lists() }
})
addEventListener('contextmenu', e => e.preventDefault())

const square = async () => $('win').classList.toggle('full', await rt.WindowIsMaximised())
const maximise = () => { rt.WindowToggleMaximise(); setTimeout(square, 150) }
$('min').onclick = () => rt.WindowMinimise()
$('max').onclick = maximise
$('close').onclick = () => rt.Quit()
$('tb').addEventListener('dblclick', e => e.target.closest('button') || maximise())
addEventListener('resize', square)

document.querySelectorAll('[data-icon]').forEach(e => { e.innerHTML = svg(e.dataset.icon) })
api.Dark().then(d => document.documentElement.classList.toggle('light', !d))
draw()
load().then(refresh).finally(() => $('win').classList.remove('fresh'))
