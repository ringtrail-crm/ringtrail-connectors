/* The builder page: reads the form, asks RTGen (generate.js) for the files, shows them, and gives
   them as a .zip (RTZip) or a review code (RTReview). Every change is kept in this browser
   (localStorage) until "Start over". Tells send.js about the files with a "rt:files" event. */
(function () {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const G = window.RTGen;
  const KEY = 'rt-builder-1';
  const ALL_FIELDS = {};
  for (const k of ['leads', 'calls']) for (const f of G.FIELDS[k]) ALL_FIELDS[f.key] = f;

  // What the field rows hold, for both kinds, so switching kind keeps each one's answers.
  const store = {fields: {}, icon: '', iconName: '', iconError: ''};
  const touched = new Set();
  let showAll = false;
  let last = null;
  let tab = 'connector.yml';

  const radio = (name) => { const el = document.querySelector('input[name="' + name + '"]:checked'); return el ? el.value : ''; };
  const setRadio = (name, value) => { const el = document.querySelector('input[name="' + name + '"][value="' + CSS.escape(String(value)) + '"]'); if (el) el.checked = true; };
  const el = (tag, attrs, kids) => {
    const e = document.createElement(tag);
    for (const k in attrs || {}) {
      if (k === 'text') e.textContent = attrs[k];
      else if (k === 'html') throw new Error('no html');
      else if (attrs[k] === true) e.setAttribute(k, '');
      else if (attrs[k] !== false && attrs[k] !== undefined && attrs[k] !== null) e.setAttribute(k, attrs[k]);
    }
    for (const c of kids || []) e.append(c);
    return e;
  };

  // ------------------------------------------------------------------ the field rows

  function fieldRow(f, kind) {
    const s = store.fields[f.key] || (store.fields[f.key] = {});
    const id = 'f-map-' + f.key;
    const row = el('div', {class: 'maprow', 'data-field': f.key});
    const label = el('label', {for: id, text: f.label});
    if (f.need) label.append(el('span', {class: 'need', text: 'needed'}));
    const flat = ['form', 'query'].includes(radio('format'));
    const ph = flat ? f.ph.split(',').map((p) => p.trim().split('.').pop()).join(', ') : f.ph;
    const input = el('input', {id, type: 'text', list: 'paths-all', spellcheck: 'false', autocomplete: 'off', placeholder: ph,
      'aria-describedby': (f.hint ? 'h-map-' + f.key + ' ' : '') + 'e-map-' + f.key, 'data-store': f.key + '.from'});
    input.value = s.from || '';
    row.append(label, input);
    if (f.hint) row.append(el('p', {class: 'hint', id: 'h-map-' + f.key, text: f.hint}));
    row.append(el('p', {class: 'err', id: 'e-map-' + f.key}));

    if (f.time) {
      const wrap = el('div', {class: 'row3', 'data-when': f.key});
      const fmt = el('select', {id: id + '-format', 'data-store': f.key + '.format', 'aria-label': f.label + ': how it is written'});
      for (const k of Object.keys(G.TIME_FORMATS)) fmt.append(el('option', {value: k, text: G.TIME_FORMATS[k].label}));
      fmt.value = s.format || 'plain';
      const zone = el('select', {id: id + '-zone', 'data-store': f.key + '.zone', 'aria-label': f.label + ': its time zone'});
      const zn = {'Asia/Kolkata': 'India time', 'UTC': 'UTC', 'Asia/Dubai': 'Gulf time (Dubai)', 'Asia/Singapore': 'Singapore time'};
      for (const k of Object.keys(G.ZONES)) zone.append(el('option', {value: k, text: zn[k] || k}));
      zone.value = s.zone || 'Asia/Kolkata';
      const layout = el('input', {id: id + '-layout', type: 'text', spellcheck: 'false', placeholder: '02/01/2006 03:04 PM',
        'data-store': f.key + '.layout', 'aria-label': f.label + ': its layout', 'aria-describedby': 'h-map-' + f.key + '-layout e-map-' + f.key + '-layout'});
      layout.value = s.layout || '';
      wrap.append(
        el('div', {class: 'field'}, [el('label', {for: fmt.id, class: 'hint', text: 'Written like'}), fmt]),
        el('div', {class: 'field', 'data-zone': '1'}, [el('label', {for: zone.id, class: 'hint', text: 'In'}), zone]),
        el('div', {class: 'field', 'data-layout': '1'}, [el('label', {for: layout.id, class: 'hint', text: 'Layout'}), layout]));
      row.append(wrap);
      row.append(el('p', {class: 'hint', id: 'h-map-' + f.key + '-layout', 'data-layout': '1',
        text: 'Write how the service writes 10 December 2026, 3:04:05 PM, using Go\'s reference time: 2006 the year, 01 the month, 02 the day, 15 the hour (or 03 with PM), 04 the minutes, 05 the seconds, -07:00 a zone.'}));
      row.append(el('p', {class: 'err', id: 'e-map-' + f.key + '-layout'}));
    }

    if (f.words) {
      const sub = el('div', {class: 'sub', 'data-when': f.key});
      sub.append(el('p', {class: 'hint', text: 'The words the service uses for each, with a comma between them. Leave one empty when the service uses the same word.'}));
      const grid = el('div', {class: 'words'});
      for (const w of f.words) {
        const wid = id + '-' + w;
        const inp = el('input', {id: wid, type: 'text', spellcheck: 'false', placeholder: w, 'data-store': f.key + '.words.' + w, 'aria-describedby': 'e-map-' + f.key + '-' + w});
        inp.value = (s.words && s.words[w]) || '';
        grid.append(el('div', {class: 'field'}, [el('label', {for: wid, text: w}), inp, el('p', {class: 'err', id: 'e-map-' + f.key + '-' + w})]));
      }
      sub.append(grid);
      const fb = el('select', {id: id + '-fallback', 'data-store': f.key + '.fallback', 'aria-describedby': 'e-map-' + f.key + '-fallback'});
      fb.append(el('option', {value: '', text: f.key === 'status' ? 'The call is left out' : 'Worked out from the word (in…, out…)'}));
      for (const w of f.words) fb.append(el('option', {value: w, text: w}));
      fb.value = s.fallback !== undefined ? s.fallback : (f.key === 'status' ? 'missed' : '');
      sub.append(el('div', {class: 'field'}, [el('label', {for: fb.id, text: 'Anything else, or nothing'}), fb, el('p', {class: 'err', id: 'e-map-' + f.key + '-fallback'})]));
      row.append(sub);
    }
    return row;
  }

  function renderRows() {
    const kind = radio('kind');
    if (kind === 'events') return;
    const grid = $('mapgrid');
    const more = $('mapgrid-more');
    grid.replaceChildren();
    more.replaceChildren();
    for (const f of G.FIELDS[kind]) (f.more ? more : grid).append(fieldRow(f, kind));
  }

  // ------------------------------------------------------------------ lines: extras, ignore rules

  function extraLine(x) {
    const i = $('extras').children.length;
    const line = el('div', {class: 'line'});
    const label = el('input', {id: 'f-extra-' + i + '-label', type: 'text', placeholder: 'Project', 'aria-label': 'Line ' + (i + 1) + ': its label', 'aria-describedby': 'e-extra-' + i + '-label'});
    const from = el('input', {id: 'f-extra-' + i + '-from', type: 'text', spellcheck: 'false', list: 'paths-all', placeholder: 'lead.project', 'aria-label': 'Line ' + (i + 1) + ': where it is', 'aria-describedby': 'e-extra-' + i + '-from'});
    label.value = (x && x.label) || '';
    from.value = (x && x.from) || '';
    const del = el('button', {class: 'x', type: 'button', 'aria-label': 'Remove line ' + (i + 1), 'data-remove': 'extras', text: '×'});
    line.append(label, from, del, el('p', {class: 'err', id: 'e-extra-' + i + '-label'}), el('p', {class: 'err', id: 'e-extra-' + i + '-from'}));
    $('extras').append(line);
    return line;
  }

  function ignoreLine(x) {
    const i = $('ignores').children.length;
    const line = el('div', {class: 'line three'});
    const field = el('input', {id: 'f-ignore-' + i + '-field', type: 'text', spellcheck: 'false', list: 'paths-all', placeholder: 'type', 'aria-label': 'Rule ' + (i + 1) + ': the field', 'aria-describedby': 'e-ignore-' + i + '-field'});
    const how = el('select', {id: 'f-ignore-' + i + '-how', 'aria-label': 'Rule ' + (i + 1) + ': when'});
    how.append(el('option', {value: 'equals', text: 'is'}), el('option', {value: 'in', text: 'is one of'}), el('option', {value: 'empty', text: 'is empty'}));
    const value = el('input', {id: 'f-ignore-' + i + '-value', type: 'text', placeholder: 'test', 'aria-label': 'Rule ' + (i + 1) + ': the value', 'aria-describedby': 'e-ignore-' + i + '-value'});
    field.value = (x && x.field) || '';
    how.value = (x && x.how) || 'equals';
    value.value = (x && x.value) || '';
    const del = el('button', {class: 'x', type: 'button', 'aria-label': 'Remove rule ' + (i + 1), 'data-remove': 'ignores', text: '×'});
    line.append(field, how, value, del, el('p', {class: 'err', id: 'e-ignore-' + i + '-field'}), el('p', {class: 'err', id: 'e-ignore-' + i + '-value'}));
    $('ignores').append(line);
    return line;
  }

  function readLines(boxId, parts) {
    return [...$(boxId).children].map((line) => {
      const o = {};
      const inputs = line.querySelectorAll('input, select');
      parts.forEach((p, i) => { o[p] = inputs[i] ? inputs[i].value : ''; });
      return o;
    });
  }

  function rebuildLines(boxId, make, items) {
    $(boxId).replaceChildren();
    items.forEach((x) => make(x));
  }

  // ------------------------------------------------------------------ the answers

  function collect() {
    const v = (id) => ($(id) ? $(id).value : '');
    const c = (id) => !!($(id) && $(id).checked);
    const kind = radio('kind') || 'leads';
    const fields = {};
    if (kind !== 'events') for (const f of G.FIELDS[kind]) if (store.fields[f.key]) fields[f.key] = store.fields[f.key];
    return {
      kind, name: v('f-name'), id: v('f-id'), version: v('f-version'), summary: v('f-summary'), steps: v('f-steps'),
      setup: v('f-setup'), leadSource: v('f-leadSource'), maker: v('f-maker'),
      format: radio('format'), formField: v('f-formField'), items: v('f-items'), example: v('f-example'),
      check: radio('check'), keyName: v('f-keyName'), secretFrom: radio('secretFrom'),
      sigHeader: v('f-sigHeader'), sigData: v('f-sigData'), sigEncoding: v('f-sigEncoding'),
      sigTimestampHeader: v('f-sigTimestampHeader'), sigWindow: v('f-sigWindow'),
      ownRanges: c('f-ownRanges'), senderRanges: v('f-senderRanges'),
      fields, extras: kind === 'leads' ? readLines('extras', ['label', 'from']) : [],
      ignore: readLines('ignores', ['field', 'how', 'value']), drop: v('f-drop'),
      recordingHost: v('f-recordingHost'), askNumbers: c('f-askNumbers'), askAgents: c('f-askAgents'), askExtraFields: c('f-askExtraFields'),
      arrivals: v('f-arrivals'), messageKb: v('f-messageKb'), recordingMb: v('f-recordingMb'), requestsPerMin: v('f-requestsPerMin'),
      budget: v('f-budget'), sendsPerMin: v('f-sendsPerMin'),
      events: [...document.querySelectorAll('input[name="events"]:checked')].map((x) => x.value),
      dest: radio('dest'), url: v('f-url'), destKey: v('f-destKey'), destKeyName: v('f-destKeyName'), destKeyPrefix: v('f-destKeyPrefix'),
      sign: c('f-sign'), icon: store.icon, iconName: store.iconName
    };
  }

  const PLAIN = ['name', 'id', 'version', 'summary', 'steps', 'setup', 'leadSource', 'maker', 'formField', 'items', 'example',
    'keyName', 'sigHeader', 'sigData', 'sigEncoding', 'sigTimestampHeader', 'sigWindow', 'senderRanges', 'drop', 'recordingHost',
    'arrivals', 'messageKb', 'recordingMb', 'requestsPerMin', 'budget', 'sendsPerMin', 'url', 'destKey', 'destKeyName', 'destKeyPrefix'];
  const CHECKS = ['ownRanges', 'askNumbers', 'askAgents', 'askExtraFields', 'sign'];

  function save() {
    try {
      const a = collect();
      a.allFields = store.fields;
      localStorage.setItem(KEY, JSON.stringify(a));
    } catch (e) { /* private browsing, or full: nothing kept */ }
  }

  function restore() {
    let a = null;
    try { a = JSON.parse(localStorage.getItem(KEY) || 'null'); } catch (e) { a = null; }
    if (!a || typeof a !== 'object') return;
    for (const k of ['kind', 'format', 'check', 'secretFrom', 'dest']) if (a[k]) setRadio(k, a[k]);
    for (const k of PLAIN) if (typeof a[k] === 'string' && $('f-' + k)) $('f-' + k).value = a[k];
    for (const k of CHECKS) if (typeof a[k] === 'boolean' && $('f-' + k)) $('f-' + k).checked = a[k];
    if (Array.isArray(a.events)) document.querySelectorAll('input[name="events"]').forEach((x) => { x.checked = a.events.includes(x.value); });
    if (a.allFields && typeof a.allFields === 'object') store.fields = a.allFields;
    if (Array.isArray(a.extras)) rebuildLines('extras', extraLine, a.extras);
    if (Array.isArray(a.ignore)) rebuildLines('ignores', ignoreLine, a.ignore);
    if (typeof a.icon === 'string' && a.icon) { store.icon = a.icon; store.iconName = a.iconName || 'icon.svg'; }
  }

  // ------------------------------------------------------------------ showing what applies

  function applyVisibility() {
    const kind = radio('kind') || 'leads';
    const st = {
      kind, format: radio('format'), check: radio('check'), dest: radio('dest'),
      destkey: $('f-destKey').value, sigdata: $('f-sigData').value
    };
    for (const k of Object.keys(st)) {
      document.querySelectorAll('[data-' + k + ']').forEach((e) => {
        e.hidden = !e.getAttribute('data-' + k).split(' ').includes(st[k]);
      });
    }
    const word = kind === 'calls' ? 'call' : 'lead';
    document.querySelectorAll('.kword').forEach((e) => { e.textContent = e.textContent.replace(/lead|call/, word); });
    document.querySelectorAll('.kword-secret').forEach((e) => { e.textContent = st.check === 'signature' ? 'secret' : 'key'; });
    $('l-keyName').textContent = st.check === 'header' ? 'The header\'s name' : 'The parameter\'s name';
    $('f-keyName').placeholder = st.check === 'header' ? 'X-API-Key' : 'key';
    $('l-destKeyName').textContent = st.destkey === 'query' ? 'The parameter\'s name' : 'The header\'s name';
    $('f-destKeyName').placeholder = st.destkey === 'query' ? 'api_key' : 'Authorization';
    $('l-budget').textContent = kind === 'events' ? 'Events sent a day, at most' : kind === 'calls' ? 'Calls a day, at most' : 'Leads a day, at most';
    $('n6').textContent = kind === 'events' ? '4' : '6';
    const lim = G.LIMIT_DEFAULTS[kind];
    for (const k of ['arrivals', 'messageKb', 'recordingMb', 'requestsPerMin', 'budget', 'sendsPerMin']) {
      if ($('f-' + k)) $('f-' + k).placeholder = lim[k] !== undefined ? String(lim[k]) : '';
    }
    // a field's extra parts show once it has a place
    document.querySelectorAll('.maprow').forEach((row) => {
      const key = row.dataset.field;
      const s = store.fields[key] || {};
      const filled = !!String(s.from || '').trim();
      row.querySelectorAll('[data-when]').forEach((e) => { e.hidden = !filled; });
      const fmt = s.format || 'plain';
      row.querySelectorAll('[data-layout]').forEach((e) => { e.hidden = !filled || fmt !== 'custom'; });
      row.querySelectorAll('[data-zone]').forEach((e) => { e.hidden = fmt === 'iso' || fmt === 'unix'; });
    });
    const rec = store.fields.recording && String(store.fields.recording.from || '').trim();
    $('rec-host-field').hidden = !rec;
  }

  function updatePaths() {
    const paths = G.examplePaths($('f-example').value, radio('format'), $('f-items').value.trim());
    const dl = $('paths-all');
    dl.replaceChildren(...paths.slice(0, 300).map((p) => el('option', {value: p})));
    $('ex-count').textContent = paths.length ? 'It has ' + paths.length + ' field' + (paths.length === 1 ? '' : 's') + ': start typing in a box below to pick one.' : '';
  }

  // ------------------------------------------------------------------ the files

  function labelFor(field) {
    const lab = document.querySelector('label[for="f-' + field + '"]');
    if (lab) {
      const c = lab.cloneNode(true);
      c.querySelectorAll('.opt, .need, .muted').forEach((x) => x.remove());
      return c.textContent.replace(/\s+/g, ' ').trim();
    }
    const m = /^map-([a-z_]+)(?:-(.+))?$/.exec(field);
    if (m && ALL_FIELDS[m[1]]) return ALL_FIELDS[m[1]].label + (m[2] ? ' (' + m[2] + ')' : '');
    const n = /^(extra|ignore)-(\d+)-/.exec(field);
    if (n) return (n[1] === 'extra' ? 'Line ' : 'Rule ') + (Number(n[2]) + 1);
    return {format: 'How it arrives', check: 'The check', events: 'Which events', dest: 'Where to', icon: 'Icon'}[field] || field;
  }

  function target(field) {
    return $('f-' + field) || document.querySelector('[name="' + field + '"]');
  }

  function renderErrors(errors) {
    document.querySelectorAll('#bform [id^="e-"]').forEach((e) => { e.textContent = ''; });
    document.querySelectorAll('#bform [aria-invalid="true"]').forEach((e) => e.removeAttribute('aria-invalid'));
    const shown = errors.filter((e) => showAll || touched.has(e.field));
    for (const e of shown) {
      const box = $('e-' + e.field);
      if (box) box.textContent = e.message;
      const t = target(e.field);
      if (t) t.setAttribute('aria-invalid', 'true');
    }
    const list = $('problems-list');
    list.replaceChildren();
    if (showAll && errors.length) {
      for (const e of errors) {
        const a = el('a', {href: '#f-' + e.field, 'data-goto': e.field, text: labelFor(e.field) + ': ' + e.message});
        list.append(el('li', {}, [a]));
      }
      $('problems-h').textContent = errors.length === 1 ? 'Fix this first' : 'Fix these ' + errors.length + ' first';
    }
    $('problems').hidden = !(showAll && errors.length);
  }

  function goTo(field) {
    const t = target(field);
    if (!t) return;
    let p = t.parentElement;
    while (p) { if (p.tagName === 'DETAILS') p.open = true; p = p.parentElement; }
    t.focus();
    t.scrollIntoView({block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'});
  }

  function renderFiles(g) {
    const names = g.files.map((f) => f.name);
    if (!names.includes(tab)) tab = names[0];
    const tabs = $('tabs');
    const panes = $('panes');
    const haveTabs = [...tabs.children].map((b) => b.dataset.file).join() === names.join();
    if (!haveTabs) {
      tabs.replaceChildren();
      panes.replaceChildren();
      g.files.forEach((f, i) => {
        const b = el('button', {type: 'button', role: 'tab', id: 'tab-' + i, 'aria-controls': 'pane-' + i, 'data-file': f.name, text: f.name});
        tabs.append(b);
        const pre = el('pre', {id: 'file-' + i, tabindex: '0', 'aria-label': f.name});
        const pane = el('div', {class: 'filepane', role: 'tabpanel', id: 'pane-' + i, 'aria-labelledby': 'tab-' + i}, [
          el('div', {class: 'filebar'}, [el('span', {class: 'small'}, [el('code', {text: (g.id || 'my-connector') + '/' + f.name})]),
            el('button', {class: 'copy', type: 'button', 'data-copy': 'file-' + i, text: 'Copy'})]),
          el('div', {class: 'codebox'}, [pre])
        ]);
        panes.append(pane);
      });
    }
    g.files.forEach((f, i) => {
      $('file-' + i).textContent = f.text;
      const code = $('pane-' + i).querySelector('.filebar code');
      code.textContent = (g.id || 'my-connector') + '/' + f.name;
      const on = f.name === tab;
      const b = $('tab-' + i);
      b.setAttribute('aria-selected', on ? 'true' : 'false');
      b.tabIndex = on ? 0 : -1;
      $('pane-' + i).hidden = !on;
    });
    $('folder').textContent = (g.id || 'my-connector') + '/';
    $('test-cmd').textContent = 'ringtrail-connect test ' + (g.id || 'my-connector');
  }

  function errorsOf(g) {
    const errs = g.errors.slice();
    if (store.iconError) errs.unshift({field: 'icon', message: store.iconError});
    return errs;
  }

  let timer = 0;
  function update(now) {
    clearTimeout(timer);
    if (!now) { timer = setTimeout(() => update(true), 120); return; }
    applyVisibility();
    const a = collect();
    const g = G.generate(a);
    g.errors = errorsOf(g);
    last = g;
    $('f-id').placeholder = G.slug(a.name) || 'acme-leads';
    $('f-summary').placeholder = g.summary;
    renderFiles(g);
    renderErrors(g.errors);
    const img = $('icon-img');
    const iconOk = store.icon && !g.errors.some((e) => e.field === 'icon');
    img.hidden = !iconOk;
    if (iconOk) img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(store.icon);
    $('icon-clear').hidden = !store.icon && !store.iconError;
    save();
    document.dispatchEvent(new CustomEvent('rt:files', {detail: {id: g.id, version: g.version, files: g.files, errors: g.errors}}));
  }

  // ------------------------------------------------------------------ download and review code

  function blocked() {
    update(true);
    if (!last.errors.length) return false;
    showAll = true;
    renderErrors(last.errors);
    say('Fix the ' + (last.errors.length === 1 ? 'field' : last.errors.length + ' fields') + ' marked in red first.', false);
    $('problems').scrollIntoView({block: 'nearest'});
    const first = $('problems-list').querySelector('a');
    if (first) first.focus();
    return true;
  }

  function say(text, ok) {
    const s = $('action-status');
    s.textContent = text;
    s.className = ok ? 'okline' : 'okline err';
  }

  function download() {
    if (blocked()) return;
    const g = last;
    const bytes = window.RTZip.zip(g.files.map((f) => ({name: g.id + '/' + f.name, text: f.text})), new Date());
    const url = URL.createObjectURL(new Blob([bytes], {type: 'application/zip'}));
    const a = el('a', {href: url, download: g.id + '.zip', class: 'sr-only'});
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
    say('Downloaded ' + g.id + '.zip: unzip it, then run ringtrail-connect test ' + g.id + '.', true);
  }

  async function copyCode(btn) {
    if (blocked()) return;
    if (typeof CompressionStream === 'undefined') { say('This browser can\'t make a review code: download the .zip and send that instead.', false); return; }
    const g = last;
    const code = await window.RTReview.makeCode(g.id, g.version, g.files, window.RTReview.browserGzip);
    const ok = await window.RTSite.copyText(code);
    window.RTSite.flash(btn, ok, ok ? 'Copied' : 'Copy it below');
    say(ok ? 'The review code is copied (' + code.length + ' characters). Send it as the next section says.' : 'Copy the review code from the box below.', ok);
  }

  // ------------------------------------------------------------------ wiring

  function onInput(e) {
    const t = e.target;
    if (t.dataset && t.dataset.store) {
      const [key, part, sub] = t.dataset.store.split('.');
      const s = store.fields[key] || (store.fields[key] = {});
      if (part === 'words') { s.words = s.words || {}; s.words[sub] = t.value; } else s[part] = t.value;
    }
    if (t.name === 'kind') { renderRows(); }
    if (t.name === 'format') { renderRows(); updatePaths(); }
    if (t.id === 'f-example' || t.id === 'f-items') updatePaths();
    update(e.type === 'change');
  }

  function markTouched(e) {
    const id = e.target.id || '';
    if (id.startsWith('f-')) touched.add(id.slice(2));
    else if (e.target.name) touched.add(e.target.name);
    update(true);
  }

  async function pickIcon() {
    const f = $('f-icon').files[0];
    store.iconError = '';
    store.icon = '';
    if (f) {
      if (f.size > 32 * 1024) store.iconError = 'Keep the icon under 32 KB.';
      else if (!/\.svg$/i.test(f.name) && f.type !== 'image/svg+xml') store.iconError = 'Pick an SVG file (.svg).';
      else { store.icon = await f.text(); store.iconName = 'icon.svg'; }
    }
    touched.add('icon');
    update(true);
  }

  function init() {
    if (!G) return;
    restore();
    renderRows();
    updatePaths();
    const form = $('bform');
    form.addEventListener('input', onInput);
    form.addEventListener('change', onInput);
    form.addEventListener('focusout', markTouched);
    $('f-icon').addEventListener('change', pickIcon);
    $('icon-clear').addEventListener('click', () => { $('f-icon').value = ''; store.icon = ''; store.iconError = ''; update(true); });
    $('add-extra').addEventListener('click', () => { extraLine({}).querySelector('input').focus(); update(true); });
    $('add-ignore').addEventListener('click', () => { ignoreLine({}).querySelector('input').focus(); update(true); });
    form.addEventListener('click', (e) => {
      const b = e.target.closest('[data-remove]');
      if (!b) return;
      const box = b.dataset.remove;
      const items = readLines(box, box === 'extras' ? ['label', 'from'] : ['field', 'how', 'value']);
      const idx = [...$(box).children].indexOf(b.closest('.line'));
      items.splice(idx, 1);
      rebuildLines(box, box === 'extras' ? extraLine : ignoreLine, items);
      $(box === 'extras' ? 'add-extra' : 'add-ignore').focus();
      update(true);
    });
    $('tabs').addEventListener('click', (e) => {
      const b = e.target.closest('[role="tab"]');
      if (b) { tab = b.dataset.file; renderFiles(last); }
    });
    $('tabs').addEventListener('keydown', (e) => {
      const tabs = [...$('tabs').children];
      const i = tabs.findIndex((b) => b.dataset.file === tab);
      const n = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
      if (!n) return;
      e.preventDefault();
      const next = tabs[(i + n + tabs.length) % tabs.length];
      tab = next.dataset.file;
      renderFiles(last);
      next.focus();
    });
    $('problems').addEventListener('click', (e) => {
      const a = e.target.closest('[data-goto]');
      if (a) { e.preventDefault(); goTo(a.dataset.goto); }
    });
    $('download').addEventListener('click', download);
    $('copy-code').addEventListener('click', (e) => copyCode(e.currentTarget));
    const reset = $('reset');
    reset.addEventListener('click', () => {
      if (reset.dataset.armed !== '1') {
        reset.dataset.armed = '1';
        reset.textContent = 'Press again to clear everything';
        setTimeout(() => { reset.dataset.armed = ''; reset.textContent = 'Start over'; }, 4000);
        return;
      }
      try { localStorage.removeItem(KEY); } catch (err) { /* nothing kept */ }
      location.reload();
    });
    // Tell send.js how to make a code and what is there now.
    window.RTBuilder = {current: () => last, blocked};
    update(true);
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
