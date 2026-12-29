/* Lumark — app logic (runs inside WKWebView; talks to Swift through window.webkit.messageHandlers.lumark) */
(() => {
'use strict';

const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

// ---------- Bridge ----------
// macOS: WKScriptMessageHandler. Windows: the shell injects window.LumarkHost and serves a loopback HTTP bridge
// (POST ./bridge) plus host→page events (EventSource ./events). See windows/server.go.
const wk = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.lumark;
const HOST = window.LumarkHost && window.LumarkHost.bridge === 'http' ? window.LumarkHost : null;
const native = wk || HOST;
const IS_WIN = !!(HOST && HOST.platform === 'windows');
const Bridge = {
  call(cmd, args = {}) {
    if (wk) return wk.postMessage(Object.assign({ cmd }, args)).catch((e) => { console.error(cmd, e); return null; });
    if (HOST) {
      return fetch('bridge', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({ cmd }, args)) })
        .then((r) => (r.ok ? r.json() : null)).catch((e) => { console.error(cmd, e); return null; });
    }
    if (window.LumarkMock) return Promise.resolve(window.LumarkMock.call(cmd, args));
    return Promise.resolve(null);
  },
};

// ---------- Settings ----------
const DEFAULTS = {
  theme: 'system',            // system | light | dark
  font: 'sans',               // sans | serif | custom
  customFont: '',
  fontSize: 16,
  lineHeight: 1.75,
  contentWidth: 780,          // 1400 = full width
  codeFont: '',
  codeTheme: 'github',
  codeLineNumbers: false,
  codeWrap: false,
  math: true,
  mermaid: true,
  breaks: false,
  linkify: true,
  typographer: false,
  wikiLinks: true,
  frontMatter: true,
  openOnLaunch: 'last',       // last | default | none
  defaultFolder: '',
  fileFilter: 'docs',         // docs | all
  showHidden: false,
  sortBy: 'name',             // name | mtime
  autoReload: true,
  sidebarWidth: 260,
  appIcon: 'light',           // light | dark
};
const CODE_THEMES = {
  github: ['GitHub', 'github', 'github-dark'],
  'atom-one': ['Atom One', 'atom-one-light', 'atom-one-dark'],
  'tokyo-night': ['Tokyo Night', 'tokyo-night-light', 'tokyo-night-dark'],
  stackoverflow: ['Stack Overflow', 'stackoverflow-light', 'stackoverflow-dark'],
  xcode: ['Xcode / VS', 'xcode', 'vs2015'],
};
const MD_EXT = /\.(md|markdown|mdown|mkd|mkdn|mdx|mdwn|txt)$/i;
const HTML_EXT = /\.(html?|xhtml)$/i;
const IMG_EXT = /\.(png|jpe?g|gif|webp|svg|bmp|avif|heic|ico|tiff?)$/i;
const isDoc = (n) => MD_EXT.test(n) || HTML_EXT.test(n);

let S = Object.assign({}, DEFAULTS);
let session = { root: '', file: '', expanded: [], tabs: [] };

const state = {
  root: '',
  children: new Map(),      // dir path -> entries
  expanded: new Set(),
  current: null,            // { path, kind, text, mtime }
  mode: 'render',           // render | source (of the active tab)
  tabs: [],                 // [{ path, mode }]
  outline: [],              // [{level, text, id}]
  outlineOpen: true,
  activeHeading: -1,
  scrollMemo: new Map(),
  renderer: null,
  immersive: false,
  sysDark: matchMedia('(prefers-color-scheme: dark)').matches,
};

// ---------- utils ----------
const dirname = (p) => { const i = p.lastIndexOf('/'); return i <= 0 ? '/' : p.slice(0, i); };
const basename = (p) => p.slice(p.lastIndexOf('/') + 1);
function normalize(p) {
  const out = [];
  for (const seg of p.split('/')) {
    if (!seg || seg === '.') continue;
    if (seg === '..') out.pop(); else out.push(seg);
  }
  return '/' + out.join('/');
}
function resolvePath(base, rel) {
  if (rel.startsWith('file://')) { try { return decodeURIComponent(new URL(rel).pathname); } catch (e) { return rel.slice(7); } }
  if (rel.startsWith('~/')) return rel; // resolved natively
  let r = rel;
  try { r = decodeURIComponent(rel); } catch (e) { /* keep */ }
  if (IS_WIN) {
    r = r.replace(/\\/g, '/');
    if (/^[a-z]:(\/|$)/i.test(r)) r = '/' + r; // C:/x → /C:/x (the bridge's path form on Windows)
  }
  return r.startsWith('/') ? normalize(r) : normalize(base + '/' + r);
}
// Where local files are served from: lumark://file on macOS, a loopback URL on Windows (set from getState).
let FILE_BASE = 'lumark://file', HOME_BASE = 'lumark://home/';
const fileURL = (p) => (window.LumarkMock ? window.LumarkMock.fileURL(p) : FILE_BASE + p.split('/').map(encodeURIComponent).join('/'));
function isExternal(u) { return /^(https?:|mailto:|tel:|ftp:)/i.test(u); }
function isSpecial(u) { return /^(data:|blob:|lumark:|https?:|about:)/i.test(u); }

let toastTimer;
function toast(msg, ms = 2400) {
  const t = $('#toast');
  t.textContent = msg; t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { t.hidden = true; }, ms);
}
function loadScript(src) {
  return new Promise((res, rej) => {
    const s = document.createElement('script');
    s.src = src; s.onload = res; s.onerror = rej;
    document.head.appendChild(s);
  });
}
let saveTimer;
function saveSettings() {
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => Bridge.call('saveSettings', { json: JSON.stringify(S) }), 200);
}
let sessTimer;
function saveSession() {
  clearTimeout(sessTimer);
  session = { root: state.root, file: state.current ? state.current.path : '', expanded: Array.from(state.expanded), tabs: state.tabs.map((t) => ({ path: t.path, mode: t.mode })) };
  sessTimer = setTimeout(() => Bridge.call('saveSession', { json: JSON.stringify(session) }), 300);
}

// ---------- Appearance ----------
function effectiveTheme() { return S.theme === 'system' ? (state.sysDark ? 'dark' : 'light') : S.theme; }
function applyAppearance() {
  const root = document.documentElement;
  const eff = effectiveTheme();
  root.dataset.theme = eff;
  const pair = CODE_THEMES[S.codeTheme] || CODE_THEMES.github;
  const href = `vendor/hljs/${eff === 'dark' ? pair[2] : pair[1]}.min.css`;
  const link = $('#hljs-theme');
  if (!link.href.endsWith(href)) link.href = href;
  const fonts = {
    sans: 'var(--font-ui)',
    serif: 'ui-serif, "New York", "Songti SC", "Source Han Serif SC", Georgia, "SimSun", serif',
  };
  const body = S.font === 'custom' && S.customFont.trim() ? `${S.customFont.trim()}, var(--font-ui)` : (fonts[S.font] || fonts.sans);
  root.style.setProperty('--font-body', body);
  root.style.setProperty('--font-code', S.codeFont.trim() ? `${S.codeFont.trim()}, ui-monospace, "SF Mono", Menlo, Consolas, monospace` : 'ui-monospace, "SF Mono", Menlo, Monaco, "Cascadia Mono", Consolas, monospace');
  root.style.setProperty('--fs', S.fontSize + 'px');
  root.style.setProperty('--lh', String(S.lineHeight));
  root.style.setProperty('--cw', S.contentWidth >= 1400 ? '100%' : S.contentWidth + 'px');
  root.style.setProperty('--sbw', S.sidebarWidth + 'px');
  $('#doc').classList.toggle('full', S.contentWidth >= 1400);
  document.body.classList.toggle('wrap-code', !!S.codeWrap);
  Bridge.call('setAppearance', { mode: S.theme });
}
matchMedia('(prefers-color-scheme: dark)').addEventListener('change', (e) => {
  // When an explicit theme is forced natively this media query follows it; only track it in system mode.
  if (S.theme !== 'system') return;
  state.sysDark = e.matches;
  applyAppearance();
  rerenderMermaid();
});

function rendererKey() { return [S.breaks, S.linkify, S.typographer, S.math, S.mermaid, S.wikiLinks].join(); }
let rKey = '';
function getRenderer() {
  const k = rendererKey();
  if (!state.renderer || k !== rKey) {
    state.renderer = LumarkMD.createRenderer({ breaks: S.breaks, linkify: S.linkify, typographer: S.typographer, math: S.math, mermaid: S.mermaid, wikiLinks: S.wikiLinks });
    rKey = k;
  }
  return state.renderer;
}

// ---------- File tree ----------
const ICON = {
  chev: '<svg class="chev" viewBox="0 0 24 24"><path d="m9 18 6-6-6-6"/></svg>',
  folder: '<svg viewBox="0 0 24 24"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>',
  md: '<svg class="ft" viewBox="0 0 24 24"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4M8 13h8M8 17h5"/></svg>',
  html: '<svg class="ft" viewBox="0 0 24 24"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4M10 12.5 8 15l2 2.5M14 12.5l2 2.5-2 2.5"/></svg>',
  file: '<svg class="ft" viewBox="0 0 24 24"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/></svg>',
};

async function loadDir(path, force) {
  if (!force && state.children.has(path)) return state.children.get(path);
  const list = (await Bridge.call('listDir', { path, showHidden: S.showHidden })) || [];
  state.children.set(path, list);
  return list;
}
function visibleEntries(list) {
  let l = list.filter((e) => (S.showHidden || !e.name.startsWith('.')) && (e.dir || S.fileFilter === 'all' || isDoc(e.name)));
  const byName = (a, b) => a.name.localeCompare(b.name, 'zh-CN', { numeric: true, sensitivity: 'base' });
  l.sort((a, b) => {
    if (a.dir !== b.dir) return a.dir ? -1 : 1;
    if (S.sortBy === 'mtime' && !a.dir) return (b.mtime || 0) - (a.mtime || 0) || byName(a, b);
    return byName(a, b);
  });
  return l;
}

function renderTree() {
  const tree = $('#tree');
  if (!state.root) {
    tree.innerHTML = '<div class="tree-empty">还没有打开文件夹。<br>' + (IS_WIN ? 'Ctrl+Alt+O 打开文件夹' : '⌘O 打开') + '，或把文件夹拖到窗口里。</div>';
    $('#folder-name').textContent = '';
    return;
  }
  $('#folder-name').textContent = basename(state.root) || state.root;
  $('#folder-name').title = state.root;
  const scrollTop = tree.scrollTop;
  const ul = document.createElement('ul');
  ul.className = 'tree';
  buildLevel(ul, state.root);
  tree.replaceChildren(ul);
  if (!ul.children.length) tree.innerHTML = '<div class="tree-empty">这个文件夹里没有 Markdown 或 HTML 文件。</div>';
  tree.scrollTop = scrollTop;
}
function buildLevel(ul, dir) {
  const list = state.children.get(dir);
  if (!list) return;
  for (const e of visibleEntries(list)) {
    const li = document.createElement('li');
    const row = document.createElement('div');
    row.dataset.path = e.path;
    if (e.dir) {
      const open = state.expanded.has(e.path);
      row.className = 'row dir' + (open ? ' open' : '');
      row.innerHTML = ICON.chev + ICON.folder + `<span class="name">${esc(e.name)}</span>`;
      li.appendChild(row);
      if (open) {
        const sub = document.createElement('ul');
        buildLevel(sub, e.path);
        li.appendChild(sub);
      }
    } else {
      const kind = HTML_EXT.test(e.name) ? 'html' : MD_EXT.test(e.name) ? 'md' : 'file';
      const active = state.current && state.current.path === e.path;
      row.className = `row file ${kind}${active ? ' active' : ''}${kind === 'file' ? ' dim' : ''}`;
      row.innerHTML = '<span class="spacer"></span>' + ICON[kind] + `<span class="name">${esc(e.name)}</span>`;
      row.title = e.name;
      li.appendChild(row);
      if (active && state.outlineOpen && state.outline.length) li.appendChild(buildOutline());
    }
    ul.appendChild(li);
  }
}
function buildOutline() {
  const box = document.createElement('div');
  box.className = 'outline';
  const min = Math.min(...state.outline.map((h) => h.level));
  state.outline.forEach((h, i) => {
    const a = document.createElement('div');
    a.className = 'ol-item' + (i === state.activeHeading ? ' on' : '');
    a.style.setProperty('--d', String(h.level - min));
    a.textContent = h.text || '（无标题）';
    a.title = h.text;
    a.dataset.idx = String(i);
    box.appendChild(a);
  });
  return box;
}
function refreshOutlineDOM() {
  const old = $('#tree .outline');
  const row = $('#tree .row.active');
  if (old) old.remove();
  if (row && state.outlineOpen && state.outline.length) row.parentElement.appendChild(buildOutline());
}
function setActiveHeading(i) {
  if (i === state.activeHeading) return;
  state.activeHeading = i;
  $$('#tree .ol-item').forEach((el) => el.classList.toggle('on', +el.dataset.idx === i));
  const on = $('#tree .ol-item.on');
  if (on) {
    const t = $('#tree'), r = on.getBoundingClientRect(), tr = t.getBoundingClientRect();
    if (r.top < tr.top + 4 || r.bottom > tr.bottom - 4) on.scrollIntoView({ block: 'nearest' });
  }
}

$('#tree').addEventListener('click', async (ev) => {
  const ol = ev.target.closest('.ol-item');
  if (ol) { scrollToHeading(+ol.dataset.idx); return; }
  const row = ev.target.closest('.row');
  if (!row) return;
  const path = row.dataset.path;
  if (row.classList.contains('dir')) {
    if (state.expanded.has(path)) state.expanded.delete(path);
    else { state.expanded.add(path); await loadDir(path); }
    renderTree(); saveSession();
  } else if (state.current && state.current.path === path) {
    state.outlineOpen = !state.outlineOpen;
    refreshOutlineDOM();
  } else {
    openFile(path);
  }
});
$('#tree').addEventListener('contextmenu', (ev) => {
  const row = ev.target.closest('.row');
  if (row && row.dataset.path) { ev.preventDefault(); Bridge.call('reveal', { path: row.dataset.path }); }
});

async function setRoot(path, { keepExpanded = false } = {}) {
  state.root = path;
  state.children.clear();
  if (!keepExpanded) state.expanded = new Set();
  await Bridge.call('setRoot', { path });
  await loadDir(path, true);
  for (const d of Array.from(state.expanded)) {
    if (!d.startsWith(path + '/')) { state.expanded.delete(d); continue; }
    await loadDir(d);
  }
  renderTree();
  saveSession();
}
async function revealInTree(file) {
  if (!state.root || !file.startsWith(state.root + '/')) return;
  let d = dirname(file);
  const chain = [];
  while (d.length > state.root.length) { chain.unshift(d); d = dirname(d); }
  for (const c of chain) { state.expanded.add(c); await loadDir(c); }
}

// ---------- Opening ----------
async function openPath(path) {
  const st = await Bridge.call('stat', { path });
  if (!st || !st.exists) { toast('找不到：' + path); return; }
  path = st.path || path;
  if (st.dir) {
    await setRoot(path);
    if (!state.tabs.length) showEmpty();
  } else {
    if (!state.root || !path.startsWith(state.root + '/')) await setRoot(dirname(path));
    await openFile(path);
  }
}

function rememberScroll() {
  if (!state.current) return;
  const vp = $('#viewport');
  state.scrollMemo.set(state.current.path + '|' + state.mode, vp.scrollTop);
}

async function openFile(path, { hash = '', keepScroll = false } = {}) {
  const name = basename(path);
  if (!isDoc(name)) {
    if (IMG_EXT.test(name) || S.fileFilter !== 'all') { Bridge.call('openWithSystem', { path }); return; }
  }
  const kind = HTML_EXT.test(name) ? 'html' : MD_EXT.test(name) ? (/\.txt$/i.test(name) ? 'text' : 'md') : 'text';
  // HTML documents are streamed straight into the frame; their text is only read for the source view (loadSource).
  const res = await Bridge.call('readFile', { path, mode: kind === 'html' ? 'meta' : kind === 'text' ? 'source' : '' });
  if (!res || res.error) { toast(res && res.error ? res.error : '无法读取文件'); return; }
  if (!keepScroll) rememberScroll();
  const same = state.current && state.current.path === path;
  // tabs: remember the mode of the tab we leave, add / activate the target tab
  if (state.current && !same) { const prev = state.tabs.find((t) => t.path === state.current.path); if (prev) prev.mode = state.mode; }
  let tab = state.tabs.find((t) => t.path === path);
  if (!tab) {
    tab = { path, mode: 'render' };
    const cur = state.current ? state.tabs.findIndex((t) => t.path === state.current.path) : -1;
    state.tabs.splice(cur >= 0 ? cur + 1 : state.tabs.length, 0, tab);
  }
  if (!same) state.mode = tab.mode || 'render';
  const part = same ? state.current.part : 0;
  state.current = { path, kind, text: res.text, size: res.size || 0, clipped: res.clipped, truncated: res.truncated, mtime: res.mtime || 0, binary: !!res.binary };
  splitParts(state.current, part);
  if (!same) { state.outline = []; state.activeHeading = -1; state.outlineOpen = true; }
  document.body.classList.remove('no-doc');
  renderTabs();
  Bridge.call('setTitle', { title: name, path });
  if (S.autoReload) Bridge.call('watch', { path });
  await revealInTree(path);
  renderTree();
  await renderCurrent({ keepScroll: keepScroll || same, hash });
  saveSession();
}

function showEmpty() {
  state.current = null;
  document.body.classList.add('no-doc');
  renderTabs();
  $('#empty').hidden = false;
  $('#doc').hidden = true; $('#source').hidden = true; $('#html-wrap').hidden = true;
  $('#viewport').classList.remove('html-mode');
  $('.empty-title').textContent = state.root ? '从左侧选择一个文件' : '打开一个文件夹开始阅读';
  Bridge.call('setTitle', { title: state.root ? basename(state.root) : 'Lumark', path: state.root || '' });
}

// ---------- Tabs ----------
function renderTabs() {
  const box = $('#tabs');
  const active = state.current ? state.current.path : '';
  box.replaceChildren(...state.tabs.map((t, i) => {
    const name = basename(t.path);
    const kind = HTML_EXT.test(name) ? 'html' : MD_EXT.test(name) ? 'md' : 'file';
    const el = document.createElement('div');
    el.className = `tab ${kind}${t.path === active ? ' active' : ''}`;
    el.setAttribute('role', 'tab');
    el.dataset.idx = String(i);
    el.title = t.path;
    el.innerHTML = ICON[kind] + `<span class="t-name">${esc(name)}</span><span class="t-close" title="${K('关闭标签页 (⌘W)')}"><svg viewBox="0 0 24 24"><path d="M18 6 6 18M6 6l12 12"/></svg></span>`;
    return el;
  }));
  const on = box.querySelector('.tab.active');
  if (on) on.scrollIntoView({ block: 'nearest', inline: 'nearest' });
}
async function activateTab(i) {
  const t = state.tabs[i];
  if (!t || (state.current && state.current.path === t.path)) return;
  await openFile(t.path);
}
async function closeTab(i) {
  const t = state.tabs[i];
  if (!t) return;
  const wasActive = state.current && state.current.path === t.path;
  if (wasActive) rememberScroll();
  state.tabs.splice(i, 1);
  if (wasActive) {
    const next = state.tabs[Math.min(i, state.tabs.length - 1)];
    if (next) { state.current = null; await openFile(next.path); }
    else { Bridge.call('unwatch'); state.outline = []; showEmpty(); renderTree(); }
  } else renderTabs();
  saveSession();
}
function cycleTab(d) {
  if (state.tabs.length < 2 || !state.current) return;
  const i = state.tabs.findIndex((t) => t.path === state.current.path);
  activateTab((i + d + state.tabs.length) % state.tabs.length);
}
$('#tabs').addEventListener('mousedown', (e) => {
  const tab = e.target.closest('.tab');
  if (!tab) return;
  if (e.button === 1) { e.preventDefault(); closeTab(+tab.dataset.idx); return; }
  if (e.button !== 0) return;
  if (e.target.closest('.t-close')) return;
  activateTab(+tab.dataset.idx);
});
$('#tabs').addEventListener('click', (e) => {
  const x = e.target.closest('.t-close');
  if (x) closeTab(+x.closest('.tab').dataset.idx);
});
$('#tabs').addEventListener('auxclick', (e) => { if (e.button === 1) e.preventDefault(); });
$('#tabs').addEventListener('wheel', (e) => {
  if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) { $('#tabs').scrollLeft += e.deltaY; e.preventDefault(); }
}, { passive: false });

// ---------- Rendering ----------
async function renderCurrent({ keepScroll = false, hash = '' } = {}) {
  const c = state.current;
  if (!c) return showEmpty();
  const vp = $('#viewport');
  const ratio = vp.scrollHeight > vp.clientHeight ? vp.scrollTop / (vp.scrollHeight - vp.clientHeight) : 0;
  const prevTop = vp.scrollTop;
  $('#empty').hidden = true;
  document.body.classList.toggle('mode-source', state.mode === 'source');
  const showSource = state.mode === 'source' || c.kind === 'text';
  $('#doc').hidden = showSource || c.kind !== 'md';
  $('#source').hidden = !showSource;
  $('#html-wrap').hidden = showSource || c.kind !== 'html';
  vp.classList.toggle('html-mode', !showSource && c.kind === 'html');
  if (!showSource && c.kind !== 'html') $('#html-wrap').replaceChildren();

  if (showSource) {
    if (c.text == null) { $('#source').replaceChildren(); await loadSource(c); if (state.current !== c || state.mode !== 'source') return; }
    renderSource(c);
  }
  else if (c.kind === 'md') await renderMarkdown(c);
  else if (c.kind === 'html') renderHTML(c, keepScroll);

  if (showSource || c.kind === 'md') {
    if (hash) { scrollToHash(hash); }
    else if (keepScroll === 'ratio') vp.scrollTop = ratio * (vp.scrollHeight - vp.clientHeight);
    else if (keepScroll) vp.scrollTop = prevTop;
    else vp.scrollTop = state.scrollMemo.get(c.path + '|' + state.mode) || 0;
    updateActiveHeading();
  }
}

function splitHighlighted(html) {
  const lines = []; const stack = []; let cur = '';
  const re = /(<span[^>]*>)|(<\/span>)|(\n)|([^<\n]+|<)/g; let m;
  while ((m = re.exec(html))) {
    if (m[1]) { stack.push(m[1]); cur += m[1]; }
    else if (m[2]) { stack.pop(); cur += m[2]; }
    else if (m[3]) { cur += '</span>'.repeat(stack.length); lines.push(cur); cur = stack.join(''); }
    else cur += m[4];
  }
  lines.push(cur + '</span>'.repeat(stack.length));
  return lines;
}
// Blocks of 200 lines, laid out only when they come into view (see .sb in app.css).
function blockedHTML(lines, from) {
  let out = '';
  for (let i = 0; i < lines.length; i += 200) {
    const part = lines.slice(i, i + 200);
    out += `<div class="sb" style="--n:${part.length}">${linedHTML(part, from + i)}</div>`;
  }
  return out;
}
function linedHTML(lines, from = 0) {
  return lines.map((l, i) => `<div class="sl"><span class="sn">${from + i + 1}</span><span class="sc">${l || ' '}</span></div>`).join('');
}

const BIG = 20 * 1024 * 1024;
const mb = (n) => (n >= 1073741824 ? (n / 1073741824).toFixed(1) + ' GB' : Math.round(n / 1048576) + ' MB');
async function loadSource(c) {
  const res = await Bridge.call('readFile', { path: c.path, mode: 'source' });
  if (!res || res.error) { toast(res && res.error ? res.error : '无法读取文件'); c.text = ''; return; }
  c.text = res.text; c.clipped = res.clipped; c.truncated = res.truncated;
  splitParts(c, c.part);
}
// Very long texts are shown in parts: hundreds of thousands of lines at once would make the page crawl.
const PART_LINES = 50000;
function splitParts(c, part = 0) {
  const t = c.text || '';
  c.parts = [{ start: 0, line: 0 }];
  for (let pos = 0, line = 0; t.length - pos > PART_LINES;) {
    let i = pos - 1, n = 0;
    while (n < PART_LINES && (i = t.indexOf('\n', i + 1)) >= 0) n++;
    if (i < 0 || i + 1 >= t.length) break;
    let cut = i + 1;
    if (c.kind === 'md') { // rather between two sections or paragraphs
      const min = pos + (cut - pos) / 2;
      let b = t.lastIndexOf('\n\n#', i - 1);
      if (b < min) b = t.lastIndexOf('\n\n', i - 1);
      if (b >= min) { for (let k = b + 2; k < cut; k++) if (t.charCodeAt(k) === 10) n--; cut = b + 2; }
    }
    pos = cut; line += n;
    c.parts.push({ start: pos, line });
  }
  c.part = Math.min(part, c.parts.length - 1);
}
function partText(c) {
  const next = c.parts[c.part + 1];
  return (c.text || '').slice(c.parts[c.part].start, next ? next.start : undefined);
}
// The bar above and below a text that is shown in parts.
function partBar(c) {
  if (c.parts.length < 2) return null;
  const el = document.createElement('div');
  el.className = 'big-note part-bar';
  el.innerHTML = `<span>内容很长，分段显示：第 ${c.part + 1} / ${c.parts.length} 段</span><button class="s-btn">上一段</button><button class="s-btn">下一段</button>`;
  el.querySelectorAll('button').forEach((b, i) => {
    const to = c.part + (i ? 1 : -1);
    b.disabled = !c.parts[to];
    b.addEventListener('click', async () => { c.part = to; state.activeHeading = -1; await renderCurrent(); $('#viewport').scrollTop = 0; });
  });
  return el;
}
function addNotes(el, c) {
  const note = bigNote(c), top = partBar(c), bottom = partBar(c);
  if (top) el.prepend(top);
  if (note) el.prepend(note);
  if (bottom) el.append(bottom);
}
// Says what is missing when only part of a very big file is shown.
function bigNote(c) {
  if (!c.clipped && !c.truncated) return null;
  const el = document.createElement('div');
  el.className = 'big-note';
  el.textContent = `文件较大（${mb(c.size)}）：` + [c.clipped ? `${c.clipped} 处过长的行已省略` : '', c.truncated ? '只显示开头部分' : ''].filter(Boolean).join('，');
  return el;
}

function renderSource(c) {
  const el = $('#source');
  state.sourceHeadLines = null;
  const first = c.parts[c.part].line;
  const text = c.parts[c.part + 1] ? partText(c).replace(/\n$/, '') : partText(c);
  const lang = c.kind === 'html' ? 'xml' : c.kind === 'md' ? 'markdown' : '';
  let hl;
  if (text.length >= 400000 || !lang) hl = esc(text);
  else {
    const fm = lang === 'markdown' && text.match(/^(?:\uFEFF)?---\r?\n[\s\S]*?\r?\n(?:---|\.\.\.)[ \t]*(?:\r?\n|$)/);
    hl = fm ? LumarkMD.highlight(fm[0].replace(/\r?\n$/, ''), 'yaml') + '\n' + LumarkMD.highlight(text.slice(fm[0].length), lang)
            : LumarkMD.highlight(text, lang);
  }
  const rows = splitHighlighted(hl);
  el.innerHTML = `<div class="hljs">${rows.length > 5000 ? blockedHTML(rows, first) : linedHTML(rows, first)}</div>`;
  state.sourceRows = $$('#source .sl');
  addNotes(el, c);
  if (c.kind === 'md') {
    // map outline to source lines (ATX headings outside fences)
    const lines = text.split('\n'); let fence = null; const heads = [];
    lines.forEach((l, i) => {
      const f = l.match(/^\s{0,3}(`{3,}|~{3,})/);
      if (f) { if (!fence) fence = f[1][0]; else if (f[1][0] === fence) fence = null; return; }
      if (!fence && /^\s{0,3}#{1,6}\s/.test(l)) heads.push(i);
    });
    state.sourceHeadLines = heads;
    if (c.parts.length > 1) { // the outline follows the part shown
      state.outline = heads.map((i) => { const m = lines[i].match(/^\s*(#+)\s+(.*?)(?:\s+#+)?\s*$/); return { level: m ? m[1].length : 1, text: m ? m[2] : '', id: '' }; });
      refreshOutlineDOM();
    }
  }
}

async function renderMarkdown(c) {
  const R = getRenderer();
  let out;
  try { out = R.render(partText(c)); }
  catch (e) { out = { html: `<pre>${esc(String(e))}</pre>`, meta: null }; }
  const frag = LumarkMD.sanitize(out.html);
  const holder = document.createElement('div');
  holder.appendChild(frag);
  postProcess(holder, c, out);
  const doc = $('#doc');
  doc.replaceChildren(...holder.childNodes);
  addNotes(doc, c);
  collectOutline(doc);
  refreshOutlineDOM();
  wireBrokenImages(doc);
  if (S.mermaid) renderMermaid(doc);
}

const CALLOUT = {
  note: 'note', info: 'note', todo: 'note', abstract: 'note', summary: 'note', tldr: 'note',
  tip: 'tip', hint: 'tip', important: 'important',
  warning: 'warning', attention: 'warning',
  caution: 'caution', danger: 'caution', error: 'caution', failure: 'caution', fail: 'caution', missing: 'caution', bug: 'caution',
  success: 'success', check: 'success', done: 'success',
  question: 'question', help: 'question', faq: 'question',
  example: 'example', quote: 'quote', cite: 'quote',
};
const CALLOUT_ICON = {
  note: '<path d="M12 16v-4M12 8h.01"/><circle cx="12" cy="12" r="10"/>',
  tip: '<path d="M15 14c.2-1 .7-1.7 1.5-2.5 1-.9 1.5-2.2 1.5-3.5A6 6 0 0 0 6 8c0 1 .2 2.2 1.5 3.5.7.7 1.3 1.5 1.5 2.5M9 18h6M10 22h4"/>',
  important: '<path d="M7.9 20A9 9 0 1 0 4 16.1L2 22Z"/><path d="M12 8v4M12 16h.01"/>',
  warning: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3M12 9v4M12 17h.01"/>',
  caution: '<path d="M7.86 2h8.28L22 7.86v8.28L16.14 22H7.86L2 16.14V7.86Z"/><path d="M12 8v4M12 16h.01"/>',
  success: '<path d="M20 6 9 17l-5-5"/>',
  question: '<circle cx="12" cy="12" r="10"/><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3M12 17h.01"/>',
  example: '<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>',
  quote: '<path d="M3 21c3 0 7-1 7-8V5c0-1.25-.76-2.02-2-2H4c-1.25 0-2 .75-2 1.97V11c0 1.25.75 2 2 2 1 0 1 0 1 1v1c0 1-1 2-2 2s-1 .01-1 1.03V20c0 1 0 1 1 1z"/><path d="M15 21c3 0 7-1 7-8V5c0-1.25-.76-2.02-2-2h-4c-1.25 0-2 .75-2 1.97V11c0 1.25.75 2 2 2h.75c0 2.25.25 4-2.75 4v3c0 1 0 1 1 1z"/>',
};

function postProcess(root, c, out) {
  const dir = dirname(c.path);
  // media paths
  root.querySelectorAll('img[src], video[src], audio[src], source[src], video[poster], embed[src]').forEach((el) => {
    for (const attr of ['src', 'poster']) {
      const v = el.getAttribute(attr);
      if (!v || isSpecial(v) || v.startsWith('#')) continue;
      if (v.startsWith('//')) { el.setAttribute(attr, 'https:' + v); continue; }
      const p = resolvePath(dir, v.split(/[?#]/)[0]);
      el.setAttribute(attr, p.startsWith('~/') ? HOME_BASE + p.slice(2) : fileURL(p));
    }
    if (el.tagName === 'IMG') el.setAttribute('loading', 'lazy');
  });
  // Obsidian image embeds ![[x.png]]
  root.querySelectorAll('img[data-wiki-embed]').forEach((img) => {
    const name = img.getAttribute('data-wiki-embed');
    img.setAttribute('src', fileURL(resolvePath(dir, name)));
    img.dataset.wikiFallback = name;
  });
  // tables → scroll wrapper
  root.querySelectorAll('table').forEach((t) => {
    if (t.parentElement && t.parentElement.classList.contains('table-wrap')) return;
    const w = document.createElement('div'); w.className = 'table-wrap';
    t.replaceWith(w); w.appendChild(t);
  });
  // code blocks: language label, line numbers
  root.querySelectorAll('.code-block').forEach((b) => {
    const lang = b.getAttribute('data-lang');
    if (lang) { const s = document.createElement('span'); s.className = 'lang'; s.textContent = lang; b.appendChild(s); }
    if (S.codeLineNumbers) {
      const code = b.querySelector('code');
      if (code) { code.innerHTML = linedHTML(splitHighlighted(code.innerHTML)); b.classList.add('lined'); }
    }
  });
  // callouts: > [!NOTE] Title
  root.querySelectorAll('blockquote').forEach((bq) => {
    const p = bq.firstElementChild;
    if (!p || p.tagName !== 'P') return;
    const first = p.firstChild;
    if (!first || first.nodeType !== 3) return;
    const m = first.textContent.match(/^\s*\[!([\w-]+)\]([+-]?)[ \t]*([^\n]*)\n?/);
    if (!m) return;
    const type = m[1].toLowerCase();
    const cls = CALLOUT[type] || 'note';
    const fold = m[2];
    first.textContent = first.textContent.slice(m[0].length);
    // title = rest of first line (text up to first <br> / newline)
    let title = m[3].trim();
    if (!title && !m[0].endsWith('\n')) {
      // title may continue with inline nodes until <br>
      const parts = [];
      while (p.firstChild && !(p.firstChild.nodeName === 'BR') && !(p.firstChild.nodeType === 3 && p.firstChild.textContent.includes('\n'))) {
        parts.push(p.firstChild); p.removeChild(p.firstChild);
      }
      if (p.firstChild && p.firstChild.nodeType === 3) {
        const t = p.firstChild.textContent; const k = t.indexOf('\n');
        if (k >= 0) { parts.push(document.createTextNode(t.slice(0, k))); p.firstChild.textContent = t.slice(k + 1); }
      }
      if (p.firstChild && p.firstChild.nodeName === 'BR') p.removeChild(p.firstChild);
      title = parts.map((n) => n.textContent).join('').trim();
    } else if (p.firstChild && p.firstChild.nodeName === 'BR') p.removeChild(p.firstChild);
    if (!title) title = type.charAt(0).toUpperCase() + type.slice(1);
    if (!p.textContent.trim() && !p.querySelector('img,code,a')) p.remove();
    const box = document.createElement(fold ? 'details' : 'div');
    if (fold === '+') box.setAttribute('open', '');
    box.className = `callout c-${cls}`;
    const head = document.createElement(fold ? 'summary' : 'div');
    head.className = 'callout-title';
    head.innerHTML = `<svg viewBox="0 0 24 24">${CALLOUT_ICON[cls] || CALLOUT_ICON.note}</svg><span></span>`;
    head.lastChild.textContent = title;
    const content = document.createElement('div');
    content.className = 'callout-content';
    while (bq.firstChild) content.appendChild(bq.firstChild);
    box.append(head, content);
    bq.replaceWith(box);
  });
  // front matter
  if (out.frontMatter != null && S.frontMatter) {
    const fm = document.createElement('div');
    fm.className = 'frontmatter';
    const meta = out.meta;
    if (meta && typeof meta === 'object' && !Array.isArray(meta) && !meta.__raw) {
      for (const [k, v] of Object.entries(meta)) {
        const row = document.createElement('div'); row.className = 'fm-row';
        const kk = document.createElement('div'); kk.className = 'fm-k'; kk.textContent = k;
        const vv = document.createElement('div'); vv.className = 'fm-v';
        if (Array.isArray(v)) v.forEach((x) => { const t = document.createElement('span'); t.className = 'tag'; t.textContent = typeof x === 'object' ? JSON.stringify(x) : String(x); vv.appendChild(t); });
        else if (v instanceof Date) vv.textContent = v.toISOString().slice(0, 10);
        else if (v && typeof v === 'object') vv.textContent = JSON.stringify(v);
        else vv.textContent = v == null ? '' : String(v);
        row.append(kk, vv); fm.appendChild(row);
      }
    } else {
      const pre = document.createElement('pre'); pre.textContent = out.frontMatter; fm.appendChild(pre);
    }
    if (fm.childNodes.length) root.insertBefore(fm, root.firstChild);
  }
  // external links hint
  root.querySelectorAll('a[href]').forEach((a) => { const h = a.getAttribute('href'); if (isExternal(h)) a.title = a.title || h; });
  // [TOC]
  const tocs = root.querySelectorAll('nav[data-toc]');
  if (tocs.length) {
    const hs = Array.from(root.querySelectorAll('h1,h2,h3,h4,h5,h6'));
    const make = () => {
      const top = document.createElement('ul'); const stack = [{ lvl: 0, ul: top }];
      for (const h of hs) {
        const lvl = +h.tagName[1];
        while (stack.length > 1 && stack[stack.length - 1].lvl >= lvl) stack.pop();
        let parent = stack[stack.length - 1];
        const li = document.createElement('li');
        const a = document.createElement('a'); a.href = '#' + h.id; a.textContent = h.textContent; li.appendChild(a);
        parent.ul.appendChild(li);
        const sub = document.createElement('ul'); li.appendChild(sub);
        stack.push({ lvl, ul: sub });
      }
      top.querySelectorAll('ul:empty').forEach((u) => u.remove());
      return top;
    };
    tocs.forEach((n) => n.appendChild(make()));
  }
}

function wireBrokenImages(doc) {
  doc.querySelectorAll('img').forEach((img) => {
    img.addEventListener('error', async () => {
      const name = img.dataset.wikiFallback;
      if (name && !img.dataset.tried) {
        img.dataset.tried = '1';
        const found = await Bridge.call('findFile', { root: state.root, name, near: dirname(state.current.path) });
        if (found) { img.src = fileURL(found); return; }
      }
      img.classList.add('broken');
    }, { once: false });
  });
}

function collectOutline(doc) {
  const hs = Array.from(doc.querySelectorAll('h1,h2,h3,h4,h5,h6')).filter((h) => !h.closest('.callout, blockquote, details'));
  state.headings = hs;
  state.outline = hs.map((h) => ({ level: +h.tagName[1], text: h.textContent.trim(), id: h.id }));
}

// ---------- Mermaid ----------
let mermaidReady = null; let mermaidSeq = 0;
function ensureMermaid() {
  if (!mermaidReady) mermaidReady = loadScript('vendor/mermaid.min.js');
  return mermaidReady;
}
async function renderMermaid(root) {
  const blocks = Array.from(root.querySelectorAll('.mermaid-block'));
  if (!blocks.length) return;
  try { await ensureMermaid(); } catch (e) { return; }
  const dark = effectiveTheme() === 'dark';
  window.mermaid.initialize({ startOnLoad: false, theme: dark ? 'dark' : 'neutral', securityLevel: 'strict', fontFamily: getComputedStyle(document.documentElement).getPropertyValue('--font-ui') });
  for (const b of blocks) {
    if (!b.dataset.code) { const pre = b.querySelector('.mermaid-loading'); b.dataset.code = pre ? pre.textContent : (b.getAttribute('data-src') || ''); }
    const src = b.dataset.code;
    try {
      const { svg } = await window.mermaid.render('mmd' + (++mermaidSeq), src);
      b.innerHTML = svg;
    } catch (e) {
      b.innerHTML = `<div class="mermaid-error">Mermaid 语法错误：${esc(e && e.message ? e.message : String(e))}</div>`;
      $$('#dmmd' + mermaidSeq).forEach((n) => n.remove());
    }
  }
}
function rerenderMermaid() {
  if (state.current && state.current.kind === 'md' && state.mode === 'render' && window.mermaid) renderMermaid($('#doc'));
}

// ---------- HTML (iframe) ----------
let frame = null;
function renderHTML(c, keepScroll) {
  const wrap = $('#html-wrap');
  const src = fileURL(c.path) + '?mdr=1&t=' + (c.mtime || Date.now());
  if (frame && frame.isConnected && frame.dataset.path === c.path && frame.dataset.src === src) return;
  frame = document.createElement('iframe');
  frame.dataset.path = c.path; frame.dataset.src = src;
  frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-popups allow-forms allow-modals allow-downloads');
  frame.setAttribute('allow', 'fullscreen; clipboard-read; clipboard-write');
  if (window.LumarkMock) frame.srcdoc = window.LumarkMock.htmlDoc(c);
  else frame.src = src;
  wrap.replaceChildren(frame);
  if (c.size > BIG) {
    const pill = document.createElement('div');
    pill.className = 'load-pill';
    pill.innerHTML = `<i></i>正在载入大文件（${mb(c.size)}）…`;
    frame.addEventListener('load', () => pill.remove());
    wrap.append(pill);
  }
}
// The document's own process died (Windows keeps it apart from the app's).
function documentCrashed() {
  if (!frame || !frame.isConnected) return;
  const box = document.createElement('div');
  box.className = 'doc-crash';
  box.innerHTML = '<p>这个网页占用的内存过多，已停止运行</p><button class="s-btn">重新载入</button>';
  box.querySelector('button').addEventListener('click', () => { frame = null; renderCurrent(); });
  $('#html-wrap').replaceChildren(box);
}
window.addEventListener('message', (ev) => {
  if (!frame || ev.source !== frame.contentWindow) return;
  const d = ev.data || {};
  if (d.__lumark === 'outline') { state.outline = (d.items || []).slice(0, 500); state.activeHeading = -1; refreshOutlineDOM(); }
  else if (d.__lumark === 'active') setActiveHeading(d.index);
  else if (d.__lumark === 'key' && d.key === 'Escape') onEscape();
  else if (d.__lumark === 'menu') onMenu(d.action);
  else if (d.__lumark === 'external' && typeof d.url === 'string' && isExternal(d.url)) Bridge.call('openExternal', { url: d.url });
  else if (d.__lumark === 'shortcut' && IS_WIN) { const a = winShortcut(d); if (a) onMenu(a); }
});

// ---------- Scrolling / outline sync ----------
function scrollToHeading(i) {
  const c = state.current;
  if (!c) return;
  if (c.kind === 'html' && state.mode === 'render') { frame && frame.contentWindow.postMessage({ __lumark: 'scrollTo', index: i }, '*'); return; }
  const vp = $('#viewport');
  if (state.mode === 'source' || c.kind === 'text') {
    const line = (state.sourceHeadLines || [])[i];
    const el = line != null ? state.sourceRows[line] : null;
    if (!el) return;
    const top = () => el.getBoundingClientRect().top - vp.getBoundingClientRect().top + vp.scrollTop - 12;
    if (!el.closest('.sb')) { vp.scrollTo({ top: top(), behavior: 'smooth' }); return; }
    // Heights above are estimates until laid out: jump, then correct once the target is in view.
    const go = (n) => { vp.scrollTop = top(); if (n) requestAnimationFrame(() => go(n - 1)); };
    go(3);
    return;
  }
  const h = state.headings && state.headings[i];
  if (h) vp.scrollTo({ top: h.getBoundingClientRect().top - vp.getBoundingClientRect().top + vp.scrollTop - 12, behavior: 'smooth' });
  setActiveHeading(i);
}
function scrollToHash(hash) {
  let id = hash.replace(/^#/, '');
  try { id = decodeURIComponent(id); } catch (e) { /* keep */ }
  const doc = $('#doc');
  let el = document.getElementById(id) || document.getElementById(LumarkMD.slugify(id)) || doc.querySelector(`[name="${CSS.escape(id)}"]`);
  if (!el) return false;
  const vp = $('#viewport');
  vp.scrollTo({ top: el.getBoundingClientRect().top - vp.getBoundingClientRect().top + vp.scrollTop - 12, behavior: 'smooth' });
  return true;
}
// Last index in 0…n-1 for which ok(i) holds, given that it holds up to some point only; -1 if none.
function lastWhere(n, ok) {
  let lo = -1, hi = n;
  while (hi - lo > 1) { const mid = (lo + hi) >> 1; if (ok(mid)) lo = mid; else hi = mid; }
  return lo;
}
let spyRaf = 0;
function updateActiveHeading() {
  const c = state.current;
  if (!c || c.kind === 'html' && state.mode === 'render') return;
  const vp = $('#viewport');
  let idx = -1;
  if (state.mode === 'render' && c.kind === 'md' && state.headings) {
    const top = vp.getBoundingClientRect().top + 40;
    idx = lastWhere(state.headings.length, (i) => state.headings[i].getBoundingClientRect().top <= top);
    if (vp.scrollTop + vp.clientHeight >= vp.scrollHeight - 2 && state.headings.length) {
      // at bottom: pick last heading that is visible
      for (let i = state.headings.length - 1; i >= 0; i--) { if (state.headings[i].getBoundingClientRect().top < vp.getBoundingClientRect().bottom) { idx = Math.max(idx, i); break; } }
    }
  } else if (state.sourceHeadLines) {
    const rows = state.sourceRows || [], lines = state.sourceHeadLines, top = vp.getBoundingClientRect().top + 40;
    idx = lastWhere(lines.length, (i) => { const r = rows[lines[i]]; return !!r && r.getBoundingClientRect().top <= top; });
  }
  setActiveHeading(idx);
}
$('#viewport').addEventListener('scroll', () => {
  cancelAnimationFrame(spyRaf);
  spyRaf = requestAnimationFrame(updateActiveHeading);
}, { passive: true });

// ---------- Link handling ----------
$('#doc').addEventListener('click', async (ev) => {
  if (ev.target.closest('input[type=checkbox]')) { ev.preventDefault(); return; }
  const a = ev.target.closest('a');
  if (!a) return;
  const href = a.getAttribute('href') || '';
  ev.preventDefault();
  if (a.classList.contains('wikilink')) {
    const raw = a.getAttribute('data-wiki') || '';
    const [target, hash] = raw.split('#');
    if (!target) { if (hash) scrollToHash(LumarkMD.slugify(hash)); return; }
    const name = /\.[a-z0-9]+$/i.test(target) ? target : target + '.md';
    const found = await Bridge.call('findFile', { root: state.root || dirname(state.current.path), name, near: dirname(state.current.path) });
    if (found) openFile(found, { hash: hash ? LumarkMD.slugify(hash) : '' }); else toast('找不到笔记：' + target);
    return;
  }
  if (!href) return;
  if (href.startsWith('#')) { scrollToHash(href); return; }
  if (href.startsWith(FILE_BASE + '/')) { openLocal(decodeURIComponent(href.slice(FILE_BASE.length).split(/[?#]/)[0])); return; }
  if (isExternal(href)) { Bridge.call('openExternal', { url: href }); return; }
  if (/^[a-z][a-z0-9+.-]*:/i.test(href) && !href.startsWith('file:')) { Bridge.call('openExternal', { url: href }); return; }
  const [p, h] = href.split('#');
  openLocal(resolvePath(dirname(state.current.path), p), h ? '#' + h : '');
});
async function openLocal(path, hash = '') {
  const st = await Bridge.call('stat', { path });
  if (!st || !st.exists) { toast('文件不存在：' + basename(path)); return; }
  if (st.dir) { openPath(st.path); return; }
  if (isDoc(st.path)) { if (!state.root || !st.path.startsWith(state.root + '/')) await setRoot(dirname(st.path)); openFile(st.path, { hash }); }
  else Bridge.call('openWithSystem', { path: st.path });
}

// ---------- Buttons ----------
function toggleTheme() {
  S.theme = effectiveTheme() === 'dark' ? 'light' : 'dark';
  applyAppearance(); saveSettings(); rerenderMermaid();
  if (!$('#settings').hidden) renderSettings();
}
function toggleSource() {
  if (!state.current) return;
  rememberScroll();
  state.mode = state.mode === 'source' ? 'render' : 'source';
  const tab = state.tabs.find((t) => t.path === state.current.path);
  if (tab) tab.mode = state.mode;
  saveSession();
  renderCurrent({ keepScroll: 'ratio' });
}
function toggleFullscreen() {
  if (native) Bridge.call('toggleFullScreen');
  else setImmersive(!state.immersive);
}
function setImmersive(on) {
  state.immersive = !!on;
  document.body.classList.toggle('immersive', state.immersive);
}
function onEscape() {
  if (!$('#settings').hidden) { closeSettings(); return; }
  if (state.immersive) { if (native) Bridge.call('exitFullScreen'); else setImmersive(false); }
}
$('#btn-theme').addEventListener('click', toggleTheme);
$('#btn-full').addEventListener('click', toggleFullscreen);
$('#btn-source').addEventListener('click', toggleSource);
$('#btn-settings').addEventListener('click', () => ($('#settings').hidden ? openSettings() : closeSettings()));

// Windows has no menu bar: the page owns every shortcut (the macOS menu's ⌘ keys become Ctrl).
// Also used for keys pressed inside HTML documents (forwarded by frame-helper.js).
function winShortcut(e) {
  const c = e.code || '';
  if (!e.ctrlKey && !e.altKey && !e.metaKey) {
    if (c === 'F11') return 'fullscreen';
    if (c === 'F5') return 'reload';
    return null;
  }
  if (!e.ctrlKey || e.metaKey) return null;
  if (e.altKey) return c === 'KeyO' && !e.shiftKey ? 'openFolder' : null;
  if (/^Digit[1-9]$/.test(c) || /^Numpad[1-9]$/.test(c)) return 'tab' + c.slice(-1);
  switch (c) {
    case 'KeyO': return e.shiftKey ? 'toggleOutline' : 'open';
    case 'KeyR': return 'reload';
    case 'KeyP': return 'print';
    case 'KeyW': return e.shiftKey ? 'closeWindow' : 'closeTab';
    case 'KeyL': return e.shiftKey ? 'toggleTheme' : null;
    case 'Backslash': return 'toggleSidebar';
    case 'Slash': return 'toggleSource';
    case 'Comma': return 'settings';
    case 'Equal': case 'NumpadAdd': return 'zoomIn';
    case 'Minus': case 'NumpadSubtract': return 'zoomOut';
    case 'Digit0': case 'Numpad0': return 'zoomReset';
    case 'BracketRight': case 'PageDown': return e.shiftKey || c === 'PageDown' ? 'nextTab' : null;
    case 'BracketLeft': case 'PageUp': return e.shiftKey || c === 'PageUp' ? 'prevTab' : null;
  }
  return null;
}

document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') { onEscape(); return; }
  if (e.ctrlKey && e.key === 'Tab') { e.preventDefault(); cycleTab(e.shiftKey ? -1 : 1); return; }
  if (IS_WIN) {
    const a = winShortcut(e);
    if (a) { e.preventDefault(); onMenu(a); }
    return;
  }
  if (!native && (e.metaKey || e.ctrlKey)) {
    if (e.key === '/') { e.preventDefault(); toggleSource(); }
    else if (e.key === ',') { e.preventDefault(); openSettings(); }
  }
});

// window dragging on empty chrome areas
document.addEventListener('mousedown', (e) => {
  if (e.button !== 0) return;
  const d = e.target.closest('.drag');
  if (!d || e.target.closest('button, input, select, a, .row, .tab')) return;
  if (e.detail === 2) { Bridge.call('zoomWindow'); return; }
  Bridge.call('dragWindow');
});

// sidebar resize
$('#resizer').addEventListener('mousedown', (e) => {
  e.preventDefault();
  const start = e.clientX, w0 = S.sidebarWidth;
  document.body.classList.add('resizing');
  const move = (ev) => { S.sidebarWidth = Math.max(180, Math.min(520, w0 + ev.clientX - start)); document.documentElement.style.setProperty('--sbw', S.sidebarWidth + 'px'); };
  const up = () => { document.body.classList.remove('resizing'); removeEventListener('mousemove', move); removeEventListener('mouseup', up); saveSettings(); };
  addEventListener('mousemove', move); addEventListener('mouseup', up);
});
$('#resizer').addEventListener('dblclick', () => { S.sidebarWidth = 260; applyAppearance(); saveSettings(); });

// ---------- Settings UI ----------
const SETTINGS_SCHEMA = [
  ['外观', [
    { k: 'theme', label: '主题', type: 'seg', opts: [['system', '跟随系统'], ['light', '明亮'], ['dark', '暗夜']] },
    { k: 'font', label: '正文字体', type: 'seg', opts: [['sans', '无衬线'], ['serif', '衬线'], ['custom', '自定义']] },
    { k: 'customFont', label: '自定义字体', hint: '填写字体名称，如 "LXGW WenKai"', type: 'text', when: () => S.font === 'custom', ph: '字体名称' },
    { k: 'fontSize', label: '字号', type: 'range', min: 12, max: 24, step: 1, fmt: (v) => v + ' px' },
    { k: 'lineHeight', label: '行高', type: 'range', min: 1.3, max: 2.2, step: 0.05, fmt: (v) => (+v).toFixed(2) },
    { k: 'contentWidth', label: '内容宽度', type: 'range', min: 560, max: 1400, step: 20, fmt: (v) => (v >= 1400 ? '全宽' : v + ' px') },
    { k: 'appIcon', label: '应用图标', hint: IS_WIN ? '用于窗口、任务栏和快捷方式' : '用于程序坞和访达', type: 'icon', opts: [['light', '白天'], ['dark', '暗夜']] },
  ]],
  ['代码', [
    { k: 'codeTheme', label: '代码高亮主题', hint: '明亮 / 暗夜会自动使用对应配色', type: 'select', opts: Object.entries(CODE_THEMES).map(([k, v]) => [k, v[0]]) },
    { k: 'codeFont', label: '代码字体', type: 'text', ph: 'SF Mono（默认）' },
    { k: 'codeLineNumbers', label: '显示代码块行号', type: 'switch' },
    { k: 'codeWrap', label: '代码块自动换行', type: 'switch' },
  ]],
  ['Markdown', [
    { k: 'math', label: '数学公式', hint: '$行内$、$$块级$$ 与 ```math', type: 'switch' },
    { k: 'mermaid', label: 'Mermaid 图表', type: 'switch' },
    { k: 'breaks', label: '单个换行视为换行', hint: '关闭时遵循 CommonMark（同 Typora 默认）', type: 'switch' },
    { k: 'linkify', label: '自动识别网址', type: 'switch' },
    { k: 'typographer', label: '智能标点', hint: '引号、破折号、省略号', type: 'switch' },
    { k: 'wikiLinks', label: 'Obsidian 双链 [[ ]]', type: 'switch' },
    { k: 'frontMatter', label: '显示 YAML Front Matter', type: 'switch' },
  ]],
  ['文件', [
    { label: '默认打开方式', type: 'default' },
    { k: 'openOnLaunch', label: '启动时', type: 'select', opts: [['last', '恢复上次打开的文件'], ['default', '打开默认文件夹'], ['none', '空白窗口']] },
    { k: 'defaultFolder', label: '默认文件夹', type: 'folder' },
    { k: 'fileFilter', label: '侧栏显示', type: 'seg', opts: [['docs', '仅 MD / HTML'], ['all', '全部文件']] },
    { k: 'sortBy', label: '排序方式', type: 'seg', opts: [['name', '名称'], ['mtime', '修改时间']] },
    { k: 'showHidden', label: '显示隐藏文件', type: 'switch' },
    { k: 'autoReload', label: '文件被修改时自动刷新', type: 'switch' },
  ]],
];

function openSettings() { renderSettings(); $('#settings').hidden = false; refreshDefaults(); }

// Default app for .md / .html: { md, html, mdApp, htmlApp } from the shell, null while unknown.
let defaultApps = null, defaultBusy = false;
function defaultRow() {
  const d = defaultApps;
  const all = d && d.md && d.html;
  const one = (name, ok, app) => `${name}：${ok ? 'Lumark' : esc(app || '未设置')}`;
  const info = d ? one('Markdown', d.md, d.mdApp) + ' · ' + one('HTML', d.html, d.htmlApp) : '双击 .md / .html 文件时用 Lumark 打开';
  const btn = all ? '<span class="s-done">✓ 已设为默认</span>'
    : `<button class="s-btn" data-default="1" ${defaultBusy ? 'disabled' : ''}>${defaultBusy ? '等待确认…' : '设为默认'}</button>`;
  return `<div class="s-row" id="s-default"><div class="s-label">默认打开方式<small>${info}</small></div><div class="s-ctl">${btn}</div></div>`;
}
function drawDefaultRow() { const el = $('#s-default'); if (el) el.outerHTML = defaultRow(); }
async function refreshDefaults() {
  if (defaultBusy) return;
  const d = await Bridge.call('defaultApps');
  if (d && !defaultBusy) { defaultApps = d; drawDefaultRow(); }
}
async function claimDefaults() {
  defaultBusy = true; drawDefaultRow();
  const d = await Bridge.call('setDefaultApps');
  defaultBusy = false;
  if (d) defaultApps = d;
  drawDefaultRow();
  if (!d) toast('设置失败，请重试');
  else if (d.error) toast(d.error);
  else if (d.md && d.html) toast('已将 Lumark 设为默认打开方式');
  else if (d.needsSettings) toast('请在打开的系统设置中，为剩下的文件类型选择 Lumark');
  else toast('还有文件类型未更改，可再点一次“设为默认”');
}
// Coming back from the system's settings: show the new state.
addEventListener('focus', () => { if (!$('#settings').hidden) refreshDefaults(); });
function closeSettings() { $('#settings').hidden = true; }
$('#settings').addEventListener('mousedown', (e) => { if (e.target.id === 'settings') closeSettings(); });

function renderSettings() {
  const body = $('#settings-body');
  const st = body.scrollTop;
  let h = '';
  for (const [title, items] of SETTINGS_SCHEMA) {
    h += `<div class="s-sec"><div class="s-sec-title">${title}</div><div class="s-group">`;
    for (const it of items) {
      if (it.when && !it.when()) continue;
      if (it.type === 'default') { h += defaultRow(); continue; }
      const v = S[it.k];
      let ctl = '';
      if (it.type === 'seg') ctl = `<div class="seg">${it.opts.map(([val, l]) => `<button data-k="${it.k}" data-v="${val}" class="${String(v) === val ? 'on' : ''}">${l}</button>`).join('')}</div>`;
      else if (it.type === 'icon') ctl = it.opts.map(([val, l]) => `<button class="icon-opt ${v === val ? 'on' : ''}" data-k="${it.k}" data-v="${val}" aria-pressed="${v === val}"><img src="icons/icon-${val}.png" alt="">${l}</button>`).join('');
      else if (it.type === 'switch') ctl = `<button class="switch ${v ? 'on' : ''}" data-k="${it.k}" data-switch="1" aria-pressed="${!!v}"></button>`;
      else if (it.type === 'range') ctl = `<input type="range" data-k="${it.k}" min="${it.min}" max="${it.max}" step="${it.step}" value="${v}"><span class="s-val">${it.fmt(v)}</span>`;
      else if (it.type === 'select') ctl = `<select data-k="${it.k}">${it.opts.map(([val, l]) => `<option value="${val}" ${v === val ? 'selected' : ''}>${l}</option>`).join('')}</select>`;
      else if (it.type === 'text') ctl = `<input class="s-input" data-k="${it.k}" value="${esc(v)}" placeholder="${esc(it.ph || '')}" spellcheck="false">`;
      else if (it.type === 'folder') ctl = `<span class="s-path" title="${esc(v)}">${v ? esc(v) : '未设置'}</span><button class="s-btn" data-pick="${it.k}">选择…</button>${v ? `<button class="s-btn link" data-clear="${it.k}">清除</button>` : ''}`;
      h += `<div class="s-row"><div class="s-label">${it.label}${it.hint ? `<small>${it.hint}</small>` : ''}</div><div class="s-ctl">${ctl}</div></div>`;
    }
    h += '</div></div>';
  }
  h += `<div class="s-foot"><span>Lumark ${window.LUMARK_VERSION || '0.0.5'} · 轻量 Markdown / HTML 阅读器</span><button class="s-btn link" data-reset="1">恢复默认设置</button></div>`;
  body.innerHTML = h;
  body.scrollTop = st;
}
async function applyAppIcon() {
  const ok = await Bridge.call('setAppIcon', { style: S.appIcon });
  if (ok === false) toast('图标已更换，但无法保存到应用本身，退出后可能恢复');
}
function setSetting(k, v) {
  if (typeof DEFAULTS[k] === 'number') v = +v;
  S[k] = v;
  saveSettings();
  applyAppearance();
  const relayoutKeys = ['fileFilter', 'sortBy', 'showHidden'];
  if (relayoutKeys.includes(k)) { if (k === 'showHidden') { state.children.clear(); reloadTree(); } else renderTree(); }
  const rerenderKeys = ['math', 'mermaid', 'breaks', 'linkify', 'typographer', 'wikiLinks', 'frontMatter', 'codeLineNumbers'];
  if (rerenderKeys.includes(k)) renderCurrent({ keepScroll: 'ratio' });
  if (k === 'theme' || k === 'codeTheme') rerenderMermaid();
  if (k === 'appIcon') applyAppIcon();
  if (k === 'autoReload' && state.current) Bridge.call(v ? 'watch' : 'unwatch', { path: state.current.path });
}
$('#settings-body').addEventListener('click', async (e) => {
  const b = e.target.closest('button');
  if (!b) return;
  if (b.dataset.default) claimDefaults();
  else if (b.dataset.switch) { setSetting(b.dataset.k, !S[b.dataset.k]); renderSettings(); }
  else if (b.dataset.v !== undefined && b.dataset.k) { setSetting(b.dataset.k, b.dataset.v); renderSettings(); }
  else if (b.dataset.pick) {
    const p = await Bridge.call('pickFolder');
    if (p) { setSetting(b.dataset.pick, p); renderSettings(); }
  } else if (b.dataset.clear) { setSetting(b.dataset.clear, ''); renderSettings(); }
  else if (b.dataset.reset) {
    const keepW = S.sidebarWidth, oldIcon = S.appIcon;
    S = Object.assign({}, DEFAULTS, { sidebarWidth: keepW });
    saveSettings(); applyAppearance(); renderTree(); renderCurrent({ keepScroll: 'ratio' }); renderSettings();
    if (S.appIcon !== oldIcon) applyAppIcon();
    toast('已恢复默认设置');
  }
});
$('#settings-body').addEventListener('input', (e) => {
  const el = e.target;
  if (!el.dataset.k) return;
  if (el.type === 'range') {
    el.nextElementSibling.textContent = SETTINGS_SCHEMA.flatMap((s) => s[1]).find((i) => i.k === el.dataset.k).fmt(+el.value);
    S[el.dataset.k] = +el.value; applyAppearance(); saveSettings();
  } else if (el.classList.contains('s-input')) { S[el.dataset.k] = el.value; applyAppearance(); saveSettings(); }
});
$('#settings-body').addEventListener('change', (e) => {
  const el = e.target;
  if (el.tagName === 'SELECT') { setSetting(el.dataset.k, el.value); if (el.dataset.k === 'codeTheme') renderCurrent({ keepScroll: true }); }
});

// ---------- Native → JS ----------
async function reloadTree() {
  if (!state.root) return;
  const dirs = [state.root, ...Array.from(state.expanded)];
  for (const d of dirs) await loadDir(d, true);
  renderTree();
}
async function onMenu(action) {
  switch (action) {
    case 'open': { const p = await Bridge.call('pickOpen'); if (p) openPath(p); break; }
    case 'openFolder': { const p = await Bridge.call('pickFolder'); if (p) openPath(p); break; }
    case 'print': window.print(); break;
    case 'closeWindow': Bridge.call('closeWindow'); break;
    case 'reload': if (state.current) openFile(state.current.path, { keepScroll: true }); reloadTree(); break;
    case 'toggleSource': toggleSource(); break;
    case 'toggleTheme': toggleTheme(); break;
    case 'toggleSidebar': document.body.classList.toggle('no-sidebar'); break;
    case 'toggleOutline': state.outlineOpen = !state.outlineOpen; refreshOutlineDOM(); break;
    case 'settings': $('#settings').hidden ? openSettings() : closeSettings(); break;
    case 'fullscreen': toggleFullscreen(); break;
    case 'zoomIn': setSetting('fontSize', Math.min(24, S.fontSize + 1)); toast('字号 ' + S.fontSize + 'px'); break;
    case 'zoomOut': setSetting('fontSize', Math.max(12, S.fontSize - 1)); toast('字号 ' + S.fontSize + 'px'); break;
    case 'zoomReset': setSetting('fontSize', DEFAULTS.fontSize); toast('字号 ' + S.fontSize + 'px'); break;
    case 'escape': onEscape(); break;
    case 'closeTab': {
      if (!$('#settings').hidden) { closeSettings(); break; }
      const i = state.current ? state.tabs.findIndex((t) => t.path === state.current.path) : -1;
      if (i >= 0) closeTab(i); else Bridge.call('closeWindow');
      break;
    }
    case 'nextTab': cycleTab(1); break;
    case 'prevTab': cycleTab(-1); break;
    default:
      if (/^tab[1-9]$/.test(action)) { const n = +action.slice(3); activateTab(n === 9 ? state.tabs.length - 1 : n - 1); }
      break;
  }
}
let changeTimer;
window.Lumark = {
  onOpenPath(path) { openPath(path); },
  onMenu,
  onDocumentCrashed: documentCrashed,
  onFullScreen(on) { setImmersive(on); },
  onFileChanged(path) {
    if (!S.autoReload || !state.current || state.current.path !== path) return;
    clearTimeout(changeTimer);
    changeTimer = setTimeout(() => openFile(path, { keepScroll: true }), 120);
  },
  onTreeChanged() { clearTimeout(this._tt); this._tt = setTimeout(reloadTree, 250); },
  onAppearance(dark) { if (S.theme === 'system') { state.sysDark = !!dark; applyAppearance(); rerenderMermaid(); } },
};

// ---------- Windows shell ----------
// Shortcut labels are written the macOS way (⌘O); on Windows show Ctrl+O etc.
const K = (s) => (IS_WIN ? String(s).replace(/⌃⌘F/g, 'F11').replace(/⇧⌘/g, 'Ctrl+Shift+').replace(/⌘/g, 'Ctrl+').replace(/⌥/g, 'Alt+').replace(/访达/g, '资源管理器') : s);
function setupWindows() {
  document.documentElement.classList.add('win');
  $$('[title]').forEach((el) => { el.title = K(el.title); });
  const sub = $('.empty-sub');
  if (sub) sub.innerHTML = '按 <kbd>Ctrl</kbd> <kbd>O</kbd> 打开文件，<kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>O</kbd> 打开文件夹，或直接把它们拖进窗口';
  // Host → page events (file changes, files opened from Explorer, full screen, theme).
  const es = new EventSource('events');
  es.onmessage = (ev) => {
    try { const m = JSON.parse(ev.data); if (window.Lumark[m.fn]) window.Lumark[m.fn](...(m.args || [])); } catch (e) { console.error(e); }
  };
  // Drag & drop from Explorer: the page only sees File objects; WebView2 hands their real paths to the shell.
  const wv = window.chrome && window.chrome.webview;
  addEventListener('dragover', (e) => { if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) { e.preventDefault(); e.dataTransfer.dropEffect = 'copy'; } });
  addEventListener('drop', (e) => {
    if (!e.dataTransfer || !e.dataTransfer.files.length) return;
    e.preventDefault();
    if (wv && wv.postMessageWithAdditionalObjects) wv.postMessageWithAdditionalObjects('lumark-drop', e.dataTransfer.files);
  });
}

// ---------- Boot ----------
async function boot() {
  if (!native && !window.LumarkMock) { try { await loadScript('mock.js'); } catch (e) { /* none */ } }
  if (HOST) {
    if (IS_WIN) setupWindows();
    else { const es = new EventSource('events'); es.onmessage = (ev) => { try { const m = JSON.parse(ev.data); if (window.Lumark[m.fn]) window.Lumark[m.fn](...(m.args || [])); } catch (e) { /* ignore */ } }; }
  }
  const st = (await Bridge.call('getState')) || {};
  if (st.fileBase) FILE_BASE = st.fileBase;
  if (st.homeBase) HOME_BASE = st.homeBase;
  try { if (st.settings) S = Object.assign({}, DEFAULTS, JSON.parse(st.settings)); } catch (e) { /* defaults */ }
  try { if (st.session) session = Object.assign(session, JSON.parse(st.session)); } catch (e) { /* none */ }
  if (typeof st.systemDark === 'boolean') state.sysDark = st.systemDark;
  window.LUMARK_VERSION = st.version || '0.0.5';
  applyAppearance();
  document.body.classList.add('no-doc');
  renderTree();
  if (st.pending && st.pending.length) { await openPath(st.pending[st.pending.length - 1]); }
  else if (S.openOnLaunch === 'last' && session.root) {
    const last = Object.assign({}, session);
    state.expanded = new Set(last.expanded || []);
    const ok = await Bridge.call('stat', { path: last.root });
    if (ok && ok.exists) {
      await setRoot(last.root, { keepExpanded: true });
      for (const t of (last.tabs || [])) {
        const f = t && t.path ? await Bridge.call('stat', { path: t.path }) : null;
        if (f && f.exists && !f.dir && !state.tabs.some((x) => x.path === t.path)) state.tabs.push({ path: t.path, mode: t.mode === 'source' ? 'source' : 'render' });
      }
      if (st.recovered) { showEmpty(); saveSession(); toast('内存不足，页面已重新载入' + (last.file ? '；“' + basename(last.file) + '”没有自动打开' : ''), 6000); }
      else if (last.file) { const f = await Bridge.call('stat', { path: last.file }); if (f && f.exists) await openFile(last.file); else if (state.tabs.length) await openFile(state.tabs[0].path); else showEmpty(); }
      else showEmpty();
    } else if (S.defaultFolder) await openPath(S.defaultFolder);
    else showEmpty();
  } else if (S.openOnLaunch !== 'none' && S.defaultFolder) await openPath(S.defaultFolder);
  else showEmpty();
  Bridge.call('ready');
}
boot();
})();
