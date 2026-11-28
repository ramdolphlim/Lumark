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
  window.addEventListener('keydown', function (e) { if (e.key === 'Escape') P.postMessage({ __lumark: 'key', key: 'Escape' }, '*'); });
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', send); else send();
  window.addEventListener('load', send);
  try { new MutationObserver(function () { clearTimeout(window.__lumarkT); window.__lumarkT = setTimeout(send, 400); }).observe(document.documentElement, { childList: true, subtree: true }); } catch (e) {}
})();
