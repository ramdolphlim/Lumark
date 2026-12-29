// Generates web/mock.js: an in-memory stand-in for the Swift bridge, for browser testing only.
const fs = require('fs'), path = require('path');
const root = path.resolve(__dirname, '../samples');
const files = {};
(function walk(d) { for (const n of fs.readdirSync(d)) { const p = path.join(d, n); if (fs.statSync(p).isDirectory()) walk(p); else files['/Users/lim/Docs' + p.slice(root.length)] = fs.readFileSync(p, 'utf8'); } })(root);
const helper = fs.readFileSync(path.resolve(__dirname, '../web/frame-helper.js'), 'utf8');
const src = `window.LumarkMock = (function(){
const files = ${JSON.stringify(files)};
const helper = ${JSON.stringify(helper)};
const ROOT = '/Users/lim/Docs';
let settings = null, session = null, defs = { md: false, html: false, mdApp: '文本编辑', htmlApp: 'Safari' };
function dirs(){ const s = new Set([ROOT]); Object.keys(files).forEach(f=>{ let d=f; while((d=d.slice(0,d.lastIndexOf('/'))).length>ROOT.length) s.add(d); }); return s; }
function url(p){ if (/\\.svg$/.test(p) && files[p]) return 'data:image/svg+xml;charset=utf-8,'+encodeURIComponent(files[p]); return 'about:blank'; }
return {
  fileURL: url,
  htmlDoc(c){ return c.text.replace(/src="([^"]+\\.svg)"/g,(m,s)=>'src="'+url(ROOT+'/'+s)+'"') + '<script>'+helper+'<\\/script>'; },
  call(cmd, a){
    switch(cmd){
      case 'getState': return { settings, session: JSON.stringify({root: ROOT, file: ROOT+'/功能演示.md', expanded: []}), pending: [], version: '0.0.5 (mock)' };
      case 'defaultApps': return Object.assign({}, defs);
      case 'setDefaultApps': defs.md = defs.html = true; return Object.assign({}, defs);
      case 'setAppIcon': return true;
      case 'saveSettings': settings = a.json; return true;
      case 'saveSession': session = a.json; return true;
      case 'stat': { const p=a.path; if (files[p]!=null) return {exists:true,dir:false,path:p}; if (dirs().has(p)) return {exists:true,dir:true,path:p}; return {exists:false}; }
      case 'listDir': { const out=[]; const ds=dirs(); ds.forEach(d=>{ if(d!==a.path && d.slice(0,d.lastIndexOf('/'))===a.path) out.push({name:d.slice(d.lastIndexOf('/')+1),path:d,dir:true,mtime:0}); }); Object.keys(files).forEach(f=>{ if(f.slice(0,f.lastIndexOf('/'))===a.path) out.push({name:f.slice(f.lastIndexOf('/')+1),path:f,dir:false,mtime:1}); }); return out; }
      case 'readFile': return files[a.path]!=null ? {text: files[a.path], mtime: 1} : {error:'not found'};
      case 'findFile': { const k=Object.keys(files).find(f=>f.endsWith('/'+a.name)); return k||null; }
      default: console.log('[mock]', cmd, JSON.stringify(a)); return null;
    }
  }
};})();`;
fs.writeFileSync(path.resolve(__dirname, '../web/mock.js'), src);
console.log('mock.js written,', Object.keys(files).length, 'files');
