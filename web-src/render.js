// Lumark markdown engine: markdown-it + plugins, bundled into web/md.js
import MarkdownIt from 'markdown-it';
import footnote from 'markdown-it-footnote';
import taskLists from 'markdown-it-task-lists';
import frontMatter from 'markdown-it-front-matter';
import sub from 'markdown-it-sub';
import sup from 'markdown-it-sup';
import mark from 'markdown-it-mark';
import ins from 'markdown-it-ins';
import abbr from 'markdown-it-abbr';
import deflist from 'markdown-it-deflist';
import { full as emoji } from 'markdown-it-emoji';
import mdKatex from '@vscode/markdown-it-katex';
import katex from 'katex';
import hljs from 'highlight.js/lib/common';
import DOMPurify from 'dompurify';
import * as yaml from 'js-yaml';

const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

export function slugify(s) {
  return String(s).trim().toLowerCase()
    .replace(/[\s]+/g, '-')
    .replace(/[^\p{L}\p{N}\-_]/gu, '') || 'section';
}

const LANG_ALIAS = { sh: 'bash', zsh: 'bash', shell: 'bash', console: 'bash', yml: 'yaml', js: 'javascript', ts: 'typescript', py: 'python', rb: 'ruby', html: 'xml', vue: 'xml', svg: 'xml', 'c++': 'cpp', 'objective-c': 'objectivec', objc: 'objectivec', md: 'markdown', kt: 'kotlin', rs: 'rust', golang: 'go', jsonc: 'json', 'c#': 'csharp', cs: 'csharp', ps1: 'powershell', dockerfile: 'dockerfile' };

export function highlight(code, lang) {
  lang = (lang || '').toLowerCase();
  lang = LANG_ALIAS[lang] || lang;
  try {
    if (lang && hljs.getLanguage(lang)) return hljs.highlight(code, { language: lang, ignoreIllegals: true }).value;
    if (!lang && code.length < 20000) return esc(code); // no guessing: Typora/Obsidian don't auto-detect either
  } catch (e) { /* fall through */ }
  return esc(code);
}

// [[wikilink]] / [[target|alias]] / ![[embed]]
function wikiLinks(md) {
  md.inline.ruler.before('link', 'wikilink', (state, silent) => {
    const src = state.src, pos = state.pos;
    let embed = false, start = pos;
    if (src.charCodeAt(pos) === 0x21 /* ! */ && src.startsWith('[[', pos + 1)) { embed = true; start = pos + 1; }
    else if (!src.startsWith('[[', pos)) return false;
    const end = src.indexOf(']]', start + 2);
    if (end < 0) return false;
    const inner = src.slice(start + 2, end);
    if (!inner || inner.includes('\n') || inner.includes('[[')) return false;
    if (!silent) {
      const [target, alias] = inner.split('|');
      const t = state.push(embed ? 'wiki_embed' : 'wikilink', '', 0);
      t.meta = { target: target.trim(), alias: (alias || '').trim() };
    }
    state.pos = end + 2;
    return true;
  });
  md.renderer.rules.wikilink = (tokens, idx) => {
    const { target, alias } = tokens[idx].meta;
    const label = alias || target.replace(/#.*$/, '') || target;
    return `<a class="wikilink" href="#" data-wiki="${esc(target)}">${esc(label)}</a>`;
  };
  md.renderer.rules.wiki_embed = (tokens, idx) => {
    const { target, alias } = tokens[idx].meta;
    if (/\.(png|jpe?g|gif|webp|svg|bmp|avif|heic)$/i.test(target)) {
      const w = /^\d+(x\d+)?$/.test(alias) ? ` width="${alias.split('x')[0]}"` : '';
      return `<img data-wiki-embed="${esc(target)}" alt="${esc(target)}"${w}>`;
    }
    return `<a class="wikilink embed" href="#" data-wiki="${esc(target)}">${esc(alias || target)}</a>`;
  };
}

// Heading ids for the outline and #links; repeated titles get -1, -2, … (markdown-it-anchor searches the whole
// document again for every heading, which gets very slow in files of several MB)
function headingIds(md) {
  md.core.ruler.push('heading_ids', (state) => {
    const used = new Set(), next = new Map(), t = state.tokens;
    for (let i = 0; i < t.length; i++) {
      if (t[i].type !== 'heading_open') continue;
      let id = t[i].attrGet('id');
      if (id == null) {
        const base = slugify(t[i + 1].children.filter((c) => c.type === 'text' || c.type === 'code_inline').map((c) => c.content).join(''));
        let n = next.get(base) || 1;
        id = base;
        while (used.has(id)) id = `${base}-${n++}`;
        next.set(base, n);
        t[i].attrSet('id', id);
      }
      used.add(id);
    }
  });
}

// Typora [TOC]
function tocPlaceholder(md) {
  md.core.ruler.after('inline', 'toc', (state) => {
    const t = state.tokens;
    for (let i = 0; i < t.length - 2; i++) {
      if (t[i].type === 'paragraph_open' && t[i + 1].type === 'inline' && /^\s*\[toc\]\s*$/i.test(t[i + 1].content) && t[i + 2].type === 'paragraph_close') {
        const tok = new state.Token('html_block', '', 0);
        tok.content = '<nav class="toc" data-toc="1"></nav>\n';
        t.splice(i, 3, tok);
      }
    }
  });
}

export function createRenderer(opts = {}) {
  const o = Object.assign({ breaks: false, typographer: false, linkify: true, math: true, mermaid: true, wikiLinks: true, lineNumbers: false }, opts);
  const md = new MarkdownIt({ html: true, linkify: o.linkify, typographer: o.typographer, breaks: o.breaks });
  let fm = null;
  md.use(frontMatter, (raw) => { fm = raw; });
  md.use(footnote).use(taskLists, { enabled: false, label: true }).use(sub).use(sup).use(mark).use(ins).use(abbr).use(deflist).use(emoji);
  md.use(headingIds);
  if (o.math) md.use(mdKatex.default || mdKatex, { throwOnError: false, enableFencedBlocks: true, enableBareBlocks: false, enableMathBlockInHtml: true, enableMathInlineInHtml: true, strict: 'ignore', output: 'htmlAndMathml' });
  if (o.wikiLinks) md.use(wikiLinks);
  md.use(tocPlaceholder);

  const prevFence = md.renderer.rules.fence;
  md.renderer.rules.fence = (tokens, idx, options, env, self) => {
    const t = tokens[idx];
    const info = (t.info || '').trim();
    const lang = info.split(/\s+/)[0].toLowerCase();
    const code = t.content;
    if (lang === 'mermaid' && o.mermaid) return `<div class="mermaid-block" data-src="${esc(code)}"><pre class="mermaid-loading">${esc(code)}</pre></div>\n`;
    if (lang === 'math' && o.math) {
      try { return `<div class="math-block">${katex.renderToString(code, { displayMode: true, throwOnError: false, strict: 'ignore' })}</div>\n`; } catch (e) { /* noop */ }
    }
    const body = highlight(code.replace(/\n$/, ''), lang);
    const lines = code.replace(/\n$/, '').split('\n').length;
    const gutter = o.lineNumbers ? `<div class="ln" aria-hidden="true">${Array.from({ length: lines }, (_, i) => i + 1).join('\n')}</div>` : '';
    return `<div class="code-block${o.lineNumbers ? ' has-ln' : ''}"${lang ? ` data-lang="${esc(lang)}"` : ''}>${gutter}<pre><code class="hljs${lang ? ' language-' + esc(lang) : ''}">${body}</code></pre></div>\n`;
  };

  return {
    md,
    render(src) {
      fm = null;
      src = String(src).replace(/^﻿/, '');
      const html = md.render(src, {});
      let meta = null;
      if (fm != null) {
        try { meta = yaml.load(fm); } catch (e) { meta = { __raw: fm }; }
      }
      return { html, frontMatter: fm, meta };
    },
  };
}

export function sanitize(html) {
  return DOMPurify.sanitize(html, {
    RETURN_DOM_FRAGMENT: true,
    ADD_TAGS: ['iframe', 'semantics', 'annotation', 'nav', 'details', 'summary'],
    ADD_ATTR: ['target', 'allow', 'allowfullscreen', 'frameborder', 'scrolling', 'data-src', 'data-wiki', 'data-wiki-embed', 'data-lang', 'data-toc', 'encoding', 'start', 'open', 'align'],
    ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto|tel|lumark|file|data):|[^a-z]|[a-z+.\-]+(?:[^a-z+.\-:]|$))/i,
    FORCE_BODY: true,
  });
}

export function renderKatexString(tex, display) {
  return katex.renderToString(tex, { displayMode: display, throwOnError: false });
}

export { hljs, yaml };
