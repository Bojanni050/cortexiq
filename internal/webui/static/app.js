const API = '/api/v1';
const state = { tab: 'overview', ns: '', nsMap: {}, page: {}, filter: {}, lists: {}, tags: [], tagVocab: [], tagPanel: false, tagQuery: '', mmBusy: new Set(), ctxTab: null };

const icons = {
  overview: '<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>',
  episodes: '<path d="M12 8v4l3 2"/><circle cx="12" cy="12" r="9"/>',
  recall: '<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/>',
  reflect: '<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/><path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9z"/>',
  facts: '<path d="M4 5a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/><path d="M8 8h8M8 12h8M8 16h5"/>',
  goals: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1"/>',
  goallog: '<path d="M9 6h12M9 12h12M9 18h12"/><path d="m3 6 1.6 1.6L7.5 4.7"/><path d="m3 12 1.6 1.6L7.5 10.7"/><path d="m3 18 1.6 1.6L7.5 16.7"/>',
  mental: '<path d="M12 3a8 8 0 0 0-8 8c0 2.5 1.2 4.7 3 6.2V21h10v-3.8c1.8-1.5 3-3.7 3-6.2a8 8 0 0 0-8-8z"/><path d="M9 12h.01M15 12h.01M9.5 15.5c.7.5 1.6.8 2.5.8s1.8-.3 2.5-.8"/>',
  hypotheses: '<path d="M9 18h6M10 22h4M12 2a7 7 0 0 0-4 12.7c.6.5 1 1.2 1 2V17h6v-.3c0-.8.4-1.5 1-2A7 7 0 0 0 12 2z"/>',
  contradictions: '<path d="m13 2-9 12h7l-1 8 9-12h-7z"/>',
  failures: '<path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/><path d="M12 9v4M12 17h.01"/>',
  patterns: '<path d="M3 12a9 9 0 0 1 15.4-6.4"/><path d="M21 12a9 9 0 0 1-15.4 6.4"/><path d="M7 3v4h4M17 21v-4h-4"/>',
  graph: '<circle cx="6" cy="6" r="2.6"/><circle cx="18" cy="8" r="2.6"/><circle cx="9" cy="18" r="2.6"/><path d="M8.4 6.4l7.1 1.2M7.2 8.3l1.1 7.3M16.6 10.2l-5.7 6.1"/>',
  links: '<path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1"/><path d="M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1"/>',
  namespaces: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  runs: '<path d="M3 12a9 9 0 1 0 2.6-6.4"/><path d="M3 4v4h4"/><path d="M12 8v4l3 2"/>',
  jobs: '<path d="M3 5h11M3 10h11M3 15h7"/><path d="m16 13 4 4-4 4"/><path d="M20 17h-6"/>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1-1.5 1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  metrics: '<path d="M4 19V5M4 19h16"/><path d="m7 15 3-4 3 2 5-7"/>',
  lifecycle: '<path d="M3 12a9 9 0 1 0 3-6.7"/><path d="M3 4v5h5"/><path d="M12 8v4l3 2"/>',
  status: '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
  timeline: '<path d="M3 6h10M3 12h18M3 18h14"/><circle cx="17" cy="6" r="1.6"/><circle cx="8" cy="18" r="1.6"/>',
  cleanup: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/><path d="M10 11v6M14 11v6"/>',
  stats: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v6c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 11v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>',
};
const svg = k => `<svg viewBox="0 0 24 24">${icons[k]}</svg>`;

const tabs = [
  ['overview', 'Overview', 'A snapshot of what this memory knows'],
  ['episodes', 'Episodes', 'Raw memories, before they are consolidated into facts'],
  ['recall', 'Recall', 'Search the memory and see how each result was ranked'],
  ['reflect', 'Reflect', 'Ask a question and get a synthesized answer from memory'],
  ['facts', 'Facts', 'Stored facts with confidence'],
  ['graph', 'Graph', 'How entities relate: the knowledge graph (drag, zoom, click for details)'],
  ['timeline', 'Timeline', 'When facts were learned and replaced, per entity; drag the cursor to see what was true on a day'],
  ['cleanup', 'Clean-up', 'Where the memory is untidy: names spelled several ways, entities without relations, weak and unnormalised relations'],
  ['goals', 'Goals', 'What the agent is working towards'],
  ['goallog', 'Goal log', 'Every goal event: who moved it, on what evidence, and what the consolidator inferred'],
  ['mental', 'Mental Models', 'Curated summaries searched first in reflect'],
  ['hypotheses', 'Hypotheses', 'Unverified beliefs waiting for evidence'],
  ['hypolog', 'Hypothesis log', 'Every hypothesis ever, including rejected and deleted ones, with who moved it and why'],
  ['contradictions', 'Contradictions', 'Facts that disagree with each other'],
  ['failures', 'Failures', 'What went wrong, and what was learned'],
  ['patterns', 'Patterns', 'Regularities the consolidator derived across facts and relationships'],
  ['links', 'Causal Links', 'Cause and effect between facts'],
  ['namespaces', 'Namespaces', 'How memory is organised'],
  ['runs', 'Runs', 'Recent consolidation runs and what changed'],
  ['jobs', 'Write queue', 'Deferred writes: what is waiting, what landed, and what was refused'],
  ['lifecycle', 'Lifecycle', 'What was retracted and what was purged, newest first'],
  ['status', 'Status', 'Is this server healthy: build, uptime, database and consolidator'],
  ['settings', 'Settings', 'When new memories are consolidated into facts'],
  ['metrics', 'Metrics', 'Runtime, consolidation and LLM usage metrics'],
  ['stats', 'Stats', 'What the memory store holds: totals, size and date range'],
];
// Five areas in the rail, named after what the reader came to do; the pages of
// the open area sit under the title. Twenty-five names in one column read as a
// wall, so only one area's pages are on screen at a time.
const NAV_GROUPS = [
  ['Memory', 'facts', ['overview', 'facts', 'episodes']],
  ['Ask', 'recall', ['recall', 'reflect']],
  ['Map', 'graph', ['graph', 'timeline']],
  ['Review', 'contradictions', ['contradictions', 'cleanup', 'hypotheses', 'goals', 'failures', 'patterns', 'links', 'mental', 'hypolog', 'goallog', 'lifecycle']],
  ['System', 'status', ['status', 'settings', 'namespaces', 'runs', 'jobs', 'metrics', 'stats']],
];
function tabGroup(id) {
  const g = NAV_GROUPS.find(x => x[2].includes(id));
  return g ? g[0] : 'Memory';
}
// Coming back to an area lands on the page you left there.
const areaTab = {};
const nav = document.getElementById('nav');
// The sidebar names every daily page. Review and System hold many pages each,
// so they are one entry with their pages as tabs under the title.
const RAIL = [
  ['', ['overview']],
  ['Memory', ['facts', 'episodes']],
  ['Ask', ['recall', 'reflect']],
  ['Explore', ['graph', 'timeline']],
  ['Manage', ['Review', 'System']],
];
RAIL.forEach(([head, entries]) => {
  if (head) {
    const h = document.createElement('div');
    h.className = 'nav-head';
    h.textContent = head;
    nav.appendChild(h);
  }
  entries.forEach(id => {
    const area = NAV_GROUPS.find(x => x[0] === id);
    const label = area ? id : tabs.find(x => x[0] === id)[1];
    const b = document.createElement('button');
    if (area) b.dataset.area = id; else b.dataset.tab = id;
    b.title = label;
    b.innerHTML = svg(area ? area[1] : id) + `<span>${label}</span>` + (id === 'Review' ? '<span class="n" hidden></span>' : '');
    b.onclick = () => goTab(area ? areaTab[id] || area[2][0] : id);
    nav.appendChild(b);
  });
});
// The first page of each Review group carries the group's name.
const SUB_HEADS = { contradictions: 'To decide', failures: 'Learned', hypolog: 'Logs' };
// How much waits on the reader, per page. Read with request(), not api(): a
// slow count must not be tied to the page that happened to ask for it.
let countSeq = 0;
async function paintCounts() {
  const seq = ++countSeq;
  const ns = state.ns;
  const total = async path => {
    const res = await request(path);
    return res.ok ? Number(res.headers.get('X-Total-Count')) || 0 : 0;
  };
  const scoped = '?namespaces=' + encodeURIComponent(ns);
  try {
    const [con, hypo, goals] = await Promise.all([
      total('/contradictions' + scoped + '&status=open&limit=1'),
      total('/hypotheses' + scoped + '&status=corroborated&limit=1'),
      request('/goals' + scoped + '&status=active&limit=1000').then(r => r.ok ? r.json() : null),
    ]);
    if (seq !== countSeq) return;
    const counts = { contradictions: con, hypotheses: hypo,
      goals: listOf(goals).filter(g => g.latest_event && g.latest_event.event === 'suggested_complete').length };
    for (const id in counts) {
      const n = document.querySelector(`#subnav button[data-tab="${id}"] .n`);
      if (!n) continue;
      n.hidden = !counts[id];
      n.textContent = counts[id].toLocaleString();
      n.title = counts[id] + ' waiting for you';
    }
    const sum = Object.values(counts).reduce((a, b) => a + b, 0);
    const rail = nav.querySelector('[data-area="Review"] .n');
    rail.hidden = !sum;
    rail.textContent = sum.toLocaleString();
    rail.title = sum + ' waiting for you';
  } catch (e) {}
}
function paintNav() {
  const group = tabGroup(state.tab);
  areaTab[group] = state.tab;
  nav.querySelectorAll('button').forEach(b => {
    const on = b.dataset.area ? b.dataset.area === group : b.dataset.tab === state.tab;
    b.classList.toggle('active', on);
    if (on) b.setAttribute('aria-current', b.dataset.area ? 'true' : 'page'); else b.removeAttribute('aria-current');
  });
  const sub = document.getElementById('subnav');
  sub.hidden = group !== 'Review' && group !== 'System';
  if (sub.dataset.area !== group) {
    sub.dataset.area = group;
    sub.innerHTML = NAV_GROUPS.find(x => x[0] === group)[2].map(id => {
      const t = tabs.find(x => x[0] === id);
      const head = SUB_HEADS[id] ? `<i class="sub-break"></i><span class="sub-head">${SUB_HEADS[id]}</span>` : '';
      return head + `<button data-tab="${id}" onclick="goTab('${id}')">${t[1]}<span class="n" hidden></span></button>`;
    }).join('');
  }
  // on a phone the menu is one row that pans: keep the current page in sight
  const reveal = () => {
    const current = nav.querySelector('button.active');
    if (current && nav.scrollWidth > nav.clientWidth) nav.scrollLeft = current.offsetLeft - nav.offsetLeft - (nav.clientWidth - current.offsetWidth) / 2;
  };
  reveal();
  // the counts widen the menu when they arrive
  paintCounts().then(reveal);
  sub.querySelectorAll('button').forEach(b => {
    const on = b.dataset.tab === state.tab;
    b.classList.toggle('active', on);
    if (on) b.setAttribute('aria-current', 'page'); else b.removeAttribute('aria-current');
  });
}

function toast(msg, err) {
  const t = document.getElementById('toast');
  // A modal <dialog> lives in the browser's top layer, above every z-index, so a
  // toast left in the body is painted under the dialog's blurred backdrop and
  // cannot be read. Park it inside the open dialog: it is position: fixed, so it
  // still sits in the viewport corner, but now above the backdrop.
  const openDlgs = document.querySelectorAll('dialog[open]');
  const topDlg = openDlgs.length ? openDlgs[openDlgs.length - 1] : null;
  (topDlg || document.body).appendChild(t);
  t.textContent = msg; t.className = err ? 'err' : ''; t.style.display = 'block';
  clearTimeout(t._h); t._h = setTimeout(() => t.style.display = 'none', err ? 8000 : 3500);
}

// Actions started from a button have no caller to hand an error to. Say what
// failed; an open dialog keeps what was typed in it.
window.addEventListener('unhandledrejection', e => {
  const reason = e.reason && e.reason.message ? e.reason.message : String(e.reason);
  toast('Action failed: ' + reason, true);
});

const TOKEN_KEY = 'cortexiq_token';
// The namespace is part of the view, not of the URL: keep it across reloads so
// returning to the dashboard lands where the reader left off.
const NS_KEY = 'cortexiq_ns';
function rememberNS(ns) { try { localStorage.setItem(NS_KEY, ns); } catch (e) {} }
function readStoredNS() { try { return localStorage.getItem(NS_KEY) || ''; } catch (e) { return ''; } }

function readToken() {
  try {
    return localStorage.getItem(TOKEN_KEY) || '';
  } catch (e) { return ''; }
}

function authHeaders() {
  const t = readToken();
  return t ? {'Authorization': 'Bearer ' + t} : {};
}
// request sends one call and answers with the raw Response, retrying once after
// asking for a token. Everything that needs a header (X-Total-Count) goes
// through here.
async function request(path, opts, retried) {
  opts = opts || {};
  const res = await fetch(API + path, Object.assign({}, opts, {
    headers: Object.assign({'Content-Type': 'application/json'}, authHeaders(), opts.headers || {})
  }));
  if (res.status === 401 && !retried) {
    // Where people can sign in, go there; ?token asks for a token after all.
    const signIn = res.headers.get('X-CortexIQ-Login');
    if (signIn && !readToken() && !new URLSearchParams(location.search).has('token')) {
      location.assign(signIn);
      return res;
    }
    const t = await uiPrompt({
      title: 'API token required',
      message: 'This CortexIQ server requires an API token (CORTEXIQ_API_TOKEN) to access memory data.',
      label: 'Bearer token',
      placeholder: 'Paste your API token…',
      type: 'password',
      required: true,
      confirmLabel: 'Connect',
    });
    if (t) {
      try { localStorage.setItem(TOKEN_KEY, t.trim()); } catch (e) {}
      return request(path, opts, true);
    }
  }
  return res;
}
// A view is a tab in a namespace. A read that answers after the reader has
// moved on never resolves, so its renderer cannot paint over the new page.
// Writes always resolve: the person who pressed the button hears the outcome.
function viewKey() { return state.tab + ' ' + state.ns; }
const abandoned = () => new Promise(() => {});
function isRead(path, opts) {
  return !(opts && opts.method) || opts.method === 'GET' || path === '/recall' || path === '/reflect';
}

async function api(path, opts) {
  const view = viewKey();
  const res = await request(path, opts);
  const body = await res.json().catch(() => null);
  if (isRead(path, opts) && view !== viewKey()) return abandoned();
  if (!res.ok) throw new Error((body && body.error) || res.statusText);
  return body;
}
// Endpoints return either a bare array, {items: [...]}, or null; always hand back an array.
function listOf(body) {
  if (Array.isArray(body)) return body;
  if (body && Array.isArray(body.items)) return body.items;
  return [];
}
async function apiList(path) { return listOf(await api(path)); }

// apiPage is apiList plus the real row count, which every list endpoint reports
// in X-Total-Count. Without it the dashboard silently stops at the first page:
// 1,240 facts would look like 1,000.
async function apiPage(path) {
  const view = viewKey();
  const res = await request(path);
  const body = await res.json().catch(() => null);
  if (view !== viewKey()) return abandoned();
  if (!res.ok) throw new Error((body && body.error) || res.statusText);
  const n = Number(res.headers.get('X-Total-Count'));
  return {items: listOf(body), total: Number.isFinite(n) && n >= 0 ? n : null};
}

function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}
function ts(s) { return s ? new Date(s).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : ''; }
function nsSlug(id) { return id == null ? 'global' : (state.nsMap[id] || ('#' + id)); }
function pct(v) { const n = Math.max(0, Math.min(1, Number(v) || 0)); return `<div class="conf"><i><b style="width:${n * 100}%"></b></i><span>${(n * 100).toFixed(0)}%</span></div>`; }
function bytes(n) {
  n = Number(n) || 0;
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i === 0 ? n : n.toFixed(1)) + ' ' + u[i];
}

// The server refuses writes from a read-only token; this only keeps the
// dashboard from offering them.
async function loadAccess() {
  try {
    const res = await request('/status');
    const s = res.ok ? await res.json() : null;
    state.readOnly = !!(s && s.read_only);
  } catch (e) { return; }
  document.documentElement.classList.toggle('read-only', state.readOnly);
  document.getElementById('ro-badge').hidden = !state.readOnly;
}
async function loadNamespaces() {
  const list = await apiList('/namespaces?limit=1000');
  const sel = document.getElementById('ns-select');
  sel.innerHTML = '<option value="/">All namespaces (/)</option>' +
    list.map(n => `<option value="${esc(n.slug)}">${esc(n.slug)}</option>`).join('');
  const wanted = state.ns || readStoredNS();
  // A namespace that no longer exists falls back to the first option ("/").
  if (wanted && (wanted === '/' || list.some(n => n.slug === wanted))) sel.value = wanted;
  list.forEach(n => state.nsMap[n.id] = n.slug);
  state.ns = sel.value;
  state.nsLoaded = true;
  loadAccess();
  rememberNS(state.ns);
  // The rail is painted before the namespace list arrives on first load; once
  // the slug is known, replace the empty line in the hint.
  if (!ctx.kind) ctxIdle();
}
function setNamespace(ns) {
  state.ns = ns;
  selClear();
  state.page = {};
  // Tags are a property of the memories in a namespace, so a different
  // namespace starts without a tag filter rather than inheriting a tag that may
  // not exist there.
  state.tags = [];
  state.tagVocab = [];
  state.tagPanel = false;
  state.tagQuery = '';
  state.ctxTab = null;
  rememberNS(ns);
  refresh();
}

function toolbar(html) { return `<div class="toolbar">${html}</div>`; }
// What an empty list means and how it fills.
const EMPTY = {
  facts: 'No facts yet. Consolidation writes them from stored episodes.',
  episodes: 'No episodes yet. An agent stores one each time it calls remember.',
  goals: 'No goals yet. Add one here, or let an agent call create_goal.',
  hypotheses: 'No hypotheses yet. An agent records one when a belief still has to be checked.',
  contradictions: 'No contradictions here. They appear when a new fact clashes with an older one.',
  failures: 'No failures recorded. An agent adds one when an approach did not work.',
  patterns: 'No patterns yet. They are derived once enough related facts exist.',
  links: 'No causal links yet. Consolidation adds them when one fact explains another.',
  mental: 'No mental models yet. Create one to keep an up-to-date summary on a question.',
  namespaces: 'No namespaces yet. Create one to keep a project apart.',
  jobs: 'No jobs. Writes that are queued in the background show up here.',
  runs: 'No consolidation runs yet. Run one from Settings or wait for the schedule.',
};
function emptyState(tab) {
  const filtered = state.tags.length || (tab === 'contradictions' && conStatus() !== 'all');
  const text = filtered && tab !== 'contradictions' ? 'Nothing matches the current tag filter.' : EMPTY[tab] || 'Nothing here yet.';
  return `<div class="empty"><div>${text}</div></div>`;
}
function table(headers, rows, cls) {
  if (!rows.length) return '<div class="empty"><div>Nothing here yet.</div></div>';
  return `<div class="tablewrap"><table${cls ? ` class="${cls}"` : ''}><thead><tr>${headers.map(h => `<th>${h}</th>`).join('')}</tr></thead><tbody>${rows.join('')}</tbody></table></div>`;
}
// A list tab shows one page at a time. The API caps limit at 1000 and takes an
// offset, so paging is entirely a UI concern.
const PAGE = 100;

// qs builds the query for one page of a list: the current namespace, the page
// size, the offset and any extra filters that tab needs.
function qs(offset, extra) { return nsQS('&limit=' + PAGE + '&offset=' + offset + (extra || '')); }

// nsQS is the namespace-scoped part of a request, for the few fetches that are
// not one page of a list (the filter enrichments, the namespace counts).
function nsQS(extra) { return '?namespaces=' + encodeURIComponent(state.ns) + (extra || ''); }

// ago renders a timestamp as "3 minutes ago", so the overview can say when
// extraction last ran without the reader doing arithmetic.
function ago(iso) {
  if (!iso) return 'never';
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  const units = [[31536000, 'year'], [2592000, 'month'], [604800, 'week'], [86400, 'day'], [3600, 'hour'], [60, 'minute']];
  for (const [secs, name] of units) {
    if (s >= secs) {
      const n = Math.round(s / secs);
      return n + ' ' + name + (n === 1 ? '' : 's') + ' ago';
    }
  }
  return 'just now';
}

// listTab fetches one page for a list tab and hands it to paintTab. spec:
//   path(offset)  the request for this page
//   headers       table headers
//   fields        item properties the client-side filter looks at
//   row(item)     one <tr>
//   actions       optional extra buttons for the toolbar
//   enrich()      optional extra data the rows need (set up in the closure)
async function listTab(tab, spec) {
  const offset = state.page[tab] || 0;
  const page = await apiPage(spec.path(offset));
  // enrich runs after the page and receives its rows: a label lookup needs the
  // ids that are actually on screen (causal links point at arbitrary facts), and
  // guessing which ones to preload cost a second request and got it wrong.
  const aux = spec.enrich ? await spec.enrich(page.items) : null;
  state.lists[tab] = {items: page.items, total: page.total, offset: offset, spec: spec, aux: aux};
  paintTab(tab);
}

// paintTab filters the page on screen and draws it with a pager that tells the
// truth about what is shown. The filter box sits outside the region that gets
// replaced, so typing keeps the caret where it was.
function paintTab(tab) {
  const L = state.lists[tab];
  if (!L) return;
  const term = (state.filter[tab] || '').trim().toLowerCase();
  const rows = L.items.filter(it => !term || L.spec.fields.some(k => String(it[k] == null ? '' : it[k]).toLowerCase().includes(term)));
  const from = L.items.length ? L.offset + 1 : 0;
  const to = L.offset + L.items.length;
  const total = L.total;
  const counts = total == null
    ? 'showing ' + from + '-' + to
    : 'showing ' + from + '-' + to + ' of ' + total.toLocaleString();
  const onPage = term ? ' · ' + rows.length + ' of these match “' + esc(term) + '” on this page' : '';
  const hasPrev = L.offset > 0;
  const hasNext = total == null ? L.items.length === PAGE : L.offset + L.items.length < total;
  const pager = (hasPrev || hasNext || term) ? `<div class="pager">
      <span>${counts}${onPage}</span>
      <span class="pages">
        <button onclick="goPage('${tab}', -1)"${hasPrev ? '' : ' disabled'}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7"/></svg>Prev</button>
        <button onclick="goPage('${tab}', 1)"${hasNext ? '' : ' disabled'}>Next<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 5l7 7-7 7"/></svg></button>
      </span>
    </div>` : '';
  let host = document.getElementById('list-' + tab);
  if (!host) {
    document.getElementById('content').innerHTML = toolbar((L.spec.actions || '') +
      `<div class="search-field"><svg viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>` +
      `<input id="f-${tab}" placeholder="Filter these rows…" value="${esc(state.filter[tab] || '')}" oninput="setFilter('${tab}', this.value)">` +
      `<kbd>/</kbd></div>`) +
      `<div id="above-${tab}">${L.spec.above || ''}</div>` +
      `<div id="list-${tab}"></div>`;
    host = document.getElementById('list-' + tab);
  } else if (L.spec.above != null) {
    // The tag bar changes when the filter changes; repaint it in place so the
    // table below is not rebuilt for a chip click.
    const above = document.getElementById('above-' + tab);
    if (above && above.dataset.html !== L.spec.above) {
      above.dataset.html = L.spec.above;
      above.innerHTML = L.spec.above;
    }
  }
  // A poll that returns the same page must not rebuild the table: replacing
  // identical rows is what made the list flicker under the background refresh.
  const html = (term && L.items.length && !rows.length
    ? `<div class="empty"><div>No rows on this page match “${esc(term)}”.</div></div>`
    : rows.length ? table(L.spec.headers, rows.map(r => L.spec.row(r, L)), 'lst') : emptyState(tab)) + pager;
  if (host.dataset.html === html) return;
  host.dataset.html = html;
  host.innerHTML = html;
}

function setFilter(tab, v) {
  state.filter[tab] = v;
  paintTab(tab);
}
function goPage(tab, delta) {
  const L = state.lists[tab];
  if (!L) return;
  state.page[tab] = Math.max(0, L.offset + delta * PAGE);
  refresh();
}

function badge(v) { return v ? `<span class="badge ${esc(v)}">${esc(v)}</span>` : ''; }

// --- tags -------------------------------------------------------------------
// The active tag set is AND: every selected tag must be present. It is applied
// by the server (the list endpoints accept `tags`), so it narrows the whole
// result set and the totals, not just the rows currently on screen.
//
// The vocabulary lives in a dropdown, not in a chip per tag: production carries
// over a hundred tags, and the wall of chips pushed the list it was filtering
// off the screen. Only the active filter stays visible. The panel is drawn from
// that same toggle so a refetch underneath it keeps it open — state.tagPanel is
// what survives the repaint, not the DOM.
function tagQS() { return state.tags.length ? '&tags=' + encodeURIComponent(state.tags.join(',')) : ''; }

// tagChips renders the tags of one row. On a result the chips are labels, not
// controls: the recall page has no tag filter to narrow.
function tagChips(tags, clickable) {
  return (tags || []).map(t => clickable
    ? `<button class="tagchip" title="Narrow to ${esc(t)}" data-tag="${esc(t)}" onclick="toggleTag(this.dataset.tag)">${esc(t)}</button>`
    : `<span class="tagchip static">${esc(t)}</span>`).join(' ');
}

// tagCountLabel splits the total into what it is made of. A single number here
// is ambiguous: on the Episodes tab a chip reading 7 looked like seven episodes
// while it meant six facts and one episode.
function tagCountLabel(t) {
  const f = Number(t.facts) || 0;
  const e = Number(t.episodes) || 0;
  if (f && e) return `${f}f · ${e}e`;
  if (f) return `${f}f`;
  if (e) return `${e}e`;
  return '0';
}

// tagOptionsHTML draws the checkbox list, narrowed by the panel's own find box.
// It is rebuilt on every keystroke instead of the whole bar, so the caret stays
// where the reader put it.
function tagOptionsHTML() {
  const q = (state.tagQuery || '').trim().toLowerCase();
  const vocab = (state.tagVocab || []).filter(t => !q || t.tag.toLowerCase().includes(q));
  if (!vocab.length) {
    return `<div class="tagempty muted">${q ? 'No tag matches “' + esc(state.tagQuery) + '”' : 'No tags in this namespace'}</div>`;
  }
  return vocab.map(t => {
    const on = state.tags.includes(t.tag);
    const title = `${t.facts} fact${t.facts === 1 ? '' : 's'}, ${t.episodes} episode${t.episodes === 1 ? '' : 's'}`;
    return `<label class="tagopt${on ? ' on' : ''}" title="${esc(title)}"><input type="checkbox"${on ? ' checked' : ''} data-tag="${esc(t.tag)}" onchange="toggleTag(this.dataset.tag)"><span>${esc(t.tag)}</span><em>${tagCountLabel(t)}</em></label>`;
  }).join('');
}

// tagBarInner is the control: the button that says what is filtered, the panel
// behind it, and a clear next to it once something is on. Counts in the panel
// are unfiltered, so they say how much switching a tag on would show.
function tagBarInner() {
  const n = state.tags.length;
  const label = n === 0 ? 'Tags' : n === 1 ? esc(state.tags[0]) : `${n} tags`;
  const clear = n ? `<button class="tagchip" onclick="clearTags()">Clear</button><span class="muted">${n > 1 ? 'all of these tags' : 'this tag'}</span>` : '';
  return `<div class="tagpick${state.tagPanel ? ' open' : ''}">
      <button class="tagpick-btn${n ? ' on' : ''}" onclick="toggleTagPanel()" aria-expanded="${state.tagPanel ? 'true' : 'false'}" title="Filter by tag">${label}<svg viewBox="0 0 24 24"><path d="m6 9 6 6 6-6"/></svg></button>
      <div class="tagpick-panel">
        <div class="tagpick-find"><input id="tagfind" placeholder="Find a tag…" value="${esc(state.tagQuery || '')}" oninput="setTagQuery(this.value)" onkeydown="if(event.key==='Escape'){event.target.value='';setTagQuery('')}"></div>
        <div class="tagpick-list">${tagOptionsHTML()}</div>
        <div class="tagpick-foot"><span>f = facts · e = episodes</span><button class="tagreport" onclick="tagsReport()" title="Count tags over a period instead of filtering by them">Counts by period</button></div>
      </div>
    </div>${clear}`;
}

// tagBarHTML wraps the control for the tab that renders it. No vocabulary means
// no control: a button that opens an empty list is noise.
function tagBarHTML() {
  return (state.tagVocab || []).length ? `<div class="tagbar" data-tagbar>${tagBarInner()}</div>` : '';
}

// paintTagBar repaints the control in place, for the toggles that must not
// refetch a list.
function paintTagBar() {
  document.querySelectorAll('[data-tagbar]').forEach(el => { el.innerHTML = tagBarInner(); });
}

function toggleTagPanel() {
  state.tagPanel = !state.tagPanel;
  paintTagBar();
  if (state.tagPanel) {
    const find = document.getElementById('tagfind');
    if (find) find.focus();
  }
}

function setTagQuery(v) {
  state.tagQuery = v;
  const list = document.querySelector('.tagpick-list');
  if (list) list.innerHTML = tagOptionsHTML();
}

// isoDay speaks the YYYY-MM-DD the API accepts, in local time: a UTC date would
// show the previous day for the first hours of every morning.
function isoDay(d) {
  const p = n => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}
function daysAgo(n) {
  const d = new Date();
  d.setDate(d.getDate() - n);
  return isoDay(d);
}
function monthStart() {
  const d = new Date();
  return isoDay(new Date(d.getFullYear(), d.getMonth(), 1));
}

// monthsSince turns the report's lower bound into a window length, so the trend
// below the table covers the same period the table counts. Without a bound the
// window is a year.
function monthsSince(since) {
  if (!since) return 12;
  const d = new Date(since + 'T00:00:00');
  if (isNaN(d.getTime())) return 12;
  const now = new Date();
  const n = (now.getFullYear() - d.getFullYear()) * 12 + (now.getMonth() - d.getMonth()) + 1;
  return Math.max(1, Math.min(n, 60));
}

// tagTrendChart draws one row of bars per tag over the months. Small multiples
// rather than grouped or stacked bars: with six tags and twelve months a single
// group per month is unreadable, and stacking facts on episodes hides the split
// this whole feature exists to show.
function tagTrendChart(trend) {
  if (!trend || !trend.length) return '';
  const months = [...new Set(trend.map(p => p.month))].sort();
  const totals = new Map();
  for (const p of trend) totals.set(p.tag, (totals.get(p.tag) || 0) + p.total);
  const tags = [...totals.entries()].sort((a, b) => b[1] - a[1]).slice(0, 6).map(e => e[0]);
  const byKey = new Map(trend.map(p => [p.tag + '|' + p.month, p]));
  const max = Math.max(1, ...trend.filter(p => tags.includes(p.tag)).map(p => p.total));

  const labelW = 92, barW = 11, gap = 3, rowH = 30;
  const width = labelW + months.length * (barW + gap);
  const height = tags.length * rowH + 16;
  const rows = tags.map((tag, i) => {
    const bars = months.map((m, j) => {
      const p = byKey.get(tag + '|' + m);
      const v = p ? p.total : 0;
      const h = v ? Math.max(2, Math.round((v / max) * (rowH - 8))) : 0;
      const x = labelW + j * (barW + gap);
      const y = i * rowH + (rowH - 4) - h;
      const tip = `${tag} · ${m}: ${v}${p ? ` (${p.facts}f, ${p.episodes}e)` : ''}`;
      return `<rect x="${x}" y="${y}" width="${barW}" height="${h}" rx="1.5" fill="${v ? 'var(--accent-2)' : 'transparent'}"><title>${esc(tip)}</title></rect>`;
    }).join('');
    return `<text x="0" y="${i * rowH + 15}" fill="var(--muted)" font-size="11">${esc(tag)}</text>${bars}`;
  }).join('');
  // Label every third month, plus the last one: twelve labels do not fit.
  const axis = months.map((m, j) => (j % 3 === 0 || j === months.length - 1)
    ? `<text x="${labelW + j * (barW + gap)}" y="${tags.length * rowH + 11}" fill="var(--muted)" font-size="9">${esc(m.slice(2))}</text>`
    : '').join('');
  return `<svg width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" role="img" aria-label="Tag trend per month">${rows}${axis}</svg>`;
}

// tagsReport answers "how many decisions this month?". It is a report and not a
// filter on purpose: the chips above keep filtering all-time rows (the episodes
// list has no since-bounded path), so a period on the chips would count rows
// that clicking the chip does not show. since === '' means all time.
async function tagsReport(since) {
  if (since === undefined) since = monthStart();
  let rows, trend;
  const months = monthsSince(since);
  try {
    [rows, trend] = await Promise.all([
      apiList('/tags' + nsQS('&limit=500' + (since ? '&since=' + encodeURIComponent(since) : ''))),
      apiList('/tags/timeline' + nsQS('&months=' + months)),
    ]);
  } catch (e) {
    toast('Could not load tag counts: ' + e.message, true);
    return;
  }
  const body = rows.length
    ? rows.map(t => `<tr><td>${esc(t.tag)}</td><td>${t.facts}</td><td>${t.episodes}</td><td>${t.total}</td></tr>`).join('')
    : '<tr><td colspan="4" class="muted">No tagged memories in this period.</td></tr>';
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>Tag counts</h3>
    <p class="muted" style="margin:0 0 12px">${state.ns ? esc(state.ns) : 'all namespaces'} - memories stored ${since ? 'on or after ' + esc(since) : 'at any time'}.</p>
    <input type="date" id="tr-since" value="${esc(since)}" max="${isoDay(new Date())}" onchange="tagsReport(this.value)">
    <div class="tr-quick">
      <button class="tagchip" onclick="tagsReport(daysAgo(7))">7 days</button>
      <button class="tagchip" onclick="tagsReport(daysAgo(30))">30 days</button>
      <button class="tagchip" onclick="tagsReport(daysAgo(90))">90 days</button>
      <button class="tagchip" onclick="tagsReport(monthStart())">This month</button>
      <button class="tagchip${since ? '' : ' on'}" onclick="tagsReport('')">All time</button>
    </div>
    <div class="tablewrap"><table><thead><tr><th>Tag</th><th>Facts</th><th>Episodes</th><th>Total</th></tr></thead><tbody>${body}</tbody></table></div>
    <p class="muted" style="margin:12px 0 0;font-size:12px">One memory can carry several tags, so this table does not add up to a unique memory count.</p>
    ${trend.length ? `<h4 style="margin:18px 0 6px;font-size:13px;color:var(--muted)">Trend · last ${months} month${months === 1 ? '' : 's'}</h4><div class="tablewrap">${tagTrendChart(trend)}</div>
    <p class="muted" style="margin:6px 0 0;font-size:12px">Hover a bar for that month's facts and episodes.</p>` : ''}
    <div class="actions"><button onclick="dlgClose()">Close</button></div>`;
  d.style.maxWidth = '560px';
  if (!d.open) d.showModal();
}

// tagBar fetches the namespace's tag vocabulary and returns the rendered
// control. The vocabulary is kept in state so a toggle can repaint in place.
async function tagBar() {
  state.tagVocab = await apiList('/tags' + nsQS('&limit=100'));
  return tagBarHTML();
}

function toggleTag(t) {
  const i = state.tags.indexOf(t);
  if (i >= 0) state.tags.splice(i, 1); else state.tags.push(t);
  state.page[state.tab] = 0;
  refresh();
}

function clearTags() {
  state.tags = [];
  state.page[state.tab] = 0;
  refresh();
}

// One listener closes the panel when the click lands outside it. The button sits
// inside .tagpick, so re-clicking it toggles rather than opening and closing in
// the same click.
document.addEventListener('click', e => {
  if (!state.tagPanel || e.target.closest('.tagpick')) return;
  state.tagPanel = false;
  state.tagQuery = '';
  paintTagBar();
});
/* ---------- theme ---------- */
const THEME_KEY = 'cq.theme';
const ICON_SUN = '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>';
const ICON_MOON = '<svg viewBox="0 0 24 24"><path d="M21 12.8A8.5 8.5 0 1 1 11.2 3a6.6 6.6 0 0 0 9.8 9.8z"/></svg>';
function applyTheme(t) {
  document.documentElement.dataset.theme = t;
  try { localStorage.setItem(THEME_KEY, t); } catch (e) {}
  const b = document.getElementById('theme-toggle');
  if (b) b.innerHTML = (t === 'light' ? ICON_MOON : ICON_SUN) + `<span class="theme-name">${t === 'light' ? 'Light' : 'Dark'}</span>`;
  const meta = document.getElementById('meta-theme');
  if (meta) meta.setAttribute('content', t === 'light' ? '#ffffff' : '#000000');
  if (state.tab === 'graph' && state.cy) renderGraph();
}
function toggleTheme() {
  applyTheme(document.documentElement.dataset.theme === 'light' ? 'dark' : 'light');
}
applyTheme(document.documentElement.dataset.theme || 'dark');

/* ---------- context rail ---------- */
// The right column answers one question at a time about one memory: what did
// this episode become, and where did this fact come from. It is deliberately
// separate from the table so opening a row never loses the list underneath.
const ctx = { req: 0, kind: '', id: 0 };
const CTX_SKELETON = `<div class="skeleton" style="width:58%"></div>
  <div class="skeleton" style="height:66px"></div>
  <div class="skeleton" style="width:86%"></div>
  <div class="skeleton" style="width:74%"></div>
  <div class="skeleton" style="width:44%;margin-top:24px"></div>
  <div class="skeleton"></div>
  <div class="skeleton" style="width:90%"></div>`;
const CTX_TIPS = {
  overview: ['Nothing selected', 'Pick an episode or fact from a list and its details land here.'],
  episodes: ['Pick an episode', 'Its tags, namespace and timestamps show up here, plus the facts consolidated from it.'],
  facts: ['Pick a fact', 'Its tags, namespace, validity and confidence show up here, with the episodes it came from.'],
  goals: ['Pick a goal', 'Its status, priority, related work and namespace show up here, with any notes.'],
  mental: ['Pick a mental model', 'Its source query, tags, freshness and the full text show up here.'],
  hypotheses: ['Pick a hypothesis', 'What it rests on, how to verify it and how it ended show up here.'],
  hypolog: ['No row detail', 'An audit log: every row already shows what happened, to which belief, and why.'],
  goallog: ['No row detail', 'An audit log: every row already shows what happened to which goal, on what evidence, and by whom.'],
  contradictions: ['Pick a contradiction', 'Both sides, the facts behind them and the resolution show up here.'],
  failures: ['Pick a failure', 'Why it failed, the lesson and the goal it belonged to show up here.'],
  patterns: ['Pick a pattern', 'What it rests on, how coherent it is and where it was derived show up here.'],
  cleanup: ['Pick a term', 'Click an entity name to see the facts, relations and source episodes behind that spelling.'],
  links: ['Pick a link', 'Both facts, the confidence and how the link was found show up here.'],
  namespaces: ['Pick a namespace', 'Its description, how much it holds and when it was created show up here.'],
  recall: ['Nothing selected', 'Select a result to inspect the memory behind it.'],
  graph: ['Nothing selected', 'Click a node or an edge in the graph to inspect it.'],
  runs: ['No row detail', 'One row per consolidation run; the counts are in the middle column.'],
  jobs: ['Pick a job', 'What the write asked for, how many attempts it took, and what it became.'],
  lifecycle: ['No row detail', 'An audit log: every row already shows what happened, to what, and why.'],
  settings: ['No row detail', 'Settings apply to the whole installation; the controls live in the middle column.'],
  metrics: ['No row detail', 'A summary view; the numbers are in the middle column.'],
  stats: ['No row detail', 'A summary of what the store holds, in the middle column.'],
};

// Pages without row detail: the list gets the width the column would take.
const NO_DETAIL = new Set(['hypolog', 'goallog', 'runs', 'lifecycle', 'settings', 'metrics', 'stats', 'status']);
function ctxAbsent() { return document.documentElement.classList.contains('ctx-none'); }
function syncCtxPresence() {
  const none = NO_DETAIL.has(state.tab);
  document.documentElement.classList.toggle('ctx-none', none);
  if (none) document.body.classList.remove('ctx-open');
  syncCtxToggle();
  syncListNarrow();
}
function ctxTitle(t) { document.getElementById('ctx-title').textContent = t; }
function ctxShow(html, title) {
  if (title) ctxTitle(title);
  const body = document.getElementById('ctx-body');
  body.innerHTML = html;
  body.scrollTop = 0;
  document.getElementById('ctx').classList.add('flood');
  body.querySelectorAll('.ctx-quote.lead').forEach(q => q.classList.toggle('long', q.textContent.length > 200));
  // The title only changes its text, so restart its entrance animation by hand.
  const head = document.getElementById('ctx-title');
  head.style.animation = 'none';
  void head.offsetWidth;
  head.style.animation = '';
}
function ctxIdle() {
  const tip = CTX_TIPS[state.tab] || ['Nothing selected', 'Pick a row to see its details here.'];
  ctx.kind = '';
  ctx.id = 0;
  ctxTitle(tip[0]);
  document.getElementById('ctx').classList.remove('flood');
  document.getElementById('ctx-body').innerHTML = `<div class="ctx-empty">${esc(tip[1])}</div>`;
}
const CTX_KEY = 'cq.ctx';
function ctxWide() { return window.matchMedia('(min-width: 1361px)').matches; }
function ctxCollapsed() { return document.documentElement.classList.contains('ctx-collapsed'); }
function setCtxCollapsed(v) {
  document.documentElement.classList.toggle('ctx-collapsed', v);
  try { localStorage.setItem(CTX_KEY, v ? 'closed' : 'open'); } catch (e) {}
  // Collapsing gives the rail's width back to the list, so the rows may stop
  // needing the card layout even though nothing was resized.
  syncListNarrow();
}
let drawerOpener = null;
function syncDrawer() {
  const panel = document.getElementById('ctx');
  const open = !ctxWide() && document.body.classList.contains('ctx-open');
  if (open === (panel.getAttribute('aria-modal') === 'true')) return;
  const opener = document.activeElement;
  document.querySelectorAll('.rail, .page').forEach(el => { el.inert = open; });
  if (open) {
    drawerOpener = opener;
    panel.setAttribute('role', 'dialog');
    panel.setAttribute('aria-modal', 'true');
    panel.querySelector('.ctx-head .icon-btn').focus();
  } else {
    panel.removeAttribute('role');
    panel.removeAttribute('aria-modal');
    if (drawerOpener?.isConnected) drawerOpener.focus();
  }
}
function syncCtxToggle() {
  syncDrawer();
  const b = document.getElementById('ctx-toggle');
  if (!b) return;
  const open = ctxWide() ? !ctxCollapsed() : document.body.classList.contains('ctx-open');
  b.classList.toggle('on', open);
  b.setAttribute('aria-pressed', open ? 'true' : 'false');
  b.setAttribute('aria-label', open ? 'Hide context' : 'Show context');
  const label = b.querySelector('span');
  if (label) label.textContent = open ? 'Hide context' : 'Context';
}
// A row click never forces the column back open: if it is collapsed, the toggle
// grows a dot so the detail is there when you want it.
function revealCtx() {
  const b = document.getElementById('ctx-toggle');
  if (ctxWide()) {
    if (ctxCollapsed()) b.classList.add('has-ctx');
    return;
  }
  document.body.classList.add('ctx-open');
  b.classList.remove('has-ctx');
  syncCtxToggle();
}
function toggleCtx() {
  if (ctxWide()) setCtxCollapsed(!ctxCollapsed());
  else document.body.classList.toggle('ctx-open');
  const open = ctxWide() ? !ctxCollapsed() : document.body.classList.contains('ctx-open');
  if (open) document.getElementById('ctx-toggle').classList.remove('has-ctx');
  syncCtxToggle();
}
// Escape and the scrim only close the drawer; they must not wipe the layout.
function closeCtx() {
  document.body.classList.remove('ctx-open');
  syncCtxToggle();
}
// The × in the rail head closes the column itself, drawer or not.
function hideCtx() {
  document.body.classList.remove('ctx-open');
  document.getElementById('ctx-toggle').classList.remove('has-ctx');
  if (ctxWide()) setCtxCollapsed(true);
  syncCtxToggle();
}
window.addEventListener('resize', syncCtxToggle);

// The context column remembers how wide the reader made it. The ceiling is half
// the viewport: past that the list stops being the subject of the page.
const CTX_W_KEY = 'cq.ctxw';
// The starting width answers the screen: 600px is too much below 1601px, 432px
// underuses everything above it. It is a default, not a rule - a width the
// reader dragged or saved wins (the saved value is applied inline), and the
// headline width is mirrored in the stylesheet so the very first paint without
// a saved width already matches.
const CTX_W_DEFAULT = 432;
const CTX_W_WIDE = 600;
const CTX_W_WIDE_FROM = 1601;
const CTX_W_MIN = 320;
function ctxMaxW() { return Math.round(window.innerWidth / 2); }
function ctxDefaultW() { return window.innerWidth >= CTX_W_WIDE_FROM ? CTX_W_WIDE : CTX_W_DEFAULT; }
function setCtxWidth(px, persist) {
  const w = Math.max(CTX_W_MIN, Math.min(ctxMaxW(), Math.round(px)));
  document.documentElement.style.setProperty('--ctx-w', w + 'px');
  const grip = document.getElementById('ctx-grip');
  if (grip) grip.setAttribute('aria-valuenow', String(w));
  if (persist) { try { localStorage.setItem(CTX_W_KEY, String(w)); } catch (e) {} }
  syncListNarrow();
  return w;
}
// Below roughly 620px the table cannot hold its columns, and the rows become
// cards. Computed from the intended width rather than measured from the element:
// the grid track is still animating when this runs, so the box would report the
// old width. The two breakpoints have to match the stylesheet - below 861px the
// navigation turns into a topbar and stops being a column.
function syncListNarrow() {
  const root = getComputedStyle(document.documentElement);
  const navW = window.innerWidth >= 861 ? (parseFloat(root.getPropertyValue('--nav-w')) || 264) : 0;
  const ctxW = parseFloat(root.getPropertyValue('--ctx-w')) || 0;
  const railInFlow = window.innerWidth >= 1361 && !ctxCollapsed() && !ctxAbsent();
  const padding = window.innerWidth >= 861 ? 64 : 36;
  const contentW = window.innerWidth - navW - (railInFlow ? ctxW : 0) - padding;
  document.body.classList.toggle('list-narrow', contentW < 620);
}
function loadCtxWidth() {
  let v = 0;
  try { v = parseInt(localStorage.getItem(CTX_W_KEY) || '0', 10); } catch (e) {}
  if (v > 0) setCtxWidth(v);
}
(function ctxResize() {
  const grip = document.getElementById('ctx-grip');
  const rail = document.getElementById('ctx');
  if (!grip || !rail) return;
  let startX = 0, startW = 0, dragging = false;
  grip.addEventListener('pointerdown', e => {
    if (e.button !== 0 || !ctxWide()) return;
    dragging = true;
    startX = e.clientX;
    startW = rail.getBoundingClientRect().width;
    document.body.classList.add('ctx-resizing');
    try { grip.setPointerCapture(e.pointerId); } catch (err) {}
    // No preventDefault here: it would swallow the compatibility mouse events
    // and with them the dblclick that resets the width. The handle already
    // declares touch-action:none and the body turns off text selection.
  });
  grip.addEventListener('pointermove', e => {
    if (!dragging) return;
    // The rail hangs on the right, so dragging left makes it wider.
    setCtxWidth(startW + (startX - e.clientX));
  });
  const stop = e => {
    if (!dragging) return;
    dragging = false;
    document.body.classList.remove('ctx-resizing');
    try { grip.releasePointerCapture(e.pointerId); } catch (err) {}
    setCtxWidth(rail.getBoundingClientRect().width, true);
  };
  grip.addEventListener('pointerup', stop);
  grip.addEventListener('pointercancel', stop);
  grip.addEventListener('dblclick', () => setCtxWidth(ctxDefaultW(), true));
  grip.addEventListener('keydown', e => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    setCtxWidth(rail.getBoundingClientRect().width + (e.key === 'ArrowLeft' ? 32 : -32), true);
  });
  loadCtxWidth();
  syncListNarrow();
  window.addEventListener('resize', () => {
    // A narrower window can put the saved width past the half-screen ceiling.
    const w = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--ctx-w'));
    if (w > ctxMaxW()) setCtxWidth(ctxMaxW());
    syncListNarrow();
  });
})();

function selectTr(tr) {
  document.querySelectorAll('tbody tr.selected').forEach(x => {
    x.classList.remove('selected');
    x.querySelector('[data-open]')?.removeAttribute('aria-current');
  });
  if (!tr) { syncStep(); return; }
  tr.classList.add('selected');
  tr.querySelector('[data-open]')?.setAttribute('aria-current', 'true');
  syncStep();
}
function rowStep() {
  const rows = [...document.querySelectorAll('#content tr.rowlink')];
  return {rows, i: rows.findIndex(r => r.classList.contains('selected'))};
}
// The step buttons exist while a row of the list on screen is open.
function syncStep() {
  const {rows, i} = rowStep();
  document.getElementById('ctx-step').hidden = i < 0;
  document.getElementById('ctx-prev').disabled = i <= 0;
  document.getElementById('ctx-next').disabled = i < 0 || i >= rows.length - 1;
}
function stepRow(delta) {
  const {rows, i} = rowStep();
  const tr = rows[i + delta];
  if (i < 0 || !tr) return;
  tr.click();
  tr.scrollIntoView({block: 'nearest'});
}

// Rows are clickable with a mouse; this gives the same action to a keyboard and
// a screen reader. It watches the content column because every list paints its
// own rows.
function markRows() {
  document.querySelectorAll('#content input.sel').forEach(box => { box.checked = selection.has(box.value); });
  document.querySelectorAll('#content tr.rowlink').forEach(tr => {
    const m = /pick(Fact|Episode)\((\d+)/.exec(tr.getAttribute('onclick') || '');
    if (m && withdrawn.has(m[1].toLowerCase() + ':' + m[2]) && !tr.classList.contains('withdrawn')) {
      tr.classList.add('withdrawn');
      tr.setAttribute('aria-description', 'retracted');
    }
    if (tr.querySelector('[data-open]')) return;
    let el = tr.querySelector('.mem-text');
    if (!el) {
      const cell = tr.querySelector('td.wrap') || tr.cells[0];
      el = document.createElement('span');
      el.append(...cell.childNodes);
      cell.append(el);
    }
    el.dataset.open = '';
    el.tabIndex = 0;
    el.setAttribute('role', 'button');
  });
}
new MutationObserver(markRows).observe(document.getElementById('content'), { childList: true, subtree: true });
document.addEventListener('keydown', e => {
  if (!e.target.matches?.('[data-open]') || (e.key !== 'Enter' && e.key !== ' ')) return;
  e.preventDefault();
  e.target.click();
  // The drawer takes focus itself; the fixed column has to be given it.
  if (ctxWide() && !ctxCollapsed()) document.getElementById('ctx-title').focus();
});

// --- rail detail for the other lists ---------------------------------------
// A row that carries its own detail needs no request: every list tab with
// metadata builds its rail from the row it already fetched, through the `rail`
// function in its listTab spec. Facts and episodes are the exception - they
// fetch, because their detail lives in other tables.
function metaGrid(rows) {
  return `<dl class="metagrid">${rows.filter(Boolean)
    .map(([k, v]) => `<dt>${k}</dt><dd>${v}</dd>`).join('')}</dl>`;
}
function ctxSection(title, body, count) {
  return `<div class="ctx-section"><div class="ctx-section-head"><h3>${title}</h3>` +
    (count != null ? `<span class="count">${count}</span>` : '') + `</div>${body}</div>`;
}
function pickRow(tab, id, tr) {
  const L = state.lists[tab];
  if (!L || !L.spec.rail) return;
  const item = L.items.find(x => x.id === id);
  if (!item) return;
  selectTr(tr);
  ctx.kind = tab;
  ctx.id = id;
  ctx.req++;
  revealCtx();
  ctxShow(L.spec.rail(item, L), L.spec.railTitle ? L.spec.railTitle(item) : '#' + id);
}

// pctCompact is pct without the fixed width, for the narrow rail.
function pctCompact(v) {
  const n = Math.max(0, Math.min(1, Number(v) || 0));
  return `<span class="conf"><i><b style="width:${n * 100}%"></b></i><span>${(n * 100).toFixed(0)}%</span></span>`;
}

// The gutter dot of a memory: sized by confidence for a fact, an open ring for a
// raw episode. The number is written out too, so the size is never the only cue.
function magnitude(f) {
  const n = Math.max(0, Math.min(1, Number(f.confidence) || 0));
  const gone = f.valid_until && new Date(f.valid_until) < Date.now();
  return `<i class="mag${gone ? ' gone' : n < 0.5 ? ' low' : ''}" aria-hidden="true"></i>`;
}
function sourceLine(items) { return `<div class="srcline">${items}</div>`; }

function factMini(f) {
  const triple = (f.entity || f.property || f.value)
    ? `<div class="muted" style="font-size:12.5px;margin-top:5px">${esc(f.entity || '')} · ${esc(f.property || '')} → ${esc(f.value || '')}</div>` : '';
  return `<button class="ctx-fact" onclick="pickFact(${f.id}, null)">
    <div class="body">${esc(f.content)}</div>${triple}
    <div class="meta"><span class="mono">#${f.id}</span><span class="spacer"></span>${f.confidence != null ? pctCompact(f.confidence) : ''}</div>
  </button>`;
}
function episodeMini(e) {
  return `<button class="ctx-fact" onclick="pickEpisode(${e.id}, null)">
    <div class="body clamp">${esc(e.content)}</div>
    <div class="meta"><span class="mono">#${e.id}</span><span class="spacer"></span><span class="muted" style="font-size:12px">${ts(e.occurred_at)}</span></div>
  </button>`;
}

// Memories ticked for one shared retraction, as "kind:id".
const selection = new Set();
let selecting = false;
function selectBox(kind, id) {
  return `<input type="checkbox" class="sel" value="${kind}:${id}" aria-label="Select ${kind.slice(0, -1)} ${id}" onclick="event.stopPropagation();selToggle(this)">`;
}
function selectBar() {
  return `<button type="button" id="sel-mode" aria-pressed="${selecting}" onclick="selMode()">${selecting ? 'Done selecting' : 'Select'}</button>` +
    `<button type="button" id="sel-retract" onclick="retractSelected()"${selecting ? '' : ' hidden'}${selection.size ? '' : ' disabled'}>Retract ${selection.size || ''} selected…</button>`;
}
function syncSelectBar() {
  const mode = document.getElementById('sel-mode'), go = document.getElementById('sel-retract');
  document.body.classList.toggle('selecting', selecting);
  if (!mode || !go) return;
  mode.textContent = selecting ? 'Done selecting' : 'Select';
  mode.setAttribute('aria-pressed', String(selecting));
  go.hidden = !selecting;
  go.disabled = !selection.size;
  go.textContent = `Retract ${selection.size || ''} selected…`.replace('  ', ' ');
}
function selMode() {
  selecting = !selecting;
  if (!selecting) selClear();
  syncSelectBar();
}
function selClear() {
  selection.clear();
  markRows();
  syncSelectBar();
}
function selToggle(box) {
  if (box.checked) selection.add(box.value); else selection.delete(box.value);
  syncSelectBar();
}
function retractSelected() {
  const n = selection.size;
  if (!n) return;
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>Retract ${n} memor${n === 1 ? 'y' : 'ies'}</h3>
    <p class="muted" style="margin:0 0 12px">They stop being recalled. The claims and your reason stay in the record. The same reason is stored on each.</p>
    <label for="rt-reason">What was wrong, and what is true instead?</label><textarea id="rt-reason"></textarea>
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="retractMany()">Retract ${n}</button></div>`;
  d.showModal();
  document.getElementById('rt-reason').focus();
}
// One at a time: a failure keeps the rest ticked, so it can be retried.
async function retractMany() {
  const reason = document.getElementById('rt-reason').value.trim();
  if (!reason) { toast('A retraction needs a reason', true); return; }
  let done = 0;
  try {
    for (const key of [...selection]) {
      const [kind, id] = key.split(':');
      await api(`/${kind}/${id}/retract`, { method: 'POST', body: JSON.stringify({ reason }) });
      withdrawn.add(kind.slice(0, -1) + ':' + id);
      selection.delete(key);
      done++;
    }
    dlgClose();
    toast('Retracted ' + done);
  } catch (e) {
    toast(`Retracted ${done}, then failed: ${e.message}`, true);
  }
  markRows();
  syncSelectBar();
}

// Memories retracted since the page loaded. Their rows stay where they are,
// struck through, so the reader sees what they just did.
const withdrawn = new Set();

// The retraction log is what says a memory was withdrawn, and why.
async function withdrawalOf(type, id) {
  try {
    const list = await apiList('/retractions?namespaces=%2F&limit=1000');
    return list.find(r => r.judged && r.target_type === type && r.target_id === id) || null;
  } catch (e) { return null; }
}
function withdrawnNote(w) {
  return `<div class="ctx-withdrawn"><b>Retracted</b> <span class="muted">${ts(w.created_at)} · ${esc(w.retracted_by)}</span><div>${esc(w.reason)}</div></div>`;
}
function correctButton(kind, id) {
  return `<div class="ctx-actions"><button class="btn" type="button" onclick="retractDialog('${kind}', ${id})">Retract</button></div>`;
}
function recordActions(kind, id) {
  return `<div class="ctx-record"><a class="ctx-link" href="#${kind}/${id}">Link to this ${kind.slice(0, -1)}</a>
    <button type="button" class="ctx-link danger" onclick="purge('${kind}', ${id})">Purge permanently…</button></div>`;
}
// Cards for the memories a retracted one is tied to, each with its own retract:
// neither side takes the other with it.
function relatedToCorrect(items, card, kind) {
  return sourceLine(items.map(x => card(x) +
    `<button type="button" class="ctx-link ctx-also" onclick="retractDialog('${kind}', ${x.id}, true)">Retract this ${kind.slice(0, -1)} too</button>`).join(''));
}

async function pickEpisode(id, tr) {
  selectTr(tr);
  ctx.kind = 'episode';
  ctx.id = id;
  revealCtx();
  const req = ++ctx.req;
  ctxTitle('Episode #' + id);
  ctxShow(CTX_SKELETON);
  try {
    const [d, w] = await Promise.all([api('/episodes/' + id), withdrawalOf('episode', id)]);
    if (req !== ctx.req) return;
    renderEpisodeCtx(d, w);
  } catch (e) {
    if (req === ctx.req) ctxShow(`<div class="ctx-note err">${esc(e.message)}</div><button type="button" class="btn" onclick="pickEpisode(${id}, null)">Try again</button>`);
  }
}

function renderEpisodeCtx(d, w) {
  const e = d.episode || {};
  const facts = d.facts || [];
  ctxTitle('Episode #' + e.id);
  const tags = (e.tags || []).length
    ? `<div class="ctx-tags">${e.tags.map(t => `<span class="badge">${esc(t)}</span>`).join('')}</div>`
    : '<span class="muted">-</span>';
  const backlog = facts.length ? '' : `<div class="ctx-note">Nothing has been extracted from this episode yet. It may still be waiting for a consolidation run, or the run found nothing worth keeping.</div>`;
  ctxShow(`
    <div class="ctx-section">
      ${w ? withdrawnNote(w) : ''}
      <div class="ctx-quote lead${w ? ' struck' : ''}">${esc(e.content)}</div>
      ${w ? '' : correctButton('episodes', e.id)}
      <div class="ctx-note">An episode is immutable: consolidation reads it and writes facts, but never edits the memory itself.</div>
    </div>
    <div class="ctx-section">
      <div class="ctx-section-head"><h3>Metadata</h3></div>
      <dl class="metagrid">
        <dt>Tags</dt><dd>${tags}</dd>
        <dt>Namespace</dt><dd class="mono">${esc(nsSlug(e.namespace_id))}</dd>
        <dt>Happened</dt><dd>${ts(e.occurred_at)}</dd>
        <dt>Stored</dt><dd>${ts(e.created_at)}</dd>
      </dl>
      ${(e.external_refs || []).some(r => r.startsWith('session:'))
        ? `<div class="ctx-actions"><button class="btn" onclick="sessionDialog(${e.id})">Read whole session</button></div>` : ''}
    </div>
    <div class="ctx-section">
      <div class="ctx-section-head"><h3>Facts from this episode</h3><span class="count">${facts.length}</span></div>
      ${w && facts.length ? '<div class="ctx-note" style="margin-bottom:10px">Retracting the episode leaves these facts in memory.</div>' : ''}
      ${facts.length ? (w ? relatedToCorrect(facts, factMini, 'facts') : sourceLine(facts.map(factMini).join(''))) : ''}${backlog}
    </div>
    ${recordActions('episodes', e.id)}`);
}

// sessionDialog shows every episode sharing this one's session ref as one
// conversation. The text stays plain on purpose: rendering it as markdown would
// drop anything that looks like an HTML tag from a verbatim record. The id is
// passed instead of the ref, so writer-chosen text never lands in an onclick.
async function sessionDialog(id) {
  try {
    const one = await api('/episodes/' + id);
    const ref = (one.episode.external_refs || []).find(r => r.startsWith('session:'));
    const page = await apiPage('/episodes?namespaces=%2F&limit=1000&ref=' + encodeURIComponent(ref));
    const turns = page.items.map(e => `<div class="ctx-note">${ts(e.occurred_at)} · <span class="mono">#${e.id}</span></div>
      <div class="ctx-quote${e.id === id ? ' lead' : ''}">${esc(e.content)}</div>`).join('');
    const count = page.total == null ? page.items.length : page.total;
    const cut = count > page.items.length ? ` · showing the first ${page.items.length}` : '';
    const d = document.getElementById('dlg');
    d.innerHTML = `<h3>Session</h3>
      <p class="muted" style="margin:0 0 12px"><span class="mono">${esc(ref)}</span> · ${count} episode${count === 1 ? '' : 's'}, oldest first${cut}</p>
      <div style="max-height:65vh;overflow:auto">${turns}</div>
      <div class="actions"><button onclick="dlgClose()">Close</button></div>`;
    d.style.maxWidth = '';
    d.classList.add('wide');
    if (!d.open) d.showModal();
  } catch (e) {
    toast(e.message, true);
  }
}

async function pickFact(id, tr) {
  selectTr(tr);
  ctx.kind = 'fact';
  ctx.id = id;
  revealCtx();
  const req = ++ctx.req;
  ctxTitle('Fact #' + id);
  ctxShow(CTX_SKELETON);
  try {
    const [f, src, w] = await Promise.all([api('/facts/' + id), api('/facts/' + id + '/sources'), withdrawalOf('fact', id)]);
    if (req !== ctx.req) return;
    renderFactCtx(f, (src && src.episodes) || [], w);
  } catch (e) {
    if (req === ctx.req) ctxShow(`<div class="ctx-note err">${esc(e.message)}</div><button type="button" class="btn" onclick="pickFact(${id}, null)">Try again</button>`);
  }
}

function renderFactCtx(f, episodes, w) {
  ctxTitle('Fact #' + f.id);
  const now = Date.now();
  const st = f.valid_until && new Date(f.valid_until) < now ? 'abandoned'
    : f.valid_from && new Date(f.valid_from) > now ? 'pending' : 'active';
  const stLabel = { abandoned: 'expired', pending: 'not yet valid', active: 'active' }[st];
  const range = (f.valid_from || f.valid_until)
    ? `${f.valid_from ? ts(f.valid_from) : '…'} → ${f.valid_until ? ts(f.valid_until) : 'open'}` : 'No validity window';
  const triple = (f.entity || f.property || f.value)
    ? `<dt>Claim</dt><dd>${esc(f.entity || '')} · ${esc(f.property || '')} → ${esc(f.value || '')}</dd>` : '';
  const tags = (f.tags || []).length
    ? `<div class="ctx-tags">${f.tags.map(t => `<span class="badge">${esc(t)}</span>`).join('')}</div>`
    : '<span class="muted">-</span>';
  const sources = episodes.length
    ? (w ? '<div class="ctx-note" style="margin-bottom:10px">Retracting the fact leaves its sources in memory, and they can still come up in Recall.</div>' +
        relatedToCorrect(episodes, episodeMini, 'episodes') : sourceLine(episodes.map(episodeMini).join('')))
    : `<div class="ctx-note">No source episodes in memory: none was recorded, or they have since been retracted or purged.</div>`;
  ctxShow(`
    <div class="ctx-section">
      ${w ? withdrawnNote(w) : ''}
      <div class="ctx-quote lead${w ? ' struck' : ''}">${esc(f.content)}</div>
      ${w ? '' : correctButton('facts', f.id)}
    </div>
    <div class="ctx-section">
      <div class="ctx-section-head"><h3>Source episodes</h3><span class="count">${episodes.length}</span></div>
      ${sources}
    </div>
    <div class="ctx-section">
      <div class="ctx-section-head"><h3>Metadata</h3></div>
      <dl class="metagrid">
        <dt>Tags</dt><dd>${tags}</dd>
        <dt>Namespace</dt><dd class="mono">${esc(nsSlug(f.namespace_id))}</dd>
        <dt>Validity</dt><dd><span class="badge ${w ? 'abandoned' : st}">${w ? 'retracted' : stLabel}</span><span class="muted">${esc(range)}</span></dd>
        <dt>Confidence</dt><dd>${pctCompact(f.confidence)}</dd>
        ${triple}
        <dt>Created</dt><dd>${ts(f.created_at)}</dd>
      </dl>
    </div>
    ${recordActions('facts', f.id)}`);
}

function stat(num, lbl, tab, tone, title) {
  const inner = `<div class="num">${num}</div><div class="lbl">${lbl}</div>`;
  // a count is set large; a word (Healthy, a date) has to fit its tile
  const word = !/^[\d-]/.test(String(num));
  const cls = 'stat' + (tone ? ' ' + tone : '') + (word ? ' word' : '');
  return tab
    ? `<button class="${cls} clickable" onclick="goTab('${tab}')" title="${esc(title || 'Open ' + lbl)}">${inner}</button>`
    : `<div class="${cls}"${title ? ` title="${esc(title)}"` : ''}>${inner}</div>`;
}
function goTab(id) {
  state.tab = id;
  // The tag panel is a per-view popover: carrying it (or its find text) to
  // another tab leaves a filter nobody typed there.
  state.tagPanel = false;
  state.tagQuery = '';
  selecting = false;
  selClear();
  if (location.hash.slice(1) !== id) location.hash = id;
  refresh();
}

// How many of each kind the overview lists before pointing at the full tab.
const NEEDS = 2;
// needsGroup is one kind of thing waiting on the reader: what it is, how many
// there are, and the first few with the action that settles them.
function needsGroup(title, total, tab, rows) {
  if (!rows.length) return '';
  return `<div class="needs-group">
    <div class="card-head">
      <h3>${title} <span class="muted">${Number(total).toLocaleString()}</span></h3>
      <button class="ctx-link" onclick="goTab('${tab}')">${total > rows.length ? 'View all' : 'Open tab'}</button>
    </div>
    <div class="tablewrap"><table><tbody>${rows.join('')}</tbody></table></div>
  </div>`;
}
// A side of a contradiction opens the fact it came from; one that has left
// memory is only text.
function needsSide(value, id, text) {
  return id && text
    ? `<button type="button" class="ctx-link" onclick="pickFact(${id}, null)">${esc(value)}</button>`
    : `<span>${esc(value)}</span>`;
}
function needsRow(body, actions) {
  return `<tr><td class="wrap">${body}</td><td class="row-actions">${actions}</td></tr>`;
}

async function renderOverview() {
  // Totals come from X-Total-Count (one row per request), not from the length of
  // a capped page: the old cards silently said "1000" once a list grew past the
  // API's page size.
  const countOf = async (res, extra) => (await apiPage(`/${res}` + nsQS('&limit=1' + (extra || '')))).total;
  const [episodes, facts, mental, patterns, links, proposed, testing, fails, cons, hypos, goals, recent, backlog] = await Promise.all([
    countOf('episodes'), countOf('facts'), countOf('mental-models'), countOf('patterns'), countOf('causal-links'),
    countOf('hypotheses', '&status=proposed'), countOf('hypotheses', '&status=testing'),
    countOf('failures'),
    apiPage('/contradictions' + nsQS('&status=open&limit=' + NEEDS)),
    apiPage('/hypotheses' + nsQS('&status=corroborated&limit=' + NEEDS)),
    // Whether a goal looks finished is its latest event, not its status, so the
    // active ones are read and filtered here.
    apiPage('/goals' + nsQS('&status=active&limit=1000')),
    apiPage('/facts' + qs(0)), api('/consolidation' + nsQS('')),
  ]);
  const num = v => (v === null || v === undefined) ? '-' : Number(v).toLocaleString();
  const testingNow = (proposed === null || testing === null) ? null : proposed + testing;
  const done = goals.items.filter(g => g.latest_event && g.latest_event.event === 'suggested_complete');
  const conTotal = cons.total ?? cons.items.length, hypoTotal = hypos.total ?? hypos.items.length;
  const needs = needsGroup('Contradictions', conTotal, 'contradictions', cons.items.map(c => needsRow(
      `<b>${esc(c.entity)}</b> <span class="muted">${esc(c.property)}</span><div>${needsSide(c.old_value, c.old_fact_id, c.old_fact_content)} → ${needsSide(c.new_value, c.new_fact_id, c.new_fact_content)}</div>`,
      `<button onclick="conResolve(${c.id})">Resolve</button>`)))
    + needsGroup('Hypotheses to confirm', hypoTotal, 'hypotheses', hypos.items.map(h => needsRow(
      `${esc(h.content)}${h.verification_plan ? `<div class="muted">${esc(h.verification_plan)}</div>` : ''}`,
      `<button data-text="${esc(h.content)}" onclick="hypoConfirm(${h.id}, this.dataset.text)">Confirm</button> <button onclick="hypoReject(${h.id})">Reject</button>`)))
    + needsGroup('Goals that look finished', done.length, 'goals', done.slice(0, NEEDS).map(g => needsRow(
      `${esc(g.content)}${g.latest_event.note ? `<div class="muted">${esc(g.latest_event.note)}</div>` : ''}`,
      `<button data-text="${esc(g.content)}" onclick="goalComplete(${g.id}, this.dataset.text)">Complete</button>`)));
  const pending = backlog.pending_episodes || 0;
  const backlogLine = `Last consolidation <b>${ago(backlog.last_run)}</b> · ` + (pending
    ? `<b>${pending}</b> episode${pending === 1 ? '' : 's'} waiting for extraction`
    : 'all episodes consolidated');
  document.getElementById('content').innerHTML = `
    <h2 class="ov-head">Totals</h2>
    <div class="stats totals">
      ${stat(num(facts), 'Facts', 'facts', 'cyan wide')}
      ${stat(num(episodes), 'Episodes', 'episodes', 'cyan wide')}
      ${stat(num(mental), 'Mental models', 'mental', mental ? '' : 'zero')}
      ${stat(num(patterns), 'Patterns', 'patterns', patterns ? '' : 'zero')}
      ${stat(num(links), 'Causal links', 'links', links ? '' : 'zero')}
      ${stat(num(goals.total ?? goals.items.length), 'Active goals', 'goals')}
      ${stat(num(testingNow), 'Hypotheses in testing', 'hypotheses', testingNow ? '' : 'zero')}
      ${stat(num(fails), 'Failures', 'failures', fails ? '' : 'zero')}
    </div>
    <div class="card needs">
      <h2>Needs you</h2>
      <div class="stats waiting">
        ${stat(num(conTotal), 'Contradictions', 'contradictions', conTotal ? 'magenta' : 'zero')}
        ${stat(num(hypoTotal), 'To confirm', 'hypotheses', hypoTotal ? 'lime' : 'zero')}
        ${stat(num(done.length), 'Goals that look finished', 'goals', done.length ? 'orange' : 'zero')}
      </div>
      ${needs || '<p class="muted">Nothing is waiting for you. Open contradictions, hypotheses ready to confirm and goals that look finished show up here.</p>'}
    </div>
    <div class="ov-pulse">
      <span class="pulse-dot${pending ? ' busy' : ''}"></span>
      <span>${backlogLine}</span>
      <button class="ctx-link" onclick="goTab('runs')">View runs</button>
    </div>
    <div class="card reading">
      <div class="card-head">
        <h2>Recent facts</h2>
        <button class="ctx-link" onclick="goTab('facts')">View all</button>
      </div>
      ${table(['Fact'], recent.items.slice(0, 10).map(f => `<tr class="rowlink" onclick="pickFact(${f.id}, this)"><td class="wrap">${factLine(f, `<span>${ts(f.created_at)}</span>`)}</td></tr>`))}
    </div>`;
  // never as the narrow drawer, and never over something the reader opened
  const newest = document.querySelector('#content .reading tr.rowlink');
  if (newest && !ctx.kind && ctxWide() && !ctxCollapsed()) pickFact(recent.items[0].id, newest);
}

async function renderRecall() {
  // No tag filter here on purpose: recall is a search, and the tags of the
  // results are already on their rows. The tag vocabulary lives on the list
  // tabs, where narrowing is the point.
  document.getElementById('content').innerHTML =
    `<div class="query-hero">
      <svg class="hero-ico" viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
      <input id="q" placeholder="Ask your memory anything…" autofocus>
      <button class="primary" onclick="doRecall()">Recall</button>
    </div>` + '<div class="toolbar filters">' +
    `<label class="muted"><input type="checkbox" id="rt-fact" checked> Facts</label>` +
    `<label class="muted"><input type="checkbox" id="rt-episode" checked> Episodes</label>` +
    `<label class="muted">Follow relations <select id="rt-graph"><option value="">default</option><option value="on">on</option><option value="off">off</option></select></label>` +
    `<label class="muted">Limit <select id="rlimit"><option>10</option><option selected>20</option><option>50</option><option>100</option></select></label>` +
    `<label class="muted">Memory as it was on <input type="datetime-local" id="rasof"></label>` +
    '</div><div id="recall-out"></div>';
  document.getElementById('q').addEventListener('keydown', e => { if (e.key === 'Enter') doRecall(); });
}
// armNote says where one search arm placed a result: its rank and raw score, or
// nothing when the arm did not return it.
function armNote(name, rank, score, digits) {
  if (!rank) return '';
  const n = Number(score);
  return `<span class="arm">${name} #${rank}${Number.isFinite(n) ? ` (${n.toFixed(digits)})` : ''}</span>`;
}
// Which searches found a result, in words. The ranks and scores behind it show
// once "How this recall ran" is open.
function foundBy(t) {
  const by = [t.vector_rank && 'meaning', t.keyword_rank && 'keywords', t.graph_rank && 'relations'].filter(Boolean);
  return by.length ? `<span>found by ${by.join(', ')}</span>` : '';
}
// recallLine is one result in the same reading style as the fact and episode
// lists; how it was ranked rides underneath instead of in columns of its own.
function recallLine(r) {
  const t = r.trace || {};
  const boost = (t.recency_factor != null && (t.recency_factor !== 1 || t.importance_factor !== 1))
    ? `<span class="arm">recency ×${t.recency_factor.toFixed(2)}, importance ×${t.importance_factor.toFixed(2)}</span>` : '';
  const dot = r.type === 'fact' ? magnitude(r) : '<i class="mag raw" aria-hidden="true"></i>';
  return `<div class="mem">${dot}<div><div class="mem-text">${esc(r.content)}</div><div class="mem-meta"><span>${esc(r.type)}</span>${state.ns === '/' ? `<span>${esc(nsSlug(r.namespace_id))}</span>` : ''}<span>${ts(r.occurred_at || r.created_at)}</span>${foundBy(t)}${armNote('vector', t.vector_rank, t.vector_similarity, 3)}${armNote('keyword', t.keyword_rank, t.keyword_score, 3)}${armNote('graph', t.graph_rank, t.graph_score, 2)}${t.fused_score != null ? `<span class="arm">fused ${t.fused_score.toFixed(3)}</span>` : ''}${boost}<span class="mono">#${r.id}</span>${tagChips(r.tags, false)}</div></div></div>`;
}
// Only facts and episodes have a context column to open.
function resultRow(r, cells) {
  const open = { fact: 'pickFact', episode: 'pickEpisode' }[r.type];
  return `<tr${open ? ` class="rowlink" onclick="${open}(${Number(r.id)}, this)"` : ''}>${cells}</tr>`;
}
async function doRecall() {
  const q = document.getElementById('q').value.trim();
  if (!q) return;
  const types = ['fact', 'episode'].filter(t => document.getElementById('rt-' + t).checked);
  if (!types.length) { toast('Pick facts, episodes or both', true); return; }
  const body = { query: q, namespaces: [state.ns], limit: Number(document.getElementById('rlimit').value), trace: true };
  if (types.length === 1) body.types = types;
  const asOf = document.getElementById('rasof').value;
  if (asOf) body.as_of = new Date(asOf).toISOString();
  const graph = document.getElementById('rt-graph').value;
  if (graph) body.graph = graph === 'on';
  try {
    const res = await api('/recall', { method: 'POST', body: JSON.stringify(body) });
    const results = (res && res.results) || [];
    document.getElementById('recall-out').innerHTML = (results.length ? table(['Result', 'Relevance'],
      results.map(r => resultRow(r, `<td class="wrap">${recallLine(r)}</td><td>${relevance(r.score)}</td>`)), 'reading')
      : '<div class="empty"><div>No memory matched. Try other words, or widen the namespace.</div></div>') +
      recallTraceCard(res && res.trace);
  } catch (e) { toast(e.message, true); }
}

// A search score orders the results; it says nothing about how sure the memory
// is, so it is not drawn like the confidence bar.
function relevance(v) {
  const n = Number(v);
  return `<span class="muted mono">${Number.isFinite(n) ? n.toFixed(2) : '-'}</span>`;
}

function sourceTypeBadge(type) {
  const colors = { fact: 'active', episode: 'pending', mental_model: 'completed', failure: 'abandoned', goal: 'testing' };
  return `<span class="badge ${colors[type] || 'pending'}">${esc(type)}</span>`;
}

async function renderReflect() {
  loadMarkdownLibs().catch(() => {});
  document.getElementById('content').innerHTML =
    `<div class="query-hero">
      <svg class="hero-ico" viewBox="0 0 24 24">${icons.reflect}</svg>
      <input id="rq" placeholder="Ask a question… e.g. What do we know about the Kafka migration?" autofocus>
      <button class="primary" onclick="doReflect()">Reflect</button>
    </div>` + '<div class="toolbar filters">' +
    `<label class="muted">Limit <select id="rl-limit"><option>5</option><option selected>10</option><option>20</option><option>50</option></select></label>` +
    `<label class="muted">Source variety <select id="rl-mmr"><option value="" selected>default</option><option value="0">most relevant</option><option value="0.5">balanced</option><option value="1">most varied</option></select></label>` +
    `<label class="muted">Context <input type="text" id="rl-context" placeholder="optional extra context" style="min-width:200px"></label>` +
    `<label class="muted">Memory as it was on <input type="datetime-local" id="rl-asof"></label>` +
    `<label class="muted"><input type="checkbox" id="rl-skip-mm"> Skip mental models</label>` +
    '</div><div id="reflect-out"></div>';
  document.getElementById('rq').addEventListener('keydown', e => { if (e.key === 'Enter') doReflect(); });
}

async function doReflect() {
  const q = document.getElementById('rq').value.trim();
  if (!q) return;
  const out = document.getElementById('reflect-out');
  out.innerHTML = '<div class="muted" style="padding:20px">Reflecting… this recalls memories and synthesizes an answer.</div>';
  const body = {
    query: q,
    namespaces: [state.ns],
    limit: Number(document.getElementById('rl-limit').value),
  };
  const mmr = document.getElementById('rl-mmr').value;
  if (mmr !== '') body.mmr = parseFloat(mmr);
  const ctx = document.getElementById('rl-context').value.trim();
  if (ctx) body.context = ctx;
  const asOf = document.getElementById('rl-asof').value;
  if (asOf) body.as_of = new Date(asOf).toISOString();
  if (document.getElementById('rl-skip-mm').checked) body.skip_mental_models = true;
  try {
    const res = await api('/reflect', { method: 'POST', body: JSON.stringify(body) });
    const sources = res.sources || [];
    const mmCount = res.mental_model_count || 0;
    const hyps = res.hypotheses || [];
    const srcRows = sources.map(s => resultRow(s, `<td class="wrap"><div class="mem"><i class="mag${s.type === 'fact' ? '' : ' raw'}" aria-hidden="true"></i><div><div class="mem-text">${esc(s.content)}</div><div class="mem-meta"><span>${esc(s.type)}</span><span class="mono">#${s.id}</span></div></div></div></td><td>${relevance(s.score)}</td>`));
    // The answer may rest on a belief the system has not verified. Showing it
    // here, with how thin the evidence is, is the difference between an answer
    // and a guess dressed the same way.
    const hypRows = hyps.map(h => `<tr>
      <td class="mono">#${h.id}</td>
      <td><span class="badge ${h.status === 'testing' ? 'pending' : 'pending'}">${esc(h.status)}</span></td>
      <td class="wrap" style="min-width:280px">${esc(h.content)}</td>
      <td>${pct(h.confidence)}</td>
      <td class="muted">${!h.support_facts ? 'nothing yet' : `${h.support_facts} fact${h.support_facts === 1 ? '' : 's'}${h.support_episodes <= 1 ? ' · <b>single source</b>' : ' · ' + h.support_episodes + ' conversations'}`}</td>
    </tr>`);
    out.innerHTML = `<div class="card"><h2>Answer</h2>
      <div class="card-body md answer">${md(res.answer)}</div>
      <div class="muted answer-meta">
        ${res.recall_count} memories recalled · ${mmCount} mental model${mmCount === 1 ? '' : 's'} used · ${res.duration_ms} ms
      </div>
    </div>` +
    (hyps.length ? `<div class="card"><h2>Unverified beliefs the answer considered (${hyps.length})</h2>
      <p class="muted">These are open hypotheses, not facts. If the answer leans on one, it says so.</p>
      ${table(['#', 'Status', 'Belief', 'Confidence', 'Evidence'], hypRows)}</div>` : '') +
    (sources.length ? `<div class="card"><h2>Sources (${sources.length})</h2>${table(
      ['Source', 'Relevance'], srcRows, 'reading'
    )}</div>` : '');
    if (hyps.length) toast(`${hyps.length} unverified belief${hyps.length === 1 ? '' : 's'} weighed in the answer`);
  } catch (e) {
    out.innerHTML = `<div class="empty error"><div class="big">!</div><div>${esc(e.message)}</div></div>`;
    toast(e.message, true);
  }
}

// recallTraceCard explains the run itself: how the query was read and what each
// step returned, so an unexpected ranking can be traced to the step that caused it.
function recallTraceCard(tr) {
  if (!tr) return '';
  // One chip per step: rows it produced and the time since the previous step.
  const steps = (tr.stages || []).map(s => `<span class="badge pending" title="rows returned, time since the previous step">${esc(s.name)}${s.count ? ' · ' + s.count : ''} · ${s.ms.toFixed(1)} ms</span>`).join(' ');
  const weights = [];
  if (tr.recency_weight > 0) weights.push(`recency ${tr.recency_weight} (half-life ${esc(tr.recency_half_life)})`);
  if (tr.importance_weight > 0) weights.push(`importance ${tr.importance_weight}`);
  return `<details class="card trace"><summary>How this recall ran</summary>
    <div class="card-body">
      <div class="muted" style="margin-bottom:10px">
        ${tr.hybrid ? 'Hybrid: vector + keyword' + (tr.graph ? ' + graph' : '') + ', reciprocal rank fusion (k=' + tr.rrf_k + ')' : 'Vector only (no usable keyword terms or hybrid recall is off)'} ·
        ${tr.candidates} candidates per arm · min similarity ${tr.min_similarity} · ${tr.namespace_ids} namespace${tr.namespace_ids === 1 ? '' : 's'}
        ${tr.as_of ? ' · as of ' + esc(ts(tr.as_of)) : ''}${weights.length ? ' · ' + weights.join(', ') : ' · no recency or importance weighting'}
        ${(tr.tags || []).length ? ' · tags ' + tr.tags.map(esc).join(' + ') : ''}
        · total ${tr.total_ms.toFixed(1)} ms
      </div>
      ${tr.keyword_query ? `<div style="margin-bottom:10px">Keyword query: <span class="mono">${esc(tr.keyword_query)}</span></div>` : ''}
      ${tr.graph ? `<div style="margin-bottom:10px">Entities named in the query: ${(tr.graph_entities || []).length ? (tr.graph_entities || []).map(e => `<span class="badge pending">${esc(e)}</span>`).join(' ') : '<span class="muted">none: the graph arm had nothing to start from</span>'}</div>` : ''}
      <div style="display:flex;flex-wrap:wrap;gap:6px">${steps}</div>
    </div></details>`;
}

async function renderEpisodes() {
  // Tags, namespace and timestamps are metadata: they live in the context rail
  // for the episode you open, so the list stays one readable column.
  await listTab('episodes', {
    actions: selectBar(),
    above: await tagBar(),
    path: o => '/episodes' + qs(o, tagQS()),
    headers: ['Episode', ''],
    fields: ['id', 'content', 'tags'],
    row: e => `<tr class="rowlink" onclick="pickEpisode(${e.id}, this)">
      <td class="wrap">${selectBox('episodes', e.id)}<div class="mem"><i class="mag raw" aria-hidden="true"></i><div><div class="mem-text">${esc(e.content)}</div><div class="mem-meta"><span>${ts(e.occurred_at)}</span>${state.ns === '/' ? `<span>${esc(nsSlug(e.namespace_id))}</span>` : ''}<span class="mono">#${e.id}</span></div></div></div></td>
      <td class="row-actions"><button onclick="event.stopPropagation();retractDialog('episodes', ${e.id})">Retract</button><button class="danger" onclick="event.stopPropagation();purge('episodes', ${e.id})">Purge</button></td>
    </tr>`,
  });
}

function factLine(f, extra) {
  const n = Math.round(Math.max(0, Math.min(1, Number(f.confidence) || 0)) * 100);
  return `<div class="mem">${magnitude(f)}<div><div class="mem-text">${esc(f.content)}</div><div class="mem-meta"><span>${n}% confidence</span>${state.ns === '/' ? `<span>${esc(nsSlug(f.namespace_id))}</span>` : ''}${extra || ''}<span class="mono">#${f.id}</span></div></div></div>`;
}

async function renderFacts() {
  // The structured claim rides under the sentence, and the confidence sits
  // beside the sentence: the sidebar shows it too, but reading a list without
  // it in the middle column made the number look arbitrary.
  const structured = f => f.entity || f.property || f.value
    ? `<span>${esc(f.entity || '')} · ${esc(f.property || '')} → ${esc(f.value || '')}</span>` : '';
  await listTab('facts', {
    actions: selectBar(),
    above: await tagBar(),
    path: o => '/facts' + qs(o, tagQS()),
    headers: ['Fact', ''],
    fields: ['id', 'content', 'entity', 'property', 'value', 'tags'],
    row: f => `<tr class="rowlink" onclick="pickFact(${f.id}, this)">
      <td class="wrap">${selectBox('facts', f.id)}${factLine(f, structured(f))}</td>
      <td class="row-actions"><button onclick="event.stopPropagation();retractDialog('facts', ${f.id})">Retract</button><button class="danger" onclick="event.stopPropagation();purge('facts', ${f.id})">Purge</button></td>
    </tr>`,
  });
}

// One vocabulary for the two goal views: the badge on a goal's latest event and
// the row in the log must agree, or the same event reads as two different things.
const GOAL_EVENT_TONE = {
  created: 'pending', progress: 'testing', suggested_complete: 'proposed',
  contradicted: 'rejected', completed: 'confirmed', abandoned: 'abandoned',
};

async function renderGoals() {
  // Subgoal and failure counts come from the page on screen (plus the failure
  // set fetched in enrich), so they describe what is visible.
  const fails = new Map();
  const pageMap = (L, key, build) => L[key] || (L[key] = build());
  const parentOf = (L, id) => pageMap(L, 'byId', () => new Map(L.items.map(g => [g.id, g]))).get(id);
  const subsOf = (L, id) => {
    const subs = pageMap(L, 'subs', () => {
      const m = new Map();
      for (const g of L.items) if (g.parent_id) m.set(g.parent_id, (m.get(g.parent_id) || 0) + 1);
      return m;
    });
    return subs.get(id) || 0;
  };
  const goal = (g, L) => `<span class="mono">#${g.id}</span> ${esc(g.content)}` +
    (g.parent_id ? `<div class="muted">part of ${parentOf(L, g.parent_id) ? `<span class="mono">#${g.parent_id}</span> ${esc(parentOf(L, g.parent_id).content)}` : `#${g.parent_id}`}</div>` : '') +
    (g.notes ? `<div class="muted">${esc(g.notes)}</div>` : '');
  const status = g => badge(g.status) +
    (g.completed_at ? `<div class="muted">${ts(g.completed_at)}</div>` : g.abandoned_at ? `<div class="muted">${ts(g.abandoned_at)}</div>` : '');
  const related = (g, L) => {
    const s = subsOf(L, g.id), f = fails.get(g.id) || 0;
    return s || f ? `<span class="muted">${s} subgoal${s === 1 ? '' : 's'} · ${f} failure${f === 1 ? '' : 's'}</span>` : '<span class="muted">-</span>';
  };
  await listTab('goals', {
    path: o => '/goals' + qs(o),
    headers: ['Goal', ''],
    fields: ['id', 'content', 'notes', 'status', 'priority'],
    actions: `<button class="primary" onclick="goalDialog()">+ New goal</button>`,
    enrich: async () => {
      const failures = await apiList('/failures' + nsQS('&limit=1000'));
      for (const f of failures) if (f.goal_id) fails.set(f.goal_id, (fails.get(f.goal_id) || 0) + 1);
    },
    row: (g, L) => `<tr class="rowlink" onclick="pickRow('goals', ${g.id}, this)">
        <td class="wrap">${goal(g, L)}</td>
        <td class="row-actions">
          <button onclick="event.stopPropagation();goalComplete(${g.id})">Complete</button>
          <button onclick="event.stopPropagation();goalAbandon(${g.id})">Abandon</button>
          <button class="danger" onclick="event.stopPropagation();del('goals', ${g.id})">Delete</button>
        </td>
      </tr>`,
    railTitle: g => 'Goal #' + g.id,
    rail: (g, L) => `
      <div class="ctx-section"><div class="ctx-quote lead">${esc(g.content)}</div></div>
      ${ctxSection('Metadata', metaGrid([
        ['Status', status(g)],
        ['Priority', `${pctCompact(Number(g.priority) / 10)}<span class="muted">${esc(g.priority)} / 10</span>`],
        ['Related', related(g, L)],
        ['Namespace', `<span class="mono">${esc(nsSlug(g.namespace_id))}</span>`],
        ['Created', ts(g.created_at)],
      ]))}
      ${g.notes ? ctxSection('Notes', `<div class="ctx-quote">${esc(g.notes)}</div>`) : ''}
      ${g.latest_event ? goalEventSection(g.latest_event) : ''}`,
  });
}
// goalEventSection is the last thing the log knows about a goal, shown next to it
// so "why does it say suggested_complete" needs no tab switch.
function goalEventSection(ev) {
  const evidence = ev.fact_id ? `on fact <span class="mono">#${ev.fact_id}</span>` :
    ev.episode_id ? `evidence <span class="mono">episode #${ev.episode_id}</span>` : '';
  return ctxSection('Latest event',
    `<span class="badge ${GOAL_EVENT_TONE[ev.event] || 'pending'}">${esc(ev.event)}</span>
     <span class="muted">${ts(ev.created_at)} · ${esc(ev.actor)}</span>
     ${ev.note ? `<div class="ctx-quote">${esc(ev.note)}</div>` : ''}
     ${ev.confidence != null ? `<div class="muted">confidence <span class="mono">${Number(ev.confidence).toFixed(2)}</span></div>` : ''}
     ${evidence ? `<div class="muted">${evidence}</div>` : ''}`);
}
async function goalDialog() {
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>New goal</h3>
    <label>Content</label><textarea id="g-content"></textarea>
    <label>Priority (0-10)</label><input id="g-priority" type="number" value="5">
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="goalCreate()">Create</button></div>`;
  d.showModal();
}
async function goalCreate() {
  await api('/goals', { method: 'POST', body: JSON.stringify({
    namespaces: [state.ns], content: document.getElementById('g-content').value,
    priority: parseInt(document.getElementById('g-priority').value || '5', 10) }) });
  dlgClose(); refresh(); toast('Goal created');
}
// goalNote asks before a goal is closed; the note is optional.
async function goalNote(verb, id, text) {
  const note = await uiPrompt({
    title: `${verb} goal #${id}`,
    message: text || itemText('goals', id),
    label: 'Note (optional)',
    confirmLabel: `${verb} goal`,
  });
  return note === null ? null : note.trim();
}
async function goalComplete(id, text) {
  const note = await goalNote('Complete', id, text);
  if (note === null) return;
  await api(`/goals/${id}/complete`, { method: 'POST', body: JSON.stringify({ notes: note || 'completed via UI' }) });
  refresh(); toast('Goal completed');
}
async function goalAbandon(id) {
  const note = await goalNote('Abandon', id);
  if (note === null) return;
  await api(`/goals/${id}/abandon`, { method: 'POST', body: JSON.stringify({ notes: note || 'abandoned via UI' }) });
  refresh(); toast('Goal abandoned');
}

function mmTags(tags) {
  if (!tags || !tags.length) return '<span class="muted">-</span>';
  return tags.map(t => `<span class="badge">${esc(t)}</span>`).join(' ');
}
function mmStale(m) {
  // A regeneration in flight has no row state of its own on the server: the
  // model keeps its old last_refreshed_* until the new answer lands, so without
  // this the row would show "stale" for the whole run and look stuck.
  if (state.mmBusy.has(m.id)) return '<span class="badge pending">refreshing</span>';
  if (!m.content) {
    if (!m.last_refresh_failed_at && m.last_refreshed_at) return '<span class="badge pending">cleared</span>';
    return m.last_refresh_failed_at
      ? '<span class="badge abandoned">failed</span>'
      : '<span class="badge pending">generating</span>';
  }
  if (!m.is_stale) return '<span class="badge active">fresh</span>';
  const why = m.stale_reason ? ` title="${esc(m.stale_reason)}"` : '';
  return `<span class="badge abandoned"${why}>stale</span>`;
}
/* Markdown for mental model content, bundled under /ui/vendor. Loaded on the
   tab instead of the shell: it is only needed here. */
const MD_LIBS = ['marked.umd.js', 'purify.min.js'];
let mdLibsPromise = null;
function loadMarkdownLibs() {
  if (window.marked && window.DOMPurify) return Promise.resolve();
  if (mdLibsPromise) return mdLibsPromise;
  mdLibsPromise = MD_LIBS.reduce((p, file) => p.then(() => new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = '/ui/vendor/' + file;
    s.onload = resolve;
    s.onerror = () => reject(new Error('Could not load ' + file));
    document.head.appendChild(s);
  })), Promise.resolve());
  mdLibsPromise.catch(() => { mdLibsPromise = null; });
  return mdLibsPromise;
}
// md renders model content as sanitized markdown. The content is LLM output, so
// it is never trusted: DOMPurify strips scripts, event handlers and javascript:
// URLs before it reaches innerHTML.
function md(text) {
  if (!text) return '';
  if (!window.marked || !window.DOMPurify) return `<pre class="md">${esc(text)}</pre>`;
  return DOMPurify.sanitize(marked.parse(text, { gfm: true, breaks: true }));
}
// mdPlain is the one-line preview for the table cell: markdown characters would
// make the row unreadable, and rendering a truncated document would cut tags.
function mdPlain(s) {
  return String(s || '')
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/^#{1,6}\s+/gm, '')
    .replace(/^\s*>\s?/gm, '')
    .replace(/^\s*[-*+]\s+/gm, '• ')
    .replace(/^\s*\d+\.\s+/gm, '')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/__([^_]+)__/g, '$1')
    .replace(/\*([^*]+)\*/g, '$1')
    .replace(/_([^_]+)_/g, '$1')
    .replace(/~~([^~]+)~~/g, '$1')
    .replace(/\|/g, ' ')
    .replace(/^[-: ]{3,}$/gm, '')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}
function mmContent(m) {
  const c = m.content || '';
  if (!c) {
    if (m.last_refresh_failed_at) {
      return `<div class="err">generation failed</div><div class="muted wrap">${esc(m.last_refresh_error || '')}</div>`;
    }
    return m.last_refreshed_at
      ? '<span class="muted">cleared</span>'
      : '<span class="muted">generating…</span>';
  }
  const plain = mdPlain(c);
  const short = plain.length > 240 ? plain.slice(0, 240) + '…' : plain;
  return `<div class="wrap">${esc(short)}</div>` +
    (plain.length > 240 ? `<details style="margin-top:4px"><summary class="muted" style="cursor:pointer">show more</summary><div class="md" style="margin-top:4px">${md(c)}</div></details>` : '');
}

async function renderMentalModels() {
  await loadMarkdownLibs().catch(() => {});
  await listTab('mental', {
    path: o => '/mental-models' + qs(o),
    headers: ['Name', 'Content', ''],
    fields: ['id', 'name', 'content', 'source_query', 'tags'],
    actions: `<button class="primary" onclick="mmDialog()">+ New mental model</button>`,
    row: m => `<tr class="rowlink" onclick="pickRow('mental', ${m.id}, this)">
      <td class="wrap nm"><span class="mono">#${m.id}</span> <b>${esc(m.name)}</b></td>
      <td class="wrap" style="max-width:640px">${mmContent(m)}</td>
      <td class="row-actions">
        <button onclick="event.stopPropagation();mmView(${m.id})">View</button>
        <button onclick="event.stopPropagation();mmRefresh(${m.id})">Refresh</button>
        <button class="danger" onclick="event.stopPropagation();del('mental-models', ${m.id})">Delete</button>
      </td>
    </tr>`,
    railTitle: m => m.name,
    rail: m => `
      <div class="ctx-section">
        <div class="ctx-section-head"><h3>Source query</h3><span class="count">#${m.id}</span></div>
        <div class="ctx-quote">${esc(m.source_query)}</div>
      </div>
      ${ctxSection('Metadata', metaGrid([
        ['Status', mmStale(m)],
        ['Tags', `<div class="ctx-tags">${mmTags(m.tags)}</div>`],
        ['Scope', m.namespace_id ? `<span class="mono">${esc(nsSlug(m.namespace_id))}</span>` : '<span class="muted">all namespaces</span>'],
        ['Refreshed', m.last_refreshed_at ? ts(m.last_refreshed_at) : '<span class="muted">never</span>'],
        ['Created', ts(m.created_at)],
      ]))}
      ${m.last_refresh_failed_at ? ctxSection('Last refresh failed',
        `<div class="ctx-note err">${ts(m.last_refresh_failed_at)} - ${esc(m.last_refresh_error || 'unknown error')}</div>`) : ''}
      ${ctxSection('Content', m.content
        ? `<div class="md">${md(m.content)}</div>`
        : `<div class="ctx-note">${m.last_refresh_failed_at ? 'Generation failed.' : m.last_refreshed_at ? 'Cleared.' : 'Generating…'}</div>`)}`,
  });
}

// mmSettingsFields renders the refresh and source settings shared by the create
// and the edit dialog; m is {} for a new model.
function mmSettingsFields(m) {
  const minutes = m.min_refresh_interval_seconds == null ? '' : m.min_refresh_interval_seconds / 60;
  return `
    <label><input id="mm-auto" type="checkbox" style="width:auto" ${m.auto_refresh === false ? '' : 'checked'}> Refresh automatically after consolidation</label>
    <label>Minimum minutes between automatic refreshes (empty = 60)</label><input id="mm-interval" type="number" min="0" max="43200" value="${minutes}">
    <label>Source tags (comma-separated; memories with at least one, empty = all)</label><input id="mm-source-tags" value="${esc((m.source_tags || []).join(', '))}">
    <label>Source types (fact, episode, failure, goal; empty = facts and episodes)</label><input id="mm-source-types" value="${esc((m.source_types || []).join(', '))}">
    <label>Number of source memories</label><input id="mm-source-limit" type="number" min="1" max="100" value="${m.source_limit || 20}">`;
}
function mmSettingsValues() {
  const list = id => document.getElementById(id).value.split(',').map(t => t.trim()).filter(Boolean);
  const minutes = document.getElementById('mm-interval').value.trim();
  return {
    auto_refresh: document.getElementById('mm-auto').checked,
    min_refresh_interval_seconds: minutes === '' ? -1 : Math.round(Number(minutes) * 60),
    source_tags: list('mm-source-tags'),
    source_types: list('mm-source-types'),
    source_limit: parseInt(document.getElementById('mm-source-limit').value || '0', 10),
  };
}

function mmDialog() {
  const d = document.getElementById('dlg');
  const scoped = state.ns !== '/' ? `<option value="ns">Only ${esc(state.ns)} and its children</option>` : '';
  d.innerHTML = `<h3>New mental model</h3>
    <label>Name</label><input id="mm-name" placeholder="e.g. Kafka Migration">
    <label>Source query (the question reflect answers to generate content)</label><textarea id="mm-query" placeholder="What do we know about the Kafka migration?"></textarea>
    <label>Tags (comma-separated, optional)</label><input id="mm-tags" placeholder="infrastructure, messaging">
    <label>Use memories from</label><select id="mm-scope"><option value="all">All namespaces (global)</option>${scoped}</select>
    <p class="muted" style="margin:14px 0 0">A global model reads every namespace, is refreshed when anything changes, and is available to reflect from any namespace. A scoped model only reads the chosen namespace and its children.</p>
    <label>Max tokens</label><input id="mm-tokens" type="number" value="2048" min="256" max="8192">
    ${mmSettingsFields({})}
    <div id="mm-status" class="muted" role="status" aria-live="polite" style="margin-top:10px;min-height:18px"></div>
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button id="mm-create-btn" class="primary" onclick="mmCreate()">Create</button></div>`;
  d.showModal();
}
async function mmCreate() {
  const name = document.getElementById('mm-name').value.trim();
  const query = document.getElementById('mm-query').value.trim();
  const status = document.getElementById('mm-status');
  const btn = document.getElementById('mm-create-btn');
  const stop = msg => { status.className = 'err'; status.textContent = msg; btn.disabled = false; btn.textContent = 'Create'; };
  if (!name || !query) { stop('Name and source query are required'); return; }

  const tags = document.getElementById('mm-tags').value.split(',').map(t => t.trim()).filter(Boolean);
  const maxTokens = parseInt(document.getElementById('mm-tokens').value || '2048', 10);
  const scoped = document.getElementById('mm-scope').value === 'ns';
  const namespaces = scoped ? [state.ns] : [];
  // The progress and the error belong in the dialog: a toast fired while a modal
  // is open used to render under its backdrop, which is exactly how a refused
  // create looked like "nothing happened".
  status.className = 'muted';
  status.textContent = `Queueing ${scoped ? state.ns : 'all namespaces'}…`;
  btn.disabled = true;
  let mm;
  try {
    mm = await api('/mental-models', { method: 'POST', body: JSON.stringify({
      name, source_query: query, namespaces, tags, max_tokens: maxTokens, ...mmSettingsValues(), async: true }) });
  } catch (e) {
    stop(e.message);
    return;
  }
  // Generation runs on the server in the background: close the dialog now so
  // the list is usable, and let mmWait() replace "generating…" when it lands.
  dlgClose(); refresh(); toast('Generating in the background…');
  if (mm && mm.id) mmWait(mm.id);
}

// mmBaseline records the refresh state a model had before we asked for a new
// one, so completion can be judged against that instead of against the row.
function mmBaseline(m) {
  return { refreshed: (m && m.last_refreshed_at) || '', failed: (m && m.last_refresh_failed_at) || '' };
}

// mmWait polls one queued model until the server records a refresh newer than
// the one we started from. The old test - content present and
// last_refreshed_source_query equal to source_query - was true for a model that
// went stale because new memories arrived, so the first poll (3s) declared it
// done while the regeneration was still running, and the row kept its stale
// badge until a manual reload. It keeps running when the reader moves to
// another tab, but only re-renders the mental-model tab so it never yanks them
// back.
async function mmWait(id, base) {
  base = base || { refreshed: '', failed: '' };
  for (let i = 0; i < 80; i++) {
    await new Promise(r => setTimeout(r, 3000));
    let m;
    try { m = await api(`/mental-models/${id}`); } catch (e) { state.mmBusy.delete(id); return; }
    const refreshed = m.last_refreshed_at || '';
    const failed = m.last_refresh_failed_at || '';
    if (refreshed !== base.refreshed && m.content) {
      state.mmBusy.delete(id);
      if (state.tab === 'mental') { toast('Mental model ready'); refresh({ quiet: true }); }
      return;
    }
    // A failed regeneration records its own timestamp and keeps the old content.
    // RFC3339 strings of one format compare correctly as text.
    if (failed && failed !== base.failed && failed > refreshed) {
      state.mmBusy.delete(id);
      if (state.tab === 'mental') {
        toast('Generation failed: ' + (m.last_refresh_error || 'unknown error'), true);
        refresh({ quiet: true });
      }
      return;
    }
    if (state.tab === 'mental') refresh({ quiet: true });
  }
  state.mmBusy.delete(id);
  if (state.tab === 'mental') refresh({ quiet: true });
}
async function mmRefresh(id) {
  let base;
  try {
    base = mmBaseline(await api(`/mental-models/${id}`));
  } catch (e) {
    toast(e.message, true);
    return;
  }
  toast('Refreshing in the background…');
  state.mmBusy.add(id);
  try {
    await api(`/mental-models/${id}/refresh`, { method: 'POST', body: JSON.stringify({ async: true }) });
  } catch (e) {
    state.mmBusy.delete(id);
    toast(e.message, true);
    return;
  }
  refresh({ quiet: true }); mmWait(id, base);
}

// mmEdit opens the same dialog in edit mode. Scope is fixed at creation: moving
// a document between scopes is a different decision than fixing its question.
async function mmEdit(id) {
  const m = await api(`/mental-models/${id}`);
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>Edit mental model <span class="mono muted">#${m.id}</span></h3>
    <label>Name</label><input id="mm-name" value="${esc(m.name)}">
    <label>Source query (the question reflect answers to generate content)</label><textarea id="mm-query">${esc(m.source_query)}</textarea>
    <label>Tags (comma-separated, optional)</label><input id="mm-tags" value="${esc((m.tags || []).join(', '))}">
    <label>Scope</label><div class="muted" style="margin-bottom:4px">${m.namespace_id ? esc(nsSlug(m.namespace_id)) : 'all namespaces (global)'}</div>
    <p class="muted" style="margin:10px 0 0">Changing the source query makes the stored content stale until it is rebuilt.</p>
    <label>Max tokens</label><input id="mm-tokens" type="number" value="${m.max_tokens || 2048}" min="256" max="8192">
    ${mmSettingsFields(m)}
    <div id="mm-status" class="muted" role="status" aria-live="polite" style="margin-top:10px;min-height:18px"></div>
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="mmSave(${m.id}, false)">Save</button><button id="mm-save-refresh" class="primary" onclick="mmSave(${m.id}, true)">Save &amp; refresh</button></div>`;
  if (!d.open) d.showModal();
}
async function mmSave(id, rebuild) {
  const status = document.getElementById('mm-status');
  const btn = document.getElementById('mm-save-refresh');
  const name = document.getElementById('mm-name').value.trim();
  const query = document.getElementById('mm-query').value.trim();
  const tags = document.getElementById('mm-tags').value.split(',').map(t => t.trim()).filter(Boolean);
  const maxTokens = parseInt(document.getElementById('mm-tokens').value || '2048', 10);
  if (!name || !query) {
    status.className = 'err'; status.textContent = 'Name and source query are required';
    return;
  }
  status.className = 'muted'; status.textContent = 'Saving…';
  btn.disabled = true;
  try {
    await api(`/mental-models/${id}`, { method: 'PATCH', body: JSON.stringify({
      name, source_query: query, tags, max_tokens: maxTokens, ...mmSettingsValues() }) });
  } catch (e) {
    status.className = 'err'; status.textContent = e.message; btn.disabled = false;
    return;
  }
  let base = { refreshed: '', failed: '' };
  if (rebuild) {
    try { base = mmBaseline(await api(`/mental-models/${id}`)); } catch (e) { /* keep the empty baseline */ }
    try {
      await api(`/mental-models/${id}/refresh`, { method: 'POST', body: JSON.stringify({ async: true }) });
    } catch (e) {
      status.className = 'err'; status.textContent = e.message; btn.disabled = false;
      return;
    }
    state.mmBusy.add(id);
  }
  dlgClose(); refresh();
  toast(rebuild ? 'Rebuilding in the background…' : 'Mental model saved');
  if (rebuild) mmWait(id, base);
}
async function mmView(id) {
  const [m, versions] = await Promise.all([
    api(`/mental-models/${id}`),
    api(`/mental-models/${id}/history`).catch(() => []),
  ]);
  const history = (versions || []).length
    ? `<label>Previous versions</label><div style="margin-bottom:12px">${versions.map(v =>
        `<details style="margin-bottom:4px"><summary class="muted" style="cursor:pointer">replaced ${ts(v.replaced_at)} by ${esc(v.replaced_by)}</summary><div class="md" style="margin-top:4px">${md(v.content)}</div></details>`).join('')}</div>`
    : '';
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>${esc(m.name)} <span class="mono muted">#${m.id}</span></h3>
    <label>Source query</label><div class="muted" style="margin-bottom:12px">${esc(m.source_query)}</div>
    <label>Tags</label><div style="margin-bottom:12px">${mmTags(m.tags)}</div>
    <label>Scope</label><div class="muted" style="margin-bottom:12px">${m.namespace_id ? esc(nsSlug(m.namespace_id)) : 'all namespaces (global)'}</div>
    <label>Content</label>${m.content ? `<div class="md" style="background:var(--panel-2);padding:12px;border-radius:6px;margin-bottom:12px">${md(m.content)}</div>` : `<div class="muted" style="margin-bottom:12px">${m.last_refreshed_at ? 'cleared' : 'generating…'}</div>`}
    ${history}
    ${m.last_refresh_failed_at ? `<div class="err" style="margin-bottom:12px">Last refresh failed ${ts(m.last_refresh_failed_at)}: ${esc(m.last_refresh_error || 'unknown error')}</div>` : ''}
    <div class="muted" style="margin-bottom:12px">Last refreshed: ${m.last_refreshed_at ? ts(m.last_refreshed_at) : 'never'} · Created: ${ts(m.created_at)}</div>
    <div class="actions"><button onclick="dlgClose()">Close</button><button onclick="mmEdit(${m.id})">Edit</button><button onclick="dlgClose();mmRefresh(${m.id})">Refresh</button><button class="danger" onclick="del('mental-models', ${m.id});dlgClose()">Delete</button></div>`;
  d.showModal();
}

async function renderHypotheses() {
  const byId = new Map();
  const factLine = id => `<div><span class="mono">#${id}</span> ${byId.has(id) ? esc(byId.get(id)) : '<span class="muted">(fact no longer in memory)</span>'}</div>`;
  // What the hypothesis is based on, and how it ended (if it did).
  const basis = h => (h.source_fact_ids || []).length
    ? h.source_fact_ids.map(factLine).join('') : '<span class="muted">-</span>';
  // The proof count: facts alone flatter a belief, so the episode count is the
  // number that matters. Six facts from one conversation are one leg.
  const support = h => {
    const f = h.support_facts || 0, e = h.support_episodes || 0;
    if (!f) return '<span class="muted">nothing yet</span>';
    return `${f} fact${f === 1 ? '' : 's'} from ${e} episode${e === 1 ? '' : 's'}` +
      (e <= 1 ? ' <span class="badge pending" title="Only one conversation backs this belief so far.">single source</span>' : '');
  };
  const outcome = h => {
    if (h.confirmed_fact_id) return `<div class="muted">${ts(h.confirmed_at)} → became fact</div>${factLine(h.confirmed_fact_id)}`;
    if (h.rejection_reason) return `<div class="muted">${ts(h.rejected_at)}</div><div>${esc(h.rejection_reason)}</div>`;
    if (h.tested_at) return `<div class="muted">tested ${ts(h.tested_at)}</div>`;
    return '';
  };
  // A counter is not a separate belief: it is the case against the row above it,
  // so it is shown as a marker on that row instead of its own line.
  let counters = new Map();
  const counterTag = h => counters.has(h.id)
    ? ` <span class="badge pending" title="${esc(counters.get(h.id).content)}">counter #${counters.get(h.id).id}</span>` : '';
  await listTab('hypotheses', {
    path: o => '/hypotheses' + qs(o),
    headers: ['Hypothesis', ''],
    fields: ['id', 'content', 'verification_plan', 'status'],
    enrich: async (pageItems) => {
      // The API resolves the evidence per hypothesis. Asking the facts endpoint
      // instead looked fine until a namespace grew past the page size, after
      // which older evidence read as "not available".
      for (const h of pageItems) for (const f of (h.source_facts || [])) byId.set(f.id, f.content);
      counters = new Map(pageItems.filter(h => h.counter_of).map(h => [h.counter_of, h]));
    },
    row: h => `<tr class="rowlink" onclick="pickRow('hypotheses', ${h.id}, this)">
      <td class="wrap"><span class="mono">#${h.id}</span> ${esc(h.content)}${h.method === 'inferred' ? ' <span class="badge pending" title="Proposed by the consolidator itself.">inferred</span>' : ''}${h.counter_of ? ` <span class="muted">(counter of #${h.counter_of})</span>` : counterTag(h)}${h.status === 'lapsed' ? (h.manual_revival_only ? ' <span class="badge lapsed" title="New evidence already brought this back twice. Only the revive button does now.">lapsed, manual only</span>' : ' <span class="badge lapsed" title="No evidence for a while. Not rejected; new evidence brings it back.">lapsed</span>') : ''}${h.status === 'corroborated' ? ' <span class="badge corroborated" title="Strong support in the evidence, not confirmed yet.">corroborated</span>' : ''}${h.support_facts > 0 && h.support_episodes <= 1 ? ' <span class="badge pending" title="Only one conversation backs this belief so far.">single source</span>' : ''}</td>
      <td class="row-actions">
        ${h.status === 'testing' || h.status === 'corroborated' ? `<button onclick="event.stopPropagation();hypoConfirm(${h.id})">Confirm</button>` : ''}
        ${h.status === 'confirmed' || h.status === 'rejected' ? '' : `<button onclick="event.stopPropagation();hypoReject(${h.id})">Reject</button>`}
        ${h.status === 'lapsed' ? `<button onclick="event.stopPropagation();hypoRevive(${h.id})">Revive</button>` : ''}
        ${h.status === 'rejected' ? `<button onclick="event.stopPropagation();hypoReopen(${h.id})">Reopen</button>` : ''}
        <button class="danger" onclick="event.stopPropagation();del('hypotheses', ${h.id})">Delete</button>
      </td>
    </tr>`,
    railTitle: h => 'Hypothesis #' + h.id,
    rail: h => `
      <div class="ctx-section"><div class="ctx-quote lead">${esc(h.content)}</div></div>
      ${ctxSection('How to verify', `<div class="ctx-quote">${esc(h.verification_plan || '-')}</div>`)}
      ${ctxSection('Metadata', metaGrid([
        ['Status', `${badge(h.status)}${outcome(h)}`],
        ['Confidence', pctCompact(h.confidence)],
        ['Based on', basis(h)],
        ['Support', support(h)],
        ['Namespace', `<span class="mono">${esc(nsSlug(h.namespace_id))}</span>`],
        h.method ? ['Method', esc(h.method)] : null,
        ['Updated', ts(h.updated_at)],
      ]))}`,
  });
}
async function hypoConfirm(id, text) {
  const ok = await uiConfirm({
    title: `Confirm hypothesis #${id}`,
    details: text || itemText('hypotheses', id),
    message: 'This stores the belief as a fact.',
    confirmLabel: 'Confirm as fact',
  });
  if (!ok) return;
  await api(`/hypotheses/${id}/confirm`, { method: 'POST', body: '{}' }); refresh(); toast('Hypothesis confirmed');
}
async function hypoRevive(id) {
  await api(`/hypotheses/${id}/revive`, { method: 'POST', body: JSON.stringify({ reason: 'revived via UI' }) }); refresh(); toast('Hypothesis revived');
}
async function hypoReopen(id) {
  const reason = await uiPrompt({
    title: 'Reopen hypothesis #' + id,
    label: 'Why is the rejection wrong?',
    placeholder: 'The belief goes back under test…',
    confirmLabel: 'Reopen',
  });
  if (reason === null || !reason.trim()) return;
  await api(`/hypotheses/${id}/reopen`, { method: 'POST', body: JSON.stringify({ reason: reason.trim() }) }); refresh(); toast('Hypothesis reopened');
}
async function hypoReject(id) {
  const reason = await uiPrompt({
    title: 'Reject hypothesis #' + id,
    label: 'Rejection reason',
    placeholder: 'Explain why this belief is rejected…',
    defaultValue: 'rejected via UI',
    confirmLabel: 'Reject',
    danger: true,
  });
  if (reason === null) return;
  await api(`/hypotheses/${id}/reject`, { method: 'POST', body: JSON.stringify({ reason: reason.trim() || 'rejected via UI' }) });
  refresh(); toast('Hypothesis rejected');
}

async function renderContradictions() {
  // The text of both sides now arrives with the row, resolved server-side. It
  // used to be looked up in a paged fact list, which quietly labelled any fact
  // past that page as missing.
  const side = (value, id, text) => `<div><b>${esc(value)}</b></div>` + (id
    ? `<div class="muted"><span class="mono">#${id}</span> ${text ? esc(text) : '(fact no longer in memory)'}</div>` : '');
  const card = (label, value, id, text, style) => {
    const body = `<div class="meta" style="margin:0 0 6px"><span class="mono">${label}</span></div>${side(value, id, text)}`;
    return id && text
      ? `<button type="button" class="ctx-fact" style="${style}" onclick="pickFact(${id}, null)">${body}</button>`
      : `<div class="ctx-fact" style="${style}">${body}</div>`;
  };
  const state_ = c => c.resolved
    ? `<span class="badge completed">resolved</span>${c.resolution ? `<div>${esc(c.resolution)}</div>` : ''}${c.resolved_at ? `<div class="muted">${ts(c.resolved_at)}</div>` : ''}`
    : '<span class="badge pending">open</span>';
  await listTab('contradictions', {
    path: o => '/contradictions' + qs(o, '&status=' + encodeURIComponent(conStatus())),
    headers: ['Contradiction', ''],
    fields: ['id', 'entity', 'property', 'old_value', 'new_value', 'resolution'],
    row: c => `<tr class="rowlink" onclick="pickRow('contradictions', ${c.id}, this)">
      <td class="wrap"><b>${esc(c.entity)}</b> <span class="muted">${esc(c.property)}</span>
        <div class="muted">${esc(c.old_value)} → ${esc(c.new_value)}</div></td>
      <td class="row-actions">${c.resolved ? `<button onclick="event.stopPropagation();conUnresolve(${c.id})">Reopen</button>` : `<button onclick="event.stopPropagation();conResolve(${c.id})">Resolve</button>`}</td>
    </tr>`,
    railTitle: c => 'Contradiction #' + c.id,
    rail: c => `
      <div class="ctx-section">
        <div class="ctx-section-head"><h3>${esc(c.entity)}</h3><span class="count">#${c.id}</span></div>
        <div><div class="muted" style="font-size:12.5px;margin-bottom:6px">${esc(c.property)}</div>
          ${card('old', c.old_value, c.old_fact_id, c.old_fact_content, '')}
          ${card('new', c.new_value, c.new_fact_id, c.new_fact_content, 'margin-top:8px')}
        </div>
      </div>
      ${ctxSection('Metadata', metaGrid([
        ['Status', state_(c)],
        ['Confidence', pctCompact(c.confidence)],
        ['Namespace', `<span class="mono">${esc(nsSlug(c.namespace_id))}</span>`],
        c.method ? ['Method', esc(c.method)] : null,
        ['Created', ts(c.created_at)],
      ]))}`,
    actions: '<label class="muted">Status <select onchange="conSetStatus(this.value)">' +
      '<option value="open"' + (conStatus() === 'open' ? ' selected' : '') + '>Open</option>' +
      '<option value="resolved"' + (conStatus() === 'resolved' ? ' selected' : '') + '>Resolved</option>' +
      '<option value=""' + (conStatus() === '' ? ' selected' : '') + '>All</option></select></label>',
  });
}
async function conResolve(id) {
  const resolution = await uiPrompt({
    title: 'Resolve contradiction #' + id,
    message: 'Explain how the conflicting facts were reconciled.',
    label: 'Resolution note',
    placeholder: 'e.g. Updated to the latest architecture decision…',
    required: true,
    confirmLabel: 'Resolve',
  });
  if (resolution === null) return;
  await api(`/contradictions/${id}/resolve`, { method: 'POST', body: JSON.stringify({ resolution: resolution.trim() }) });
  refresh(); toast('Contradiction resolved');
}
async function conUnresolve(id) {
  await api(`/contradictions/${id}/unresolve`, { method: 'POST' });
  refresh(); toast('Contradiction reopened');
}
function conStatus() { return state.conStatus != null ? state.conStatus : 'open'; }
function conSetStatus(v) { state.conStatus = v; goPage('contradictions', 0); }

async function renderFailures() {
  const goalById = new Map();
  // The goal this attempt belonged to, so the failure reads in context.
  const goal = f => {
    if (!f.goal_id) return '<span class="muted">-</span>';
    const g = goalById.get(f.goal_id);
    return g
      ? `<div><span class="mono">#${g.id}</span> ${esc(g.content)}</div>${badge(g.status)}`
      : `<span class="mono">#${f.goal_id}</span> <span class="muted">(goal not available)</span>`;
  };
  await listTab('failures', {
    path: o => '/failures' + qs(o),
    headers: ['Failure', ''],
    fields: ['id', 'content', 'reason', 'lesson'],
    actions: `<button class="primary" onclick="failDialog()">+ Record failure</button>`,
    enrich: async () => {
      const goals = await apiList('/goals' + nsQS('&limit=1000'));
      for (const g of goals) goalById.set(g.id, g);
    },
    row: f => `<tr class="rowlink" onclick="pickRow('failures', ${f.id}, this)">
        <td class="wrap"><span class="mono">#${f.id}</span> ${esc(f.content)}
          <div class="muted"><b>Lesson:</b> ${esc(f.lesson)}</div></td>
        <td class="row-actions"><button class="danger" onclick="event.stopPropagation();del('failures', ${f.id})">Delete</button></td>
      </tr>`,
    railTitle: f => 'Failure #' + f.id,
    rail: f => `
      <div class="ctx-section"><div class="ctx-quote lead">${esc(f.content)}</div></div>
      ${ctxSection('Why', `<div class="ctx-quote">${esc(f.reason || '-')}</div>`)}
      ${ctxSection('Lesson', `<div class="ctx-quote">${esc(f.lesson || '-')}</div>`)}
      ${ctxSection('Metadata', metaGrid([
        ['Goal', goal(f)],
        ['Namespace', `<span class="mono">${esc(nsSlug(f.namespace_id))}</span>`],
        ['Created', ts(f.created_at)],
      ]))}`,
  });
}
async function failDialog() {
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>Record failure</h3>
    <label>What failed</label><textarea id="f-content"></textarea>
    <label>Why</label><textarea id="f-reason"></textarea>
    <label>Lesson</label><textarea id="f-lesson"></textarea>
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="failCreate()">Save</button></div>`;
  d.showModal();
}
async function failCreate() {
  await api('/failures', { method: 'POST', body: JSON.stringify({
    namespaces: [state.ns],
    content: document.getElementById('f-content').value,
    reason: document.getElementById('f-reason').value,
    lesson: document.getElementById('f-lesson').value }) });
  dlgClose(); refresh(); toast('Failure recorded');
}

// factCache holds the text of facts named by causal links. A link can point at a
// fact far older than the newest page of /facts, so its text is fetched by id
// once and kept: null means the server does not have that fact any more.
const factCache = new Map();

async function renderLinks() {
  // Show the fact text; a link can outlive its fact, so say that instead of
  // leaving the row looking like a failed lookup.
  const fact = id => factCache.get(id) != null
    ? `<span class="mono">#${id}</span> ${esc(factCache.get(id))}`
    : `<span class="mono">#${id}</span> <span class="muted">(fact no longer stored)</span>`;
  await listTab('links', {
    path: o => '/causal-links' + qs(o),
    headers: ['Link'],
    fields: ['id', 'cause_fact_id', 'effect_fact_id', 'method'],
    enrich: async items => {
      const missing = new Set();
      for (const l of items) {
        if (!factCache.has(l.cause_fact_id)) missing.add(l.cause_fact_id);
        if (!factCache.has(l.effect_fact_id)) missing.add(l.effect_fact_id);
      }
      if (!missing.size) return;
      const ids = [...missing];
      const facts = await apiList('/facts?ids=' + ids.join(','));
      for (const f of facts) factCache.set(f.id, f.content);
      // Remember what the server does not have, so a repaint does not ask again.
      for (const id of ids) if (!factCache.has(id)) factCache.set(id, null);
    },
    row: l => `<tr class="rowlink" onclick="pickRow('links', ${l.id}, this)">
      <td class="wrap">${fact(l.cause_fact_id)} <span class="muted">→</span> ${fact(l.effect_fact_id)}</td>
    </tr>`,
    railTitle: l => 'Causal link #' + l.id,
    rail: l => `
      <div class="ctx-section">
        <div class="ctx-section-head"><h3>Cause</h3><span class="count">#${l.cause_fact_id}</span></div>
        <div class="ctx-quote">${fact(l.cause_fact_id)}</div>
      </div>
      <div class="ctx-section">
        <div class="ctx-section-head"><h3>Effect</h3><span class="count">#${l.effect_fact_id}</span></div>
        <div class="ctx-quote lead">${fact(l.effect_fact_id)}</div>
      </div>
      ${ctxSection('Metadata', metaGrid([
        ['Confidence', pctCompact(l.confidence)],
        l.method ? ['Method', esc(l.method)] : null,
        ['Created', ts(l.created_at)],
      ]))}`,
  });
}

async function renderNamespaces() {
  const kinds = ['episodes', 'facts', 'goals', 'hypotheses', 'failures'];
  // Counted by the server, per namespace including everything under it.
  let counts = {};
  const depth = n => n.slug.split('/').filter(Boolean).length - 1;
  const cell = (id, i) => {
    const v = (counts[id] || {})[kinds[i]] || 0;
    return v ? String(v) : '<span class="muted">-</span>';
  };
  // Keys each namespace overrides itself; a child inherits its ancestors'.
  let overrides = {};
  const configButton = n => {
    const parts = n.slug.split('/').filter(Boolean);
    const own = overrides[n.slug];
    const from = parts.map((_, i) => '/' + parts.slice(0, i).join('/'))
      .filter(s => overrides[s]);
    const cls = own ? 'cfg-own' : from.length ? 'cfg-inherited' : '';
    const title = [
      own ? 'Own override: ' + own.join(', ') : '',
      from.length ? 'Inherited from ' + from.join(', ') : '',
    ].filter(Boolean).join(' | ');
    return `<button class="${cls}" title="${esc(title)}" onclick="event.stopPropagation();nsConfigDialog('${encodeURIComponent(n.slug)}')">Config</button>`;
  };
  await listTab('namespaces', {
    path: o => `/namespaces?limit=${PAGE}&offset=${o}`,
    headers: ['Namespace', 'Description', ''],
    fields: ['slug', 'name', 'description'],
    actions: '<button class="primary" onclick="nsDialog()">+ New namespace</button>',
    enrich: async () => {
      counts = (await api('/namespace-counts')) || {};
      overrides = (await api('/namespace-overrides')) || {};
    },
    row: n => `<tr class="rowlink" onclick="pickRow('namespaces', ${n.id}, this)">
        <td class="nsname" style="--depth:${depth(n)}"><b>${esc(n.name || n.slug)}</b><div class="mono">${esc(n.slug)}</div></td>
        <td class="wrap"><span class="muted">${esc(n.description)}</span></td>
        <td class="row-actions">${configButton(n)}</td>
      </tr>`,
    railTitle: n => n.slug,
    rail: n => `
      <div class="ctx-section"><div class="ctx-quote lead">${esc(n.description || 'No description.')}</div></div>
      ${ctxSection('What it holds', metaGrid([
        ...kinds.map((k, i) => [k.charAt(0).toUpperCase() + k.slice(1), cell(n.id, i)]),
        ['Created', ts(n.created_at)],
      ]))}
      <div class="ctx-note">Counts include this namespace and everything under it.</div>`,
  });
}
async function renderMetrics() {
  const body = await api('/metrics');
  const items = (body && body.metrics) || [];
  const byName = new Map();
  for (const m of items) byName.set(m.name, (byName.get(m.name) || 0) + 1);
  const reasoner = items.filter(m => m.name.startsWith('reasoner_'));
  const sum = name => reasoner.filter(m => m.name === name).reduce((n, m) => n + Number(m.value || 0), 0);
  const prompt = sum('reasoner_prompt_tokens_total');
  const completion = sum('reasoner_completion_tokens_total');
  const cost = sum('reasoner_cost_total');
  const unpriced = sum('reasoner_unpriced_calls_total');
  // Every unpriced call is labelled with the stage and the model, so the page
  // can say which model needs a price instead of only that one does.
  const unpricedBy = new Map();
  for (const m of reasoner) {
    if (m.name !== 'reasoner_unpriced_calls_total') continue;
    const l = m.labels || {};
    const key = `${l.model || 'unknown'} · ${l.stage || 'unknown'}`;
    unpricedBy.set(key, (unpricedBy.get(key) || 0) + Number(m.value || 0));
  }
  const unpricedRows = [...unpricedBy.entries()].sort((a, b) => b[1] - a[1])
    .map(([key, n]) => `<tr><td class="mono wrap">${esc(key)}</td><td class="mono">${n.toLocaleString()}</td></tr>`);
  const hint = unpriced > 0
    ? `<div class="card"><h2>Unpriced calls</h2>
        <p class="muted" style="margin:0 0 8px">A price comes from the provider's catalogue. For a model no catalogue lists, enter it under <a href="#settings">Settings → Models</a>. These counters are cumulative, so a call made with a model that has since been priced keeps showing here.</p>
        ${table(['Model · stage', 'Calls'], unpricedRows)}</div>`
    : '';
  // Estimated cost per stage, from the reasoner_cost_total series.
  const byStage = new Map();
  for (const m of reasoner) {
    if (m.name !== 'reasoner_cost_total') continue;
    const stage = (m.labels && m.labels.stage) || 'unknown';
    byStage.set(stage, (byStage.get(stage) || 0) + Number(m.value || 0));
  }
  const money = n => Number(n).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 4 });
  const moneyFine = n => Number(n).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 6 });
  const costRows = [...byStage.entries()].sort((a, b) => b[1] - a[1])
    .map(([stage, v]) => `<tr><td class="mono">${esc(stage)}</td><td class="mono">${money(v)}</td></tr>`);
  // The backend compares the live reasoner_cost_total sum with a stored
  // snapshot over a known window, because a persisted counter outlives process
  // uptime and must never be divided by it.
  const est = (body && body.cost_estimate) || null;
  const fmtSpan = days => {
    const mins = Math.max(0, Number(days || 0) * 24 * 60);
    if (mins < 1) return 'less than a minute';
    if (mins < 60) return `${Math.round(mins)} min`;
    const hrs = mins / 60;
    if (hrs < 48) return `${hrs.toFixed(1)} hours`;
    return `${Number(days).toFixed(1)} days`;
  };
  let estNote, estTitle;
  if (est && est.ready) {
    const span = fmtSpan(est.window_days);
    estTitle = `Based on ${moneyFine(est.window_cost)} of reasoner spend over ${span}`;
    estNote = est.extrapolated
      ? `Estimated monthly and yearly LLM costs (USD) are projected from ${moneyFine(est.window_cost)} of reasoner spend over the last ${span}, extrapolated to a month (30.42 days) and a year (365 days) at that rate. Once 30 days of history is stored, monthly uses measured 30-day spend. Excludes unpriced calls.`
      : `Estimated monthly LLM cost (USD) averages ${moneyFine(est.window_cost)} of reasoner spend measured over the last ${span} to a 30.42-day month; yearly is twelve of those months (365 days). Excludes unpriced calls.`;
  } else if (est && (!est.reason || /collecting baseline|first cost snapshot/.test(est.reason))) {
    estTitle = est.reason || 'Collecting cost history';
    estNote = `Collecting cost history for monthly and yearly LLM estimates: ${moneyFine(est.window_cost)} measured over the last ${fmtSpan(est.window_days)}. A cost baseline is saved every minute; projections appear after 1 hour of recorded spend and use a full 30-day window once 30 days of history exist.`;
  } else if (est) {
    estTitle = est.reason;
    estNote = `Monthly and yearly LLM cost estimates are unavailable right now: ${est.reason}.`;
  } else {
    estTitle = 'Cost projection not configured';
    estNote = 'Monthly and yearly LLM cost estimates are not configured on this server.';
  }
  // The split deployment records these counters on the MCP process, not in the
  // dashboard process that serves this page; say which one is shown.
  const source = body && body.source === 'mcp' ? 'consolidation process' : 'dashboard process';
  document.getElementById('content').innerHTML =
    `<div class="stats" style="margin-bottom:10px">
      ${stat(money(cost), 'Estimated reasoner cost')}
      ${stat(est && est.ready ? money(est.monthly) : '—', 'Estimated monthly LLM cost', '', '', estTitle)}
      ${stat(est && est.ready ? money(est.yearly) : '—', 'Estimated yearly LLM cost', '', '', estTitle)}
      ${stat(unpriced.toLocaleString(), 'Unpriced reasoner calls')}
    </div>` +
    `<p class="muted" style="margin:0 0 20px">${esc(estNote)}</p>` +
    `<div class="stats">
      ${stat(prompt.toLocaleString(), 'Reasoner prompt tokens')}
      ${stat(completion.toLocaleString(), 'Reasoner completion tokens')}
      ${stat(items.length, 'Metric samples')}
      ${stat(byName.size, 'Metric families')}
    </div>` +
    (costRows.length ? `<div class="card"><h2>Estimated cost by stage</h2><div class="tablewrap"><table><thead><tr><th>Stage</th><th>Cost (configured unit)</th></tr></thead><tbody>${costRows.join('')}</tbody></table></div></div>` : '') +
    hint +
    `<div class="card"><h2>All metrics <span class="muted">${esc(ts(body.updated_at))} · ${esc(source)}</span></h2>` +
    table(['Metric', 'Type', 'Labels', 'Value'], items.map(m => `<tr>
      <td><b>${esc(m.name)}</b>${m.help ? `<div class="muted">${esc(m.help)}</div>` : ''}</td>
      <td class="muted">${esc(m.type)}</td>
      <td class="mono">${esc(Object.entries(m.labels || {}).map(([k, v]) => `${k}=${v}`).join(', '))}</td>
      <td class="mono">${Number(m.value).toLocaleString(undefined, { maximumFractionDigits: 4 })}</td>
    </tr>`)) + '</div>';
}
async function renderStats() {
  const s = await api('/stats');
  const rows = (s && s.tables) || [];
  const when = v => v ? ts(v) : '<span class="muted">N/A</span>';
  document.getElementById('content').innerHTML =
    `<div class="stats">
      ${stat(Number(s.entry_count || 0).toLocaleString(), 'Total entries')}
      ${stat(bytes(s.database_bytes), 'Database size')}
      ${stat(when(s.oldest), 'Oldest memory')}
      ${stat(when(s.newest), 'Newest memory')}
    </div>
    <div class="card"><h2>Tables by size</h2>` +
    table(['Table', 'Rows', 'Size'], rows.slice()
      .sort((a, b) => (b.size_bytes || 0) - (a.size_bytes || 0))
      .map(t => `<tr>
        <td class="mono">${esc(t.name)}</td>
        <td>${Number(t.rows || 0).toLocaleString()}</td>
        <td class="mono">${bytes(t.size_bytes)}</td>
      </tr>`)) + '</div>';
}
// Status answers "is this server healthy": the build identity, how long the
// process has been up, the database pulse, and what the consolidator is doing
// (or stuck on). It reads /api/v1/status, which always answers even when a
// component cannot be checked yet - an error is reported, never swallowed.
async function renderStatus() {
  const s = await api('/status');
  const db = s.database || {};
  const cons = s.consolidation || {};
  const pending = cons.pending_episodes || 0;
  // A duration, not an "Ago": uptime counts up, so the phrase of ago() would read backwards.
  const uptimeFmt = s => {
    if (s < 60) return Math.round(s) + 's';
    const parts = [];
    for (const [unit, name] of [[86400, 'd'], [3600, 'h'], [60, 'm']]) {
      if (s >= unit) { const n = Math.floor(s / unit); parts.push(n + name); s -= n * unit; }
      if (parts.length === 2) break;
    }
    return parts.join(' ');
  };
  const uptime = isFinite(Number(s.uptime_seconds)) ? uptimeFmt(Number(s.uptime_seconds)) : '-';
  const whenRun = cons.last_run ? `${ts(cons.last_run)} <span class="muted">(${ago(cons.last_run)})</span>` : '<span class="muted">never</span>';
  const freq = s.consolidation_error ? `<span class="muted">could not be read: ${esc(s.consolidation_error)}</span>`
    : (!s.schedule ? '<span class="muted">unknown</span>'
    : `${esc(s.schedule.mode)}${s.schedule.mode !== 'events' && s.schedule.interval_seconds
      ? ` · every ${secs(Number(s.schedule.interval_seconds))}` : ''}`);
  const kv = (k, v) => `<tr><td class="muted">${k}</td><td>${v}</td></tr>`;
  document.getElementById('content').innerHTML = `
    <div class="stats">
      ${stat('Online', 'Server')}
      ${stat(db.ok ? 'Healthy' : '<span class="err">Unhealthy</span>', 'Database')}
      ${stat(pending, pending === 1 ? 'Episode waiting' : 'Episodes waiting')}
      ${stat(uptime, 'Uptime')}
    </div>` +
    `<div class="card"><h2>Build</h2>` + table(['', ''], [
      kv('Version', esc(s.version || 'unknown')),
      kv('Commit', `<span class="mono">${esc(s.commit || 'none')}</span>`),
      kv('Built', esc(s.built || 'unknown')),
      kv('Go', esc(s.go_version || 'unknown')),
      kv('Started', ts(s.started_at)),
    ]) + '</div>' +
    `<div class="card"><h2>Consolidation</h2>` + table(['', ''], [
      kv('Schedule', freq),
      kv('Last extraction run', whenRun),
    ]) + '</div>';
}
async function nsDialog() {
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>New namespace</h3>
    <label>Slug (e.g. /work/projects)</label><input id="n-slug">
    <label>Name</label><input id="n-name">
    <label>Description</label><input id="n-desc">
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="nsCreate()">Create</button></div>`;
  d.showModal();
}
async function nsCreate() {
  const slug = document.getElementById('n-slug').value.trim();
  await api('/namespaces', { method: 'POST', body: JSON.stringify({
    slug, name: document.getElementById('n-name').value,
    description: document.getElementById('n-desc').value }) });
  dlgClose(); await loadNamespaces(); refresh(); toast('Namespace created');
}

// Known namespace config keys with their expected type and a short label, in
// display order. The effective value comes from the API; the own-override
// column is what this namespace sets itself (ancestors may add more).
const NS_CONFIG_KEYS = [
  ['consolidation.enabled', 'boolean', 'Consolidation (extract facts)'],
  ['consolidation.similarity_threshold', 'number', 'Consolidation similarity threshold'],
  ['consolidation.dedup_threshold', 'number', 'Consolidation dedup threshold'],
  ['consolidation.batch_size', 'integer', 'Consolidation batch size'],
  ['consolidation.max_llm_calls_per_run', 'integer', 'Max LLM calls per run'],
  ['recall.hybrid', 'boolean', 'Recall hybrid (vector + keyword)'],
  ['recall.min_similarity', 'number', 'Recall min similarity'],
  ['recall.recency_weight', 'number', 'Recall recency weight'],
  ['remember.social_filter', 'boolean', 'Remember social filter'],
  ['remember.min_episode_length', 'integer', 'Remember min episode length'],
  ['remember.skip_terms', 'terms', 'Do not store text containing (one term per line)'],
  ['consolidation.fact_mission', 'string', 'Fact extraction mission'],
  ['consolidation.pattern_mission', 'string', 'Pattern mission'],
  ['reflect.mission', 'string', 'Reflect mission'],
  ['reflect.directives', 'string', 'Reflect directives (hard rules, one per line)'],
];

// nsConfigDialog opens the configuration editor for one namespace: the
// effective values (defaults merged with ancestor and own overrides) with the
// own overrides editable. Saving replaces the namespace's own overrides.
async function nsConfigDialog(encSlug) {
  const slug = decodeURIComponent(encSlug);
  const cfg = await api(`/namespaces/${encSlug}/config`);
  const d = document.getElementById('dlg');
  const fmt = v => v === true ? 'true' : v === false ? 'false' : String(v);
  const row = ([key, type, label]) => {
    const own = Object.prototype.hasOwnProperty.call(cfg.overrides, key);
    const eff = fmt(cfg.effective[key]);
    const value = own ? esc(fmt(cfg.overrides[key])) : '';
    const reset = own ? `<button onclick="nsConfigUnset('${encodeURIComponent(slug)}', '${esc(key)}')">Reset</button>` : '';
    const name = `<b>${esc(label)}</b><div class="mono">${esc(key)}</div>`;
    // Free text needs the full width. What applies here is in the field itself:
    // as the value when set here, as the placeholder when inherited.
    // Skip terms add up over the ancestors, so what applies here is listed
    // separately from what this namespace sets itself.
    if (type === 'terms') {
      const applies = String(cfg.effective[key] || '').split('\n').map(t => t.trim()).filter(Boolean);
      return `<tr>
      <td colspan="3">${name}<textarea class="cfg-input" rows="3" style="width:100%" data-key="${esc(key)}" data-type="${type}" placeholder="Familie De Vries">${value}</textarea>
        <div class="muted">New memories containing one of these terms are not stored, in this namespace and everything below it. Case is ignored; a short term also matches inside longer words. Memories already stored stay where they are.</div>
        ${applies.length ? `<div class="muted">Applies here, parents included: ${esc(applies.join(', '))}</div>` : ''}</td>
      <td class="row-actions">${reset}</td>
    </tr>`;
    }
    if (type === 'string') {
      const off = own && cfg.overrides[key] === '';
      const hint = off ? 'switched off here' : own ? '' : eff ? `inherited: ${eff}` : 'inherit';
      return `<tr>
      <td colspan="3">${name}<textarea class="cfg-input" rows="3" style="width:100%" data-key="${esc(key)}" data-type="${type}" data-empty="${off ? '1' : ''}" placeholder="${esc(hint)}">${value}</textarea></td>
      <td class="row-actions">${reset}</td>
    </tr>`;
    }
    return `<tr>
      <td>${name}</td>
      <td class="mono">${esc(eff)}</td>
      <td>${type === 'boolean'
        ? `<select class="cfg-input" data-key="${esc(key)}" data-type="${type}">${[['', 'inherit'], ['true', 'on'], ['false', 'off']]
            .map(([v, text]) => `<option value="${v}"${v === value ? ' selected' : ''}>${text}</option>`).join('')}</select>`
        : `<input class="cfg-input" data-key="${esc(key)}" data-type="${type}" value="${value}" placeholder="${own ? '' : 'inherit'}">`}</td>
      <td class="row-actions">${reset}</td>
    </tr>`;
  };
  d.innerHTML = `<h3>Configuration</h3>
    <div class="mono" style="margin-bottom:8px">${esc(slug)}</div>
    <p class="muted" style="margin:0 0 8px">Effective values come from the global default, overridden by this namespace and its ancestors (nearest wins). The middle column is what applies here; the input is this namespace's own override - empty means inherit.</p>
    <div class="tablewrap"><table><thead><tr><th>Key</th><th>Effective</th><th>Override</th><th></th></tr></thead>
    <tbody>${NS_CONFIG_KEYS.map(row).join('')}</tbody></table></div>
    <div class="actions"><button onclick="dlgClose()">Close</button><button class="primary" onclick="nsConfigSave('${encodeURIComponent(slug)}')">Save overrides</button></div>`;
  d.style.maxWidth = '720px';
  d.showModal();
}

// nsConfigSave collects the override inputs, parses them by their declared type,
// and PUTs them as the namespace's own overrides. Empty inputs are dropped, so
// clearing a field resets that key to inherit.
async function nsConfigSave(encSlug) {
  const slug = decodeURIComponent(encSlug);
  const overrides = {};
  document.querySelectorAll('#dlg .cfg-input').forEach(inp => {
    const raw = inp.value.trim();
    const key = inp.dataset.key, type = inp.dataset.type;
    if (!raw) {
      // A stored empty text switches an inherited one off; keep it.
      if (inp.dataset.empty) overrides[key] = '';
      return;
    }
    if (type === 'string' || type === 'terms') {
      overrides[key] = raw;
    } else if (type === 'boolean') {
      if (raw !== 'true' && raw !== 'false') { toast(`"${key}" must be true or false`, true); throw new Error('invalid'); }
      overrides[key] = raw === 'true';
    } else if (type === 'integer') {
      const n = Number(raw);
      if (!Number.isInteger(n)) { toast(`"${key}" must be an integer`, true); throw new Error('invalid'); }
      overrides[key] = n;
    } else {
      const n = Number(raw);
      if (Number.isNaN(n)) { toast(`"${key}" must be a number`, true); throw new Error('invalid'); }
      overrides[key] = n;
    }
  });
  await api(`/namespaces/${encSlug}/config`, {
    method: 'PUT', body: JSON.stringify({ overrides }) });
  dlgClose(); refresh(); toast('Configuration saved');
}

// nsConfigUnset removes one override key so the namespace inherits it again.
async function nsConfigUnset(encSlug, key) {
  await api(`/namespaces/${encSlug}/config?key=${encodeURIComponent(key)}`, { method: 'DELETE' });
  dlgClose(); await nsConfigDialog(encSlug); toast('Override reset');
}

async function memoryText(kind, id) {
  try {
    const d = await api(`/${kind}/${id}`);
    return (d.episode || d).content || '';
  } catch (e) { return ''; }
}
async function purge(kind, id) {
  const ok = await uiConfirm({
    title: `Purge ${kind.slice(0, -1)} #${id}`,
    details: await memoryText(kind, id),
    message: 'This permanently removes the record and its embeddings from memory. This cannot be undone.',
    confirmLabel: 'Purge permanently',
    danger: true,
  });
  if (!ok) return;
  await api(`/${kind}/${id}`, { method: 'DELETE' });
  if (ctx.kind === kind.slice(0, -1) && ctx.id === id) { ctx.req++; ctxIdle(); closeCtx(); }
  refresh(); toast('Purged');
}
// retractDialog asks what was wrong before anything is touched: the reason is
// the part that makes a retraction worth more than a delete.
// related: the memory being retracted is shown beside another one, which stays
// open afterwards.
async function retractDialog(kind, id, related) {
  const text = await memoryText(kind, id);
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>Retract ${kind.slice(0, -1)} #${id}</h3>
    <div class="ctx-quote lead" style="max-height:30vh;overflow:auto;margin:0 0 12px">${esc(text)}</div>
    <p class="muted" style="margin:0 0 12px">The memory stops being recalled, but the claim and what you
      write here stay in the record, so a later reader finds the correction instead of a hole.
      If it was not wrong and you just want it gone, purge it instead.</p>
    <label>What was wrong, and what is true instead?</label><textarea id="rt-reason"></textarea>
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="retract('${kind}', ${id}, ${!!related})">Retract</button></div>`;
  d.showModal();
  document.getElementById('rt-reason').focus();
}
async function retract(kind, id, related) {
  const reason = document.getElementById('rt-reason').value.trim();
  if (!reason) { toast('A retraction needs a reason', true); return; }
  try {
    await api(`/${kind}/${id}/retract`, { method: 'POST', body: JSON.stringify({ reason }) });
    dlgClose();
    withdrawn.add(kind.slice(0, -1) + ':' + id);
    markRows();
    // Repaint the column instead of the page: the list keeps the struck row.
    const [show, showID] = related && ctx.id ? [ctx.kind, ctx.id] : [kind.slice(0, -1), id];
    const pick = show === 'fact' ? pickFact : pickEpisode;
    await pick(showID, document.querySelector(`#content tr[onclick*="${show === 'fact' ? 'pickFact' : 'pickEpisode'}(${showID},"]`));
    document.getElementById('ctx-title').focus();
    toast('Retracted');
  } catch (e) { toast(e.message, true); }
}
const NOUNS = {goals: 'goal', hypotheses: 'hypothesis', failures: 'failure', patterns: 'pattern', 'mental-models': 'mental model'};
// The sentence a dialog is about, from the list or overview row that holds it.
function itemText(tab, id) {
  const L = state.lists[tab];
  const it = L && L.items.find(x => x.id === id);
  return it ? it.content || it.name || '' : '';
}
async function del(kind, id) {
  const noun = NOUNS[kind] || kind;
  const ok = await uiConfirm({
    title: `Delete ${noun} #${id}`,
    details: itemText(kind === 'mental-models' ? 'mental' : kind, id),
    message: `Delete this ${noun}? The dashboard has no undo.`,
    confirmLabel: 'Delete',
    danger: true,
  });
  if (!ok) return;
  await api(`/${kind}/${id}`, { method: 'DELETE' }); refresh(); toast('Deleted');
}
function dlgClose() {
  const d = document.getElementById('dlg');
  d.close();
  // The toast may have been parked inside the dialog to stay above its
  // backdrop; put it back so later messages are visible again.
  document.body.appendChild(document.getElementById('toast'));
}
// The model dialog is wider than the others; Escape closes a dialog without
// going through dlgClose, so the width is dropped on the close event.
document.getElementById('dlg').addEventListener('close', () => document.getElementById('dlg').classList.remove('wide'));

// Custom modal confirm & prompt dialogs replacing browser native confirm()/prompt().
function uiConfirm(opts) {
  return new Promise(resolve => {
    const d = document.getElementById('modal-ui');
    let settled = false;
    const finish = val => {
      if (settled) return;
      settled = true;
      d.close();
      document.body.appendChild(document.getElementById('toast'));
      resolve(val);
    };
    d.innerHTML = `<h3>${esc(opts.title || 'Confirm')}</h3>
      ${opts.message ? `<p class="modal-msg">${esc(opts.message)}</p>` : ''}
      ${opts.details ? `<div class="modal-details">${esc(opts.details)}</div>` : ''}
      <div class="actions">
        <button type="button" id="mui-cancel">${esc(opts.cancelLabel || 'Cancel')}</button>
        <button type="button" id="mui-ok" class="${opts.danger ? 'danger' : 'primary'}">${esc(opts.confirmLabel || 'Confirm')}</button>
      </div>`;
    d.oncancel = e => { e.preventDefault(); finish(false); };
    document.getElementById('mui-cancel').onclick = () => finish(false);
    document.getElementById('mui-ok').onclick = () => finish(true);
    d.showModal();
    document.getElementById(opts.danger ? 'mui-cancel' : 'mui-ok').focus();
  });
}

function uiPrompt(opts) {
  return new Promise(resolve => {
    const d = document.getElementById('modal-ui');
    let settled = false;
    const finish = val => {
      if (settled) return;
      settled = true;
      d.close();
      document.body.appendChild(document.getElementById('toast'));
      resolve(val);
    };
    const isArea = opts.multiline;
    const field = isArea
      ? `<textarea id="mui-in" placeholder="${esc(opts.placeholder || '')}">${esc(opts.defaultValue || '')}</textarea>`
      : `<input id="mui-in" type="${esc(opts.type || 'text')}" value="${esc(opts.defaultValue || '')}" placeholder="${esc(opts.placeholder || '')}" autocomplete="off">`;
    d.innerHTML = `<h3>${esc(opts.title || 'Input')}</h3>
      ${opts.message ? `<p class="modal-msg">${esc(opts.message)}</p>` : ''}
      <label for="mui-in">${esc(opts.label || 'Value')}</label>
      ${field}
      <div id="mui-err" class="err" style="font-size:12.5px;margin-top:6px;min-height:18px"></div>
      <div class="actions">
        <button type="button" id="mui-cancel">${esc(opts.cancelLabel || 'Cancel')}</button>
        <button type="button" id="mui-ok" class="${opts.danger ? 'danger' : 'primary'}">${esc(opts.confirmLabel || 'Submit')}</button>
      </div>`;
    const input = document.getElementById('mui-in');
    const errEl = document.getElementById('mui-err');
    const submit = () => {
      const val = input.value;
      if (opts.required && !val.trim()) {
        errEl.textContent = (opts.label || 'This field') + ' is required.';
        input.focus();
        return;
      }
      finish(val);
    };
    d.oncancel = e => { e.preventDefault(); finish(null); };
    document.getElementById('mui-cancel').onclick = () => finish(null);
    document.getElementById('mui-ok').onclick = submit;
    input.addEventListener('keydown', e => {
      if (e.key === 'Enter' && !isArea) { e.preventDefault(); submit(); }
    });
    d.showModal();
    input.focus();
    if (!isArea && input.select) input.select();
  });
}

// Command Palette (Ctrl+K / Cmd+K) over all tabs and quick actions.
const cmdkState = { q: '', hi: 0, items: [] };
function cmdkBuildItems() {
  const isLight = document.documentElement.dataset.theme === 'light';
  const ctxIsOpen = ctxWide() ? !ctxCollapsed() : document.body.classList.contains('ctx-open');
  const tabItems = tabs.map(([id, title, sub]) => ({
    section: tabGroup(id),
    icon: id,
    title,
    sub,
    tag: 'Tab',
    keywords: `${id} ${title} ${sub} ${tabGroup(id)}`.toLowerCase(),
    run: () => goTab(id),
  }));
  const actionItems = [
    {
      section: 'Actions',
      icon: 'settings',
      title: `Switch to ${isLight ? 'Dark' : 'Light'} theme`,
      sub: 'Toggle between dark and light',
      tag: 'Action',
      keywords: 'theme dark light appearance toggle mode',
      run: () => toggleTheme(),
    },
    {
      section: 'Actions',
      icon: 'overview',
      title: ctxIsOpen ? 'Hide context column' : 'Show context column',
      sub: 'Toggle the right-hand memory inspector rail',
      tag: 'Action',
      keywords: 'context rail sidebar inspector hide show toggle',
      run: () => toggleCtx(),
    },
    {
      section: 'Actions',
      icon: 'runs',
      title: 'Run consolidation now',
      sub: 'Start a full consolidation round across namespaces',
      tag: 'Action',
      keywords: 'consolidate run extraction now trigger',
      run: () => runConsolidationNow(),
    },
  ];
  if (state.readOnly) actionItems.splice(actionItems.findIndex(a => a.title === 'Run consolidation now'), 1);
  // Only a signed-in session has a page of its own to manage spaces.
  if (!document.getElementById('account-link').hidden) actionItems.push({
    section: 'Actions',
    icon: 'settings',
    title: 'Spaces and account',
    sub: 'Manage your memoryspaces',
    tag: 'Action',
    keywords: 'spaces account memoryspaces members sign',
    run: () => { location.href = '/spaces'; },
  });
  return [...actionItems, ...tabItems];
}
function cmdkOpen() {
  const d = document.getElementById('cmdk');
  if (!d) return;
  cmdkState.q = '';
  cmdkState.hi = 0;
  d.innerHTML = `
    <div class="cmdk-head">
      <svg viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
      <input id="cmdk-q" type="search" placeholder="Jump to tab, feature, or action…" autocomplete="off" aria-label="Quick jump">
      <kbd>ESC</kbd>
    </div>
    <div class="cmdk-list" id="cmdk-list" role="listbox"></div>
    <div class="cmdk-foot">
      <span><kbd>↑</kbd> <kbd>↓</kbd> navigate · <kbd>↵</kbd> open</span>
      <span>${tabs.length} views available</span>
    </div>`;
  const input = document.getElementById('cmdk-q');
  input.addEventListener('input', () => { cmdkState.q = input.value; cmdkState.hi = 0; cmdkRender(); });
  input.addEventListener('keydown', cmdkKey);
  d.onclick = e => { if (e.target === d) cmdkClose(); };
  d.showModal();
  cmdkRender();
  input.focus();
}
function cmdkClose() {
  const d = document.getElementById('cmdk');
  if (d && d.open) d.close();
}
function cmdkRender() {
  const listEl = document.getElementById('cmdk-list');
  if (!listEl) return;
  const q = cmdkState.q.trim().toLowerCase();
  const all = cmdkBuildItems();
  const shown = q ? all.filter(it => it.keywords.includes(q)) : all;
  cmdkState.items = shown;
  if (cmdkState.hi >= shown.length) cmdkState.hi = Math.max(0, shown.length - 1);
  if (!shown.length) {
    listEl.innerHTML = '<div class="empty" style="padding:28px 16px"><div class="big">∅</div><div>No matching views or actions</div></div>';
    return;
  }
  let lastSec = '';
  listEl.innerHTML = shown.map((it, i) => {
    const sec = it.section !== lastSec ? `<div class="cmdk-sec">${esc(lastSec = it.section)}</div>` : '';
    return `${sec}<button type="button" class="cmdk-item${i === cmdkState.hi ? ' hi' : ''}" id="cmdk-i${i}" role="option" aria-selected="${i === cmdkState.hi}" onclick="cmdkRun(${i})" onmouseenter="cmdkHover(${i})">
      ${svg(it.icon)}
      <span class="c-main"><span class="c-title">${esc(it.title)}</span><span class="c-sub">${esc(it.sub)}</span></span>
      <span class="c-tag">${esc(it.tag)}</span>
    </button>`;
  }).join('');
}
function cmdkHover(i) {
  cmdkState.hi = i;
  document.querySelectorAll('#cmdk-list .cmdk-item').forEach((el, idx) => el.classList.toggle('hi', idx === i));
}
function cmdkRun(i) {
  const it = cmdkState.items[i];
  cmdkClose();
  if (it) it.run();
}
function cmdkKey(e) {
  const n = cmdkState.items.length;
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault();
    if (!n) return;
    cmdkHover((cmdkState.hi + (e.key === 'ArrowDown' ? 1 : n - 1)) % n);
    const el = document.getElementById('cmdk-i' + cmdkState.hi);
    if (el) el.scrollIntoView({ block: 'nearest' });
  } else if (e.key === 'Enter') {
    e.preventDefault();
    cmdkRun(cmdkState.hi);
  }
}

// Lifecycle is the audit trail of the two verbs that leave a record. They are
// merged into one timeline because the question a reader has is "what happened
// to this memory", not "which table is it in".
async function renderLifecycle() {
  const [retractions, purges] = await Promise.all([
    apiList('/retractions' + nsQS('&limit=200')),
    apiList('/purge-log?limit=200'),
  ]);
  const events = retractions.map(r => ({
    kind: 'retracted', at: r.created_at, target_type: r.target_type, target_id: r.target_id,
    ns: r.namespace_id, content: r.content, reason: r.reason, by: r.retracted_by, details: null,
  })).concat(purges.map(p => ({
    kind: 'purged', at: p.purged_at, target_table: p.target_table, target_id: p.target_id,
    ns: p.namespace_id, content: '', reason: p.reason, by: p.requested_by, details: p.details,
  }))).sort((a, b) => new Date(b.at) - new Date(a.at));

  // A retraction can still quote the claim; a purge cannot, by design.
  const what = ev => {
    if (ev.kind === 'retracted') return `<span class="wrap">${esc(ev.content)}</span>`;
    const parts = Object.entries(ev.details || {}).filter(([, v]) => v)
      .map(([k, v]) => `${v} ${v === 1 && k.endsWith('s') ? k.slice(0, -1) : k}`);
    return parts.length ? `<span class="muted">${esc(parts.join(' · '))}</span>` : '<span class="muted">-</span>';
  };
  // Purge rows name their table in the plural ("episodes #258"); a single row
  // reads better in the singular, like the retraction rows next to it.
  const target = ev => ev.kind === 'retracted'
    ? `${ev.target_type} #${ev.target_id}`
    : `${ev.target_table.replace(/s$/, '')} #${ev.target_id}`;

  document.getElementById('content').innerHTML =
    `<div class="card"><h2>Retractions and purges</h2>
      <p class="muted" style="margin:0 0 12px">
        Newest first, up to 200 of each. <b>Retracted</b> means the memory was wrong: it is hidden and
        the claim plus the reason stay here. <b>Purged</b> means it is gone, embedding included; the log
        records that it happened and never what it said. Retractions follow the namespace selector;
        purge records are global, because a purge can take the namespace with it.
      </p>` +
      table(['When', 'What', 'Target', 'Namespace', 'Content or counts', 'Reason', 'By'],
        events.map(ev => `<tr>
          <td class="muted">${ts(ev.at)}</td>
          <td><span class="badge ${ev.kind === 'purged' ? 'abandoned' : 'pending'}">${ev.kind}</span></td>
          <td class="mono">${esc(target(ev))}</td>
          <td class="mono">${esc(ev.ns == null ? 'gone' : nsSlug(ev.ns))}</td>
          <td>${what(ev)}</td>
          <td class="wrap">${esc(ev.reason)}</td>
          <td class="mono">${esc(ev.by)}</td>
        </tr>`)) +
    '</div>';
}

// The hypothesis row only holds the latest state, so this is where a rejection
// that was later reopened, or a confidence that drifted call by call, is still
// visible. Deleted hypotheses stay readable here on purpose: the log is the
// only place that says what they were.
async function renderHypothesisLog() {
  const events = await apiList('/hypothesis-events' + nsQS('&limit=200'));
  const tone = { proposed: 'proposed', testing: 'testing', evidence: 'pending', refined: 'pending',
    counter: 'pending', corroborated: 'corroborated', lapsed: 'abandoned', revived: 'proposed', demoted: 'testing', reopened: 'testing', confirmed: 'confirmed', rejected: 'rejected', deleted: 'abandoned' };
  const num = v => Number(v).toFixed(2);
  const conf = ev => {
    if (ev.confidence_from == null && ev.confidence_to == null) return '<span class="muted">-</span>';
    if (ev.confidence_from == null || ev.confidence_to == null || ev.confidence_from === ev.confidence_to) {
      return `<span class="mono">${num(ev.confidence_to == null ? ev.confidence_from : ev.confidence_to)}</span>`;
    }
    return `<span class="mono">${num(ev.confidence_from)} → ${num(ev.confidence_to)}</span>`;
  };
  // An evidence row's reason is the model's own wording; the detail carries the
  // verdict and how much it weighed, which is what explains a confidence jump.
  const why = ev => {
    const d = ev.detail || {};
    const bits = [];
    if (d.verdict) bits.push(d.verdict);
    if (d.llm_confidence != null) bits.push('llm ' + num(d.llm_confidence));
    if (d.facts_considered) bits.push(d.facts_considered + ' facts');
    if (d.source_fact_ids && d.source_fact_ids.length) bits.push(d.source_fact_ids.length + ' source facts');
    if (d.counter_of) bits.push('counter of #' + d.counter_of);
    if (d.counter_id) bits.push('counter #' + d.counter_id);
    if (d.independent === false) bits.push('not independent');
    if (d.method) bits.push(d.method);
    if (d.critic_model) bits.push(d.critic_model);
    if (d.reasoning) bits.push(d.reasoning);
    if (ev.fact_id) bits.push('fact #' + ev.fact_id);
    const head = ev.reason ? `<span class="wrap">${esc(ev.reason)}</span>` : '';
    const tail = bits.length ? `<div class="muted">${esc(bits.join(' · '))}</div>` : '';
    return head + tail || '<span class="muted">-</span>';
  };
  document.getElementById('content').innerHTML =
    `<div class="card"><h2>Hypothesis log</h2>
      <p class="muted" style="margin:0 0 12px">
        Newest first, up to 200. Every belief that was ever proposed lands here, including the ones
        that were rejected or deleted and therefore no longer appear under Hypotheses. The actor is
        the token that made the change, <b>consolidator</b> for the background sweep, <b>critic</b>
        for a counter-hypothesis, or <b>system</b>.
      </p>` +
      (events.length ? table(['When', 'Event', 'Hypothesis', 'State', 'Confidence', 'Why', 'By'],
        events.map(ev => `<tr>
          <td class="muted">${ts(ev.created_at)}</td>
          <td><span class="badge ${tone[ev.event] || 'pending'}">${esc(ev.event)}</span></td>
          <td><span class="mono">#${ev.hypothesis_id}</span> <span class="wrap">${esc(ev.hypothesis_content)}</span></td>
          <td class="mono">${esc((ev.status_from || '-') + ' → ' + ev.status_to)}</td>
          <td>${conf(ev)}</td>
          <td>${why(ev)}</td>
          <td class="mono">${esc(ev.actor)}</td>
        </tr>`))
        : `<p class="muted">Nothing has ever been proposed. That is different from "nothing is open":
           the consolidator only tests hypotheses it finds, it never invents one. A client with a
           read-only token cannot create one either - that call is refused with 403 and now shows up
           in the server log.</p>`) +
    '</div>';
}

// The goal log answers the question the goal itself cannot: how it got here. It
// is the read side of the same events the consolidator writes and the completion
// that remember can trigger, so a suggestion can never be mistaken for a fact.
async function renderGoalLog() {
  const events = await apiList('/goal-events' + nsQS('&limit=200'));
  const num = v => Number(v).toFixed(2);
  const move = ev => (ev.status_from || ev.status_to)
    ? `<span class="mono">${esc((ev.status_from || '-') + ' → ' + (ev.status_to || '-'))}</span>`
    : '<span class="muted">-</span>';
  const why = ev => {
    const bits = [];
    if (ev.fact_id) bits.push('fact #' + ev.fact_id);
    if (ev.episode_id) bits.push('episode #' + ev.episode_id);
    const head = ev.note ? `<span class="wrap">${esc(ev.note)}</span>` : '';
    const tail = bits.length ? `<div class="muted">${esc(bits.join(' · '))}</div>` : '';
    return head + tail || '<span class="muted">-</span>';
  };
  document.getElementById('content').innerHTML =
    `<div class="card"><h2>Goal log</h2>
      <p class="muted" style="margin:0 0 12px">
        Newest first, up to 200. Creating a goal writes the first entry; after that the log records
        what the consolidator inferred (<b>progress</b>, <b>suggested_complete</b>,
        <b>contradicted</b>) and who actually moved the goal (<b>completed</b>, <b>abandoned</b>).
        The consolidator only suggests - it never completes a goal itself. An inference points at the
        fact it rested on; a completion points at the episode that closed it. The actor is the token
        that made the change, <b>consolidator</b> for the background sweep, or <b>system</b>.
      </p>` +
      (events.length ? table(['When', 'Event', 'Goal', 'State', 'Confidence', 'Note', 'By'],
        events.map(ev => `<tr>
          <td class="muted">${ts(ev.created_at)}</td>
          <td><span class="badge ${GOAL_EVENT_TONE[ev.event] || 'pending'}">${esc(ev.event)}</span></td>
          <td><span class="mono">#${ev.goal_id}</span> <span class="wrap">${esc(ev.goal_content)}</span></td>
          <td>${move(ev)}</td>
          <td>${ev.confidence == null ? '<span class="muted">-</span>' : `<span class="mono">${num(ev.confidence)}</span>`}</td>
          <td>${why(ev)}</td>
          <td class="mono">${esc(ev.actor)}</td>
        </tr>`))
        : `<p class="muted">No goal events yet. That means there are no goals in this namespace:
           creating one writes the first entry, and the consolidator only reports on goals that
           already exist.</p>`) +
    '</div>';
}

// A deferred write has five endings, and "failed" must not look like "refused":
// one is a bug or a broken dependency, the other is the gates doing their job.
const JOB_TONE = { queued: 'proposed', running: 'testing', done: 'confirmed', skipped: 'pending', failed: 'rejected' };

async function renderJobs() {
  const what = j => j.error ? `<span class="wrap">${esc(j.error)}</span>` : '<span class="muted">-</span>';
  await listTab('jobs', {
    path: o => '/jobs' + qs(o),
    headers: ['When', 'State', 'Namespace', 'By', 'What happened'],
    fields: ['state', 'namespace', 'actor', 'error'],
    above: `<p class="muted" style="margin:0 0 12px">
      Deferred writes, newest first. <b>queued</b> is a promise the server has not kept yet - it survives a
      restart. <b>skipped</b> means the gates refused it (noise, a social closer), which is an answer, not a
      fault. <b>failed</b> carries the reason; a transient one is retried up to three times before it lands
      there. A queue that keeps growing means no worker is running: check the server log for "write worker".
    </p>`,
    row: (j, L) => `<tr class="rowlink" onclick="pickRow('jobs', ${j.id}, this)">
        <td class="muted">${ts(j.created_at)}</td>
        <td><span class="badge ${JOB_TONE[j.state] || 'pending'}">${esc(j.state)}</span>${j.attempts > 1 ? `<div class="muted">${j.attempts} attempts</div>` : ''}</td>
        <td class="mono">${esc(j.namespace)}</td>
        <td class="mono">${esc(j.actor)}</td>
        <td>${what(j)}</td>
      </tr>`,
    railTitle: j => 'Job #' + j.id,
    rail: j => `
      ${ctxSection('Outcome', `<span class="badge ${JOB_TONE[j.state] || 'pending'}">${esc(j.state)}</span>
        ${j.error ? `<div class="ctx-quote">${esc(j.error)}</div>` : ''}`)}
      ${ctxSection('Metadata', metaGrid([
        ['Namespace', `<span class="mono">${esc(j.namespace)}</span>`],
        ['By', `<span class="mono">${esc(j.actor)}</span>`],
        ['Attempts', String(j.attempts)],
        ['Episode', j.episode_id ? `<span class="mono">#${j.episode_id}</span>` : '<span class="muted">not stored</span>'],
        ['Created', ts(j.created_at)],
        ['Started', j.started_at ? ts(j.started_at) : '<span class="muted">-</span>'],
        ['Finished', j.finished_at ? ts(j.finished_at) : '<span class="muted">-</span>'],
      ]))}
      ${ctxSection('Payload', `<button onclick="jobPayload(${j.id})">Load the queued write</button>
        <div id="job-payload-${j.id}" class="muted"></div>`)}`,
  });
}
// The list omits the payload on purpose; one job is cheap to fetch when a reader
// actually wants to see what a stuck write was going to say.
async function jobPayload(id) {
  const el = document.getElementById('job-payload-' + id);
  if (!el) return;
  el.textContent = 'loading…';
  try {
    const j = await api('/jobs/' + id);
    el.innerHTML = `<pre class="wrap">${esc(JSON.stringify(j.payload, null, 2))}</pre>`;
  } catch (e) {
    el.textContent = e.message;
  }
}

// Patterns are derived across facts and relationships, so a reader has to see
// what each one rests on. The ids are the trail back: this is a suggestion the
// consolidator made, not a fact, and the confidence is the weakest source times
// its own coherence.
async function renderPatterns() {
  const score = v => (v == null ? '<span class="muted">-</span>' : Number(v).toFixed(2));
  const ids = (list, prefix) => (list && list.length)
    ? list.map(id => `<span class="mono">${prefix}#${id}</span>`).join(' ')
    : '<span class="muted">-</span>';
  await listTab('patterns', {
    path: o => '/patterns' + qs(o),
    headers: ['Pattern', 'Confidence', 'Coherence', ''],
    fields: ['id', 'content'],
    row: p => `<tr class="rowlink" onclick="pickRow('patterns', ${p.id}, this)">
        <td class="wrap"><span class="mono">#${p.id}</span> ${esc(p.content)}</td>
        <td class="mono">${score(p.confidence)}</td>
        <td class="mono">${score(p.coherence_score)}</td>
        <td class="row-actions"><button class="danger" onclick="event.stopPropagation();del('patterns', ${p.id})">Delete</button></td>
      </tr>`,
    railTitle: p => 'Pattern #' + p.id,
    rail: p => `
      <div class="ctx-section"><div class="ctx-quote lead">${esc(p.content)}</div></div>
      ${ctxSection('Derived from', metaGrid([
        ['Confidence', score(p.confidence)],
        ['Coherence', score(p.coherence_score)],
        ['Facts', ids(p.source_fact_ids, '#')],
        ['Relationships', ids(p.source_rel_ids, '#')],
        ['Namespace', `<span class="mono">${esc(nsSlug(p.namespace_id))}</span>`],
        ['Created', ts(p.created_at)],
      ]))}`,
  });
}

/* ---------- live run state (Runs tab) ---------- */
// The runs table is written when a round ends, so on its own it cannot answer
// "is one going on now" — the question a reader has exactly while waiting. The
// consolidator's loop publishes that state as gauges; this strip reads it from
// /consolidation/live. A one-second tick moves the clock and a two-second poll
// corrects it: a countdown that jumps in five-second steps reads as broken, and
// "did my Run now start" should not take that long to answer either.
const liveRuns = {poll: null, tick: null, snap: null, at: 0};

function liveStop() {
  clearInterval(liveRuns.poll); clearInterval(liveRuns.tick);
  liveRuns.poll = liveRuns.tick = liveRuns.snap = null;
}

function clockText(seconds) {
  const s = Math.max(0, Math.round(seconds));
  const two = n => String(n).padStart(2, '0');
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60);
  return h ? `${h}:${two(m)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}

// liveLeft turns the server's countdown into an on-screen one: the snapshot is
// the base, the time since it arrived is the subtraction. Negative means "no
// such moment", which is not the same as zero.
function liveLeft(seconds) {
  if (!(seconds >= 0)) return -1;
  return Math.max(0, seconds - (performance.now() - liveRuns.at) / 1000);
}

function livePaint() {
  const host = document.getElementById('live-runs');
  if (!host) return;
  const s = liveRuns.snap;
  let bits;
  if (!s) {
    bits = `<span class="badge">…</span><span class="grow muted">Reading the consolidator’s state…</span>`;
  } else if (!s.available) {
    bits = `<span class="badge">unknown</span><span class="grow muted">${esc(s.error
      ? 'Cannot read the consolidator’s state: ' + s.error
      : 'No live state from the consolidator: it publishes that as metrics, and none came back, so whether a round is running cannot be told from here.')}</span>`;
  } else if (s.running) {
    bits = `<span class="badge running">running</span>` +
      `<span class="grow">${s.namespace_id ? 'Consolidating <span class="mono">' + esc(nsSlug(s.namespace_id)) + '</span>' : 'A round is running'}` +
      ` <span class="muted">for <b class="mono">${clockText(liveLeft(s.running_for_seconds))}</b></span></span>` +
      (s.next_run_in_seconds >= 0
        ? `<span class="muted">next scheduled run in <b class="mono">${clockText(liveLeft(s.next_run_in_seconds))}</b></span>`
        : `<span class="muted">no timer: a new remember starts the next round</span>`);
  } else if (s.mode === 'events') {
    bits = `<span class="badge">idle</span><span class="grow">Waiting for a new remember: this schedule has no timer.</span>` +
      `<button onclick="runConsolidationNow()" title="Start a full round now instead of waiting">Run now</button>`;
  } else if (s.next_run_in_seconds >= 0) {
    bits = `<span class="badge">idle</span>` +
      `<span class="grow">Next run in <b class="mono">${clockText(liveLeft(s.next_run_in_seconds))}</b>` +
      (s.interval_seconds ? ` <span class="muted">· every ${secs(Number(s.interval_seconds))}</span>` : '') + `</span>` +
      `<button onclick="runConsolidationNow()" title="Start a full round now instead of waiting">Run now</button>`;
  } else {
    bits = `<span class="badge">idle</span><span class="grow muted">The consolidator has no timer armed.</span>` +
      `<button onclick="runConsolidationNow()" title="Start a full round now">Run now</button>`;
  }
  if (s && s.available && s.retry_in_seconds >= 0) {
    bits += `<span class="muted">work still waiting: retry in <b class="mono">${clockText(liveLeft(s.retry_in_seconds))}</b></span>`;
  }
  const html = `<div class="live">${bits}</div>`;
  if (host.dataset.html !== html) { host.dataset.html = html; host.innerHTML = html; }
}

async function livePoll() {
  try {
    liveRuns.snap = await api('/consolidation/live');
  } catch (e) {
    liveRuns.snap = {available: false, error: e.message};
  }
  liveRuns.at = performance.now();
  livePaint();
}

function liveStart() {
  liveStop();
  liveRuns.at = performance.now();
  livePaint();
  livePoll();
  liveRuns.poll = setInterval(livePoll, 2000);
  liveRuns.tick = setInterval(livePaint, 1000);
}

async function renderRuns() {
  const dur = ms => ms >= 1000 ? (ms / 1000).toFixed(1) + 's' : (ms || 0) + 'ms';
  const n = v => v ? String(v) : '<span class="muted">-</span>';
  // Compact on purpose: four hypothesis counters in one cell, because a run row
  // is already 13 columns wide and only the non-zero ones matter.
  const hyp = r => {
    const bits = [];
    if (r.hypotheses_proposed) bits.push('+' + r.hypotheses_proposed);
    if (r.hypotheses_auto_confirmed) bits.push('corroborated ' + r.hypotheses_auto_confirmed);
    if (r.hypotheses_auto_rejected) bits.push('rejected ' + r.hypotheses_auto_rejected);
    if (r.hypotheses_updated) bits.push('~' + r.hypotheses_updated);
    if (!bits.length) return '<span class="muted">-</span>';
    return `<span class="mono" title="proposed / corroborated / auto-rejected / confidence updated">${bits.join(' ')}</span>`;
  };
  // A stage that stopped moving is invisible in the run list: a failing batch
  // shows one error line per run, and every fact behind it is skipped in silence.
  // This is the block that says it out loud.
  let stalls = [];
  try { stalls = await apiList('/consolidation/stages' + nsQS('')); } catch (e) { stalls = []; }
  const stuck = stalls.filter(x => x.stalled);
  const stuckBlock = stuck.length ? `<div class="card" style="border-color:var(--red);margin:0 0 16px">
      <h2>Stalled stages</h2>
      <p class="muted">Work is waiting behind a checkpoint that has not moved. Everything after that point is skipped in silence until it clears, which is what a batch the model keeps failing on looks like.</p>
      ${table(['Namespace', 'Stage', 'Checkpoint', 'Waiting', 'Last move'], stuck.map(x => `<tr>
        <td class="mono">${esc(x.namespace)}</td>
        <td>${esc(x.stage)}</td>
        <td class="mono">#${x.checkpoint}</td>
        <td><span class="badge pending">${x.pending}</span></td>
        <td class="muted">${ts(x.changed_at)} (${ago(x.changed_at)})</td>
      </tr>`))}
    </div>` : '';

  await listTab('runs', {
    path: o => '/runs' + qs(o),
    headers: ['Started', 'Namespace', 'Duration', 'Episodes', 'Skipped', 'Facts', 'Dedup', 'Near-miss', 'Rels', 'Patterns', 'Contra', 'Hyp', 'LLM calls', 'Errors'],
    fields: ['id', 'namespace_slug', 'error_sample'],
    above: `<div class="card" style="margin:0 0 16px"><div id="live-runs"></div></div>` + stuckBlock,
    row: r => `<tr>
      <td class="muted">${ts(r.started_at)}</td>
      <td class="mono">${esc(r.namespace_slug || nsSlug(r.namespace_id))}</td>
      <td class="mono">${dur(r.duration_ms)}</td>
      <td>${n(r.episodes_read)}</td>
      <td>${n(r.episodes_skipped)}</td>
      <td>${n(r.facts_created)}</td>
      <td>${n(r.facts_deduplicated)}</td>
      <td>${n(r.dedup_near_misses)}</td>
      <td>${n(r.relationships_found)}</td>
      <td>${n(r.patterns_found)}</td>
      <td>${n(r.contradictions_found)}</td>
      <td>${hyp(r)}</td>
      <td>${n(r.llm_calls)}${r.llm_calls_limited ? ' <span class="badge pending">limited</span>' : ''}</td>
      <td>${r.errors ? `<span class="badge abandoned">${r.errors}</span>${r.error_sample ? `<div class="muted">${esc(r.error_sample)}</div>` : ''}` : '<span class="muted">-</span>'}</td>
    </tr>`,
  });
  // The strip above the table runs its own clock for as long as this tab is on
  // screen; refresh() stops it when the tab changes.
  liveStart();
}
/* ---------- Graph tab (Cytoscape.js, bundled under /ui/vendor) ---------- */
const GRAPH_LIBS = ['cytoscape.min.js', 'layout-base.js', 'cose-base.js', 'cytoscape-fcose.js'];
let graphLibsPromise = null;
function loadGraphLibs() {
  if (window.cytoscape && window.__fcoseReady) return Promise.resolve();
  if (graphLibsPromise) return graphLibsPromise;
  // Order matters: each file registers a global the next one needs.
  graphLibsPromise = GRAPH_LIBS.reduce((p, file) => p.then(() => new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = '/ui/vendor/' + file;
    s.onload = resolve;
    s.onerror = () => reject(new Error('Could not load ' + file));
    document.head.appendChild(s);
  })), Promise.resolve()).then(() => { window.cytoscape.use(window.cytoscapeFcose); window.__fcoseReady = true; });
  graphLibsPromise.catch(() => { graphLibsPromise = null; });
  return graphLibsPromise;
}

const graphState = { q: '', canonical: '', limit: 150, minConf: 0, data: null };
const NS_COLORS = ['#c9973a', '#3f9c98', '#5b86c9', '#8c76c4', '#4ea67a', '#c4794a', '#b9605a', '#6f7fa8', '#9a8f4e', '#4d8fae'];
const REL_COLORS = NS_COLORS.concat(['#a86fb0', '#3d8f6a', '#b58a2e', '#5f9bbf', '#9d6c86', '#7d9150']);
const UNMAPPED_COLOR = '#5d677c';
let relColor = () => UNMAPPED_COLOR;

const graphView = () => localStorage.getItem('cortexiq.graphView') === '2d' ? '2d' : '3d';
let graphSpace = null;     // the 3D view, when it is on
let graphLaidOut = false;  // the flat layout runs only once it is looked at

function destroySpace() {
  if (graphSpace) { graphSpace.destroy(); graphSpace = null; }
}

// Shows the chosen view on top of the same Cytoscape model.
function applyGraphView() {
  const view = graphView(), box = document.getElementById('cy');
  document.querySelectorAll('[data-gview]').forEach(b => {
    b.classList.toggle('on', b.dataset.gview === view);
    b.setAttribute('aria-pressed', String(b.dataset.gview === view));
  });
  const motion = document.getElementById('g-motion');
  if (motion) motion.hidden = view !== '3d';
  if (!box) return;
  destroySpace();
  hideGraphTip();
  box.style.visibility = '';
  if (!state.cy) return;
  if (view === '3d') {
    box.style.visibility = 'hidden';
    graphSpace = window.Space3D.create(box, state.cy, {
      hover: showGraphTip, unhover: hideGraphTip, clear: closeGraphPanel,
      select: el => {
        state.cy.elements().unselect();
        el.select();
        (el.isNode() ? showNodePanel : showEdgePanel)(el);
      },
      open: el => graphFocus(el.data('label')),
    });
    paintGraphMotion();
  } else {
    state.cy.resize();
    if (!graphLaidOut) graphLayout(false);
  }
}

function graphSetView(view) {
  localStorage.setItem('cortexiq.graphView', view);
  applyGraphView();
}

function graphFit() {
  if (graphSpace) graphSpace.fit();
  else if (state.cy) state.cy.animate({fit: {padding: 30}, duration: 350});
}

function paintGraphMotion() {
  const b = document.getElementById('g-motion');
  if (b && graphSpace) b.textContent = graphSpace.moving ? 'Pause motion' : 'Play motion';
}

function graphToggleMotion() {
  if (graphSpace) graphSpace.setMoving(!graphSpace.moving);
  paintGraphMotion();
}

function destroyGraph() {
  destroySpace();
  if (state.cy) { try { state.cy.destroy(); } catch (e) {} state.cy = null; }
}

async function renderGraph() {
  destroyGraph();
  document.getElementById('content').innerHTML = `
    ${toolbar(`
      <input id="g-q" placeholder="Focus on an entity (e.g. CortexIQ)…" value="${esc(graphState.q)}"
        onkeydown="if(event.key==='Enter'){graphState.q=this.value.trim();loadGraph()}">
      <select id="g-type" title="Relation type" onchange="graphState.canonical=this.value;loadGraph()"></select>
      <select id="g-conf" title="Minimum confidence" onchange="graphState.minConf=Number(this.value);loadGraph()">
        ${[0, 0.8, 0.9].map(v => `<option value="${v}"${graphState.minConf === v ? ' selected' : ''}>${v ? 'Confidence ≥ ' + v : 'Any confidence'}</option>`).join('')}
      </select>
      <select id="g-limit" title="Maximum number of entities" onchange="graphState.limit=Number(this.value);loadGraph()">
        ${[50, 100, 150, 300, 500].map(v => `<option value="${v}"${graphState.limit === v ? ' selected' : ''}>${v} entities</option>`).join('')}
      </select>
      <button onclick="graphLayout(true)" title="Shake the layout">Re-layout</button>
      <button onclick="graphFit()">Fit</button>
      <span class="gview" role="group" aria-label="View">
        <button type="button" class="chip" data-gview="3d" onclick="graphSetView('3d')">3D space</button>
        <button type="button" class="chip" data-gview="2d" onclick="graphSetView('2d')">2D flat</button>
      </span>
      <button id="g-motion" onclick="graphToggleMotion()">Pause motion</button>`)}
    <div class="gmeta" id="g-meta"></div>
    <div class="gwrap">
      <div id="cy"></div>
      <div class="gpanel" id="g-panel" hidden></div>
      <div class="gtip" id="g-tip" hidden role="tooltip"></div>
      <div class="glegend" id="g-legend"></div>
    </div>
    <details class="card alt-list" id="g-list" ontoggle="graphList()"><summary>Relations as a list</summary><div class="card-body" id="g-list-body"></div></details>`;
  await loadGraphLibs();
  await loadGraph();
}

function graphColors(data) {
  // Most used relation types get the first (most distinct) colours.
  const types = Object.entries(data.canonical_counts || {}).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(x => x[0]);
  relColor = c => { const i = types.indexOf(c); return i < 0 ? UNMAPPED_COLOR : REL_COLORS[i % REL_COLORS.length]; };
}

async function loadGraph() {
  const meta = document.getElementById('g-meta');
  if (meta) meta.textContent = 'Loading…';
  const p = new URLSearchParams({ namespaces: state.ns, limit: graphState.limit });
  if (graphState.q) p.set('q', graphState.q);
  if (graphState.minConf) p.set('min_confidence', graphState.minConf);
  if (graphState.canonical === '@mapped') p.set('mapped', '1');
  else if (graphState.canonical) p.set('canonical', graphState.canonical);
  const data = await api('/graph?' + p.toString());
  graphState.data = data;
  graphColors(data);
  drawGraphChrome(data);
  drawGraph(data);
  graphList();
}

// Built only while open: a large graph has thousands of relations.
function graphList() {
  const box = document.getElementById('g-list'), body = document.getElementById('g-list-body');
  const data = graphState.data;
  if (!box || !body || !data || !box.open) return;
  const name = new Map(data.nodes.map(n => [n.id, n.label]));
  const node = id => `<button type="button" class="ctx-link" data-node="${esc(id)}">${esc(name.get(id) || id)}</button>`;
  const rows = data.edges.map((e, i) => ({e, i}))
    .sort((a, b) => String(name.get(a.e.source)).localeCompare(String(name.get(b.e.source))))
    .map(({e, i}) => `<tr><td>${node(e.source)}</td><td><button type="button" class="ctx-link" data-edge="e${i}">${esc(e.label)}</button></td><td>${node(e.target)}</td><td class="num">${pct(e.confidence)}</td></tr>`);
  body.innerHTML = table(['From', 'Relation', 'To', 'Confidence'], rows);
  body.onclick = ev => {
    const b = ev.target.closest('[data-node],[data-edge]');
    if (!b || !state.cy) return;
    if (b.dataset.node !== undefined) graphSelectNode(b.dataset.node);
    else showEdgePanel(state.cy.getElementById(b.dataset.edge));
    const panel = document.getElementById('g-panel');
    panel.scrollIntoView({block: 'nearest'});
    panel.querySelector('.gx')?.focus();
  };
}

function drawGraphChrome(data) {
  const sel = document.getElementById('g-type');
  if (sel) {
    const counts = Object.entries(data.canonical_counts || {}).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
    sel.innerHTML = `<option value="">All relation types</option><option value="@mapped">Only normalised types</option>` +
      counts.map(([c, n]) => `<option value="${esc(c)}">${esc(c)} (${n})</option>`).join('');
    sel.value = graphState.canonical;
    if (sel.value !== graphState.canonical) { graphState.canonical = ''; sel.value = ''; }
  }
  const meta = document.getElementById('g-meta');
  if (meta) {
    const mapped = Object.values(data.canonical_counts || {}).reduce((a, b) => a + b, 0);
    meta.innerHTML = `Showing <b>${data.nodes.length}</b> of ${data.total_nodes} entities and <b>${data.edges.length}</b> of ${data.total_edges} relations` +
      (data.truncated ? ' <span class="muted">· cut to the best-connected entities, raise the limit or focus on one</span>' : '') +
      ` · ${mapped} normalised, ${data.unmapped} free-text relation${data.unmapped === 1 ? '' : 's'} <span class="muted">(dashed)</span>`;
  }
  const legend = document.getElementById('g-legend');
  if (legend) {
    const used = new Map();
    data.edges.forEach(e => used.set(e.canonical || '', (used.get(e.canonical || '') || 0) + 1));
    const items = [...used.entries()].sort((a, b) => b[1] - a[1]);
    legend.innerHTML = items.slice(0, 14).map(([c, n]) => {
      const name = c || 'free text';
      const on = graphState.canonical === c && c;
      return `<button class="chip${on ? ' on' : ''}" ${c ? `onclick="graphPickType('${esc(c)}')"` : 'disabled'} title="${n} relation${n === 1 ? '' : 's'} shown">
        <i style="background:${relColor(c)}${c ? '' : ';opacity:.6'}"></i>${esc(name)}</button>`;
    }).join('');
  }
}

function graphPickType(c) {
  graphState.canonical = graphState.canonical === c ? '' : c;
  loadGraph();
}

function graphElements(data) {
  const maxDeg = Math.max(1, ...data.nodes.map(n => n.degree));
  const nodes = data.nodes.map(n => ({ group: 'nodes', data: {
    id: n.id, label: n.label, degree: n.degree, ns: n.namespace_id, size: 16 + 40 * Math.sqrt(n.degree / maxDeg),
    color: NS_COLORS[Math.abs(n.namespace_id) % NS_COLORS.length] } }));
  const edges = data.edges.map((e, i) => ({ group: 'edges', data: {
    id: 'e' + i, source: e.source, target: e.target, label: e.label, canonical: e.canonical || '', count: e.count,
    conf: e.confidence, types: e.types, factId: e.fact_id || 0, ns: e.namespace_id, color: relColor(e.canonical || '') } }));
  return nodes.concat(edges);
}

function graphStyle() {
  const light = document.documentElement.dataset.theme === 'light';
  const ink = light ? '#000000' : '#ffffff';
  const halo = light ? '#ffffff' : '#000000';
  const borderCol = light ? 'rgba(23,23,23,.22)' : 'rgba(237,237,237,.28)';
  const selCol = light ? '#00647d' : '#00c4ee';
  return [
  { selector: 'node', style: {
    'label': 'data(label)', 'background-color': 'data(color)', 'width': 'data(size)', 'height': 'data(size)',
    'font-size': 11, 'color': ink, 'text-valign': 'bottom', 'text-margin-y': 5, 'text-wrap': 'ellipsis', 'text-max-width': 130,
    'text-outline-color': halo, 'text-outline-width': 2.5, 'min-zoomed-font-size': 8,
    'border-width': 2, 'border-color': borderCol, 'overlay-opacity': 0,
    'transition-property': 'opacity, border-width, border-color', 'transition-duration': '0.15s' } },
  { selector: 'edge', style: {
    'width': 'mapData(count, 1, 6, 1.4, 4.5)', 'line-color': 'data(color)', 'target-arrow-color': 'data(color)',
    'target-arrow-shape': 'triangle', 'arrow-scale': 0.85, 'curve-style': 'bezier', 'opacity': 0.58,
    'font-size': 9.5, 'color': ink, 'text-background-color': halo, 'text-background-opacity': 0.92,
    'text-background-padding': 2, 'text-rotation': 'autorotate', 'overlay-opacity': 0,
    'transition-property': 'opacity, width', 'transition-duration': '0.15s' } },
  { selector: 'edge[canonical = ""]', style: { 'line-style': 'dashed', 'line-dash-pattern': [5, 4] } },
  { selector: 'node.hub', style: { 'min-zoomed-font-size': 0, 'font-size': 13, 'font-weight': 600 } },
  { selector: '.faded', style: { 'opacity': 0.08, 'text-opacity': 0 } },
  { selector: 'node.hl', style: { 'border-color': selCol, 'border-width': 3 } },
  { selector: 'edge.hl', style: { 'opacity': 1, 'label': 'data(label)', 'z-index': 10 } },
  { selector: 'node:selected', style: { 'border-color': selCol, 'border-width': 4 } },
  { selector: 'edge:selected', style: { 'opacity': 1, 'label': 'data(label)', 'width': 5, 'z-index': 11 } },
  ];
}

function drawGraph(data) {
  const box = document.getElementById('cy');
  if (!box) return;
  closeGraphPanel();
  if (!data.nodes.length) {
    destroyGraph();
    box.innerHTML = '<div class="empty"><div class="big">∅</div>No relations match these filters</div>';
    return;
  }
  box.innerHTML = '';
  destroyGraph();
  const cy = state.cy = cytoscape({
    container: box, elements: graphElements(data), style: graphStyle(),
    minZoom: 0.1, maxZoom: 3.5, wheelSensitivity: 0.25, boxSelectionEnabled: false,
  });
  // The best-connected entities keep their name visible even when zoomed far out.
  cy.nodes().sort((a, b) => b.data('degree') - a.data('degree')).slice(0, 14).addClass('hub');
  cy.on('mouseover', 'node', ev => {
    const nb = ev.target.closedNeighborhood();
    cy.elements().not(nb).addClass('faded');
    nb.addClass('hl');
    showGraphTip(ev.target, ev.renderedPosition);
  });
  cy.on('mouseout', 'node', () => { cy.elements().removeClass('faded hl'); hideGraphTip(); });
  cy.on('mouseover', 'edge', ev => { ev.target.addClass('hl'); showGraphTip(ev.target, ev.renderedPosition); });
  cy.on('mouseout', 'edge', ev => { ev.target.removeClass('hl'); hideGraphTip(); });
  cy.on('viewport drag grab', hideGraphTip);
  cy.on('tap', 'node', ev => { hideGraphTip(); showNodePanel(ev.target); });
  cy.on('tap', 'edge', ev => { hideGraphTip(); showEdgePanel(ev.target); });
  cy.on('tap', ev => { if (ev.target === cy) closeGraphPanel(); });
  cy.on('dbltap', 'node', ev => { graphFocus(ev.target.data('label')); });
  graphLaidOut = false;
  applyGraphView();
}

/* Hover card: the facts behind an entity or a relation, so the graph reads as
   knowledge and not only as structure. Facts are fetched on first hover and
   cached; the token drops answers that arrive after the pointer moved on. */
const graphFactCache = new Map();
const TIP_FACTS = 3;
let graphTipToken = 0;

function graphFact(id) {
  if (!graphFactCache.has(id)) {
    const p = api('/facts/' + id).catch(() => { graphFactCache.delete(id); return null; });
    graphFactCache.set(id, p);
  }
  return graphFactCache.get(id);
}

function tipFactHtml(f) {
  const when = f.created_at ? new Date(f.created_at).toLocaleDateString() : '';
  const tags = (f.tags || []).slice(0, 4).map(t => `<span class="tt">${esc(t)}</span>`).join('');
  return `<div class="tf"><div>${esc(f.content)}</div><div class="tm"><span>#${f.id}</span>${when ? `<span>${esc(when)}</span>` : ''}<span>${Math.round((f.confidence || 0) * 100)}%</span>${tags}</div></div>`;
}

function placeGraphTip(tip, pos) { placeTip(tip, document.getElementById('cy'), pos); }

function placeTip(tip, box, pos) {
  if (!box || !pos) return;
  // Only the part of the graph box that is on screen counts: the box can be taller than the window.
  const top = box.getBoundingClientRect().top;
  const w = box.clientWidth, h = Math.min(box.clientHeight, window.innerHeight - top);
  const tw = tip.offsetWidth || 340, th = tip.offsetHeight || 80;
  let x = pos.x + 16, y = pos.y + 16;
  if (x + tw > w - 8) x = Math.max(8, pos.x - tw - 16);
  // No room below the pointer: go above it, so the hovered node stays visible.
  if (y + th > h - 8) y = pos.y - th - 16 >= 8 ? pos.y - th - 16 : Math.max(8, h - th - 8);
  tip.style.left = x + 'px';
  tip.style.top = y + 'px';
}

function hideGraphTip() {
  graphTipToken++;
  const tip = document.getElementById('g-tip');
  if (tip) tip.hidden = true;
}

async function showGraphTip(el, pos) {
  const tip = document.getElementById('g-tip');
  if (!tip) return;
  const token = ++graphTipToken;
  const isNode = el.isNode();
  let ids, head;
  if (isNode) {
    const d = el.data();
    // Best-supported relations first; one fact can back several, so dedupe.
    const edges = el.connectedEdges().toArray().sort((a, b) => b.data('count') - a.data('count') || (b.data('conf') || 0) - (a.data('conf') || 0));
    ids = [...new Set(edges.map(e => e.data('factId')).filter(Boolean))];
    head = `<h5>${esc(d.label)} <span class="muted">· ${d.degree} relation${d.degree === 1 ? '' : 's'}</span></h5>`;
  } else {
    const d = el.data();
    ids = d.factId ? [d.factId] : [];
    head = `<h5>${esc(el.source().data('label'))} ${relPill(el)} ${esc(el.target().data('label'))}</h5>`;
  }
  const shown = ids.slice(0, TIP_FACTS), more = ids.length - shown.length;
  tip.innerHTML = head + (shown.length ? '<div class="muted">Loading facts…</div>' : '<div class="muted">No source fact recorded</div>');
  tip.hidden = false;
  placeGraphTip(tip, pos);
  if (!shown.length) return;
  const facts = (await Promise.all(shown.map(graphFact))).filter(Boolean);
  if (token !== graphTipToken) return;
  tip.innerHTML = head + (facts.length ? facts.map(tipFactHtml).join('') : '<div class="muted">Source facts not available</div>') +
    (more > 0 ? `<div class="tm">+${more} more, click for the full list</div>` : '');
  placeGraphTip(tip, pos);
}

function graphLayout(shake) {
  const cy = state.cy;
  if (!cy) return;
  if (graphSpace) { graphSpace.layout(shake); return; }
  graphLaidOut = true;
  const n = cy.nodes().length, big = n > 250;
  // Small graphs get tighter spacing; big ones need room.
  const repulsion = n < 60 ? 5500 : n < 200 ? 9500 : 14000, edgeLen = n < 60 ? 75 : n < 200 ? 95 : 120;
  cy.layout({
    name: 'fcose', quality: big ? 'draft' : 'default', randomize: true, animate: !big || shake, animationDuration: 800,
    fit: true, padding: 36, nodeRepulsion: () => repulsion, idealEdgeLength: () => edgeLen, edgeElasticity: () => 0.45,
    gravity: 0.3, numIter: 2500, packComponents: true, tile: true, nodeSeparation: 80,
  }).run();
}

function graphFocus(label) {
  graphState.q = label;
  const input = document.getElementById('g-q');
  if (input) input.value = label;
  loadGraph();
}

function closeGraphPanel() {
  const p = document.getElementById('g-panel');
  if (p) { p.hidden = true; p.innerHTML = ''; }
  if (state.cy) state.cy.elements().unselect();
}

function relPill(e) {
  const d = e.data();
  return `<span class="pill" style="--c:${d.color}">${esc(d.label)}</span>`;
}

function showNodePanel(node) {
  const d = node.data();
  const out = node.outgoers('edge'), inc = node.incomers('edge');
  const row = (e, dir) => {
    const other = dir === 'out' ? e.target() : e.source();
    return `<button type="button" class="grow" onclick="graphSelectNode('${esc(other.id()).replace(/'/g, '&#39;')}')">
      <span class="muted">${dir === 'out' ? '→' : '←'}</span> ${relPill(e)} <b>${esc(other.data('label'))}</b>${e.data('count') > 1 ? ` <span class="muted">×${e.data('count')}</span>` : ''}</button>`;
  };
  const panel = document.getElementById('g-panel');
  panel.innerHTML = `
    <button class="gx" onclick="closeGraphPanel()" aria-label="Close"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg></button>
    <h4>${esc(d.label)}</h4>
    <div class="muted">${d.degree} relation${d.degree === 1 ? '' : 's'} · <span class="mono">${esc(nsSlug(d.ns))}</span></div>
    <div class="gactions"><button class="btn" onclick="graphFocus(${esc(JSON.stringify(d.label))})">Focus on this entity</button></div>
    <div class="glist">${out.map(e => row(e, 'out')).join('')}${inc.map(e => row(e, 'in')).join('')}</div>`;
  panel.hidden = false;
}

function graphSelectNode(id) {
  const cy = state.cy;
  if (!cy) return;
  const n = cy.getElementById(id);
  if (!n.length) return;
  cy.elements().unselect();
  n.select();
  cy.animate({ center: { eles: n }, duration: 300 });
  showNodePanel(n);
}

async function showEdgePanel(edge) {
  const d = edge.data();
  const panel = document.getElementById('g-panel');
  panel.innerHTML = `
    <button class="gx" onclick="closeGraphPanel()" aria-label="Close"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg></button>
    <h4><b>${esc(edge.source().data('label'))}</b> ${relPill(edge)} <b>${esc(edge.target().data('label'))}</b></h4>
    <div class="muted">${d.canonical ? 'Normalised type <b>' + esc(d.canonical) + '</b>' : 'Free-text relation (no normalised type)'}</div>
    <div class="gkv"><span>Stated</span><b>${d.count}×</b><span>Confidence</span>${pct(d.conf)}</div>
    <div class="gkv"><span>Original wording</span><b>${(d.types || []).map(esc).join(', ')}</b></div>
    <div class="gsrc muted">${d.factId ? 'Loading source fact…' : ''}</div>`;
  panel.hidden = false;
  if (!d.factId) return;
  try {
    const f = await api('/facts/' + d.factId);
    if (panel.hidden || !state.cy) return;
    const src = panel.querySelector('.gsrc');
    if (src) src.innerHTML = `<div class="label" style="padding:0 0 4px">Source fact <span class="mono">#${f.id}</span></div><div class="gquote">${esc(f.content)}</div>`;
  } catch (e) {
    const src = panel.querySelector('.gsrc');
    if (src) src.textContent = 'Source fact not available';
  }
}

/* ---------- Timeline tab ----------
   One row per entity, one dot per fact on the day the memory learned it. A fact is
   true from then until a newer one replaces it, so the cursor can answer "what did
   the memory believe on day X": live facts, facts not learned yet, facts replaced. */
const timelineState = { rows: 12, data: null, days: [], dots: [], day: 0, geo: null,
  // compare: pick a period instead of one day; `from` is where the drag started and
  // `day` where it ended, in either order. shown: how many facts each list opens with.
  compare: false, from: 0, shown: { added: 12, gone: 12, both: 12 } };
let tlDiffToken = 0;
const TL = { label: 150, right: 14, hist: 44, axis: 18, row: 30 };
let tlTipToken = 0;

function tlDayStart(ms) { const d = new Date(ms); d.setHours(0, 0, 0, 0); return d.getTime(); }

async function renderTimeline() {
  document.getElementById('content').innerHTML = `
    ${toolbar(`<label class="muted">Entities <select id="t-rows" onchange="timelineState.rows=Number(this.value);loadTimeline()">
      ${[8, 12, 20, 40].map(v => `<option value="${v}"${timelineState.rows === v ? ' selected' : ''}>${v}</option>`).join('')}</select></label>`)}
    <div class="tl-head" id="t-head"></div>
    <div class="tl-wrap" id="t-wrap"><div id="t-host"></div><div class="gtip" id="t-tip" hidden role="tooltip"></div></div>
    <div class="tl-legend" id="t-legend"></div>
    <div class="tl-diff" id="t-diff"></div>
    <details class="card alt-list" id="t-list" ontoggle="timelineList()"><summary>Facts as a list</summary><div class="card-body" id="t-list-body"></div></details>`;
  await loadTimeline();
}

async function loadTimeline() {
  const host = document.getElementById('t-host');
  if (!host) return;
  host.innerHTML = '<div class="muted" style="padding:20px">Loading…</div>';
  const data = await api('/timeline' + nsQS('&rows=' + timelineState.rows));
  const listed = document.getElementById('t-list-body');
  if (listed) listed.replaceChildren();
  timelineState.data = data;
  if (!data.total) {
    document.getElementById('t-head').innerHTML = '';
    host.innerHTML = '<div class="empty"><div class="big">∅</div>No facts to put on a timeline yet</div>';
    return;
  }
  const first = tlDayStart(new Date(data.from).getTime()), last = tlDayStart(new Date(data.to).getTime());
  const days = [];
  for (let d = new Date(first); d.getTime() <= last; d.setDate(d.getDate() + 1)) days.push(d.getTime());
  timelineState.days = days;
  timelineState.day = days.length - 1;
  drawTimeline();
}

function tlDayIndex(ms) {
  const days = timelineState.days;
  const i = Math.round((tlDayStart(ms) - days[0]) / 86400000);
  return Math.max(0, Math.min(days.length - 1, i));
}

function drawTimeline() {
  const data = timelineState.data, days = timelineState.days, host = document.getElementById('t-host');
  if (!data || !host || !days.length) return;
  const n = days.length, rows = data.rows;
  const W = Math.max(host.clientWidth, 560), plotW = W - TL.label - TL.right;
  const t0 = days[0], span = n * 86400000;
  const xAt = ms => TL.label + ((ms - t0) / span) * plotW;
  const top = TL.hist + TL.axis;
  const H = top + rows.length * TL.row + 8;

  // Per-day counts for the strip above the rows: learned goes up, replaced goes down.
  const learned = new Array(n).fill(0), closed = new Array(n).fill(0);
  const dots = [], byId = new Map();
  rows.forEach((row, ri) => row.facts.forEach(f => {
    const at = new Date(f.at).getTime();
    const ai = tlDayIndex(at);
    const ci = f.valid_until ? Math.max(ai, tlDayIndex(new Date(f.valid_until).getTime())) : null;
    learned[ai]++;
    if (ci !== null) closed[ci]++;
    // A stable spread inside the row, so a busy day reads as a cloud and not one dot.
    const jitter = (((f.id * 2654435761) >>> 0) % 1000) / 1000 - 0.5;
    const d = { f, ai, ci, entity: row.entity || '', x: xAt(at), y: top + ri * TL.row + TL.row / 2 + jitter * (TL.row - 12), el: null };
    dots.push(d);
    byId.set(f.id, d);
  }));
  timelineState.dots = dots;
  timelineState.geo = { n, plotW, W };

  const maxL = Math.max(1, ...learned), maxC = Math.max(1, ...closed);
  const colW = plotW / n, base = 28;
  let svg = `<svg id="t-svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="Fact timeline per entity">`;
  svg += `<text x="8" y="14" class="tl-axis">Learned</text><text x="8" y="${base + 14}" class="tl-axis">Replaced</text>`;
  learned.forEach((c, i) => { if (c) { const h = Math.max(1.5, (c / maxL) * (base - 4)); svg += `<rect x="${TL.label + i * colW + 0.5}" y="${base - h}" width="${Math.max(1, colW - 1)}" height="${h}" fill="var(--accent)" fill-opacity=".75"/>`; } });
  closed.forEach((c, i) => { if (c) { const h = Math.max(1.5, (c / maxC) * 12); svg += `<rect x="${TL.label + i * colW + 0.5}" y="${base + 1}" width="${Math.max(1, colW - 1)}" height="${h}" fill="var(--red)" fill-opacity=".8"/>`; } });
  const step = n <= 21 ? 1 : n <= 70 ? 7 : 30;
  days.forEach((d, i) => {
    if (i % step) return;
    svg += `<text class="tl-axis" x="${TL.label + i * colW}" y="${TL.hist + 12}">${new Date(d).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })}</text>`;
  });
  rows.forEach((row, ri) => {
    const y = top + ri * TL.row;
    if (ri % 2 === 0) svg += `<rect x="0" y="${y}" width="${W}" height="${TL.row}" fill="var(--hover)"/>`;
    const name = row.entity || 'other';
    svg += `<text x="8" y="${y + TL.row / 2 + 4}"${row.entity ? '' : ' font-style="italic"'}>${esc(name.length > 18 ? name.slice(0, 17) + '…' : name)} <tspan class="tl-axis">${row.total}</tspan></text>`;
  });
  // A replaced fact points at the fact that replaced it, when both are on screen.
  dots.forEach(d => {
    const to = d.f.superseded_by && byId.get(d.f.superseded_by);
    if (to) svg += `<line class="tl-link" data-l="${dots.indexOf(d)}" x1="${d.x}" y1="${d.y}" x2="${to.x}" y2="${to.y}"/>`;
  });
  // Replaced facts are drawn last, so on a busy row they stay on top and reachable.
  const drawOrder = dots.map((d, i) => i).sort((a, b) => (dots[a].ci !== null) - (dots[b].ci !== null));
  drawOrder.forEach(i => { const d = dots[i]; svg += `<circle data-i="${i}" cx="${d.x.toFixed(1)}" cy="${d.y.toFixed(1)}" r="3.2"/>`; });
  svg += `<rect id="t-band" x="0" y="0" width="0" height="${H}" fill="var(--accent)" fill-opacity=".09" pointer-events="none" display="none"/>`;
  svg += `<rect id="t-future" x="0" y="0" width="0" height="${H}" fill="var(--panel)" fill-opacity=".45" pointer-events="none"/>`;
  svg += `<line id="t-cur0" class="tl-cur tl-cur0" x1="0" x2="0" y1="0" y2="${H}" pointer-events="none" display="none"/>`;
  svg += `<line id="t-cur" class="tl-cur" x1="0" x2="0" y1="0" y2="${H}" pointer-events="none"/></svg>`;
  host.innerHTML = svg;

  const nodes = host.querySelectorAll('circle[data-i]');
  nodes.forEach(el => { dots[Number(el.dataset.i)].el = el; });
  host.querySelectorAll('line[data-l]').forEach(el => { dots[Number(el.dataset.l)].link = el; });
  document.getElementById('t-head').innerHTML = `
    <div class="tl-date"><button class="btn" onclick="tlStep(-1)" aria-label="Previous day"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7"/></svg></button><b id="t-date"></b>
      <button class="btn" onclick="tlStep(1)" aria-label="Next day"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 5l7 7-7 7"/></svg></button><button class="btn" onclick="tlStep(9999)">Latest</button>
      <button class="btn" id="t-cmp" aria-pressed="false" onclick="tlToggleCompare()">Compare two dates</button>
      <span id="t-presets" hidden><button class="btn" onclick="tlPreset(7)">Past 7 days</button><button class="btn" onclick="tlPreset(30)">Past 30 days</button></span></div>
    <div class="tl-stats" id="t-stats"></div>`;
  tlBindPointer(host.querySelector('svg'));
  applyTimelineCursor();
  timelineList();
}

// The same facts per entity, newest first, a few at a time.
const TL_LIST = 5;
function timelineList() {
  const box = document.getElementById('t-list'), body = document.getElementById('t-list-body');
  const data = timelineState.data;
  if (!box || !body || !data || !box.open || body.childElementCount) return;
  const day = v => esc(new Date(v).toLocaleDateString());
  const item = f => `<li data-id="${f.id}"><button type="button" class="ctx-link" onclick="timelineOpen(${f.id})">#${f.id}</button>
    <span class="muted">learned ${day(f.at)}${f.valid_until ? ' · replaced ' + day(f.valid_until) + (f.superseded_by ? ' by #' + f.superseded_by : '') : ''}</span>
    <div class="t-text muted">Loading…</div></li>`;
  body.innerHTML = data.rows.map((row, ri) => {
    const facts = [...row.facts].sort((a, b) => new Date(b.at) - new Date(a.at));
    return `<section><h3>${esc(row.entity || 'other')}</h3><ul>${facts.slice(0, TL_LIST).map(item).join('')}</ul>
      ${facts.length > TL_LIST ? `<button type="button" class="btn" data-row="${ri}">Show ${facts.length - TL_LIST} more</button>` : ''}</section>`;
  }).join('');
  const fill = () => body.querySelectorAll('li[data-id] .t-text.muted').forEach(el => {
    graphFact(Number(el.parentElement.dataset.id)).then(f => {
      el.classList.remove('muted');
      el.textContent = f ? f.content : 'Fact not available';
    });
  });
  body.onclick = ev => {
    const more = ev.target.closest('[data-row]');
    if (!more) return;
    const facts = [...data.rows[Number(more.dataset.row)].facts].sort((a, b) => new Date(b.at) - new Date(a.at));
    more.previousElementSibling.insertAdjacentHTML('beforeend', facts.slice(TL_LIST).map(item).join(''));
    more.remove();
    fill();
  };
  fill();
}
function timelineOpen(id) {
  pickFact(id, null);
  if (ctxWide() && !ctxCollapsed()) document.getElementById('ctx-title').focus();
}

// A fact is true on a day when it was learned by then and not yet replaced.
function tlTrueOn(d, k) { return d.ai <= k && (d.ci === null || d.ci > k); }

// The period being compared, in day order: lo is the day the memory is compared from,
// hi the day it is compared to. The diff covers what happened after lo, up to hi.
function tlPeriod() {
  const { from, day } = timelineState;
  return { lo: Math.min(from, day), hi: Math.max(from, day) };
}

// How a fact sits in the period: added (true at hi, not at lo), gone (true at lo, not
// at hi), both (learned and replaced inside the period), same (true throughout), or
// none (not true at either end).
function tlChange(d, lo, hi) {
  const a = tlTrueOn(d, lo), b = tlTrueOn(d, hi);
  if (a && b) return 'same';
  if (b) return 'added';
  if (a) return 'gone';
  return d.ai > lo && d.ci !== null && d.ci <= hi ? 'both' : 'none';
}

function applyTimelineCursor() {
  const { days, dots, day, geo, compare } = timelineState;
  if (!geo) return;
  const { lo, hi } = tlPeriod();
  const fmt = (i, year) => new Date(days[i]).toLocaleDateString(undefined, year ? { day: 'numeric', month: 'short', year: 'numeric' } : { day: 'numeric', month: 'short' });
  const counts = { live: 0, later: 0, old: 0, same: 0, added: 0, gone: 0, both: 0 };
  dots.forEach(d => {
    let cls = 'td';
    if (compare) {
      const c = tlChange(d, lo, hi);
      counts[c === 'none' ? 'later' : c]++;
      cls = { same: 'tu', added: 'tn', gone: 'tc', both: 'tf', none: 'tf' }[c];
    } else if (d.ai > day) { cls = 'tf'; counts.later++; }
    else if (d.ci !== null && d.ci <= day) { cls = 'tc'; counts.old++; }
    else counts.live++;
    if (d.el && d.el.getAttribute('class') !== cls) d.el.setAttribute('class', cls);
    // The arrow to the replacing fact only shows once the replacement has happened:
    // before the cursor reaches it, the old fact was still simply true.
    if (d.link) d.link.style.display = cls === 'tc' ? '' : 'none';
  });
  const xEnd = i => TL.label + ((i + 1) / geo.n) * geo.plotW;
  const xHi = xEnd(compare ? hi : day);
  const attr = (id, a, v) => { const el = document.getElementById(id); if (el) el.setAttribute(a, v); };
  attr('t-cur', 'x1', xHi); attr('t-cur', 'x2', xHi);
  attr('t-future', 'x', xHi); attr('t-future', 'width', Math.max(0, geo.W - xHi));
  attr('t-cur0', 'display', compare ? 'inline' : 'none');
  attr('t-band', 'display', compare ? 'inline' : 'none');
  if (compare) {
    const xLo = xEnd(lo);
    attr('t-cur0', 'x1', xLo); attr('t-cur0', 'x2', xLo);
    attr('t-band', 'x', xLo); attr('t-band', 'width', Math.max(0, xHi - xLo));
  }
  const set = (id, v) => { const el = document.getElementById(id); if (el) el.textContent = v; };
  set('t-date', compare ? `${fmt(lo)} to ${fmt(hi, true)}` : fmt(day, true));
  const stat = (k, v, cls) => `<div><div class="k">${k}</div><div class="v${cls ? ' ' + cls : ''}">${v}</div></div>`;
  const stats = document.getElementById('t-stats');
  if (stats) {
    stats.innerHTML = compare
      ? stat('True on ' + fmt(lo), counts.same + counts.gone) + stat('True on ' + fmt(hi), counts.same + counts.added) +
        stat('Became true', '+' + counts.added) + stat('Stopped being true', '-' + counts.gone, 'red') + stat('Learned and replaced', counts.both)
      : stat('True then', counts.live) + stat('Learned later', counts.later) + stat('Replaced by then', counts.old, 'red');
  }
  const cmp = document.getElementById('t-cmp');
  if (cmp) { cmp.setAttribute('aria-pressed', compare ? 'true' : 'false'); cmp.classList.toggle('on', !!compare); }
  const pre = document.getElementById('t-presets');
  if (pre) pre.hidden = !compare;
  const legend = document.getElementById('t-legend');
  if (legend) {
    legend.innerHTML = compare
      ? '<span><i class="n"></i>became true in the period</span><span><i class="r"></i>stopped being true</span><span><i class="u"></i>true throughout</span><span>drag across the chart to pick a period</span>'
      : '<span><i class="l"></i>learned, still true</span><span><i class="r"></i>replaced by a newer fact</span><span><i class="f"></i>not learned yet at the cursor</span><span>click or drag on the chart to move the cursor</span>';
  }
}

function tlStep(delta) {
  const n = timelineState.days.length;
  if (!n) return;
  timelineState.day = Math.max(0, Math.min(n - 1, timelineState.day + delta));
  applyTimelineCursor();
  tlRenderDiff();
}

function tlToggleCompare() {
  const t = timelineState;
  if (!t.days.length) return;
  t.compare = !t.compare;
  // Start with the week before the cursor, so the first view already shows a diff.
  if (t.compare) t.from = Math.max(0, t.day - 7);
  t.shown = { added: 12, gone: 12, both: 12 };
  applyTimelineCursor();
  tlRenderDiff();
}

function tlPreset(days) {
  const t = timelineState;
  t.compare = true;
  t.from = Math.max(0, t.day - days);
  t.shown = { added: 12, gone: 12, both: 12 };
  applyTimelineCursor();
  tlRenderDiff();
}

function tlDiffMore(kind) {
  timelineState.shown[kind] += 25;
  tlRenderDiff();
}

// The lists under the chart: which facts became true, stopped being true, or were
// learned and replaced inside the period. Texts load on demand, only for what shows.
function tlRenderDiff() {
  const box = document.getElementById('t-diff');
  if (!box) return;
  const token = ++tlDiffToken;
  const t = timelineState;
  if (!t.compare) { box.innerHTML = ''; return; }
  const { lo, hi } = tlPeriod();
  if (lo === hi) { box.innerHTML = '<div class="none">Drag across the chart, or pick a preset, to compare two dates.</div>'; return; }
  const lists = { added: [], gone: [], both: [] };
  t.dots.forEach(d => { const c = tlChange(d, lo, hi); if (lists[c]) lists[c].push(d); });
  const newestFirst = (a, b) => new Date(b.f.at) - new Date(a.f.at);
  const titles = { added: ['add', 'Became true'], gone: ['gone', 'Stopped being true'], both: ['', 'Learned and replaced'] };
  let html = '';
  Object.keys(lists).forEach(kind => {
    const list = lists[kind].sort(newestFirst), shown = list.slice(0, t.shown[kind]);
    html += `<section><h4 class="${titles[kind][0]}">${titles[kind][1]}<b>${list.length}</b></h4>`;
    if (!list.length) html += '<div class="none">Nothing</div>';
    shown.forEach(d => {
      const f = d.f, when = new Date(f.at).toLocaleDateString();
      const repl = f.valid_until ? ` · replaced ${esc(new Date(f.valid_until).toLocaleDateString())}${f.superseded_by ? ' by #' + f.superseded_by : ''}` : '';
      html += `<div class="di" data-id="${f.id}"><div class="dm">#${f.id} · ${esc(d.entity || 'other')} · ${esc(when)}${kind === 'added' ? '' : repl}</div><div class="dc muted">Loading…</div></div>`;
    });
    if (list.length > shown.length) html += `<button class="btn" onclick="tlDiffMore('${kind}')">Show ${Math.min(25, list.length - shown.length)} more</button>`;
    html += '</section>';
  });
  box.innerHTML = html;
  box.querySelectorAll('.di').forEach(el => {
    graphFact(Number(el.dataset.id)).then(f => {
      if (token !== tlDiffToken) return;
      const c = el.querySelector('.dc');
      c.classList.remove('muted');
      c.textContent = f ? f.content : 'Fact not available';
    });
  });
}

function tlBindPointer(svg) {
  if (!svg) return;
  let dragging = false;
  const dayAt = e => {
    const { n, plotW } = timelineState.geo, r = svg.getBoundingClientRect();
    return Math.max(0, Math.min(n - 1, Math.floor(((e.clientX - r.left - TL.label) / plotW) * n)));
  };
  svg.addEventListener('pointerdown', e => {
    if (e.clientX - svg.getBoundingClientRect().left < TL.label) return;
    dragging = true; hideTimelineTip();
    svg.setPointerCapture(e.pointerId);
    // In compare mode the press picks the start of the period and the drag its end.
    timelineState.day = dayAt(e);
    if (timelineState.compare) timelineState.from = timelineState.day;
    applyTimelineCursor();
  });
  svg.addEventListener('pointermove', e => {
    if (dragging) { timelineState.day = dayAt(e); applyTimelineCursor(); return; }
    const t = e.target;
    if (t && t.dataset && t.dataset.i !== undefined) showTimelineTip(timelineState.dots[Number(t.dataset.i)], e);
    else hideTimelineTip();
  });
  // The lists reload once, when the drag ends, not on every pointer move.
  const end = () => { if (dragging) { dragging = false; tlRenderDiff(); } };
  svg.addEventListener('pointerup', end);
  svg.addEventListener('pointercancel', end);
  svg.addEventListener('pointerleave', hideTimelineTip);
}

function hideTimelineTip() {
  tlTipToken++;
  const tip = document.getElementById('t-tip');
  if (tip) tip.hidden = true;
}

async function showTimelineTip(d, e) {
  const tip = document.getElementById('t-tip'), wrap = document.getElementById('t-wrap');
  if (!tip || !wrap) return;
  const token = ++tlTipToken;
  const r = wrap.getBoundingClientRect();
  const pos = { x: e.clientX - r.left + wrap.scrollLeft, y: e.clientY - r.top };
  const replaced = d.f.valid_until
    ? `<div class="tm"><span>Replaced ${esc(new Date(d.f.valid_until).toLocaleDateString())}${d.f.superseded_by ? ' by #' + d.f.superseded_by : ''}</span></div>` : '';
  tip.innerHTML = '<div class="muted">Loading fact…</div>';
  tip.hidden = false;
  placeTip(tip, wrap, pos);
  const f = await graphFact(d.f.id);
  if (token !== tlTipToken) return;
  tip.innerHTML = (f ? tipFactHtml(f) : '<div class="muted">Fact not available</div>') + replaced;
  placeTip(tip, wrap, pos);
}

let tlResizeTimer = null;
window.addEventListener('resize', () => {
  if (state.tab !== 'timeline') return;
  clearTimeout(tlResizeTimer);
  tlResizeTimer = setTimeout(() => { if (state.tab === 'timeline' && timelineState.data) drawTimeline(); }, 150);
});

/* ---------- Clean-up tab ----------
   Read only: where the memory is untidy. Entities spelled several ways, entities no
   relation connects, weak relations, relation wordings that were never normalised.
   Nothing here changes data until a button is pressed. Merging asks a person
   wherever the spellings could name two things; a group that differs only in
   capitals, or by a leading "the", carries the answer itself, because the system
   writes exactly one form of such a name. A note is never on the table: it is part
   of the name — an instance, an address, a file, a list of examples — so those
   spellings stay apart until a person edits them. */
const cleanupState = { kind: '', minConf: 0.8, data: null, shown: 25, names: [], bulking: false };
const CLEANUP_KINDS = {
  case: ['Capitals', 'c', 'Only capitals differ, so there is nothing to decide: the group merges into the spelling the system writes itself.'],
  article: ['Article', 'a', 'One spelling has a leading "the". The system writes names without it, so when that is the only difference the group settles itself.'],
};

async function renderCleanup() {
  document.getElementById('content').innerHTML = '<div id="cl-body"><div class="muted" style="padding:20px">Loading…</div></div>';
  await loadCleanup();
}

async function loadCleanup() {
  const data = await api('/cleanup' + nsQS('&limit=200&min_confidence=' + cleanupState.minConf));
  cleanupState.data = data;
  drawCleanup();
}

// cleanupJob says what merging a group would do: which spelling stays and which
// ones fold into it. The server carries the answer for every group — a group only
// holds spellings the system writes one way — so there is nothing for a reader to
// weigh.
function cleanupJob(g) {
  return { g, keep: g.keep, others: g.variants.filter(v => v.name.trim() !== g.keep).map(v => v.name) };
}

// cleanupMergeJob merges one job. It asks the server for a dry run first, so the
// confirmation says how many facts and relations change before anything does.
async function cleanupMergeJob(job, extra) {
  const { g, keep, others } = job;
  const q = nsQS('');
  const call = dry => api('/entities/merge' + q, { method: 'POST', body: JSON.stringify({ keep, variants: others, dry_run: dry }) });
  let plan;
  try { plan = await call(true); } catch (e) { toast(e.message, true); return; }
  const lines = [
    `${plan.facts} fact${plan.facts === 1 ? '' : 's'} and ${plan.relations} relation end${plan.relations === 1 ? '' : 's'} change.`,
  ];
  if (plan.duplicates || plan.self_loops) lines.push(`${plan.duplicates} duplicate and ${plan.self_loops} self-pointing relation${plan.duplicates + plan.self_loops === 1 ? '' : 's'} are removed.`);
  if (extra) lines.push('', extra);
  lines.push('', 'Fact texts stay as they are. This cannot be undone from here.');
  const ok = await uiConfirm({
    title: `Rename ${others.map(o => `"${o}"`).join(', ')} to "${keep}"?`,
    details: lines.join('\n'),
    confirmLabel: `Keep "${keep}"`,
  });
  if (!ok) return;
  try { await call(false); } catch (e) { toast(e.message, true); return; }
  toast(`Merged into "${keep}"`);
  await loadCleanup();
}

// cleanupNormalise merges a group into the form the system writes, in one press.
// The group already carries the answer.
function cleanupNormalise(gi) {
  const g = cleanupState.data && cleanupState.data.duplicates[gi];
  if (!g || !g.keep) return undefined;
  const job = cleanupJob(g);
  if (!job.others.length) return loadCleanup();
  return cleanupMergeJob(job,
    `New memories write "${g.keep}", so a merge to any other spelling would split again on the next fact.`);
}

// cleanupBulkGroups is the set a Bulk merge acts on: every loaded group in the
// current view. Every group carries its answer, so nothing is left out.
function cleanupBulkGroups() {
  const d = cleanupState.data;
  if (!d) return [];
  return d.duplicates.filter(g => !cleanupState.kind || g.kind === cleanupState.kind);
}

// cleanupBulk merges every group in the view into the spelling the system writes.
// Each group is dry-run first and the totals go into ONE confirmation, so nothing
// changes before the person has seen how much will.
async function cleanupBulk() {
  if (cleanupState.bulking) return;
  const jobs = cleanupBulkGroups().map(cleanupJob).filter(j => j.others.length > 0);
  if (!jobs.length) { toast('No groups to merge in this view', true); return; }
  const q = nsQS('');
  const call = (j, dry) => api('/entities/merge' + q, { method: 'POST', body: JSON.stringify({ keep: j.keep, variants: j.others, dry_run: dry }) });
  cleanupState.bulking = true;
  drawCleanup();
  try {
    const sum = { facts: 0, relations: 0, duplicates: 0, self_loops: 0 };
    try {
      for (const j of jobs) {
        const p = await call(j, true);
        sum.facts += p.facts; sum.relations += p.relations; sum.duplicates += p.duplicates || 0; sum.self_loops += p.self_loops || 0;
      }
    } catch (e) { toast(e.message, true); return; }
    const sample = jobs.slice(0, 5).map(j => `  ${j.others.map(o => `"${o}"`).join(', ')} → "${j.keep}"`);
    const lines = [
      ...sample,
      ...(jobs.length > sample.length ? [`  … and ${jobs.length - sample.length} more`] : []),
      '',
      `${sum.facts} fact${sum.facts === 1 ? '' : 's'} and ${sum.relations} relation end${sum.relations === 1 ? '' : 's'} change.`,
    ];
    if (sum.duplicates || sum.self_loops) lines.push(`${sum.duplicates} duplicate and ${sum.self_loops} self-pointing relation${sum.duplicates + sum.self_loops === 1 ? '' : 's'} are removed.`);
    lines.push('', 'Fact texts stay as they are. This cannot be undone from here.');
    const ok = await uiConfirm({
      title: `Merge ${jobs.length} group${jobs.length === 1 ? '' : 's'} into the spelling the system writes?`,
      details: lines.join('\n'),
      confirmLabel: `Merge ${jobs.length} group${jobs.length === 1 ? '' : 's'}`,
    });
    if (!ok) return;
    let done = 0;
    try {
      for (const j of jobs) { await call(j, false); done++; }
    } catch (e) {
      toast(`Stopped after ${done} of ${jobs.length}: ${e.message}`, true);
      await loadCleanup();
      return;
    }
    toast(`Merged ${done} group${done === 1 ? '' : 's'}`);
    await loadCleanup();
  } finally {
    cleanupState.bulking = false;
    drawCleanup();
  }
}

// cleanupInspect fills the context column with what the memory holds under one
// spelling, so it can be checked before a merge or a removal.
function cleanupInspect(i) {
  const name = cleanupState.names[i];
  if (name == null) return;
  return ctxEntity(name);
}

// ctxEntity is the rail for one entity spelling: what facts and relations carry it,
// and the one place a name can be changed by hand.
async function ctxEntity(name) {
  ctx.kind = 'entity';
  ctx.id = 0;
  revealCtx();
  const req = ++ctx.req;
  ctxTitle(name);
  ctxShow(CTX_SKELETON);
  try {
    const d = await api('/entities/context' + nsQS('&name=' + encodeURIComponent(name)));
    if (req !== ctx.req) return;
    const count = (shown, total) => shown < total ? `${shown} of ${total}` : total;
    const none = text => `<div class="ctx-note">${text}</div>`;
    const relRow = r => {
      const body = `<div class="body">${esc(r.from)} <span class="mono">${esc(r.type)}</span> ${esc(r.to)}</div>` +
        `<div class="meta"><span class="mono">${r.fact_id ? '#' + r.fact_id : 'no fact'}</span><span class="spacer"></span>${pctCompact(r.confidence)}</div>`;
      return r.fact_id ? `<button class="ctx-fact" onclick="pickFact(${r.fact_id}, null)">${body}</button>` : `<div class="ctx-fact">${body}</div>`;
    };
    ctxShow(
      `<div class="ctx-tools"><button class="ctx-rename" data-name="${esc(name)}" onclick="ctxRename(this.dataset.name)" title="Give this entity a new name everywhere it is used">Rename…</button></div>` +
      ctxSection('Facts', d.facts.map(factMini).join('') || none('No fact has this spelling in its entity field.'), count(d.facts.length, d.facts_total)) +
      ctxSection('Relations', d.relations.map(relRow).join('') || none('No relation has this spelling on either end.'), count(d.relations.length, d.relations_total)) +
      ctxSection('Source episodes', d.episodes.map(episodeMini).join('') || none('No episode is recorded behind these facts.'), count(d.episodes.length, d.episodes_total)),
      name);
  } catch (e) {
    if (req === ctx.req) ctxShow(`<div class="ctx-note err">${esc(e.message)}</div>`);
  }
}

// ctxRename changes one entity name by hand: the clean-up only folds spellings that are
// already the same thing, and a note never folds at all, so a name that says the right
// thing in a clumsy way has no other way out. The dry run is what the confirmation
// counts, and the server stores the form the write side uses — the dialog says so when
// that differs from what was typed.
async function ctxRename(name) {
  if (!name) return;
  const typed = await uiPrompt({
    title: 'Rename entity',
    message: `Every fact and relation that carries "${name}" gets the new name.`,
    label: 'New name',
    defaultValue: name,
    required: true,
    confirmLabel: 'Rename',
  });
  if (typed == null) return;
  const to = typed.trim();
  if (!to || to === name) return;
  const call = dry => api('/entities/rename' + nsQS(''), { method: 'POST', body: JSON.stringify({ from: name, to, dry_run: dry }) });
  let plan;
  try { plan = await call(true); } catch (e) { toast(e.message, true); return; }
  const lines = [
    `${plan.facts} fact${plan.facts === 1 ? '' : 's'} and ${plan.relations} relation end${plan.relations === 1 ? '' : 's'} change.`,
  ];
  if (plan.duplicates || plan.self_loops) lines.push(`${plan.duplicates} duplicate and ${plan.self_loops} self-pointing relation${plan.duplicates + plan.self_loops === 1 ? '' : 's'} are removed.`);
  if (plan.to !== plan.requested) lines.push('', `Stored as "${plan.to}": that is the form every new fact is written in.`);
  lines.push('', 'Fact texts stay as they are. This cannot be undone from here.');
  const ok = await uiConfirm({
    title: `Rename "${name}" to "${plan.to}"?`,
    details: lines.join('\n'),
    confirmLabel: 'Rename',
  });
  if (!ok) return;
  try { await call(false); } catch (e) { toast(e.message, true); return; }
  toast(`Renamed to "${plan.to}"`);
  if (state.tab === 'cleanup') await loadCleanup();
  await ctxEntity(plan.to);
}

async function cleanupDismiss(id) {
  const d = cleanupState.data;
  const w = d && d.weak.find(x => x.id === id);
  if (!w) return;
  const ok = await uiConfirm({
    title: 'Remove relation from graph',
    message: `Remove "${w.from} ${w.type} ${w.to}" from the graph? The fact behind it stays.`,
    confirmLabel: 'Remove relation',
    danger: true,
  });
  if (!ok) return;
  try {
    await api(`/relationships/${id}/dismiss`, { method: 'POST', body: '{}' });
  } catch (e) { toast(e.message, true); return; }
  d.weak = d.weak.filter(x => x.id !== id);
  d.weak_total = Math.max(0, d.weak_total - 1);
  d.totals.relations = Math.max(0, d.totals.relations - 1);
  toast('Relation removed');
  drawCleanup();
}

function cleanupSet(key, value) {
  cleanupState[key] = value;
  if (key === 'minConf') { loadCleanup(); return; }
  cleanupState.shown = 25;
  drawCleanup();
}

function drawCleanup() {
  const d = cleanupState.data, body = document.getElementById('cl-body');
  if (!d || !body) return;
  const t = d.totals;
  cleanupState.names = [];
  const nameBtn = n => `<button class="cl-name" title="Show the facts, relations and episodes behind this spelling" onclick="cleanupInspect(${cleanupState.names.push(n) - 1})">${esc(n)}</button>`;
  const tile = (k, v, s) => `<div class="cl-tile"><div class="k">${k}</div><div class="v">${v}</div><div class="s">${s}</div></div>`;
  const kindCount = { case: 0, article: 0 };
  d.duplicates.forEach(g => { kindCount[g.kind] = (kindCount[g.kind] || 0) + 1; });
  const groups = d.duplicates.filter(g => !cleanupState.kind || g.kind === cleanupState.kind);
  const shown = groups.slice(0, cleanupState.shown);
  const of = (n, total) => n < total ? `showing ${n} of ${total}` : `${total}`;
  const bulkN = cleanupBulkGroups().length;

  const chips =[['', 'All', d.duplicates.length], ...Object.keys(CLEANUP_KINDS).map(k => [k, CLEANUP_KINDS[k][0], kindCount[k]])]
    .map(([k, label, n]) => `<button class="chip${cleanupState.kind === k ? ' on' : ''}" onclick="cleanupSet('kind','${k}')">${esc(label)} <span class="muted">${n}</span></button>`).join('');
  const dupHtml = shown.map(g => {
    const [label, cls, why] = CLEANUP_KINDS[g.kind];
    const gi = d.duplicates.indexOf(g);
    const fix = `<button class="cl-keep cl-fix" title="Merge every spelling above into this one; nothing to decide" onclick="cleanupNormalise(${gi})">Normalise to "${esc(g.keep)}"</button>`;
    return `<div class="cl-group"><span class="cl-kind ${cls}" title="${esc(why)}">${esc(label)}</span>` +
      g.variants.map(v => `<span class="cl-v">${nameBtn(v.name)}<small>${v.facts} fact${v.facts === 1 ? '' : 's'} · ${v.relations} rel.</small></span>`).join('') + fix + '</div>';
  }).join('') || '<div class="none">Nothing in this group</div>';

  const islandRows = d.islands.map(i => `<tr><td>${nameBtn(i.entity)}</td><td class="num">${i.facts}</td></tr>`);
  const weakRows = d.weak.map(w => `<tr><td>${esc(w.from)}</td><td><span class="mono">${esc(w.type)}</span></td><td>${esc(w.to)}</td><td class="num">${pct(w.confidence)}</td>` +
    `<td class="cl-fact muted"${w.fact_id ? ` data-id="${w.fact_id}">#${w.fact_id}` : '>none'}</td>` +
    `<td><button class="btn" title="Remove this relation from the graph. The fact it came from stays." onclick="cleanupDismiss(${w.id})">Remove</button></td></tr>`);
  const typeRows = d.unmapped.map(u => `<tr><td><span class="mono">${esc(u.type)}</span></td><td class="num">${u.count}</td>` +
    `<td class="muted">${u.spellings.length > 1 ? u.spellings.map(esc).join(', ') : ''}</td></tr>`);

  body.innerHTML = `
    <p class="cl-note">Nothing changes until you press Normalise on a group and confirm.</p>
    <details class="cl-rules"><summary>What counts as the same name</summary>
      <p class="cl-note">A group appears only when its spellings differ in capitals or by a leading "the". Normalise merges them into the form the system writes, which the background sweep also does every few hours.</p>
      <p class="cl-note">A note in brackets is part of the name: "Nginx (web-01.example.net)", "Nginx cache (example.net)", "integration tests (api_test.go)" and "Trigger 12 (Example Shop, GTM-XXXXXXX)" each name their own thing, so those spellings are never grouped and are never folded; merging across a note is refused by the server. A separator is never treated as a duplicate either: "Google Ads" the product and "google-ads" the package are two names, as are "negative prompt" and "negative_prompt". Spelling cannot find real aliases, such as a person named in full in one place and by first name in another, so those still need your eye.</p>
    </details>
    <div class="cl-grid">
      ${tile('Spelled several ways', d.duplicate_total, 'groups of entity names that look like one')}
      ${tile('Entities without relations', d.island_total, `of ${t.fact_entities} entities that facts mention`)}
      ${tile('Weak relations', d.weak_total, `below ${Math.round(t.min_confidence * 100)}% confidence, of ${t.relations}`)}
      ${tile('Wordings not normalised', t.unmapped_relations, `of ${t.relations} relations, in ${d.unmapped_total} distinct wordings`)}
    </div>

    <div class="card"><h2>Entities spelled several ways <span class="muted">${cleanupState.kind ? `${groups.length} of the ${d.duplicates.length} most used` : `showing ${d.duplicates.length} of ${d.duplicate_total}`}</span></h2>
      <div class="card-body"><div class="cl-chips">${chips}</div>
      <div class="toolbar filters"><button class="btn" id="cl-bulk"${cleanupState.bulking || !bulkN ? ' disabled' : ''} title="Merge every group here into the spelling the system writes itself. You see the total and confirm once." onclick="cleanupBulk()">${cleanupState.bulking ? 'Merging…' : `Bulk: normalise (${bulkN})`}</button></div>
      ${dupHtml}
      ${groups.length > shown.length ? `<button class="btn" onclick="cleanupState.shown+=25;drawCleanup()">Show ${Math.min(25, groups.length - shown.length)} more</button>` : ''}</div></div>

    <div class="card"><h2>Entities no relation mentions <span class="muted">${of(d.islands.length, d.island_total)}</span></h2>
      <p class="muted" style="margin:0 0 8px">Facts talk about these, but consolidation found no relation for them yet. Some are fine: new or standalone things.</p>
      ${table(['Entity', 'Facts'], islandRows)}</div>

    <div class="card"><h2>Weak relations <span class="muted">${of(d.weak.length, d.weak_total)}</span></h2>
      <div class="toolbar"><label class="muted">Below <select onchange="cleanupSet('minConf',Number(this.value))">
        ${[0.6, 0.7, 0.8, 0.9].map(v => `<option value="${v}"${cleanupState.minConf === v ? ' selected' : ''}>${Math.round(v * 100)}%</option>`).join('')}</select></label></div>
      ${table(['From', 'Type', 'To', 'Confidence', 'Source fact', ''], weakRows)}</div>

    <div class="card"><h2>Relation wordings never normalised <span class="muted">${of(d.unmapped.length, d.unmapped_total)}</span></h2>
      <p class="muted" style="margin:0 0 8px">Wordings that only differ in punctuation (for example "pushed to" and "pushed_to") count as one.</p>
      ${table(['Wording', 'Relations', 'Spelled as'], typeRows)}</div>`;

  // Fact texts for the weak relations load on demand, for the first rows only.
  body.querySelectorAll('.cl-fact[data-id]').forEach((el, i) => {
    if (i >= 40) return;
    graphFact(Number(el.dataset.id)).then(f => {
      if (!f || !el.isConnected) return;
      el.classList.remove('muted');
      el.textContent = f.content.length > 140 ? f.content.slice(0, 139) + '…' : f.content;
      el.title = f.content;
    });
  });
}

function secs(v) {
  if (v < 60) return v + ' seconds';
  if (v < 3600) return (v / 60) + (v === 60 ? ' minute' : ' minutes');
  const h = v / 3600;
  return h + (h === 1 ? ' hour' : ' hours');
}

async function renderSettings() {
  const s = await api('/settings/schedule');
  const modes = [
    ['events', 'Only after a new remember', 'A run starts as soon as an episode is stored; nothing runs on a timer.'],
    ['events_interval', 'After a new remember, and every …', 'New episodes start a run, and the interval runs as a safety net for writes from another process.'],
    ['interval', 'Only every …', 'The timer ignores new episodes until its next tick.'],
  ];
  const modeOpts = modes.map(([v, label]) => `<option value="${v}"${v === s.mode ? ' selected' : ''}>${label}</option>`).join('');
  const intOpts = (s.intervals || []).map(v => `<option value="${v}"${v === s.interval_seconds ? ' selected' : ''}>${secs(v)}</option>`).join('');
  const current = s.mode === 'events'
    ? 'only after a new remember'
    : (s.mode === 'events_interval' ? 'after a new remember, plus every ' : 'every ') + esc(secs(s.interval_seconds));

  document.getElementById('content').innerHTML = `
    <div class="card">
      <h2>Consolidation schedule</h2>
      <p class="muted">New memories arrive as episodes; a run turns them into facts, relationships and patterns. One setting covers the whole installation and takes effect without a restart.</p>
      <div class="card-body">
        <label class="label" for="sc-mode" style="display:block;padding:0 0 6px">When to consolidate</label>
        <select id="sc-mode" onchange="scSync()" style="width:100%;max-width:460px">${modeOpts}</select>
        <label class="label" for="sc-interval" style="display:block;padding:20px 0 6px">Interval</label>
        <select id="sc-interval" style="width:100%;max-width:460px">${intOpts}</select>
        <p class="muted" style="margin:16px 0 0">${modes.find(m => m[0] === s.mode)[2]}</p>
      </div>
      <div class="actions"><button class="primary" onclick="saveSchedule()">Save</button> <button id="sc-run-now" onclick="runConsolidationNow()" title="Start a full consolidation round for every namespace now, outside the schedule">Run now</button></div>
      <p class="muted" style="margin:0 0 18px">Current: <b>${current}</b>. Every start does one catch-up run, so memories written while the service was down are not missed.</p>
    </div>
    <div id="models-card"></div>`;
  scSync();
  renderModelsCard();
}

/* ---------- Models and providers ---------- */
const PURPOSES = [
  ['reasoner', 'Reasoner', 'Extracts facts, relationships and patterns. Takes effect immediately.'],
  ['triage', 'Triage', 'Cheap model in front of the extractor; unset means every cluster goes straight to the reasoner.'],
  ['embedding', 'Embedding', 'Turns text into the vectors recall searches. Cannot change under a running instance.'],
  ['reranker', 'Reranker', 'Cross-encoder that re-orders fused candidates. Takes effect after a restart.'],
  ['critic', 'Critic', 'Argues the other side of a hypothesis. Pick a different model than the reasoner, or the check is not independent. Unset reuses the reasoner.'],
];
const PROVIDER_BASE_HINT = 'OpenAI-compatible, usually ending in /v1 - for example https://api.hopscotchlabs.ai/v1';
function money(v) { return typeof v === 'number' && v > 0 ? '$' + v.toFixed(2) : 'price unknown'; }
function modelLabel(m) {
  const bits = [];
  if (m.context) bits.push((m.context / 1000).toFixed(0) + 'k ctx');
  if (m.input_per_mtok || m.output_per_mtok) bits.push(money(m.input_per_mtok) + ' in / ' + money(m.output_per_mtok) + ' out per Mtok');
  if ((m.capabilities || []).length) bits.push(m.capabilities.slice(0, 4).join(', '));
  return m.id + (bits.length ? ' - ' + bits.join(' · ') : '');
}
async function renderModelsCard() {
  const el = document.getElementById('models-card');
  if (!el) return;
  let purposes = [], providers = [], manual = [];
  try {
    purposes = await api('/models');
    providers = await api('/providers');
  } catch (e) {
    el.innerHTML = `<div class="card"><h2>Models</h2><p class="muted">${esc(e.message)}</p></div>`;
    return;
  }
  // A server that predates the price table still renders the rest of Settings.
  try { manual = await api('/prices'); } catch (e) { manual = []; }
  const rate = v => '$' + (v < 0.01 ? v.toFixed(4) : v.toFixed(2));
  const rows = purposes.map(p => {
    const spec = PURPOSES.find(x => x[0] === p.purpose) || [p.purpose, p.purpose, ''];
    const source = p.source === 'dashboard'
      ? `<span class="badge pending" title="A choice made in this dashboard is in use. The environment value below is not used for this purpose.">dashboard override</span> <span class="mono">${esc(p.provider)}</span>`
      : '<span class="badge active" title="No dashboard choice is set, so the environment configuration is in use.">env (in use)</span>';
    const model = p.model ? `<span class="mono">${esc(p.model)}</span>` : '<span class="muted">not configured</span>';
    const env = p.source === 'dashboard' && p.env ? `<div class="muted">replaces env default: <span class="mono">${esc(p.env)}</span></div>` : '';
    const note = p.restart_required ? '<div class="muted">a change here needs a restart</div>' : '';
    // The price in use, wherever it came from: a provider catalogue first, a
    // rate entered here for a model no catalogue prices. A model with neither is
    // not free - its calls are counted as unpriced - so say that instead of
    // printing 0.00.
    const price = p.input_per_mtok != null
      ? `<span class="mono">${rate(p.input_per_mtok)}</span> <span class="muted">in</span><br>
         <span class="mono">${rate(p.output_per_mtok)}</span> <span class="muted">out</span>
         ${p.price_source === 'manual' ? '<div class="muted">entered here</div>' : ''}`
      : (p.model ? '<span class="muted" title="No provider catalogue lists this model, so its calls are counted as unpriced. Enter a rate below to price them.">not priced</span>' : '');
    // The embedding model is read-only here on purpose: stored vectors carry its
    // dimensions, so changing it is a re-embed job, not a dropdown.
    const btn = p.purpose === 'embedding'
      ? '<span class="muted">read-only</span>'
      : `<button class="primary" onclick="modelDialog('${p.purpose}')">Change model</button>`;
    // A catalogue rate cannot be edited, so the button only appears for a model
    // with no price or one priced here.
    const priceBtn = (p.purpose === 'embedding' || !p.model || p.price_source === 'catalogue')
      ? ''
      : `<button data-model="${esc(p.model)}" onclick="priceDialog(this.dataset.model)">${p.price_source === 'manual' ? 'Edit price' : 'Set price'}</button>`;
    return `<tr><td><b>${esc(spec[1])}</b><div class="muted">${esc(spec[2])}</div></td>
      <td>${source}${env}</td><td>${model}${note}</td><td>${price}</td><td class="row-actions">${btn}${priceBtn}</td></tr>`;
  }).join('');
  const manualRows = manual.map(m => `<tr>
      <td class="mono wrap">${esc(m.model)}</td>
      <td class="mono">${rate(m.input_per_mtok)}</td>
      <td class="mono">${rate(m.output_per_mtok)}</td>
      <td>${m.overruled
        ? '<span class="badge pending">catalogue wins</span><div class="muted">The provider publishes its own rate for this model.</div>'
        : '<span class="badge active">in use</span>'}</td>
      <td class="row-actions">
        <button data-model="${esc(m.model)}" onclick="priceDialog(this.dataset.model)">Edit</button>
        <button data-model="${esc(m.model)}" onclick="priceDelete(this.dataset.model)">Remove</button></td></tr>`);
  const provRows = providers.map(p => `<tr><td><b>${esc(p.name)}</b><div class="muted mono">${esc(p.slug)}</div></td>
      <td class="mono wrap">${esc(p.base_url)}</td>
      <td>${p.key_hint ? `<span class="badge active">key ${esc(p.key_hint)}</span>` : '<span class="badge abandoned">no key</span>'}</td>
      <td class="row-actions"><button onclick="providerTest('${p.slug}')">Test</button><button onclick="providerForm('${p.slug}')">Edit</button></td></tr>`).join('');
  const addButton = '<button class="primary" onclick="providerAdd()">Add provider</button>';
  el.innerHTML = `<div class="card">
      <h2>Models</h2>
      <p class="muted">What each part of consolidation calls. The environment stays the default; a choice made here overrides it and is shown next to it, never instead of it.</p>
      ${table(['Purpose', 'Source', 'Model', 'Price / Mtok', ''], [rows])}
    </div>
    <div class="card">
      <h2>Prices you entered</h2>
      <p class="muted">Used for a model no provider catalogue prices. A rate the catalogue publishes always replaces a rate here, so nothing has to be removed when a provider catches up. Both are per million tokens, in dollars.</p>
      ${table(['Model', 'Input / Mtok', 'Output / Mtok', 'Status', ''], manualRows)}
      <div class="actions" style="margin-top:14px"><button class="primary" onclick="priceDialog('')">Add price</button></div>
    </div>
    <div class="card">
      <h2>Providers</h2>
      <p class="muted">OpenAI-compatible endpoints. The key is write-only: it is stored and never shown again, only its last four characters.</p>
      ${table(['Provider', 'Base URL', 'Key', ''], [provRows])}
      <div class="actions" style="margin-top:14px">${addButton}</div>
    </div>`;
}
function providerAdd() { providerForm('', '', ''); }
async function providerForm(slug, name, url) {
  let p = { slug: slug || '', name: name || '', base_url: url || '', key_hint: '' };
  if (!name && slug) {
    try { const list = await api('/providers'); const found = list.find(x => x.slug === slug); if (found) p = found; } catch (e) {}
  }
  const editing = !!slug;
  const d = document.getElementById('dlg');
  d.innerHTML = `<h3>${editing ? 'Provider' : 'Add provider'}</h3>
    <div class="label">Name</div><input id="pv-name" value="${esc(p.name)}" placeholder="Hopscotch" oninput="pvSlugFromName()" style="width:100%">
    <div class="label">Slug</div><input id="pv-slug" value="${esc(p.slug)}" placeholder="hopscotch" ${editing ? 'readonly' : ''} style="width:100%">
    <div class="muted" style="margin-top:4px">${editing ? 'The slug is the identifier model bindings point at, so it cannot change.' : 'Short identifier for model bindings. Filled from the name; it cannot change later.'}</div>
    <div class="label">Base URL</div><input id="pv-url" value="${esc(p.base_url)}" placeholder="https://api.hopscotchlabs.ai/v1" style="width:100%">
    <div class="muted" style="margin-top:4px">${PROVIDER_BASE_HINT}</div>
    <div class="label">API key ${p.key_hint ? `<span class="muted">(stored: ${esc(p.key_hint)} - leave empty to keep it)</span>` : ''}</div>
    <input id="pv-key" type="password" autocomplete="off" style="width:100%">
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="providerSave()">Save</button></div>`;
  d.showModal();
}
// The slug is the only thing the user should not have to think about, so it
// follows the name until it is edited by hand.
function pvSlugFromName() {
  const name = document.getElementById('pv-name');
  const slug = document.getElementById('pv-slug');
  if (!name || !slug || slug.readOnly) return;
  const derived = name.value.toLowerCase().trim().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');
  if (slug.value === '' || slug.value === slug.dataset.derived) {
    slug.value = derived;
    slug.dataset.derived = derived;
  }
}
async function providerSave() {
  const body = {
    slug: document.getElementById('pv-slug').value.trim(),
    name: document.getElementById('pv-name').value.trim(),
    base_url: document.getElementById('pv-url').value.trim(),
    api_key: document.getElementById('pv-key').value,
  };
  if (!body.slug) { toast('Give the provider a name first', true); return; }
  if (!body.base_url) { toast('Base URL is required', true); return; }
  try {
    await api('/providers', { method: 'POST', body: JSON.stringify(body) });
    dlgClose(); renderModelsCard(); toast('Provider saved');
  } catch (e) { toast(e.message, true); }
}
async function providerTest(slug) {
  try {
    const r = await api('/providers/' + encodeURIComponent(slug) + '/test', { method: 'POST' });
    toast(r.ok ? `${slug}: ${r.models} models · ${r.message}` : `${slug}: ${r.message}`, !r.ok);
  } catch (e) { toast(e.message, true); }
}
async function modelDialog(purpose) {
  const spec = PURPOSES.find(x => x[0] === purpose) || [purpose, purpose, ''];
  let providers = [];
  try { providers = await api('/providers'); } catch (e) { toast(e.message, true); return; }
  if (!providers.length) { toast('Add a provider first', true); return; }
  // A model already chosen in this dashboard for the purpose is shown as picked,
  // so the dialog opens on what is in use instead of on an empty choice.
  let current = null;
  try { current = (await api('/models')).find(p => p.purpose === purpose && p.source === 'dashboard') || null; } catch (e) {}
  const opts = providers.map(p => `<option value="${esc(p.slug)}"${current && current.provider === p.slug ? ' selected' : ''}>${esc(p.name)}</option>`).join('');
  Object.assign(mp, { models: [], picked: current ? current.model : '', q: '', hi: 0, open: false });
  const d = document.getElementById('dlg');
  d.classList.add('wide');
  d.innerHTML = `<h3>${esc(spec[1])} model</h3>
    <p class="muted">${esc(spec[2])}</p>
    <div class="label">Provider</div><select id="md-provider" style="width:100%" onchange="mdLoad()">${opts}</select>
    <div class="actions" style="margin:10px 0"><button onclick="mdLoad(true)">Fetch models</button></div>
    <div class="label">Model</div>
    <div class="mpick" id="md-pick">
      <input type="hidden" id="md-model" value="">
      <button type="button" class="mpick-trigger" id="md-trigger" onclick="mpToggle()" aria-haspopup="listbox" aria-expanded="false"></button>
      <div class="mpick-panel" id="md-panel" hidden>
        <div class="mpick-bar">
          <input id="md-q" type="search" placeholder="Search models" aria-label="Search models" autocomplete="off"
            oninput="mpSearch(this.value)" onkeydown="mpKey(event)">
          <div class="mpick-seg" role="group" aria-label="Sort models">
            <button type="button" id="md-sort-cheapest" onclick="mpSort('cheapest')">Cheapest</button>
            <button type="button" id="md-sort-name" onclick="mpSort('name')">A to Z</button>
          </div>
        </div>
        <div class="mpick-count" id="md-count"></div>
        <div class="mpick-list" id="md-list" role="listbox" aria-label="Models"></div>
      </div>
    </div>
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="mdSave('${purpose}')">Save</button>
      <button onclick="mdClear('${purpose}')">Use env</button></div>`;
  d.showModal();
  mpTrigger();
  mdLoad();
}
async function mdLoad() {
  const slug = document.getElementById('md-provider').value;
  try {
    mp.models = await api('/providers/' + encodeURIComponent(slug) + '/models');
  } catch (e) {
    mp.models = [];
    toast(e.message, true);
  }
  // A choice that this provider does not list cannot stay picked.
  if (!mp.models.some(m => m.id === mp.picked)) mp.picked = '';
  mp.q = ''; mp.hi = 0;
  mpTrigger(); mpRender();
}

// The model picker. A <select> holding hundreds of ids cannot be searched or
// sorted and says nothing about what a model costs, so the dialog uses a list
// that shows the price per million tokens on every row, sorts by price or by
// name, and filters as you type. The hidden #md-model carries the choice to Save.
const mp = { models: [], picked: '', sort: 'cheapest', q: '', hi: 0, open: false, shown: [] };
const MP_LIMIT = 100;
function mpPrice(v) { return typeof v === 'number' && v > 0 ? (v < 0.01 ? '<$0.01' : '$' + v.toFixed(2)) : 'n/a'; }
// A model with no published price sorts last: unpriced is not the same as free.
function mpCost(m) { const t = (m.input_per_mtok || 0) + (m.output_per_mtok || 0); return t > 0 ? t : Infinity; }
function mpProvider(id) { const i = id.indexOf('/'); return i > 0 ? id.slice(0, i) : ''; }
function mpCtx(n) { return n >= 1000000 ? +(n / 1000000).toFixed(1) + 'M' : Math.round(n / 1000) + 'k'; }
function mpSub(m) {
  const bits = [];
  if (mpProvider(m.id)) bits.push(mpProvider(m.id));
  if (m.context) bits.push(mpCtx(m.context) + ' context');
  bits.push('per million tokens, in / out');
  return bits.join(' · ');
}
function mpVisible() {
  const needle = mp.q.trim().toLowerCase();
  const list = mp.models.filter(m => !needle
    || m.id.toLowerCase().includes(needle)
    || (m.description || '').toLowerCase().includes(needle)
    || (m.capabilities || []).some(c => c.toLowerCase().includes(needle)));
  return list.sort((a, b) => {
    if (mp.sort === 'cheapest') {
      const ca = mpCost(a), cb = mpCost(b);
      if (ca !== cb) return ca < cb ? -1 : 1;
    }
    return a.id.localeCompare(b.id);
  });
}
function mpTrigger() {
  const t = document.getElementById('md-trigger');
  if (!t) return;
  const m = mp.models.find(x => x.id === mp.picked);
  t.setAttribute('aria-expanded', mp.open ? 'true' : 'false');
  const price = m ? esc(mpPrice(m.input_per_mtok)) + ' / ' + esc(mpPrice(m.output_per_mtok)) : '';
  const main = m
    ? `<span class="mpick-name">${esc(m.id)}</span><span class="mpick-sub">${esc(mpSub(m))}</span>`
    : (mp.picked
      ? `<span class="mpick-name">${esc(mp.picked)}</span><span class="mpick-sub">not in the fetched list</span>`
      : `<span class="mpick-sub">${mp.models.length ? 'Select a model' : 'Fetch the list first'}</span>`);
  t.innerHTML = `<span class="mpick-price">${price}</span><span class="mpick-main">${main}</span><span class="mpick-chev"></span>`;
  document.getElementById('md-model').value = mp.picked;
}
function mpRender() {
  const box = document.getElementById('md-list');
  if (!box) return;
  document.getElementById('md-sort-cheapest').setAttribute('aria-pressed', mp.sort === 'cheapest');
  document.getElementById('md-sort-name').setAttribute('aria-pressed', mp.sort === 'name');
  const all = mpVisible();
  mp.shown = all.slice(0, MP_LIMIT);
  if (mp.hi >= mp.shown.length) mp.hi = 0;
  document.getElementById('md-count').textContent = all.length > MP_LIMIT
    ? `Showing ${MP_LIMIT} of ${all.length} matches, type to narrow the list`
    : `${all.length} of ${mp.models.length} models`;
  box.innerHTML = mp.shown.length ? mp.shown.map((m, i) => {
    const desc = (m.description || '').trim();
    const caps = (m.capabilities || []).slice(0, 5).map(c => `<span class="mpick-tag">${esc(c)}</span>`).join('');
    return `<div class="mpick-opt${i === mp.hi ? ' hi' : ''}" role="option" id="mp-o${i}" aria-selected="${m.id === mp.picked}"
        onmousedown="mpPick(event, ${i})" onmouseenter="mpHover(${i})">
      <div class="mpick-rate"><div>in <b>${esc(mpPrice(m.input_per_mtok))}</b></div><div>out <b>${esc(mpPrice(m.output_per_mtok))}</b></div></div>
      <div class="mpick-body">
        <div class="mpick-title">${esc(m.id)}</div>
        <div class="mpick-tags">
          ${mpProvider(m.id) ? `<span class="mpick-tag prov">${esc(mpProvider(m.id))}</span>` : ''}
          ${m.context ? `<span class="mpick-tag">${mpCtx(m.context)} ctx</span>` : ''}
          ${caps}
          ${m.deprecated ? `<span class="mpick-tag warn">deprecated${m.replaced_by ? ', use ' + esc(m.replaced_by) : ''}</span>` : ''}
        </div>
        ${desc ? `<div class="mpick-desc" id="mp-d${i}">${esc(desc)}</div>` : ''}
        ${desc.length > 110 ? `<button type="button" class="mpick-more" id="mp-m${i}" onmousedown="mpMore(event, ${i})">Read more</button>` : ''}
      </div>
    </div>`;
  }).join('') : '<div class="mpick-empty">No models match</div>';
}
function mpToggle() { mp.open ? mpClose() : mpOpen(); }
function mpOpen() {
  mp.open = true; mp.q = '';
  document.getElementById('md-panel').hidden = false;
  const input = document.getElementById('md-q');
  input.value = '';
  // Start on the model already picked, when it is among the rows shown.
  mp.hi = 0;
  mpRender();
  const at = mp.shown.findIndex(m => m.id === mp.picked);
  if (at > 0) { mp.hi = at; mpRender(); }
  mpTrigger();
  input.focus();
  const row = document.getElementById('mp-o' + mp.hi);
  if (row) row.scrollIntoView({ block: 'nearest' });
}
function mpClose() {
  mp.open = false;
  const p = document.getElementById('md-panel');
  if (p) p.hidden = true;
  mpTrigger();
}
function mpSearch(v) { mp.q = v; mp.hi = 0; mpRender(); }
function mpSort(mode) { mp.sort = mode; mp.hi = 0; mpRender(); }
function mpHover(i) {
  mp.hi = i;
  document.querySelectorAll('#md-list .mpick-opt').forEach((el, n) => el.classList.toggle('hi', n === i));
}
function mpPick(ev, i) {
  ev.preventDefault();
  const m = mp.shown[i];
  if (!m) return;
  mp.picked = m.id;
  mpClose();
}
function mpMore(ev, i) {
  ev.preventDefault(); ev.stopPropagation();
  const d = document.getElementById('mp-d' + i), b = document.getElementById('mp-m' + i);
  if (!d || !b) return;
  const open = d.classList.toggle('open');
  b.textContent = open ? 'Show less' : 'Read more';
}
function mpKey(ev) {
  const n = mp.shown.length;
  if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
    ev.preventDefault();
    if (!n) return;
    mpHover((mp.hi + (ev.key === 'ArrowDown' ? 1 : n - 1)) % n);
    const row = document.getElementById('mp-o' + mp.hi);
    if (row) row.scrollIntoView({ block: 'nearest' });
  } else if (ev.key === 'Enter') {
    ev.preventDefault();
    mpPick(ev, mp.hi);
  } else if (ev.key === 'Escape') {
    // Close the list, not the dialog around it.
    ev.preventDefault(); ev.stopPropagation();
    mpClose();
    document.getElementById('md-trigger').focus();
  }
}
document.addEventListener('mousedown', ev => {
  const pick = document.getElementById('md-pick');
  if (mp.open && pick && !pick.contains(ev.target)) mpClose();
});
async function mdSave(purpose) {
  const provider = document.getElementById('md-provider').value;
  const model = document.getElementById('md-model').value;
  if (!model) { toast('Pick a model', true); return; }
  try {
    const r = await api('/models/' + encodeURIComponent(purpose), { method: 'PUT', body: JSON.stringify({ provider, model }) });
    dlgClose(); renderModelsCard();
    toast(r.live ? 'Saved and in use' : (r.error ? 'Saved, not live yet: ' + r.error : 'Saved'));
  } catch (e) { toast(e.message, true); }
}
async function mdClear(purpose) {
  try {
    await api('/models/' + encodeURIComponent(purpose), { method: 'DELETE' });
    dlgClose(); renderModelsCard(); toast('Back to the environment value');
  } catch (e) { toast(e.message, true); }
}
// A rate entered by hand exists for the models no catalogue prices. The dialog
// is shared by "set price" on a purpose row and "add price" on the card, so both
// paths ask for the same two numbers and nothing else.
async function priceDialog(model) {
  let row = null;
  try {
    const list = await api('/prices');
    row = list.find(x => x.model.toLowerCase() === (model || '').toLowerCase()) || null;
  } catch (e) {}
  const d = document.getElementById('dlg');
  const value = v => (v == null ? '' : v);
  d.innerHTML = `<h3>${row ? 'Price' : 'Add a price'}</h3>
    <p class="muted">Per million tokens, in dollars. Used only for a model no provider catalogue prices; a published catalogue rate always wins.</p>
    <div class="label">Model</div>
    <input id="pr-model" value="${esc(row ? row.model : (model || ''))}" placeholder="deepinfra/gemma-4-31B-it-turbo" style="width:100%">
    <div class="label">Input $/Mtok</div>
    <input id="pr-in" type="number" min="0" step="0.0001" value="${value(row && row.input_per_mtok)}" style="width:100%">
    <div class="label">Output $/Mtok</div>
    <input id="pr-out" type="number" min="0" step="0.0001" value="${value(row && row.output_per_mtok)}" style="width:100%">
    <div class="muted" style="margin-top:4px">Leave one of the two empty when the provider charges only for the other. The id must match what the reasoner sends, including the provider prefix.</div>
    <div class="actions"><button onclick="dlgClose()">Cancel</button><button class="primary" onclick="priceSave()">Save</button></div>`;
  d.showModal();
}
async function priceSave() {
  const model = document.getElementById('pr-model').value.trim();
  const num = id => {
    const v = document.getElementById(id).value.trim();
    return v === '' ? 0 : Number(v);
  };
  const input = num('pr-in'), output = num('pr-out');
  if (!model) { toast('A model id is required', true); return; }
  if (!(input >= 0) || !(output >= 0)) { toast('Rates must be zero or more', true); return; }
  if (input <= 0 && output <= 0) { toast('Enter at least one rate above zero', true); return; }
  try {
    const saved = await api('/prices/' + encodeURIComponent(model), {
      method: 'PUT', body: JSON.stringify({ input_per_mtok: input, output_per_mtok: output }),
    });
    dlgClose(); renderModelsCard();
    toast(saved.overruled
      ? 'Saved, but the provider catalogue publishes its own rate for this model'
      : 'Price saved');
  } catch (e) { toast(e.message, true); }
}
async function priceDelete(model) {
  const ok = await uiConfirm({
    title: 'Remove manual price',
    message: `Remove the manual price for ${model}?`,
    confirmLabel: 'Remove price',
    danger: true,
  });
  if (!ok) return;
  try {
    await api('/prices/' + encodeURIComponent(model), { method: 'DELETE' });
    renderModelsCard(); toast('Price removed');
  } catch (e) { toast(e.message, true); }
}



function scSync() {
  const mode = document.getElementById('sc-mode').value;
  const interval = document.getElementById('sc-interval');
  if (interval) {
    interval.disabled = mode === 'events';
    interval.style.opacity = mode === 'events' ? '.45' : '';
  }
}

// Run now only sends the request; the round runs in the consolidator process
// and its result appears under Runs, so the toast says "requested", not "done".
async function runConsolidationNow() {
  const btn = document.getElementById('sc-run-now');
  if (btn) btn.disabled = true;
  try {
    await api('/consolidation/run', { method: 'POST', body: '{}' });
    toast('Consolidation round requested; follow it under Runs');
  } catch (e) {
    toast(e.message, true);
  } finally {
    // Brief lock so a double click does not queue noise; the server collapses repeats anyway.
    setTimeout(() => { if (btn) btn.disabled = false; }, 3000);
  }
}

async function saveSchedule() {
  const mode = document.getElementById('sc-mode').value;
  const interval_seconds = Number(document.getElementById('sc-interval').value);
  try {
    await api('/settings/schedule', { method: 'PUT', body: JSON.stringify({ mode, interval_seconds }) });
    toast('Schedule saved');
    await renderSettings();
  } catch (e) {
    toast(e.message, true);
  }
}

const renderers = { overview: renderOverview, graph: renderGraph, timeline: renderTimeline, cleanup: renderCleanup, episodes: renderEpisodes, recall: renderRecall, reflect: renderReflect, facts: renderFacts,
  goals: renderGoals, goallog: renderGoalLog, mental: renderMentalModels, hypotheses: renderHypotheses, hypolog: renderHypothesisLog, contradictions: renderContradictions,
  failures: renderFailures, patterns: renderPatterns, links: renderLinks, namespaces: renderNamespaces, runs: renderRuns, jobs: renderJobs, lifecycle: renderLifecycle,
  status: renderStatus, settings: renderSettings, metrics: renderMetrics, stats: renderStats };

async function refresh(opts) {
  const quiet = !!(opts && opts.quiet);
  paintNav();
  const t = tabs.find(x => x[0] === state.tab);
  document.getElementById('page-title').textContent = t[1];
  document.getElementById('page-sub').textContent = t[2];
  // Only a tab change resets the rail: a quiet refresh must not close the
  // memory the reader is looking at.
  if (state.ctxTab !== state.tab) { state.ctxTab = state.tab; ctxIdle(); }
  syncCtxPresence();
  document.getElementById('ns-select').disabled = state.tab === 'namespaces' || state.tab === 'settings' || state.tab === 'status';
  const c = document.getElementById('content');
  // Another page: take the old one off the screen with its buttons, and forget
  // lookups that were still waiting.
  if (c.dataset.view !== viewKey()) {
    c.dataset.view = viewKey();
    c.replaceChildren();
    graphFactCache.clear();
  }
  if (!quiet) document.getElementById('loading').style.display = 'block';
  // A blank column reads as broken once a request takes noticeable time.
  clearTimeout(refresh.slow);
  refresh.slow = setTimeout(() => {
    if (!c.childElementCount) c.innerHTML = '<div class="empty" role="status">Loading…</div>';
  }, 300);
  destroyGraph();
  liveStop();
  try {
    // Namespaces only change through this dashboard, so load them on the first
    // paint (and after a mutation), not on every refresh or poll.
    if (!state.nsLoaded) await loadNamespaces();
    // No c.innerHTML = '': the renderer replaces the content when the tab
    // changes, and list tabs swap only their table, so a refresh no longer
    // blanks the screen.
    await renderers[state.tab]();
  } catch (e) {
    const what = e instanceof TypeError && /fetch|network|load failed/i.test(e.message)
      ? 'Could not reach the CortexIQ server.' : e.message;
    c.innerHTML = `<div class="empty error" role="alert"><div>${esc(what)}</div><button type="button" onclick="refresh()">Try again</button></div>`;
  } finally {
    clearTimeout(refresh.slow);
    document.getElementById('loading').style.display = 'none';
    syncStep();
  }
}
// #facts/10 and #episodes/5 open one memory on its list.
function openFromHash() {
  const m = /^#(facts|episodes)\/(\d+)$/.exec(location.hash);
  if (m) (m[1] === 'facts' ? pickFact : pickEpisode)(Number(m[2]), null);
}
function tabFromHash() {
  const id = location.hash.replace(/^#/, '').split('/')[0];
  return tabs.some(([t]) => t === id) ? id : 'overview';
}
window.addEventListener('hashchange', async () => {
  const id = tabFromHash();
  if (id !== state.tab) {
    state.tab = id;
    await refresh();
  }
  openFromHash();
});
document.addEventListener('keydown', e => {
  const cmdk = document.getElementById('cmdk');
  const modalUi = document.getElementById('modal-ui');
  const dlg = document.getElementById('dlg');
  const anyModal = (dlg && dlg.open) || (modalUi && modalUi.open);
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    if (cmdk && cmdk.open) cmdkClose();
    else if (!anyModal) cmdkOpen();
    return;
  }
  const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement && document.activeElement.tagName);
  if (e.key === '/' && !typing && !anyModal && !(cmdk && cmdk.open)) {
    const f = document.querySelector('#content input[placeholder^="Filter"]') || document.getElementById('q') || document.getElementById('rq');
    if (f) { e.preventDefault(); f.focus(); }
  }
  if (e.key === 'Escape' && !anyModal && !(cmdk && cmdk.open)) closeCtx();
  if ((e.key === 'j' || e.key === 'k') && !typing && !anyModal && !(cmdk && cmdk.open) && !e.ctrlKey && !e.metaKey && !e.altKey) stepRow(e.key === 'j' ? 1 : -1);
});
if (navigator.platform && /mac/i.test(navigator.platform)) {
  document.querySelectorAll('#cmdk-kbd, .cmdk-kbd-hint').forEach(el => { el.textContent = '⌘K'; });
}
state.tab = tabFromHash();
syncCtxToggle();
refresh().then(openFromHash);
