(function () {
  if (window.__lumarkHelper || window.parent === window) return;
  window.__lumarkHelper = true;
  var P = window.parent;
  function hs() { return Array.prototype.slice.call(document.querySelectorAll('h1,h2,h3,h4,h5,h6')); }
  function send() {
    P.postMessage({ __lumark: 'outline', items: hs().map(function (h) { return { level: +h.tagName.charAt(1), text: (h.textContent || '').trim().slice(0, 200) }; }) }, '*');
    spy();
  }
  var last = -2;
  function spy() {
    var list = hs(), idx = -1;
    for (var i = 0; i < list.length; i++) { if (list[i].getBoundingClientRect().top <= 40) idx = i; else break; }
    if (idx !== last) { last = idx; P.postMessage({ __lumark: 'active', index: idx }, '*'); }
  }
  var raf = 0;
  window.addEventListener('scroll', function () { cancelAnimationFrame(raf); raf = requestAnimationFrame(spy); }, { passive: true, capture: true });
  window.addEventListener('message', function (e) {
    if (e.source !== P) return;
    var d = e.data || {};
    if (d.__lumark === 'scrollTo') { var h = hs()[d.index]; if (h) h.scrollIntoView({ behavior: 'smooth', block: 'start' }); }
    if (d.__lumark === 'getOutline') send();
  });
  window.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') { P.postMessage({ __lumark: 'key', key: 'Escape' }, '*'); return; }
    // App shortcuts typed while the document has focus (used on Windows, which has no menu bar)
    if (e.ctrlKey || e.key === 'F5' || e.key === 'F11') P.postMessage({ __lumark: 'shortcut', code: e.code, ctrlKey: e.ctrlKey, shiftKey: e.shiftKey, altKey: e.altKey, metaKey: e.metaKey }, '*');
  });
  // Web links open in the system browser instead of inside the document frame.
  var WEB = /^(https?:|mailto:|tel:)/i;
  window.addEventListener('click', function (e) {
    if (e.defaultPrevented || e.button !== 0) return;
    var a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
    if (!a || !WEB.test(a.href)) return;
    if (a.target !== '_blank' && a.origin === location.origin) return;
    e.preventDefault();
    P.postMessage({ __lumark: 'external', url: a.href }, '*');
  });
  var open0 = window.open;
  window.open = function (u) {
    try { var abs = new URL(u, location.href).href; if (WEB.test(abs)) { P.postMessage({ __lumark: 'external', url: abs }, '*'); return null; } } catch (err) {}
    return open0.apply(window, arguments);
  };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', send); else send();
  window.addEventListener('load', send);
  try { new MutationObserver(function () { clearTimeout(window.__lumarkT); window.__lumarkT = setTimeout(send, 400); }).observe(document.documentElement, { childList: true, subtree: true }); } catch (e) {}
})();
