/* "Send it for review" (the builder page's #send section; replace both together). It shows the
   review code for the builder's files, or for files the visitor picks, and, when assets/send.json
   has a "url", a form that posts the code to Ringtrail's web-form intake as JSON:
     {name, phone, email, account, message, connector, version, website, code_1 … code_30}
   The url must be on crm_origin, and the page's connect-src must allow that origin. With no url,
   the visitor copies the code and sends it to their Ringtrail contact. */
(function () {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const R = window.RTReview;
  if (!R || !$('send')) return;

  let fromBuilder = null;   // {id, version, files, errors}, from builder.js
  let picked = null;        // the same, from the visitor's own files
  let code = '';
  let seq = 0;
  let config = null;

  const current = () => picked || fromBuilder;

  async function refresh() {
    const c = current();
    const my = ++seq;
    const what = $('send-what');
    code = '';
    $('send-code').value = '';
    if (!c) { what.textContent = 'The review code holds your connector\'s files. Build one above first.'; return; }
    if (c.errors && c.errors.length) {
      what.textContent = 'The builder has ' + (c.errors.length === 1 ? 'a field' : c.errors.length + ' fields') + ' to fix before it can make a review code.';
      return;
    }
    if (typeof CompressionStream === 'undefined') {
      what.textContent = 'This browser can\'t make a review code: download the .zip and send that to your Ringtrail contact.';
      return;
    }
    const made = await R.makeCode(c.id, c.version, c.files, R.browserGzip);
    if (my !== seq) return;
    code = made;
    $('send-code').value = code;
    what.textContent = 'The review code for ' + c.id + ' ' + c.version + (picked ? ', from the files you picked' : ', from the builder above') +
      ' (' + code.length + ' characters).' + (R.pieces(code).error ? ' ' + R.pieces(code).error : '');
  }

  let timer = 0;
  document.addEventListener('rt:files', (e) => {
    fromBuilder = e.detail;
    if (picked) return;
    clearTimeout(timer);
    timer = setTimeout(refresh, 250);
  });

  // The copy button beside the code.
  $('send-copy').addEventListener('click', async (e) => {
    const btn = e.currentTarget;
    if (!code) {
      const c = current();
      if (c && c.errors && c.errors.length && window.RTBuilder) window.RTBuilder.blocked();
      window.RTSite.flash(btn, false, c ? 'Fix the builder first' : 'Build one first');
      return;
    }
    const ok = await window.RTSite.copyText(code);
    if (!ok) { $('send-code').focus(); $('send-code').select(); }
    window.RTSite.flash(btn, ok, ok ? 'Copied' : 'Selected: copy it');
  });

  // Files made by hand (or by a coding agent): the same four names, nothing else.
  $('send-files').addEventListener('change', async () => {
    const err = $('send-files-e');
    err.textContent = '';
    const list = [...$('send-files').files];
    if (!list.length) return;
    const texts = {};
    for (const f of list) {
      if (!R.NAMES.includes(f.name)) continue;
      if (f.size > 256 * 1024) { err.textContent = f.name + ' is over 256 KB: that isn\'t a connector\'s file.'; return; }
      texts[f.name] = await f.text();
    }
    const missing = ['connector.yml', 'samples.yml', 'guide.md'].filter((n) => !(n in texts));
    if (missing.length) { err.textContent = 'Pick ' + missing.join(', ') + ' too: send the whole folder\'s files at once.'; return; }
    const id = /^id:\s*"?([a-z0-9-]{2,41})"?\s*(?:#.*)?$/m.exec(texts['connector.yml']);
    const version = /^version:\s*"?(\d+\.\d+\.\d+)"?\s*(?:#.*)?$/m.exec(texts['connector.yml']);
    if (!id || !version) { err.textContent = 'Its connector.yml has no id: or version: line that can be read.'; return; }
    picked = {id: id[1], version: version[1], files: R.NAMES.filter((n) => n in texts).map((n) => ({name: n, text: texts[n]})), errors: []};
    $('send-use-builder').hidden = false;
    refresh();
  });
  $('send-use-builder').addEventListener('click', () => {
    picked = null;
    $('send-files').value = '';
    $('send-use-builder').hidden = true;
    refresh();
  });

  // The form, when send.json gives an address on the intake's origin.
  fetch('../assets/send.json', {cache: 'no-cache', credentials: 'same-origin'})
    .then((r) => (r.ok ? r.json() : {}))
    .then((cfg) => {
      const url = cfg && typeof cfg.url === 'string' ? cfg.url.trim() : '';
      const origin = cfg && typeof cfg.crm_origin === 'string' ? cfg.crm_origin.trim() : '';
      if (!url) return;
      let u = null;
      try { u = new URL(url); } catch (e) { u = null; }
      if (!u || u.protocol !== 'https:' || u.origin !== origin) return;
      config = {url: u.href};
      $('send-form').hidden = false;
      $('send-manual').hidden = true;
    })
    .catch(() => { /* no settings: the visitor copies the code */ });

  const FIELDS = ['name', 'phone', 'email', 'account', 'message'];
  const status = (text, ok) => { const s = $('send-status'); s.textContent = text; s.className = 'status ' + (ok ? 'ok' : 'bad'); };

  $('send-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    if (!config) return;
    const form = {};
    for (const k of FIELDS) form[k] = $('s-' + k).value.trim();
    form.website = $('s-website').value;
    const errs = R.checkForm(form);
    for (const k of FIELDS) {
      $('se-' + k).textContent = errs[k] || '';
      if (errs[k]) $('s-' + k).setAttribute('aria-invalid', 'true'); else $('s-' + k).removeAttribute('aria-invalid');
    }
    const first = FIELDS.find((k) => errs[k]);
    if (first) { status('Check the fields marked in red.', false); $('s-' + first).focus(); return; }
    const c = current();
    if (!c) { status('Build a connector above first, or pick your files.', false); return; }
    if (c.errors && c.errors.length) {
      status('Fix the fields marked in red in the builder first.', false);
      if (window.RTBuilder) window.RTBuilder.blocked();
      return;
    }
    if (!code) await refresh();
    if (!code) { status('There is no review code to send yet.', false); return; }
    const body = R.requestBody(form, c.id, c.version, code);
    if (body.error) { status(body.error, false); return; }
    const btn = $('send-submit');
    btn.disabled = true;
    btn.textContent = 'Sending…';
    status('', true);
    const ctl = new AbortController();
    const t = setTimeout(() => ctl.abort(), 20000);
    try {
      const r = await fetch(config.url, {
        method: 'POST', headers: {'Content-Type': 'application/json'}, body: body.text,
        mode: 'cors', credentials: 'omit', cache: 'no-store', signal: ctl.signal
      });
      if (!r.ok) throw new Error('the answer was ' + r.status);
      status('Sent. We\'ll reply by email or phone.', true);
    } catch (err) {
      const why = err && err.name === 'AbortError' ? 'no answer in 20 seconds' : (err && /answer was/.test(err.message) ? err.message : 'the connection failed');
      status('It couldn\'t be sent (' + why + '). Nothing is lost: try again, or copy the review code and send it to your Ringtrail contact.', false);
    } finally {
      clearTimeout(t);
      btn.disabled = false;
      btn.textContent = 'Send for review';
    }
  });
})();
