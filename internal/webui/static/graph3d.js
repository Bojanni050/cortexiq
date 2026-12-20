/* The knowledge graph as a small universe: entities are planets, relations are
   the threads between them. Drawn on a plain 2D canvas with its own projection,
   so there is nothing to download. Cytoscape stays the model: this view reads
   its elements and drives the same hover card and side panel as the flat view. */
(function () {
  'use strict';

  const SPACING = 105;       // ideal distance between linked planets
  const LABEL_HUBS = 14;
  const calm = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  // A fixed pseudo random sequence, so the sky looks the same every visit.
  function rng(seed) {
    let s = seed >>> 0;
    return () => { s = (s + 0x6D2B79F5) >>> 0; let t = Math.imul(s ^ (s >>> 15), 1 | s);
      t ^= t + Math.imul(t ^ (t >>> 7), 61 | t); return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
  }

  function mix(hex, to, f) {
    const n = parseInt(hex.slice(1), 16);
    const c = [n >> 16, (n >> 8) & 255, n & 255].map((v, i) => Math.round(v + (to[i] - v) * f));
    return `rgb(${c[0]},${c[1]},${c[2]})`;
  }

  // Planets are painted once per colour and surface, then stamped every frame.
  const sprites = new Map();
  function planetSprite(color, kind) {
    const key = color + kind;
    if (sprites.has(key)) return sprites.get(key);
    const size = 160, r = size / 2, c = document.createElement('canvas');
    c.width = c.height = size;
    const g = c.getContext('2d'), rand = rng(kind * 977 + parseInt(color.slice(1), 16));
    g.beginPath(); g.arc(r, r, r - 1, 0, Math.PI * 2); g.clip();
    g.fillStyle = color; g.fillRect(0, 0, size, size);
    if (kind === 0) {                       // gas giant: bands
      g.save(); g.translate(r, r); g.rotate(-0.35); g.translate(-r, -r);
      for (let y = -20; y < size + 20; y += 6 + rand() * 16) {
        g.fillStyle = rand() > 0.5 ? `rgba(255,255,255,${0.05 + rand() * 0.2})` : `rgba(0,0,0,${0.08 + rand() * 0.24})`;
        g.fillRect(-30, y, size + 60, 3 + rand() * 12);
      }
      g.restore();
    } else {                                // rocky: continents or craters
      for (let i = 0; i < (kind === 1 ? 26 : 46); i++) {
        g.beginPath();
        g.ellipse(rand() * size, rand() * size, 3 + rand() * (kind === 1 ? 24 : 9), 3 + rand() * (kind === 1 ? 15 : 9), rand() * 3, 0, Math.PI * 2);
        g.fillStyle = rand() > (kind === 1 ? 0.45 : 0.7) ? 'rgba(255,255,255,.16)' : 'rgba(0,0,0,.2)';
        g.fill();
      }
    }
    // Light from the upper left, night side towards the lower right.
    const shade = g.createRadialGradient(r * 0.62, r * 0.55, r * 0.05, r * 0.85, r * 0.85, r * 1.25);
    shade.addColorStop(0, 'rgba(255,255,255,.55)');
    shade.addColorStop(0.3, 'rgba(255,255,255,0)');
    shade.addColorStop(0.65, 'rgba(0,0,10,.45)');
    shade.addColorStop(1, 'rgba(0,0,10,.92)');
    g.fillStyle = shade; g.fillRect(0, 0, size, size);
    sprites.set(key, c);
    return c;
  }

  const glows = new Map();
  function glowSprite(color) {
    if (glows.has(color)) return glows.get(color);
    const c = document.createElement('canvas');
    c.width = c.height = 128;
    const g = c.getContext('2d'), grad = g.createRadialGradient(64, 64, 20, 64, 64, 64);
    grad.addColorStop(0, mix(color, [255, 255, 255], 0.2).replace('rgb', 'rgba').replace(')', ',.55)'));
    grad.addColorStop(1, mix(color, [0, 0, 0], 0).replace('rgb', 'rgba').replace(')', ',0)'));
    g.fillStyle = grad; g.fillRect(0, 0, 128, 128);
    glows.set(color, c);
    return c;
  }

  function create(box, cy, hooks) {
    const canvas = document.createElement('canvas');
    canvas.className = 'gspace';
    canvas.tabIndex = 0;
    canvas.setAttribute('role', 'img');
    canvas.setAttribute('aria-label', '3D view of the knowledge graph. Arrow keys turn, plus and minus zoom. The relations are also listed below.');
    box.after(canvas);
    const ctx = canvas.getContext('2d');

    const maxDeg = Math.max(1, ...cy.nodes().map(n => n.data('degree')));
    const nodes = cy.nodes().map((ele, i) => {
      const d = ele.data(), w = Math.sqrt(d.degree / maxDeg);
      return { ele, id: d.id, label: d.label, color: d.color, w, r: 13 + 26 * w, kind: i % 3, x: 0, y: 0, z: 0, dx: 0, dy: 0, dz: 0 };
    });
    const byId = new Map(nodes.map(n => [n.id, n]));
    const edges = cy.edges().map(ele => {
      const d = ele.data();
      return { ele, a: byId.get(d.source), b: byId.get(d.target), color: d.color, dashed: !d.canonical, width: Math.min(3, 0.7 + d.count * 0.35) };
    }).filter(e => e.a && e.b);
    nodes.slice().sort((a, b) => b.w - a.w).slice(0, LABEL_HUBS).forEach((n, i) => { n.hub = true; n.ring = i < 4; });

    const sky = rng(7);
    const stars = Array.from({ length: 1100 }, () => {
      const u = sky() * 2 - 1, a = sky() * Math.PI * 2, s = Math.sqrt(1 - u * u);
      return { x: s * Math.cos(a), y: u, z: s * Math.sin(a), size: sky() < 0.93 ? 0.8 + sky() : 2 + sky() * 1.2, alpha: 0.4 + sky() * 0.6, phase: sky() * 6.28 };
    });
    const clouds = [[95, 70, 230], [0, 150, 190], [180, 45, 140]].map((c, i) => ({
      c, x: [0.5, -0.8, 0.1][i], y: [-0.35, 0.25, 0.6][i], z: [0.75, 0.3, -0.8][i] }));

    const cam = { yaw: 0.5, pitch: 0.28, dist: 900, x: 0, y: 0, z: 0 };
    let goal = null;                        // where the camera is flying to
    let W = 0, H = 0, focal = 1, heat = 0, frame = 0, dead = false, fitted = false;
    let hover = null, selected = null, pointer = null, drag = null, moving = !calm(), idleUntil = 0;
    const touches = new Map();

    function scatter(random) {
      const n = nodes.length, spread = SPACING * Math.cbrt(n);
      nodes.forEach((p, i) => {
        const u = 1 - 2 * (i + 0.5) / n, a = i * 2.39996, s = Math.sqrt(1 - u * u);
        const j = () => (random ? (random() - 0.5) * spread : 0);
        p.x = s * Math.cos(a) * spread + j(); p.y = u * spread + j(); p.z = s * Math.sin(a) * spread + j();
      });
      heat = SPACING * 0.8;
    }

    // One round of repulsion between all planets and springs along the relations.
    function step() {
      const k2 = SPACING * SPACING;
      for (const p of nodes) { p.dx = -p.x * 0.11; p.dy = -p.y * 0.11; p.dz = -p.z * 0.11; }
      for (let i = 0; i < nodes.length; i++) {
        const a = nodes[i];
        for (let j = i + 1; j < nodes.length; j++) {
          const b = nodes[j];
          const x = a.x - b.x, y = a.y - b.y, z = a.z - b.z;
          const f = k2 / Math.max(x * x + y * y + z * z, 1);
          a.dx += x * f; a.dy += y * f; a.dz += z * f;
          b.dx -= x * f; b.dy -= y * f; b.dz -= z * f;
        }
      }
      for (const e of edges) {
        if (e.a === e.b) continue;
        const x = e.a.x - e.b.x, y = e.a.y - e.b.y, z = e.a.z - e.b.z;
        const f = Math.sqrt(x * x + y * y + z * z) / SPACING;
        e.a.dx -= x * f; e.a.dy -= y * f; e.a.dz -= z * f;
        e.b.dx += x * f; e.b.dy += y * f; e.b.dz += z * f;
      }
      for (const p of nodes) {
        const len = Math.sqrt(p.dx * p.dx + p.dy * p.dy + p.dz * p.dz);
        if (!len) continue;
        const move = Math.min(len, heat) / len;
        p.x += p.dx * move; p.y += p.dy * move; p.z += p.dz * move;
      }
      heat *= 0.975;
    }

    function fit(instant) {
      const dists = nodes.map(p => Math.hypot(p.x, p.y, p.z)).sort((a, b) => a - b);
      const radius = Math.max(120, dists[Math.floor(dists.length * 0.92)] || 0);
      const to = { x: 0, y: 0, z: 0, dist: radius * 2.45 };
      if (instant) Object.assign(cam, to); else goal = to;
    }

    function layout(shake) {
      scatter(shake ? rng(Date.now()) : null);
      // Without motion, settle out of sight; otherwise let the last stretch play.
      const first = calm() ? 220 : 90;
      for (let i = 0; i < first; i++) step();
      if (calm()) heat = 0;
      fit(!fitted || calm());
      fitted = true;
      wake();
    }

    function focus(id) {
      const p = byId.get(id);
      if (!p) return;
      goal = { x: p.x, y: p.y, z: p.z, dist: Math.max(620, Math.min(cam.dist, 800)) };
      if (calm()) { Object.assign(cam, goal); goal = null; }
      wake();
    }

    function resize() {
      const w = box.clientWidth, h = box.clientHeight;
      if (!w || !h) return false;
      const ratio = Math.min(2, window.devicePixelRatio || 1);
      if (w !== W || h !== H || canvas.width !== Math.round(w * ratio)) {
        W = w; H = h;
        canvas.width = Math.round(w * ratio); canvas.height = Math.round(h * ratio);
        canvas.style.width = w + 'px'; canvas.style.height = h + 'px';
      }
      ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
      focal = Math.min(W, H) * 1.25;
      return true;
    }

    function rotate(x, y, z) {
      const cy1 = Math.cos(cam.yaw), sy = Math.sin(cam.yaw), cp = Math.cos(cam.pitch), sp = Math.sin(cam.pitch);
      const x1 = x * cy1 - z * sy, z1 = x * sy + z * cy1;
      return [x1, y * cp - z1 * sp, y * sp + z1 * cp];
    }

    function project(p) {
      const [x, y, z] = rotate(p.x - cam.x, p.y - cam.y, p.z - cam.z);
      const depth = z + cam.dist, s = focal / Math.max(depth, 1);
      p.sx = W / 2 + x * s; p.sy = H / 2 + y * s; p.depth = depth; p.s = s; p.sr = p.r * s;
      p.seen = depth > 30;
      // Far planets fade into the dark.
      p.fog = Math.max(0.3, Math.min(1, 1.45 - 0.6 * depth / cam.dist));
    }

    function drawSky(t) {
      ctx.globalAlpha = 1;
      const bg = ctx.createRadialGradient(W * 0.5, H * 0.45, 0, W * 0.5, H * 0.5, Math.max(W, H) * 0.75);
      bg.addColorStop(0, '#0d1030'); bg.addColorStop(0.55, '#070918'); bg.addColorStop(1, '#02030a');
      ctx.fillStyle = bg; ctx.fillRect(0, 0, W, H);
      const reach = Math.max(W, H) * 0.8;
      for (const n of clouds) {
        const [x, y, z] = rotate(n.x, n.y, n.z);
        if (z < -0.2) continue;
        const px = W / 2 + x * reach, py = H / 2 + y * reach, r = reach * 0.6;
        const g = ctx.createRadialGradient(px, py, 0, px, py, r);
        g.addColorStop(0, `rgba(${n.c[0]},${n.c[1]},${n.c[2]},${0.3 * Math.min(1, z + 0.4)})`);
        g.addColorStop(1, `rgba(${n.c[0]},${n.c[1]},${n.c[2]},0)`);
        ctx.fillStyle = g; ctx.fillRect(px - r, py - r, r * 2, r * 2);
      }
      ctx.fillStyle = '#dfe8ff';
      for (const s of stars) {
        const [x, y, z] = rotate(s.x, s.y, s.z);
        if (z < 0.15) continue;
        const k = Math.max(W, H) * 0.62 / (z + 0.25);
        const px = W / 2 + x * k, py = H / 2 + y * k;
        if (px < 0 || px > W || py < 0 || py > H) continue;
        ctx.globalAlpha = s.alpha * (moving ? 0.8 + 0.2 * Math.sin(t / 900 + s.phase) : 1);
        ctx.fillRect(px, py, s.size, s.size);
      }
      ctx.globalAlpha = 1;
    }

    function lit() {
      const at = hover || selected;
      if (!at) return null;
      if (at.a) return { nodes: new Set([at.a, at.b]), edges: new Set([at]) };
      const set = new Set([at]), lines = new Set();
      for (const e of edges) if (e.a === at || e.b === at) { lines.add(e); set.add(e.a); set.add(e.b); }
      return { nodes: set, edges: lines };
    }

    function drawEdge(e, on, t) {
      const { a, b } = e;
      if (!a.seen || !b.seen || a === b) return;
      const alpha = (on === null ? 0.34 : on.edges.has(e) ? 0.95 : 0.05) * Math.min(a.fog, b.fog);
      ctx.globalAlpha = alpha;
      ctx.strokeStyle = e.color === '#5d677c' ? '#8a96b8' : e.color;
      ctx.lineWidth = e.width * Math.max(0.5, Math.min(1.8, (a.s + b.s) / 2));
      ctx.setLineDash(e.dashed ? [4, 5] : []);
      ctx.beginPath(); ctx.moveTo(a.sx, a.sy); ctx.lineTo(b.sx, b.sy); ctx.stroke();
      ctx.setLineDash([]);
      if (!on || !on.edges.has(e)) return;
      // A spark travels from subject to object, showing which way it reads.
      const f = moving ? (t / 1400) % 1 : 0.7;
      const x = a.sx + (b.sx - a.sx) * f, y = a.sy + (b.sy - a.sy) * f;
      ctx.globalAlpha = 1; ctx.fillStyle = '#fff';
      ctx.beginPath(); ctx.arc(x, y, 2.4, 0, Math.PI * 2); ctx.fill();
    }

    function ring(p, front) {
      ctx.lineWidth = Math.max(1, p.sr * 0.16);
      ctx.strokeStyle = mix(p.color, [255, 255, 255], 0.45);
      for (const [size, fade] of [[1.75, 0.8], [2.05, 0.4]]) {
        ctx.globalAlpha *= fade;
        ctx.beginPath();
        ctx.ellipse(p.sx, p.sy, p.sr * size, p.sr * size * 0.34, -0.38, front ? 0 : Math.PI, front ? Math.PI : Math.PI * 2);
        ctx.stroke();
        ctx.globalAlpha /= fade;
      }
    }

    function drawPlanet(p, on) {
      if (!p.seen || p.sr < 0.5) return;
      const alpha = on === null || on.nodes.has(p) ? p.fog : 0.14;
      const glow = p.sr * (p.hub || p === hover || p === selected ? 3.4 : 2.5);
      ctx.globalAlpha = alpha * (p.hub ? 0.85 : 0.55);
      ctx.drawImage(glowSprite(p.color), p.sx - glow / 2, p.sy - glow / 2, glow, glow);
      // Planets are solid: dim them by darkening, not by letting stars through.
      ctx.globalAlpha = 1;
      ctx.fillStyle = '#05060f';
      if (p.ring) { ctx.globalAlpha = alpha; ring(p, false); ctx.globalAlpha = 1; }
      ctx.beginPath(); ctx.arc(p.sx, p.sy, p.sr, 0, Math.PI * 2); ctx.fill();
      ctx.globalAlpha = alpha;
      ctx.drawImage(planetSprite(p.color, p.kind), p.sx - p.sr, p.sy - p.sr, p.sr * 2, p.sr * 2);
      if (p.ring) ring(p, true);
      if (p === selected || p === hover) {
        ctx.globalAlpha = 1; ctx.strokeStyle = '#7fe9ff'; ctx.lineWidth = 1.5;
        ctx.beginPath(); ctx.arc(p.sx, p.sy, p.sr + 6, 0, Math.PI * 2); ctx.stroke();
      }
    }

    // Names in order of importance; one that would cover another is left out.
    function drawLabels(on) {
      const want = nodes.filter(p => p.seen && (on ? on.nodes.has(p) : p.hub || p.sr > 11))
        .sort((a, b) => (b === selected) - (a === selected) || (b === hover) - (a === hover) || b.w - a.w);
      const taken = [];
      ctx.textAlign = 'center'; ctx.textBaseline = 'top'; ctx.lineJoin = 'round';
      const family = getComputedStyle(canvas).fontFamily;
      for (const p of want) {
        const big = p.hub || p === selected || p === hover;
        ctx.font = `${big ? '600 13px' : '11px'} ${family}`;
        const text = p.label.length > 26 ? p.label.slice(0, 25) + '…' : p.label;
        const w = ctx.measureText(text).width, y = p.sy + p.sr + 6;
        const rect = [p.sx - w / 2 - 3, y - 2, p.sx + w / 2 + 3, y + 15];
        if (p !== selected && p !== hover && taken.some(r => rect[0] < r[2] && rect[2] > r[0] && rect[1] < r[3] && rect[3] > r[1])) continue;
        taken.push(rect);
        ctx.globalAlpha = on ? 1 : p.fog;
        ctx.strokeStyle = 'rgba(2,3,10,.85)'; ctx.lineWidth = 3;
        ctx.strokeText(text, p.sx, y);
        ctx.fillStyle = '#eef2ff';
        ctx.fillText(text, p.sx, y);
      }
      ctx.globalAlpha = 1;
    }

    function draw(t) {
      frame = 0;
      if (dead) return;
      if (!canvas.isConnected) { destroy(); return; }
      if (!resize()) { wake(); return; }
      if (heat > 0.6) step();
      if (goal) {
        let left = 0;
        for (const k of ['x', 'y', 'z', 'dist']) { cam[k] += (goal[k] - cam[k]) * 0.12; left += Math.abs(goal[k] - cam[k]); }
        if (left < 1) goal = null;
      }
      // Slow orbit while nobody is reading anything.
      if (moving && !drag && !hover && !selected && t > idleUntil) cam.yaw += 0.0012;
      nodes.forEach(project);
      drawSky(t);
      const on = lit();
      edges.forEach(e => drawEdge(e, on, t));
      ctx.globalAlpha = 1;
      nodes.slice().sort((a, b) => b.depth - a.depth).forEach(p => drawPlanet(p, on));
      drawLabels(on);
      if (moving || goal || drag || heat > 0.6) wake();
    }

    function wake() { if (!frame && !dead) frame = requestAnimationFrame(draw); }

    const local = ev => { const r = canvas.getBoundingClientRect(); return { x: ev.clientX - r.left, y: ev.clientY - r.top }; };

    function pick(pos) {
      let best = null;
      for (const p of nodes) {
        if (p.seen && Math.hypot(p.sx - pos.x, p.sy - pos.y) <= Math.max(p.sr, 6) + 3 && (!best || p.depth < best.depth)) best = p;
      }
      if (best) return best;
      let near = 6;
      for (const e of edges) {
        const { a, b } = e;
        if (!a.seen || !b.seen) continue;
        const vx = b.sx - a.sx, vy = b.sy - a.sy;
        const f = Math.max(0, Math.min(1, ((pos.x - a.sx) * vx + (pos.y - a.sy) * vy) / (vx * vx + vy * vy || 1)));
        const d = Math.hypot(a.sx + vx * f - pos.x, a.sy + vy * f - pos.y);
        if (d < near) { near = d; best = e; }
      }
      return best;
    }

    function setHover(item, pos) {
      if (item === hover) return;
      hover = item;
      canvas.style.cursor = item ? 'pointer' : 'grab';
      if (item) hooks.hover(item.ele, pos); else hooks.unhover();
      wake();
    }

    const zoom = factor => { goal = null; cam.dist = Math.max(120, Math.min(12000, cam.dist * factor)); idleUntil = performance.now() + 4000; wake(); };
    const turn = (dx, dy) => { cam.yaw += dx; cam.pitch = Math.max(-1.45, Math.min(1.45, cam.pitch + dy)); idleUntil = performance.now() + 4000; wake(); };

    canvas.addEventListener('pointerdown', ev => {
      canvas.setPointerCapture(ev.pointerId);
      touches.set(ev.pointerId, local(ev));
      drag = { from: local(ev), last: local(ev), moved: false };
      goal = null;
      wake();
    });
    canvas.addEventListener('pointermove', ev => {
      pointer = local(ev);
      if (!drag) { setHover(pick(pointer), pointer); return; }
      if (touches.size === 2) {             // pinch
        const gap = () => { const [a, b] = [...touches.values()]; return Math.hypot(a.x - b.x, a.y - b.y); };
        const before = gap();
        touches.set(ev.pointerId, pointer);
        zoom(before / Math.max(1, gap()));
        drag.moved = true;
        return;
      }
      touches.set(ev.pointerId, pointer);
      if (Math.hypot(pointer.x - drag.from.x, pointer.y - drag.from.y) > 4) drag.moved = true;
      if (drag.moved) {
        setHover(null);
        // Dragging turns the sky the way the pointer goes.
        turn(-(pointer.x - drag.last.x) * 0.006, -(pointer.y - drag.last.y) * 0.006);
      }
      drag.last = pointer;
    });
    const release = ev => {
      touches.delete(ev.pointerId);
      const was = drag;
      if (!touches.size) drag = null;
      if (!was || was.moved || ev.type !== 'pointerup') return;
      const item = pick(local(ev));
      hooks.unhover();
      if (!item) { selected = null; hooks.clear(); }
      else { hooks.select(item.ele); selected = item; if (!item.a) focus(item.id); }
      wake();
    };
    canvas.addEventListener('pointerup', release);
    canvas.addEventListener('pointercancel', release);
    canvas.addEventListener('pointerleave', () => { if (!drag) setHover(null); });
    canvas.addEventListener('dblclick', ev => { const item = pick(local(ev)); if (item && !item.a) hooks.open(item.ele); });
    canvas.addEventListener('wheel', ev => { ev.preventDefault(); hooks.unhover(); zoom(Math.exp(ev.deltaY * 0.0012)); }, { passive: false });
    canvas.addEventListener('keydown', ev => {
      const act = { ArrowLeft: () => turn(0.12, 0), ArrowRight: () => turn(-0.12, 0), ArrowUp: () => turn(0, 0.12),
        ArrowDown: () => turn(0, -0.12), '+': () => zoom(0.85), '=': () => zoom(0.85), '-': () => zoom(1.18) }[ev.key];
      if (act) { ev.preventDefault(); act(); }
    });

    // The panel and the list select through Cytoscape; follow them.
    const onSelect = ev => { selected = ev.target.isNode() ? byId.get(ev.target.id()) || null : edges.find(e => e.ele.id() === ev.target.id()) || null;
      if (selected && !selected.a) focus(selected.id); wake(); };
    const onUnselect = () => { selected = null; wake(); };
    cy.on('select', onSelect);
    cy.on('unselect', onUnselect);
    const watch = new ResizeObserver(wake);
    watch.observe(box);

    function destroy() {
      dead = true;
      cancelAnimationFrame(frame);
      watch.disconnect();
      if (!cy.destroyed()) { cy.off('select', onSelect); cy.off('unselect', onUnselect); }
      canvas.remove();
    }

    resize();
    layout(false);

    return {
      destroy, layout,
      fit: () => fit(calm()) || wake(),
      setMoving: on => { moving = on; wake(); },
      get moving() { return moving; },
    };
  }

  window.Space3D = { create };
})();
