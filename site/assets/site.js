/* The old connectors.ringtrail.in pages (they now forward to ringtrail.in/integrations/build/), every page: copy buttons, and on the download page the visitor's computer
   picked out. No inline scripts anywhere (the pages' security policy allows only files from here). */
(function () {
  'use strict';

  // Copy text: the clipboard where the browser allows it, else a selected textarea and the old command.
  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text).then(() => true, () => fallback(text));
    }
    return Promise.resolve(fallback(text));
  }
  function fallback(text) {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.className = 'sr-only';
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
    ta.remove();
    return ok;
  }
  // A button says "Copied" for a moment (or that it couldn't), and a screen reader hears it.
  function flash(btn, ok, text) {
    if (!btn.dataset.label) btn.dataset.label = btn.textContent;
    btn.textContent = text || (ok ? 'Copied' : 'Select and copy it');
    btn.classList.toggle('done', !!ok);
    const live = document.getElementById('live');
    if (live) live.textContent = btn.textContent;
    clearTimeout(btn._t);
    btn._t = setTimeout(() => { btn.textContent = btn.dataset.label; btn.classList.remove('done'); }, 1800);
  }
  window.RTSite = {copyText, flash};

  document.addEventListener('click', (e) => {
    const btn = e.target.closest('button[data-copy]');
    if (!btn) return;
    const el = document.getElementById(btn.dataset.copy);
    if (!el) return;
    const text = 'value' in el && el.tagName !== 'BUTTON' ? el.value : el.textContent;
    copyText(text.replace(/\n$/, '')).then((ok) => flash(btn, ok));
  });

  // Tabs (the download page's "run it" steps): one panel shown, arrow keys move along.
  document.querySelectorAll('[role="tablist"][data-tabs]').forEach((list) => {
    const tabs = [...list.querySelectorAll('[role="tab"]')];
    const show = (t, focus) => {
      tabs.forEach((x) => {
        const on = x === t;
        x.setAttribute('aria-selected', on ? 'true' : 'false');
        x.tabIndex = on ? 0 : -1;
        document.getElementById(x.getAttribute('aria-controls')).hidden = !on;
      });
      if (focus) t.focus();
    };
    tabs.forEach((t, i) => {
      t.addEventListener('click', () => show(t, false));
      t.addEventListener('keydown', (e) => {
        const n = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
        if (n) { e.preventDefault(); show(tabs[(i + n + tabs.length) % tabs.length], true); }
        if (e.key === 'Home') { e.preventDefault(); show(tabs[0], true); }
        if (e.key === 'End') { e.preventDefault(); show(tabs[tabs.length - 1], true); }
      });
    });
  });

  // The download page: which computer this is, as far as the browser says.
  const oss = document.querySelectorAll('[data-os]');
  if (oss.length) {
    const pick = (key) => {
      document.querySelectorAll('.os').forEach((el) => {
        const here = el.dataset.os === key;
        el.classList.toggle('here', here);
        const tag = el.querySelector('.tag');
        if (tag) tag.hidden = !here;
      });
      const name = document.getElementById('os-name');
      const card = document.querySelector('.os[data-os="' + key + '"] b');
      if (name && card) name.textContent = card.textContent;
      const tab = document.querySelector('[data-os-tab="' + key.split('-')[0] + '"]');
      if (tab) tab.click();
    };
    const ua = navigator.userAgent || '';
    const plat = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || '';
    let os = /win/i.test(plat) || /Windows/.test(ua) ? 'windows'
      : /mac/i.test(plat) || /Mac OS X|Macintosh/.test(ua) ? 'darwin'
        : /linux|x11|cros/i.test(plat + ' ' + ua) && !/Android/.test(ua) ? 'linux' : '';
    let arch = os === 'darwin' ? 'arm64' : 'amd64';   // most Macs sold since 2020 are Apple silicon
    if (/aarch64|arm64|armv8/i.test(ua + ' ' + plat) && os === 'linux') arch = 'arm64';
    if (os) pick(os + '-' + (os === 'windows' ? 'amd64' : arch));
    if (os && navigator.userAgentData && navigator.userAgentData.getHighEntropyValues) {
      navigator.userAgentData.getHighEntropyValues(['architecture']).then((v) => {
        if (v.architecture === 'arm' && os !== 'windows') pick(os + '-arm64');
        if (v.architecture === 'x86' && os === 'darwin') pick('darwin-amd64');
      }).catch(() => {});
    }
  }
})();
