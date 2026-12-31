// The replay on the score page: notes, presses and problem spots on a canvas. The data is `replay` from player.go.
(function () {
  const root = document.getElementById('player'), D = JSON.parse(document.getElementById('playdata').textContent), T = D.Text
  const $ = s => root.querySelector(s), out = n => $(`[data-out=${n}]`), act = n => $(`[data-do=${n}]`)
  const strip = $('.strip canvas'), seek = $('.strip input'), field = $('.playfield')
  const css = getComputedStyle(root), color = n => css.getPropertyValue('--' + n).trim()
  const C = { j: [0, 1, 2, 3, 4, 5].map(i => color('j' + i)), fg: color('fg'), mut: color('mut'), lane: color('soft'), cap: color('grid'), heat: color('heat') }
  // Notes have the colours of the usual 7K skin: 1 3 5 7 blue, 2 6 red, 4 yellow. Other key counts go the same way from the edges in.
  const side = k => Math.min(k, D.Keys - 1 - k), paint = k => D.Keys % 2 && k == D.Keys >> 1 ? '#ffd93d' : side(k) % 2 ? '#ff4d4d' : '#4d9fff'
  const WORTH = [305, 300, 200, 100, 50, 0], MISS = 5, LEAD = 2000 * D.Rate // how long before a spot to start
  const hits = D.Hits.map(([t, end, col, j, err, tail, cause]) => ({ t, end, col, j, err, tail, cause, at: t + (err || 0) * D.Rate }))
  const events = [...hits].sort((a, b) => a.at - b.at || a.j - b.j), misses = hits.filter(h => h.j == MISS)
  const presses = (D.Presses || []).map(([col, a, b]) => ({ col, a, b })) // each with the note it hit, if any
  const heads = Array.from({ length: D.Keys }, (_, k) => hits.filter(h => h.col == k && !h.tail && h.err != null))
  for (const p of presses) p.hit = heads[p.col].find(h => Math.abs(h.at - p.a) <= D.Rate + 1)
  const errors = events.filter(e => e.err != null && !e.tail), reach = Math.max(...errors.map(e => Math.abs(e.err)), 50)
  const spots = [...root.querySelectorAll('.spots button')].map(el => ({ el, a: +el.dataset.seek, b: +el.dataset.end, num: el.dataset.num }))
  const start = hits[0].t - LEAD, end = hits.reduce((m, h) => Math.max(m, h.t, h.end), 0) + 1000 * D.Rate
  let sum = 0, combo = 0, missed = 0
  for (const e of events) { // totals after each judgement, so that any moment can be shown at once
    sum += WORTH[e.j]; e.j == MISS ? (missed++, combo = 0) : combo++
    Object.assign(e, { sum, combo, missed })
  }
  const count = (list, key, t) => { let a = 0, b = list.length; while (a < b) { const m = a + b >> 1; list[m][key] <= t ? a = m + 1 : b = m } return a }
  const clock = t => { const s = Math.max(0, Math.floor(t / 1000)); return Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0') }
  const number = (x, d) => x.toLocaleString(document.documentElement.lang, { minimumFractionDigits: d, maximumFractionDigits: d })

  const song = $('audio'), volume = act('volume')
  let blocked = false // the browser did not let the page make sound; the next click on Play tries again
  let hasSong = false // until it is loaded; the notes do not wait for it
  const noSong = () => { hasSong = false; volume.closest('label').hidden = true; out('nosong').hidden = false }
  song.onerror = noSong
  fetch(song.dataset.src).then(r => r.ok ? r.blob() : Promise.reject(r.status)).then(exact).then(b => { song.src = URL.createObjectURL(b); tune(); hasSong = true }).catch(noSong)

  // exact is the song in a form where a jump lands exactly. In an mp3 of variable bit rate, which has the Xing or VBRI mark
  // in its first frame, right after the ID3 tag, browsers miss by up to 0.3 s, so it is unpacked to WAV.
  async function exact(file) {
    const h = new Uint8Array(await file.slice(0, 10).arrayBuffer()), tag = h[0] == 73 && h[1] == 68 && h[2] == 51 ? 10 + (h[6] << 21 | h[7] << 14 | h[8] << 7 | h[9]) : 0
    if (!/Xing|VBRI/.test(await file.slice(tag, tag + 4096).text())) return file
    const a = await new OfflineAudioContext(2, 1, 44100).decodeAudioData(await file.arrayBuffer()), n = Math.min(2, a.numberOfChannels), size = a.length * n * 2
    const v = new DataView(new ArrayBuffer(44 + size)), text = (at, s) => [...s].forEach((c, i) => v.setUint8(at + i, c.charCodeAt(0)))
    text(0, 'RIFF'); v.setUint32(4, 36 + size, true); text(8, 'WAVEfmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, n, true)
    v.setUint32(24, a.sampleRate, true); v.setUint32(28, a.sampleRate * n * 2, true); v.setUint16(32, n * 2, true); v.setUint16(34, 16, true)
    text(36, 'data'); v.setUint32(40, size, true)
    const pcm = new Int16Array(v.buffer, 44)
    for (let c = 0; c < n; c++) { const s = a.getChannelData(c); for (let i = 0; i < s.length; i++) pcm[i * n + c] = Math.max(-1, Math.min(1, s[i])) * 32767 }
    return new Blob([v], { type: 'audio/wav' })
  }

  song.preservesPitch = !D.Pitch
  for (const name of ['ahead', 'shape', 'volume', 'taps']) { // these choices are kept for the next score
    const el = act(name), saved = localStorage.getItem('player-' + name)
    if (saved && (el.type == 'range' || [...el.options].some(o => o.value == saved))) el.value = saved
    el.addEventListener('change', () => localStorage.setItem('player-' + name, el.value))
  }
  const tune = () => { song.volume = volume.value; song.playbackRate = D.Rate * act('speed').value }
  volume.oninput = tune
  act('speed').onchange = () => { tune(); hush() }
  tune()

  let now = start, playing = false, before = 0
  seek.min = Math.floor(start); seek.max = Math.ceil(end); seek.value = now

  function fit(c) {
    const r = devicePixelRatio || 1, w = c.clientWidth, h = c.clientHeight, g = c.getContext('2d')
    c.width = Math.round(w * r); c.height = Math.round(h * r); g.setTransform(r, 0, 0, r, 0, 0)
    return [g, w, h]
  }

  const sums = [0]; for (const n of hits) sums.push(sums[sums.length - 1] + WORTH[n.j])
  const around = t => { // the accuracy of the four seconds around t, null where there are almost no notes
    const a = count(hits, 't', t - LEAD), b = count(hits, 't', t + LEAD)
    return b - a < 8 ? null : (sums[b] - sums[a]) / (b - a) / 305
  }
  // dense is the notes in the second around t, in real time: a speed mod makes them come faster.
  const notes = hits.filter(h => !h.tail), HALF = Math.round(500 * D.Rate), dense = t => count(notes, 't', t + HALF) - count(notes, 't', t - HALF)
  const peak = notes.reduce((m, n) => { const t = n.t - HALF, v = dense(t); return v > m.v ? { t, v } : m }, { t: 0, v: 0 })
  function drawStrip() { // accuracy and misses above, density in the last 64 px, on the same time axis
    const [g, w, full] = fit(strip), x = t => (t - start) / (end - start) * w, h = full - 68, floor = h - 14
    g.fillStyle = C.lane; g.fillRect(0, 0, w, h); g.fillRect(0, h + 4, w, 64)
    g.fillStyle = C.mut; g.beginPath(); g.moveTo(0, full)
    for (let px = 0; px <= w; px++) g.lineTo(px, full - dense(start + px / w * (end - start)) / peak.v * 44) // above it is room for the label
    g.lineTo(w, full); g.fill()
    for (const s of spots) {
      g.fillStyle = C.heat; g.globalAlpha = .4; g.fillRect(x(s.a) - 1, 0, Math.max(4, x(s.b) - x(s.a) + 2), full); g.globalAlpha = 1
    }
    const accs = []
    for (let px = 0; px <= w; px += 2) accs.push(around(start + px / w * (end - start)))
    const low = Math.min(.9, ...accs.filter(a => a != null))
    g.strokeStyle = C.fg; g.lineWidth = 2; g.beginPath()
    accs.forEach((a, i) => { if (a != null) g[i && accs[i - 1] != null ? 'lineTo' : 'moveTo'](i * 2, 4 + (1 - a) / (1 - low) * (floor - 8)) })
    g.stroke(); g.fillStyle = C.j[MISS]
    for (const m of misses) g.fillRect(x(m.t) - 1, floor, 2, 14)
    g.fillStyle = C.fg; g.font = '700 14px Sofia,sans-serif'; g.textBaseline = 'top'
    let free = 0
    for (const s of spots) if (s.num && x(s.a) >= free) { g.fillText(s.num, x(s.a) + 4, 3); free = x(s.a) + 20 }
    const label = `${T.peak} ${peak.v} ${T.nps}`, half = g.measureText(label).width / 2 + 4
    g.textAlign = 'center'; g.fillText(label, Math.max(half, Math.min(w - half, x(peak.t))), h + 6)
  }

  // The tip names what is under the pointer on the strip.
  const tip = $('.tip')
  seek.addEventListener('pointermove', e => {
    const w = strip.clientWidth, px = e.clientX - strip.getBoundingClientRect().left, ms = (end - start) / w, t = Math.max(start, Math.min(end, start + px * ms)), near = 4 * ms
    const acc = around(t), found = misses.filter(m => Math.abs(m.t - t) <= near), lines = [clock(t) + ' · ' + (acc == null ? T.rest : T.around + ' ' + number(100 * acc, 1) + '%'), dense(t) + ' ' + T.nps]
    if (Math.abs(now - t) <= near) lines.push(T.here)
    for (const s of spots) if (s.a - near <= t && s.b + near >= t) lines.push(s.el.childNodes[1].textContent.trim())
    if (found.length) lines.push(found.length > 1 ? T.misses + ': ' + found.length : say(found[0]))
    tip.textContent = lines.join('\n'); tip.hidden = false
    tip.style.left = Math.max(0, Math.min(w - tip.offsetWidth, px - tip.offsetWidth / 2)) + 'px'
  })
  for (const n of ['pointerleave', 'pointercancel']) seek.addEventListener(n, () => { tip.hidden = true })

  let [ctx, W, H] = fit(field)
  function draw() {
    const g = ctx, K = D.Keys, lw = W / K, line = Math.round(H * .76), perMs = line / (act('ahead').value * D.Rate), y = t => line - (t - now) * perMs
    const top = now + line / perMs, bottom = now - (H - line) / perMs
    g.clearRect(0, 0, W, H)
    for (let k = 0; k < K; k++) { g.fillStyle = C.lane; g.fillRect(k * lw + 1, 0, lw - 2, H) }
    g.fillStyle = C.heat
    for (const s of spots) if (s.a <= top && s.b >= bottom) {
      const a = y(s.b) - 12, b = y(s.a) + 12
      g.globalAlpha = .2; g.fillRect(0, a, W, b - a); g.globalAlpha = 1; g.fillRect(0, a, 4, b - a); g.fillRect(W - 4, a, 4, b - a)
    }
    const round = act('shape').value == 'circle', R = Math.min(lw * .43, 30)
    const disc = (x, y, r, ring) => { g.beginPath(); g.arc(x, y, r, 0, 7); ring ? g.stroke() : g.fill() }
    for (const n of hits) if (n.end && n.t <= top && n.end >= bottom) {
      g.fillStyle = paint(n.col); g.globalAlpha = .4; g.fillRect(n.col * lw + lw * .2, y(n.end), lw * .6, y(n.t) - y(n.end)); g.globalAlpha = 1
    }
    for (const n of hits) if (n.t <= top + 50 && n.t >= bottom - 50) {
      const x = n.col * lw, c = y(n.t)
      g.fillStyle = g.strokeStyle = paint(n.col)
      if (n.j == MISS) {
        const r = Math.min(9, lw * .22)
        g.lineWidth = 2; if (round) disc(x + lw / 2, c, R - 1, true); else g.strokeRect(x + 4, c - 11, lw - 8, 22)
        g.strokeStyle = C.j[MISS]; g.lineWidth = 4; g.beginPath(); g.moveTo(x + lw / 2 - r, c - r); g.lineTo(x + lw / 2 + r, c + r); g.moveTo(x + lw / 2 + r, c - r); g.lineTo(x + lw / 2 - r, c + r); g.stroke()
      } else if (n.tail) g.fillRect(x + lw * .15, c - 2, lw * .7, 4)
      else if (round) disc(x + lw / 2, c, R)
      else g.fillRect(x + 4, c - 7, lw - 8, 14)
    }
    if (round) { g.strokeStyle = C.mut; g.lineWidth = 2; for (let k = 0; k < K; k++) disc(k * lw + lw / 2, line, R, true) } // rings to catch the notes
    else { g.fillStyle = C.mut; g.fillRect(0, line - 1, W, 2) }
    const down = new Set()
    for (const { col: k, a, b, hit } of presses) {
      if (a > now || b < bottom) continue // a press shows up when it happens
      const from = y(a), to = y(Math.min(b, now)), x = k * lw, mid = x + lw / 2, left = b > now ? 1 : 1 - (now - b) / (150 * D.Rate)
      if (left > 0) { // the key is down or has just been let go: the column and its ring light up in the colour of the judgement
        const c = hit ? C.j[hit.j] : C.fg, beam = g.createLinearGradient(0, line, 0, line * .3)
        beam.addColorStop(0, c); beam.addColorStop(1, 'transparent')
        g.globalAlpha = .55 * left; g.fillStyle = beam; g.fillRect(x + 1, line * .3, lw - 2, line * .7)
        g.globalAlpha = left; g.fillStyle = c; g.strokeStyle = C.fg; g.lineWidth = 4
        if (round) { disc(mid, line, R, false); disc(mid, line, R, true) } else { g.fillRect(x + 4, line - 9, lw - 8, 18); g.strokeRect(x + 4, line - 9, lw - 8, 18) }
        g.globalAlpha = 1
      }
      g.fillStyle = C.fg; g.fillRect(mid - 3, to, 6, from - to); g.fillRect(mid - lw * .28, from - 2, lw * .56, 4)
      if (b > now) down.add(k)
    }
    g.textAlign = 'center'; g.textBaseline = 'middle'; g.font = '700 16px Sofia,sans-serif'
    for (let k = 0; k < K; k++) {
      g.fillStyle = down.has(k) ? C.fg : C.cap; g.fillRect(k * lw + 1, H - 30, lw - 2, 30)
      g.fillStyle = down.has(k) ? C.lane : C.mut; g.fillText(k + 1, k * lw + lw / 2, H - 14)
    }
    verdict(g)
    seek.value = now; seek.setAttribute('aria-valuetext', clock(now))
    const n = count(events, 'at', now), e = events[n - 1]
    out('time').textContent = clock(now) + ' / ' + clock(end); out('acc').textContent = e ? number(100 * e.sum / n / 305, 2) + '%' : '—'
    out('combo').textContent = e ? e.combo : 0; out('miss').textContent = e ? e.missed : 0
    out('last').textContent = e ? say(e) : '\u00a0'; out('last').style.color = ''
    for (const s of spots) s.el.toggleAttribute('data-on', now >= s.a - LEAD && now <= s.b + 500 * D.Rate)
  }

  // verdict is the last judgement in the middle of the field, as in the game, with the last presses on a scale below the rings: early
  // to the left, late to the right.
  function verdict(g) {
    const fresh = 900 * D.Rate, n = count(events, 'at', now), at = H * .36
    let e = events[n - 1]
    for (let i = n - 1; i >= 0 && events[i].at > now - 60 * D.Rate; i--) if (events[i].j > e.j) e = events[i] // the worst of a chord
    const write = (s, y, size, c) => { g.font = `800 ${size}px Sofia,sans-serif`; g.lineWidth = 6; g.lineJoin = 'round'; g.strokeStyle = C.lane; g.strokeText(s, W / 2, y); g.fillStyle = c; g.fillText(s, W / 2, y) }
    if (e && now - e.at < fresh) {
      g.globalAlpha = Math.min(1, 3 * (1 - (now - e.at) / fresh))
      write(D.Judge[e.j].toUpperCase(), at, 52, C.j[e.j])
      if (e.err && e.j) write(Math.abs(e.err) + ' ' + (e.err < 0 ? T.early : T.late), at + 38, 20, C.fg)
      g.globalAlpha = 1
    }
    const half = W * .3, y = H - 50 // below the rings, clear of the notes that are still to come
    g.fillStyle = C.lane; g.globalAlpha = .8; g.fillRect(W / 2 - half - 8, y - 15, half * 2 + 16, 30); g.globalAlpha = 1
    g.fillStyle = C.mut; g.fillRect(W / 2 - half, y - 1, half * 2, 2)
    for (let i = count(errors, 'at', now) - 1; i >= 0; i--) {
      const age = (now - errors[i].at) / (3000 * D.Rate)
      if (age > 1) break
      g.globalAlpha = 1 - age; g.fillStyle = C.j[errors[i].j]; g.fillRect(W / 2 + errors[i].err / reach * half - 2, y - 9, 4, 18)
    }
    g.globalAlpha = 1; g.fillStyle = C.fg; g.fillRect(W / 2 - 1, y - 13, 2, 26)
  }

  function say(e) {
    let s = `${D.Judge[e.j]}, ${T.column} ${e.col + 1}` + (e.tail ? `, ${T.tail}` : '')
    if (e.cause) s += ': ' + D.Causes[e.cause]
    else if (e.err != null) s += ': ' + (e.err ? Math.abs(e.err) + ' ' + (e.err < 0 ? T.early : T.late) : T.exact)
    return s
  }

  function sing() {
    song.currentTime = Math.max(0, now) / 1000; tune()
    song.play().catch(e => { if (e.name == 'NotAllowedError') blocked = true; else if (e.name != 'AbortError') noSong() })
  }
  // follow is how far to move so that the notes stay with the song: its clock is the one that is heard.
  function follow(step) {
    if (!hasSong || blocked || now + step < 0 || now + step >= song.duration * 1000) return step // the map can start before the song and end after it
    if (song.paused) { sing(); return 0 }
    if (song.seeking || song.readyState < 3) return 0
    const off = song.currentTime * 1000 - now - step
    return Math.abs(off) > 80 * D.Rate ? step + off : Math.max(0, step + off * .1)
  }

  // Every press sounds: a click if it hit a note, a duller and quieter one if not. Without the presses the notes that were hit sound.
  const taps = (presses.length ? presses.map(p => ({ t: p.a, hit: !!p.hit })) : heads.flat().map(h => ({ t: h.at, hit: true }))).sort((a, b) => a.t - b.t)
  let sound, bus, clicks, heard = 0 // presses up to this moment are already on their way to the speakers
  function click(hz, fade, loud) {
    const b = sound.createBuffer(1, sound.sampleRate * .08, sound.sampleRate), x = b.getChannelData(0)
    for (let i = 0; i < x.length; i++) { const t = i / sound.sampleRate; x[i] = loud * Math.exp(-t / fade) * (.7 * Math.sin(2 * Math.PI * hz * t) + .3 * (2 * Math.random() - 1)) }
    return b
  }
  function hush() { // drops the sounds that are scheduled but not heard yet
    heard = now
    if (!sound) return
    bus?.disconnect(); bus = sound.createGain(); bus.connect(sound.destination)
  }
  function tap() {
    if (!sound) return
    // Frames are too uneven to play from, so the sounds are scheduled a little ahead, by the clock of the sound card.
    const delay = sound.outputLatency || sound.baseLatency || 0, perSecond = 1000 * D.Rate * act('speed').value, until = now + (.1 + delay) * perSecond
    bus.gain.value = act('taps').value
    for (let i = count(taps, 't', heard); i < taps.length && taps[i].t <= until; i++) {
      const wait = (taps[i].t - now) / perSecond
      if (wait < -.03) continue // jumped over
      const s = sound.createBufferSource()
      s.buffer = clicks[taps[i].hit ? 0 : 1]; s.connect(bus); s.start(sound.currentTime + Math.max(0, wait - delay))
    }
    heard = Math.max(heard, until)
  }

  function tick(at) {
    if (!playing) return
    const step = follow(Math.min(100, at - before) * D.Rate * act('speed').value)
    now += step; before = at
    if (step) tap() // while the song is loading the notes stand still
    if (now >= end) { now = end; run(false) }
    draw(); requestAnimationFrame(tick)
  }
  function run(on) {
    if (on && now >= end) now = start
    if (on && !playing) { before = performance.now(); requestAnimationFrame(tick) }
    if (on && !sound) { sound = new AudioContext(); clicks = [click(1100, .012, .5), click(260, .018, .3)] }
    if (on) sound.resume()
    if (on != playing) hush()
    if (!on) song.pause()
    else if (hasSong && !playing) { blocked = false; sing(); if (now < 0) song.pause() } // Safari lets a page make sound only if it began in a click
    playing = on; act('play').textContent = on ? T.pause : T.play
  }
  function go(t) { now = Math.max(start, Math.min(end, t)); song.pause(); hush(); draw() } // follow starts it again from the new place

  seek.addEventListener('input', () => go(+seek.value))
  act('play').onclick = () => run(!playing)
  act('ahead').onchange = act('shape').onchange = draw
  document.addEventListener('visibilitychange', () => { if (document.hidden && playing) run(false) })
  act('next').onclick = () => { const m = misses.find(m => m.t > now + 1); if (m) { run(false); go(m.t) } }
  act('prev').onclick = () => { const m = misses.findLast(m => m.t < now - 1); if (m) { run(false); go(m.t) } }
  document.addEventListener('click', e => {
    const b = e.target.closest('[data-seek]')
    if (!b) return
    go(b.dataset.seek - LEAD); run(true)
    if (!root.contains(b)) root.scrollIntoView()
    field.focus({ preventScroll: true })
  })
  root.addEventListener('keydown', e => {
    if (e.target != field && e.target != seek) return // buttons and lists have their own keys
    if (e.key == ' ') run(!playing)
    else if (e.key == 'ArrowLeft' || e.key == 'ArrowRight') go(now + (e.key == 'ArrowLeft' ? -1000 : 1000) * D.Rate)
    else return
    e.preventDefault()
  })
  new ResizeObserver(() => { drawStrip(); [ctx, W, H] = fit(field); draw() }).observe(field)
  document.fonts.ready.then(drawStrip)
})()
