// Panel sizes and places, and the window's own edges. Go keeps the result between runs.
const cols = $('cols')
const GAP = 8, SPLIT = 0.54
const LEAST = { row: [280, 280], column: [150, 232] } // [Available, This update], in px
const layout = { row: SPLIT, column: SPLIT, stacked: false, swapped: false } // row and column: the share Available gets

const inner = () => { const r = cols.getBoundingClientRect(); return { left: r.left + 8, top: r.top, width: r.width - 16, height: r.height - 8 } }
const narrow = () => cols.clientWidth - 16 < LEAST.row[0] + LEAST.row[1] + GAP
const way = () => (layout.stacked || narrow() ? 'column' : 'row')

function place() {
  const w = way(), share = layout[w], [a, b] = LEAST[w]
  const tracks = [`minmax(${a}px,${share * 100}fr)`, `minmax(${b}px,${(1 - share) * 100}fr)`]
  if (layout.swapped) tracks.reverse()
  const line = tracks.join(` ${GAP}px `)
  cols.style.gridTemplateColumns = w === 'row' ? line : 'minmax(0,1fr)'
  cols.style.gridTemplateRows = w === 'row' ? 'minmax(0,1fr)' : line
  cols.classList.toggle('stacked', w === 'column')
  cols.classList.toggle('swap', layout.swapped)
  $('bar').setAttribute('aria-orientation', w === 'row' ? 'vertical' : 'horizontal')
  $('bar').setAttribute('aria-valuenow', Math.round(share * 100))
  $('turn').hidden = narrow()
  const icon = w === 'row' ? 'stack' : 'cols'
  if ($('turn').dataset.icon !== icon) {
    $('turn').dataset.icon = icon
    $('turn').innerHTML = svg(icon)
    $('turn').title = w === 'row' ? 'Stack the panels' : 'Put the panels side by side'
    $('turn').setAttribute('aria-label', $('turn').title)
  }
}

let saving
function save() {
  clearTimeout(saving)
  saving = setTimeout(async () => {
    const full = await rt.WindowIsMaximised()
    api.SaveLayout({ ...layout, width: full ? 0 : innerWidth, height: full ? 0 : innerHeight }).catch(() => {})
  }, 300)
}

// The panels glide to their new places; their sizes change at once, so text never stretches.
function rearrange(change) {
  ;[...moving.keys()].forEach(settle)
  const pans = [$('from'), $('to')], was = pans.map(p => p.getBoundingClientRect())
  change()
  place()
  save()
  if (calm.matches) return
  pans.forEach((p, k) => {
    const now = p.getBoundingClientRect(), x = was[k].left - now.left, y = was[k].top - now.top
    if (x || y) p.animate([{ transform: `translate(${x}px,${y}px)` }, { transform: 'none' }], { duration: 180, easing: GLIDE })
  })
}

function setShare(px) {
  const w = way(), box = inner(), room = (w === 'row' ? box.width : box.height) - GAP
  const [a, b] = LEAST[w]
  layout[w] = Math.min(Math.max(px, a), Math.max(a, room - b)) / room
  place()
}

const bar = $('bar')
bar.addEventListener('pointerdown', e => {
  if (e.button) return
  e.preventDefault()
  ;[...moving.keys()].forEach(settle)
  const w = way(), at = w === 'row' ? 'clientX' : 'clientY', side = w === 'row' ? 'width' : 'height'
  const start = e[at], size = $('from').getBoundingClientRect()[side], sign = layout.swapped ? -1 : 1
  bar.setPointerCapture(e.pointerId)
  $('win').classList.add('sizing')
  $('win').style.cursor = w === 'row' ? 'col-resize' : 'row-resize'
  const move = e => setShare(size + (e[at] - start) * sign)
  const end = () => {
    bar.removeEventListener('pointermove', move)
    bar.removeEventListener('lostpointercapture', end)
    $('win').classList.remove('sizing')
    $('win').style.cursor = ''
    save()
  }
  bar.addEventListener('pointermove', move)
  bar.addEventListener('lostpointercapture', end)
})
bar.addEventListener('dblclick', () => { layout[way()] = SPLIT; place(); save() })
bar.addEventListener('keydown', e => {
  const step = { ArrowLeft: -24, ArrowUp: -24, ArrowRight: 24, ArrowDown: 24 }[e.key]
  if (!step) return
  e.preventDefault()
  const size = $('from').getBoundingClientRect()[way() === 'row' ? 'width' : 'height']
  setShare(size + (layout.swapped ? -step : step))
  save()
})

// Carry a panel by its header: the nearest edge under the pointer is where it lands.
function target(e) {
  const b = inner(), x = (e.clientX - b.left) / b.width, y = (e.clientY - b.top) / b.height
  const ways = [['top', y], ['bottom', 1 - y]]
  if (!narrow()) ways.push(['left', x], ['right', 1 - x])
  return ways.sort((p, q) => p[1] - q[1])[0][0]
}
function preview(edge, pan) {
  const b = inner(), win = $('win').getBoundingClientRect(), half = edge === 'left' || edge === 'right'
  const from = pan.id === 'from', share = layout[half ? 'row' : 'column'], [a, c] = LEAST[half ? 'row' : 'column']
  const room = (half ? b.width : b.height) - GAP, first = Math.min(Math.max(share * room, a), Math.max(a, room - c))
  const part = from ? first : room - first, w = half ? part : b.width, h = half ? b.height : part
  $('drop').style.cssText = `left:${b.left - win.left + (edge === 'right' ? b.width - w : 0)}px;top:${b.top - win.top + (edge === 'bottom' ? b.height - h : 0)}px;width:${w}px;height:${h}px`
}
for (const pan of [$('from'), $('to')]) {
  const head = pan.querySelector('header')
  head.addEventListener('pointerdown', e => {
    if (e.button || e.target.closest('button,label,input') || phase === 'busy') return
    const from = [e.clientX, e.clientY]
    let edge
    head.setPointerCapture(e.pointerId)
    const move = e => {
      if (!edge && Math.hypot(e.clientX - from[0], e.clientY - from[1]) < 8) return
      if (!edge) { $('win').classList.add('carry'); pan.classList.add('held') }
      const next = target(e)
      if (next !== edge) preview(edge = next, pan)
    }
    const stop = land => {
      head.removeEventListener('pointermove', move)
      head.removeEventListener('pointerup', drop)
      head.removeEventListener('lostpointercapture', cancel)
      removeEventListener('keydown', key, true)
      $('win').classList.remove('carry')
      pan.classList.remove('held')
      if (!land || !edge) return
      const first = edge === 'left' || edge === 'top'
      const stacked = edge === 'top' || edge === 'bottom'
      rearrange(() => {
        layout.swapped = first !== (pan.id === 'from')
        if (!narrow()) layout.stacked = stacked // a narrow window stacks by itself; keep the wide choice
      })
    }
    const drop = () => stop(true), cancel = () => stop(false)
    const key = e => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); stop(false) } }
    head.addEventListener('pointermove', move)
    head.addEventListener('pointerup', drop)
    head.addEventListener('lostpointercapture', cancel)
    addEventListener('keydown', key, true)
  })
}
$('turn').onclick = () => rearrange(() => { layout.stacked = !layout.stacked })

// Wails' own edges are 6px and its cursor never shows over the page, so the window has real ones.
// The bottom corners carry a grip you can see. The top ones stay small, clear of the buttons there.
const E = 7, TOP = 16, GRIP = 28
const edges = {
  n: `top:0;left:${TOP}px;right:${TOP}px;height:${E}px`, s: `bottom:0;left:${GRIP}px;right:${GRIP}px;height:${E}px`,
  w: `left:0;top:${TOP}px;bottom:${GRIP}px;width:${E}px`, e: `right:0;top:${TOP}px;bottom:${GRIP}px;width:${E}px`,
  nw: `top:0;left:0;width:${TOP}px;height:${TOP}px;clip-path:polygon(0 0,100% 0,0 100%)`, ne: `top:0;right:0;width:${TOP}px;height:${TOP}px;clip-path:polygon(0 0,100% 0,100% 100%)`,
  sw: `bottom:0;left:0;width:${GRIP}px;height:${GRIP}px`, se: `bottom:0;right:0;width:${GRIP}px;height:${GRIP}px`,
}
// Two-way arrows: themes draw se-resize and friends as a one-sided corner that is hard to read.
const arrows = { n: 'ns', s: 'ns', w: 'ew', e: 'ew', nw: 'nwse', se: 'nwse', ne: 'nesw', sw: 'nesw' }
for (const [dir, css] of Object.entries(edges)) {
  const i = document.createElement('i')
  i.style.cssText = `${css};cursor:${arrows[dir]}-resize`
  if (dir === 'se' || dir === 'sw') {
    i.className = `grip ${dir}`
    i.title = 'Drag to resize the window'
    i.innerHTML = '<svg viewBox="0 0 28 28" aria-hidden="true"><path d="M22.8 15.9A11.5 11.5 0 0 1 15.9 22.8"/></svg>'
  }
  i.addEventListener('mousedown', e => {
    if (e.button) return
    e.preventDefault()
    e.stopPropagation() // or Wails would start a second resize from the same press
    window.WailsInvoke('resize:' + dir + '-resize')
  })
  $('edges').append(i)
}

addEventListener('resize', () => { ;[...moving.keys()].forEach(settle); place(); save() })

cols.classList.add('wait')
api.Layout().then(l => { for (const k in layout) if (typeof l?.[k] === typeof layout[k]) layout[k] = l[k] }).catch(() => {})
  .then(() => { place(); cols.classList.remove('wait') })
