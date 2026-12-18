/* The connector builder's files, from its form's answers: connector.yml, samples.yml, guide.md
   (and icon.svg when one is picked). A pure function, with no page and no network: the builder
   page calls it on every change, and site/tests/run.mjs calls it for each case and runs
   `ringtrail-connect test` on what it gives. Every key it writes is one README.md documents.

   generate(answers) -> {id, files: [{name, text}], errors: [{field, message}]}
   The files are made even while there are errors, so the preview can show them; a page should
   offer the download only when errors is empty. */
(function (root, factory) {
  'use strict';
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.RTGen = api;
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  // ---------------------------------------------------------------- what the form offers

  const LEAD_SOURCES = ['Portal', 'Web Site', 'Partner', 'Campaign', 'Other'];
  const SETUPS = ['self', 'portal', 'custom'];
  const STATUS = ['answered', 'missed', 'busy', 'failed', 'voicemail'];
  const DIRECTION = ['inbound', 'outbound'];
  const EVENTS = ['lead.created', 'call.created', 'call.analysed'];
  // Time zones without summer time, so a sample's time in UTC is always the same.
  const ZONES = {'Asia/Kolkata': 330, 'UTC': 0, 'Asia/Dubai': 240, 'Asia/Singapore': 480};
  // How a service may write a time. layout: Go's reference time, as the manifest takes it.
  const TIME_FORMATS = {
    plain: {label: '2026-12-10 11:42:05', zone: true},
    dmy: {label: '10-12-2026 11:42:05', zone: true, layout: '02-01-2006 15:04:05'},
    dmyslash: {label: '10/12/2026 11:42:05', zone: true, layout: '02/01/2006 15:04:05'},
    iso: {label: '2026-12-10T11:42:05+05:30', zone: false},
    unix: {label: '1796883125 (Unix time, seconds)', zone: false},
    custom: {label: 'Another layout', zone: true}
  };

  // The standard fields of each kind (README.md, "Map"), with the made-up values samples use.
  const FIELDS = {
    leads: [
      {key: 'external_id', label: "The lead's id", hint: 'The service\'s own id for the enquiry: the same enquiry twice is one lead.', need: true, value: 'L-1001', ph: 'lead.id'},
      {key: 'name', label: 'Name', value: 'Ravi Kumar', ph: 'lead.name'},
      {key: 'phone', label: 'Phone', hint: 'A phone or an email is needed.', value: '98765 43210', ph: 'lead.mobile, lead.phone'},
      {key: 'email', label: 'Email', value: 'ravi@example.com', ph: 'lead.email'},
      {key: 'city', label: 'City', value: 'Pune', ph: 'lead.city'},
      {key: 'message', label: 'Message', value: 'Is the 2BHK still free?', ph: 'lead.message'},
      {key: 'requirement', label: 'What they are looking for', value: '2BHK near the station', ph: 'lead.requirement', more: true},
      {key: 'listing_ref', label: 'Listing or product reference', value: 'LST-2041', ph: 'lead.listing_id', more: true},
      {key: 'campaign', label: 'Campaign', value: 'Diwali offer', ph: 'lead.campaign', more: true},
      {key: 'submitted_at', label: 'When it was sent', time: true, ph: 'lead.created_at'},
      {key: 'agent', label: 'Agent', value: 'priya@example.com', ph: 'lead.agent', more: true}
    ],
    calls: [
      {key: 'external_id', label: "The call's id", hint: 'The service\'s own id for the call: the same call twice is one call.', need: true, value: 'CALL-1001', ph: 'call_id'},
      {key: 'customer', label: "The customer's number", need: true, value: '9876543210', ph: 'from'},
      {key: 'virtual_number', label: 'Your number on the service', hint: 'The number they called, or called from.', value: '8012345678', ph: 'to'},
      {key: 'agent', label: "The agent's number", value: '9812345670', ph: 'agent_number'},
      {key: 'direction', label: 'Direction', words: DIRECTION, ph: 'direction'},
      {key: 'started_at', label: 'When it started', need: true, time: true, ph: 'start_time'},
      {key: 'ended_at', label: 'When it ended', time: true, ph: 'end_time', more: true},
      {key: 'talk_s', label: 'Talk time, in seconds', value: 48, ph: 'duration'},
      {key: 'status', label: 'Status', need: true, words: STATUS, ph: 'status'},
      {key: 'recording', label: 'Recording link', ph: 'recording_url'}
    ]
  };

  const DEFAULTS = {
    kind: 'leads', name: '', id: '', version: '1.0.0', summary: '', steps: '', setup: 'self',
    leadSource: 'Portal', maker: '',
    format: 'json', formField: 'data', items: '', example: '',
    check: 'address', keyName: '', secretFrom: 'ringtrail',
    sigHeader: '', sigData: 'body', sigEncoding: 'hex', sigTimestampHeader: '', sigWindow: '5m',
    ownRanges: true, senderRanges: '',
    fields: {}, extras: [], ignore: [], drop: '',
    recordingHost: '', askNumbers: true, askAgents: true, askExtraFields: false,
    arrivals: '', messageKb: '', recordingMb: '', requestsPerMin: '', budget: '',
    events: ['lead.created', 'call.created'], dest: 'setting', url: '', destKey: 'none',
    destKeyName: '', destKeyPrefix: '', sign: true, sendsPerMin: '',
    icon: '', iconName: ''
  };

  const LIMIT_DEFAULTS = {
    leads: {arrivals: 60, messageKb: 32, budget: 1000},
    calls: {arrivals: 300, messageKb: 32, recordingMb: 100, requestsPerMin: 60, budget: 5000},
    events: {sendsPerMin: 60, budget: 5000}
  };

  // ---------------------------------------------------------------- YAML, written by hand

  const RESERVED = /^(?:true|false|yes|no|on|off|y|n|null|~)$/i;

  function dq(s) {
    return '"' + String(s).replace(/[\\"\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, (c) => {
      if (c === '\\') return '\\\\';
      if (c === '"') return '\\"';
      if (c === '\n') return '\\n';
      if (c === '\t') return '\\t';
      if (c === '\r') return '\\r';
      return '\\u' + c.charCodeAt(0).toString(16).padStart(4, '0');
    }) + '"';
  }

  // A scalar, plain when that can't be misread (a word, a name, a path), else double-quoted.
  function sc(v) {
    if (v === null || v === undefined) return 'null';
    if (typeof v === 'number') return String(v);
    if (typeof v === 'boolean') return v ? 'true' : 'false';
    const s = String(v);
    if (/^[A-Za-z_][A-Za-z0-9_ ./@()+-]*$/.test(s) && !/ $/.test(s) && !RESERVED.test(s)) return s;
    if (/^\d+\.\d+\.\d+$/.test(s)) return s;   // a version: three numbers can't be read as one
    return dq(s);
  }

  function flow(v) {
    if (Array.isArray(v)) return '[' + v.map(flow).join(', ') + ']';
    if (v && typeof v === 'object') return '{' + Object.keys(v).map((k) => sc(k) + ': ' + flow(v[k])).join(', ') + '}';
    return sc(v);
  }

  function isPlainObject(v) { return v && typeof v === 'object' && !Array.isArray(v); }

  // JSON as a person would write it: what fits on a line stays on it.
  function prettyJson(v, indent) {
    indent = indent || 0;
    const line = (x) => (Array.isArray(x) ? '[' + x.map(line).join(', ') + ']'
      : x && typeof x === 'object' ? '{' + Object.keys(x).map((k) => JSON.stringify(k) + ': ' + line(x[k])).join(', ') + '}'
        : JSON.stringify(x === undefined ? null : x));
    const one = line(v);
    if (v === null || typeof v !== 'object' || one.length + indent <= 96) return one;
    const pad = ' '.repeat(indent + 2);
    const items = Array.isArray(v)
      ? v.map((x) => pad + prettyJson(x, indent + 2))
      : Object.keys(v).map((k) => pad + JSON.stringify(k) + ': ' + prettyJson(v[k], indent + 2 + JSON.stringify(k).length + 2));
    return (Array.isArray(v) ? '[' : '{') + '\n' + items.join(',\n') + '\n' + ' '.repeat(indent) + (Array.isArray(v) ? ']' : '}');
  }

  // "Exotel's", "Ads Leads'".
  function poss(s) { return /s$/i.test(s) ? s + '\'' : s + '\'s'; }

  // A mapping as indented lines: nested mappings as blocks, lists of scalars in flow style,
  // lists of mappings one "- {…}" a line.
  function block(obj, indent) {
    const pad = ' '.repeat(indent);
    const out = [];
    for (const k of Object.keys(obj)) {
      const v = obj[k];
      if (isPlainObject(v) && Object.keys(v).length) {
        out.push(pad + sc(k) + ':');
        out.push(...block(v, indent + 2));
      } else if (Array.isArray(v) && v.some((x) => x && typeof x === 'object')) {
        out.push(pad + sc(k) + ':');
        for (const x of v) out.push(pad + '  - ' + flow(x));
      } else {
        out.push(pad + sc(k) + ': ' + flow(v));
      }
    }
    return out;
  }

  // A literal block (key: |), for multi-line text: setup steps, a JSON body.
  function literal(key, text, indent) {
    const pad = ' '.repeat(indent);
    const lines = String(text).split('\n');
    return [pad + key + ': |'].concat(lines.map((l) => (l ? pad + '  ' + l : '')));
  }

  // ---------------------------------------------------------------- small checks

  const ID_RE = /^[a-z0-9](?:[a-z0-9-]{0,39}[a-z0-9])?$/;
  const SEG_RE = /^[A-Za-z0-9_$@:#\/-](?:[A-Za-z0-9_$@:#\/ -]*[A-Za-z0-9_$@:#\/-])?$/;
  const FLAT_RE = /^[A-Za-z0-9_$@:#\/.\[\]-](?:[A-Za-z0-9_$@:#\/.\[\] -]*[A-Za-z0-9_$@:#\/.\[\]-])?$/;
  const HEADER_RE = /^[A-Za-z0-9][A-Za-z0-9-]{0,63}$/;
  const PARAM_RE = /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$/;
  const HOST_RE = /^(?:\*\.)?(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,62}$/;

  function slug(name) {
    return String(name || '').toLowerCase().normalize('NFKD').replace(/[̀-ͯ]/g, '')
      .replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 41).replace(/-+$/g, '');
  }

  function oneLine(s) { return !/[\r\n]/.test(s); }
  function hasControl(s) { return /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/.test(s); }
  function list(s) { return String(s || '').split(',').map((x) => x.trim()).filter(Boolean); }
  function words(s) { return String(s || '').split(/[\s,]+/).map((x) => x.trim()).filter(Boolean); }
  function clone(v) { return v === undefined ? v : JSON.parse(JSON.stringify(v)); }
  function isIndex(s) { return /^\d+$/.test(s); }

  function ipv4(s) {
    const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})(?:\/(\d{1,2}))?$/.exec(s);
    if (!m) return null;
    const o = m.slice(1, 5).map(Number);
    if (o.some((x) => x > 255) || m.slice(1, 5).some((x) => x.length > 1 && x[0] === '0')) return null;
    const bits = m[5] === undefined ? 32 : Number(m[5]);
    if (bits > 32 || (m[5] && m[5].length > 1 && m[5][0] === '0')) return null;
    const n = ((o[0] << 24) >>> 0) + (o[1] << 16) + (o[2] << 8) + o[3];
    const mask = bits === 0 ? 0 : (0xffffffff << (32 - bits)) >>> 0;
    return {net: (n & mask) >>> 0, mask, bits, n};
  }
  function ipText(n) { return [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.'); }
  function inRange(n, r) { return ((n & r.mask) >>> 0) === r.net; }

  // ---------------------------------------------------------------- times

  // Go's layout pieces (time/format.go), so a sample's time is written in the layout the
  // manifest gives and the engine reads it back as the same instant.
  function layoutPieces(layout) {
    const out = [];
    let lit = '';
    let i = 0;
    const L = layout;
    const push = (std, len) => { if (lit) out.push({lit}); lit = ''; out.push({std}); i += len; };
    while (i < L.length) {
      const c = L[i];
      const r = L.slice(i);
      if (c === 'J' && r.startsWith('January')) { push('January', 7); continue; }
      if (c === 'J' && r.startsWith('Jan')) { push('Jan', 3); continue; }
      if (c === 'M' && r.startsWith('Monday')) { push('Monday', 6); continue; }
      if (c === 'M' && r.startsWith('Mon')) { push('Mon', 3); continue; }
      if (c === 'M' && r.startsWith('MST')) { push('MST', 3); continue; }
      if (c === '0' && /^0[1-6]/.test(r)) { push(r.slice(0, 2), 2); continue; }
      if (c === '0' && r.startsWith('002')) { push('002', 3); continue; }
      if (c === '1') { if (r.startsWith('15')) push('15', 2); else push('1', 1); continue; }
      if (c === '2') { if (r.startsWith('2006')) push('2006', 4); else push('2', 1); continue; }
      if (c === '_' && r.startsWith('_2')) {
        if (r.startsWith('_2006')) { lit += '_'; i += 1; push('2006', 4); continue; }
        push('_2', 2); continue;
      }
      if (c === '_' && r.startsWith('__2')) { push('__2', 3); continue; }
      if (c === '3' || c === '4' || c === '5') { push(c, 1); continue; }
      if (c === 'P' && r.startsWith('PM')) { push('PM', 2); continue; }
      if (c === 'p' && r.startsWith('pm')) { push('pm', 2); continue; }
      if (c === '-' || c === 'Z') {
        const t = [c + '070000', c + '07:00:00', c + '0700', c + '07:00', c + '07'].find((x) => r.startsWith(x));
        if (t) { push(t, t.length); continue; }
      }
      if ((c === '.' || c === ',') && (L[i + 1] === '0' || L[i + 1] === '9')) {
        let j = i + 1;
        while (j < L.length && L[j] === L[i + 1]) j++;
        if (!(j < L.length && /\d/.test(L[j]))) { push(L.slice(i, j), j - i); continue; }
      }
      lit += c;
      i += 1;
    }
    if (lit) out.push({lit});
    return out;
  }

  // What's wrong with a layout for this builder, or ''.
  function layoutProblem(layout) {
    if (!layout) return 'Write the layout, using Go\'s reference time: 2006-01-02 15:04:05.';
    if (!oneLine(layout) || layout.length > 60) return 'One line, at most 60 characters.';
    const std = layoutPieces(layout).filter((p) => p.std).map((p) => p.std);
    if (std.includes('MST')) return 'A zone name (MST) can\'t be read reliably: use -07:00 or Z07:00.';
    if (std.some((s) => s === '__2' || s === '-07' || s === 'Z07' || s === '-070000' || s === 'Z070000' || s === '-07:00:00' || s === 'Z07:00:00')) {
      return 'Use -0700, -07:00, Z0700 or Z07:00 for the zone.';
    }
    const has = (...xs) => xs.some((x) => std.includes(x));
    if (!has('2006', '06')) return 'It needs the year: 2006 (or 06).';
    if (!has('002') && !has('01', '1', 'Jan', 'January')) return 'It needs the month: 01, 1, Jan or January.';
    if (!has('002') && !has('02', '2', '_2')) return 'It needs the day: 02, 2 or _2.';
    if (!has('15', '03', '3')) return 'It needs the hour: 15 (or 03 with PM).';
    if (!has('04', '4')) return 'It needs the minutes: 04.';
    return '';
  }

  const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
  const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
  const p2 = (n) => String(n).padStart(2, '0');

  // A local time {y, mo, d, h, mi, s} in a zone (offset in minutes), as a layout writes it.
  function formatLayout(layout, t, offset) {
    const date = new Date(Date.UTC(t.y, t.mo - 1, t.d));
    const yday = Math.round((date - Date.UTC(t.y, 0, 1)) / 86400000) + 1;
    const h12 = t.h % 12 === 0 ? 12 : t.h % 12;
    const sign = offset < 0 ? '-' : '+';
    const oh = p2(Math.floor(Math.abs(offset) / 60));
    const om = p2(Math.abs(offset) % 60);
    let s = '';
    for (const p of layoutPieces(layout)) {
      if (p.lit !== undefined) { s += p.lit; continue; }
      const z = p.std;
      if (z === 'January') s += MONTHS[t.mo - 1];
      else if (z === 'Jan') s += MONTHS[t.mo - 1].slice(0, 3);
      else if (z === 'Monday') s += DAYS[date.getUTCDay()];
      else if (z === 'Mon') s += DAYS[date.getUTCDay()].slice(0, 3);
      else if (z === '01') s += p2(t.mo);
      else if (z === '02') s += p2(t.d);
      else if (z === '03') s += p2(h12);
      else if (z === '04') s += p2(t.mi);
      else if (z === '05') s += p2(t.s);
      else if (z === '06') s += p2(t.y % 100);
      else if (z === '002') s += String(yday).padStart(3, '0');
      else if (z === '15') s += p2(t.h);
      else if (z === '1') s += String(t.mo);
      else if (z === '2006') s += String(t.y);
      else if (z === '2') s += String(t.d);
      else if (z === '_2') s += (t.d < 10 ? ' ' : '') + t.d;
      else if (z === '3') s += String(h12);
      else if (z === '4') s += String(t.mi);
      else if (z === '5') s += String(t.s);
      else if (z === 'PM') s += t.h >= 12 ? 'PM' : 'AM';
      else if (z === 'pm') s += t.h >= 12 ? 'pm' : 'am';
      else if (z === '-0700' || (z === 'Z0700' && offset !== 0)) s += sign + oh + om;
      else if (z === '-07:00' || (z === 'Z07:00' && offset !== 0)) s += sign + oh + ':' + om;
      else if (z === 'Z0700' || z === 'Z07:00') s += 'Z';
      else if (z[1] === '0') s += z[0] + '0'.repeat(z.length - 1);   // .000: no fraction to show
      // .999: an empty fraction is left out, as Go does
    }
    return s;
  }

  // Which parts of the time a layout writes, so the expected instant drops the rest.
  function layoutKeeps(layout) {
    const std = layoutPieces(layout).filter((p) => p.std).map((p) => p.std);
    return {seconds: std.includes('05') || std.includes('5')};
  }

  function isoUTC(t, offset) {
    const ms = Date.UTC(t.y, t.mo - 1, t.d, t.h, t.mi, t.s) - offset * 60000;
    return new Date(ms).toISOString().replace('.000Z', 'Z');
  }

  // A sample's time as the service writes it, and what the engine must read it as.
  function timeSample(spec, t) {
    const fmt = TIME_FORMATS[spec.format] ? spec.format : 'plain';
    const zone = ZONES[spec.zone] !== undefined ? spec.zone : 'Asia/Kolkata';
    const offset = ZONES[zone];
    if (fmt === 'iso') {
      const s = t.y + '-' + p2(t.mo) + '-' + p2(t.d) + 'T' + p2(t.h) + ':' + p2(t.mi) + ':' + p2(t.s) +
        (offset === 0 ? 'Z' : (offset < 0 ? '-' : '+') + p2(Math.floor(Math.abs(offset) / 60)) + ':' + p2(Math.abs(offset) % 60));
      return {raw: s, want: isoUTC(t, offset)};
    }
    if (fmt === 'unix') {
      const secs = (Date.UTC(t.y, t.mo - 1, t.d, t.h, t.mi, t.s) - offset * 60000) / 1000;
      return {raw: String(secs), want: isoUTC(t, offset)};
    }
    const layout = fmt === 'custom' ? spec.layout : (TIME_FORMATS[fmt].layout || '2006-01-02 15:04:05');
    const kept = Object.assign({}, t);
    if (!layoutKeeps(layout).seconds) kept.s = 0;
    return {raw: formatLayout(layout, t, offset), want: isoUTC(kept, offset)};
  }

  // ---------------------------------------------------------------- messages

  function segs(path) { return String(path).split('.'); }

  function getPath(root, path) {
    let cur = root;
    for (const k of segs(path)) {
      if (cur === null || typeof cur !== 'object') return undefined;
      cur = cur[k];
    }
    return cur;
  }

  function setPath(root, path, val) {
    const ss = segs(path);
    let cur = root;
    for (let i = 0; i < ss.length - 1; i++) {
      const wantList = isIndex(ss[i + 1]);
      let nxt = cur[ss[i]];
      if (nxt === null || typeof nxt !== 'object' || Array.isArray(nxt) !== wantList) {
        nxt = wantList ? [] : {};
        cur[ss[i]] = nxt;
      }
      cur = nxt;
    }
    const last = ss[ss.length - 1];
    if (Array.isArray(cur) && isIndex(last)) {
      while (cur.length < Number(last)) cur.push(null);
    }
    cur[last] = val;
  }

  function delPath(root, path) {
    const ss = segs(path);
    let cur = root;
    for (let i = 0; i < ss.length - 1; i++) {
      if (cur === null || typeof cur !== 'object') return;
      cur = cur[ss[i]];
    }
    if (cur && typeof cur === 'object') delete cur[ss[ss.length - 1]];
  }

  // Leaf paths of an example message, for the builder's suggestions.
  function leafPaths(v, prefix, out, depth) {
    if (depth > 12 || out.length > 400) return out;
    if (Array.isArray(v)) {
      v.slice(0, 3).forEach((x, i) => leafPaths(x, prefix ? prefix + '.' + i : String(i), out, depth + 1));
    } else if (v && typeof v === 'object') {
      for (const k of Object.keys(v)) leafPaths(v[k], prefix ? prefix + '.' + k : k, out, depth + 1);
    } else if (prefix) {
      out.push(prefix);
    }
    return out;
  }

  function flatFormat(format) { return format === 'form' || format === 'query'; }

  // The example message the maker pasted: {value, error}. JSON for json and form_json; a query
  // string (or a flat JSON object) for form and query.
  function parseExample(text, format) {
    const s = String(text || '').trim();
    if (!s) return {value: null, error: ''};
    if (s.length > 64 * 1024) return {value: null, error: 'Keep it under 64 KB: one message is enough.'};
    if (flatFormat(format) && s[0] !== '{') {
      const out = {};
      for (const part of s.replace(/^\?/, '').split('&')) {
        if (!part) continue;
        const eq = part.indexOf('=');
        const dec = (x) => { try { return decodeURIComponent(x.replace(/\+/g, ' ')); } catch (e) { return x; } };
        out[dec(eq < 0 ? part : part.slice(0, eq))] = dec(eq < 0 ? '' : part.slice(eq + 1));
      }
      return {value: out, error: ''};
    }
    let v;
    try { v = JSON.parse(s); } catch (e) { return {value: null, error: 'This isn\'t valid JSON: ' + e.message}; }
    if (!isPlainObject(v)) return {value: null, error: 'It should be one JSON object, in { }.'};
    if (flatFormat(format)) {
      const out = {};
      for (const k of Object.keys(v)) out[k] = v[k] === null || typeof v[k] !== 'object' ? String(v[k] === null ? '' : v[k]) : JSON.stringify(v[k]);
      return {value: out, error: ''};
    }
    return {value: v, error: ''};
  }

  function examplePaths(text, format, items) {
    const ex = parseExample(text, format).value;
    if (!ex) return [];
    if (flatFormat(format)) return Object.keys(ex).slice(0, 400);
    let base = ex;
    if (items) {
      const at = getPath(ex, items);
      if (Array.isArray(at) && isPlainObject(at[0])) base = at[0];
      else if (isPlainObject(at)) base = at;
    }
    return leafPaths(base, '', [], 0);
  }

  // ---------------------------------------------------------------- the answers, tidied

  function normalize(input) {
    const a = Object.assign({}, DEFAULTS, input || {});
    const str = (k) => { a[k] = a[k] === undefined || a[k] === null ? '' : String(a[k]).trim(); };
    ['kind', 'name', 'id', 'version', 'summary', 'setup', 'leadSource', 'maker', 'format', 'formField',
      'items', 'check', 'keyName', 'secretFrom', 'sigHeader', 'sigData', 'sigEncoding', 'sigTimestampHeader',
      'sigWindow', 'senderRanges', 'drop', 'recordingHost', 'dest', 'url', 'destKey', 'destKeyName', 'iconName'].forEach(str);
    a.steps = String(a.steps || '');
    a.example = String(a.example || '');
    a.icon = String(a.icon || '');
    a.destKeyPrefix = String(a.destKeyPrefix || '');
    if (!['leads', 'calls', 'events'].includes(a.kind)) a.kind = 'leads';
    a.idGiven = a.id !== '';
    if (!a.id) a.id = slug(a.name);
    a.fields = isPlainObject(a.fields) ? a.fields : {};
    a.extras = Array.isArray(a.extras) ? a.extras : [];
    a.ignore = Array.isArray(a.ignore) ? a.ignore : [];
    a.events = Array.isArray(a.events) ? a.events.filter((e) => EVENTS.includes(e)) : [];
    for (const k of ['ownRanges', 'askNumbers', 'askAgents', 'askExtraFields', 'sign']) a[k] = a[k] === true || a[k] === 'true' || a[k] === 'on';
    const lim = LIMIT_DEFAULTS[a.kind];
    for (const k of ['arrivals', 'messageKb', 'recordingMb', 'requestsPerMin', 'budget', 'sendsPerMin']) {
      const v = a[k] === undefined || a[k] === null ? '' : String(a[k]).trim();
      a[k] = v === '' ? (lim[k] !== undefined ? lim[k] : null) : (/^\d+$/.test(v) ? Number(v) : NaN);
    }
    if (!a.keyName) a.keyName = a.check === 'header' ? 'X-API-Key' : 'key';
    if (!a.sigHeader) a.sigHeader = 'X-Signature';
    if (!a.sigTimestampHeader) a.sigTimestampHeader = 'X-Timestamp';
    if (!a.destKeyName) a.destKeyName = a.destKey === 'query' ? 'api_key' : 'Authorization';
    return a;
  }

  // One field's answers: {paths, format, zone, layout, words: {std: [..]}, fallback}.
  function fieldSpec(a, f) {
    const raw = a.fields[f.key] || {};
    const spec = {
      paths: list(raw.from),
      format: TIME_FORMATS[raw.format] ? raw.format : 'plain',
      zone: ZONES[raw.zone] !== undefined ? raw.zone : 'Asia/Kolkata',
      layout: String(raw.layout || '').trim(),
      words: {},
      fallback: String(raw.fallback === undefined ? (f.key === 'status' ? 'missed' : '') : raw.fallback).trim()
    };
    if (f.words) for (const w of f.words) spec.words[w] = list(raw.words && raw.words[w]);
    return spec;
  }

  // ---------------------------------------------------------------- generate

  function generate(input) {
    const a = normalize(input);
    const errors = [];
    const err = (field, message) => { if (!errors.some((e) => e.field === field)) errors.push({field, message}); };
    const svc = a.name || 'the service';
    const inbound = a.kind !== 'events';
    const flat = flatFormat(a.format);

    // About it
    if (!a.name) err('name', 'Give it a name, as its card in Ringtrail should show it.');
    else if (a.name.length > 60 || !oneLine(a.name) || hasControl(a.name)) err('name', 'One line, at most 60 characters.');
    if (!a.id) err('id', 'Give it an id: lower-case letters, digits and -.');
    else if (!ID_RE.test(a.id)) err('id', 'Lower-case letters, digits and -, 2 to 41 characters, not starting or ending with -.');
    if (!/^\d{1,4}\.\d{1,4}\.\d{1,4}$/.test(a.version)) err('version', 'Three numbers with dots, like 1.0.0.');
    if (a.summary && (a.summary.length > 200 || !oneLine(a.summary) || hasControl(a.summary))) err('summary', 'One line, at most 200 characters.');
    if (a.steps.length > 3000 || hasControl(a.steps)) err('steps', 'At most 3000 characters.');
    if (!SETUPS.includes(a.setup)) err('setup', 'Choose who sets it up.');
    if (a.kind === 'leads' && !LEAD_SOURCES.includes(a.leadSource)) err('leadSource', 'Choose where its leads come from.');
    if (a.maker && (a.maker.length > 60 || !oneLine(a.maker) || hasControl(a.maker))) err('maker', 'One line, at most 60 characters.');
    if (a.icon) {
      const ic = a.icon;
      if (ic.length > 32 * 1024) err('icon', 'Keep the icon under 32 KB.');
      else if (!/<svg[\s>]/i.test(ic)) err('icon', 'That isn\'t an SVG file: it has no <svg>.');
      else if (/<script|<foreignObject|\bon[a-z]+\s*=|javascript:|<!ENTITY|(?:href|src)\s*=\s*["']?\s*(?:https?:|\/\/)/i.test(ic)) {
        err('icon', 'The icon can\'t have scripts, event handlers, or links to other files.');
      }
    }
    const lim = (k, field, lo, hi, what) => {
      if (a[k] === null) return;
      if (!Number.isInteger(a[k]) || a[k] < lo || a[k] > hi) err(field, what + ': a whole number from ' + lo + ' to ' + hi + '.');
    };
    lim('budget', 'budget', 1, 100000, 'A day\'s most');

    const ctx = {a, svc, flat, settings: [], errors, err};
    let manifest;
    let samples;
    if (inbound) {
      lim('arrivals', 'arrivals', 1, 3000, 'Messages a minute');
      lim('messageKb', 'messageKb', 1, 1024, 'Size of a message');
      if (a.kind === 'calls') lim('recordingMb', 'recordingMb', 1, 200, 'Size of a recording');
      lim('requestsPerMin', 'requestsPerMin', 1, 600, 'Requests a minute');
      const r = inboundFiles(ctx);
      manifest = r.manifest;
      samples = r.samples;
    } else {
      lim('sendsPerMin', 'sendsPerMin', 1, 600, 'Events a minute');
      const r = eventFiles(ctx);
      manifest = r.manifest;
      samples = r.samples;
    }
    const files = [
      {name: 'connector.yml', text: manifest},
      {name: 'samples.yml', text: samples},
      {name: 'guide.md', text: guide(ctx)}
    ];
    if (a.icon) files.push({name: 'icon.svg', text: a.icon.replace(/\r\n/g, '\n')});
    return {id: a.id, version: a.version, summary: ctx.summary || defaultSummary(a, svc), files, errors};
  }

  function defaultSummary(a, svc) {
    if (a.kind === 'leads') return 'Every ' + svc + ' enquiry in Ringtrail as a lead, the moment it comes.';
    if (a.kind === 'calls') return 'Every call on your ' + svc + ' numbers in Ringtrail as it ends.';
    const what = eventWords(a.events);
    return (what ? what.charAt(0).toUpperCase() + what.slice(1) : 'Ringtrail\'s events') + ' sent to ' +
      (a.dest === 'fixed' ? svc : 'your own system') + ' the moment ' + (a.events.length === 1 ? 'it happens.' : 'they happen.');
  }

  function eventWords(evs) {
    const w = {'lead.created': 'each new lead', 'call.created': 'each call filed', 'call.analysed': 'each call analysed'};
    const xs = evs.map((e) => w[e]);
    if (xs.length <= 1) return xs.join('');
    return xs.slice(0, -1).join(', ') + ' and ' + xs[xs.length - 1];
  }

  function header(a, comment) {
    return [
      '# ' + comment,
      '# Made with the connector builder at ringtrail.in/integrations. Check every line against the',
      '# service\'s public documentation, then run: ringtrail-connect test ' + (a.id || '<id>')
    ];
  }

  function aboutLines(a, svc, min, scopes) {
    const out = [
      'id: ' + sc(a.id || 'my-connector'),
      'version: ' + sc(a.version || '1.0.0'),
      'engine: {min: ' + min + ', target: 2}',
      'name: ' + sc(a.name || 'My connector'),
      'kind: ' + a.kind,
      'setup: ' + (SETUPS.includes(a.setup) ? a.setup : 'self'),
      'scopes: ' + flow(scopes)
    ];
    if (a.kind === 'leads') out.push('lead_source: ' + sc(LEAD_SOURCES.includes(a.leadSource) ? a.leadSource : 'Portal'));
    return out;
  }

  function settingLines(settings) {
    if (!settings.length) return [];
    return ['settings:'].concat(settings.map((s) => '  - ' + flow(s)));
  }

  function stepsText(a, defaults) {
    let lines = String(a.steps || '').replace(/\r\n?/g, '\n').replace(/\t/g, '  ').split('\n').map((l) => l.replace(/\s+$/, ''));
    while (lines.length && !lines[0]) lines.shift();
    while (lines.length && !lines[lines.length - 1]) lines.pop();
    if (!lines.length) return defaults.map((s, i) => (i + 1) + '. ' + s).join('\n');
    const ind = Math.min(...lines.filter(Boolean).map((l) => l.match(/^ */)[0].length));
    lines = lines.map((l) => l.slice(ind));
    lines[0] = lines[0].replace(/^ +/, '');
    return lines.join('\n');
  }

  function copyLines(a, summary, steps) {
    return ['copy:', '  summary: ' + sc(summary)].concat(literal('steps', steps, 2));
  }

  // ---------------------------------------------------------------- leads and calls

  function inboundFiles(ctx) {
    const {a, svc, flat, err} = ctx;
    const kind = a.kind;
    const fields = FIELDS[kind];
    const specs = {};
    for (const f of fields) specs[f.key] = fieldSpec(a, f);

    // How it arrives
    if (!['json', 'form', 'query', 'form_json'].includes(a.format)) err('format', 'Choose how the service sends it.');
    if (a.format === 'form_json' && !PARAM_RE.test(a.formField)) err('formField', 'The form field\'s name: letters, digits, _ . and -.');
    const useItems = !flat && a.items;
    if (useItems && !segs(a.items).every((s) => SEG_RE.test(s))) err('items', 'A path like data.leads: names with a dot between them.');
    const ex = parseExample(a.example, a.format);
    if (ex.error) err('example', ex.error);

    // Paths
    const pathOk = (p) => (flat ? FLAT_RE.test(p) : segs(p).every((s) => SEG_RE.test(s)) && segs(p).length <= 12);
    const pathMsg = flat
      ? 'Field names, with a comma between them: letters, digits and _ - . [ ].'
      : 'Paths like lead.mobile: names with a dot between them, a number for a place in a list; a comma between several.';
    const used = [];   // [path, what] for clashes
    const use = (path, what, field) => {
      for (const [p, w] of used) {
        if (p === path) { err(field, 'It reads the same place as ' + w + ': each needs its own.'); return; }
        if (!flat && (p.startsWith(path + '.') || path.startsWith(p + '.'))) { err(field, 'It is inside ' + w + ' (' + p + '): each needs its own place.'); return; }
      }
      used.push([path, what]);
    };
    for (const f of fields) {
      const s = specs[f.key];
      const id = 'map-' + f.key;
      if (f.need && !s.paths.length) err(id, 'Needed: where is it in the message?');
      if (s.paths.length > 6) err(id, 'At most 6 places.');
      for (const p of s.paths) {
        if (!pathOk(p)) { err(id, pathMsg); break; }
      }
      for (const p of s.paths) use(p, '"' + f.label + '"', id);
      if (f.time && s.paths.length) {
        if (s.format === 'custom') {
          const why = layoutProblem(s.layout);
          if (why) err(id + '-layout', why);
        }
      }
      if (f.words && s.paths.length) {
        const seen = {};
        for (const w of f.words) {
          for (const x of s.words[w]) {
            if (x.length > 40 || !/^[^\s,{}"'][^,{}"']*$/.test(x) || /\s$/.test(x)) { err(id + '-' + w, 'Words with a comma between them, each at most 40 characters, without quotes or braces.'); break; }
            if (seen[x] && seen[x] !== w) { err(id + '-' + w, '"' + x + '" is already ' + seen[x] + '.'); break; }
            seen[x] = w;
          }
        }
        if (s.fallback && !f.words.includes(s.fallback)) err(id + '-fallback', 'Choose one of the list.');
      }
    }
    if (kind === 'leads' && !specs.phone.paths.length && !specs.email.paths.length) {
      err('map-phone', 'A lead needs a phone or an email: say where at least one is.');
    }

    // Extras (leads), ignore rules, fields never kept
    const extras = [];
    if (kind === 'leads') {
      a.extras.forEach((x, i) => {
        const label = String((x && x.label) || '').trim();
        const from = String((x && x.from) || '').trim();
        if (!label && !from) return;
        if (!label || label.length > 60 || !oneLine(label) || hasControl(label)) err('extra-' + i + '-label', 'A label, one line, at most 60 characters.');
        if (!from) err('extra-' + i + '-from', 'Where is it in the message?');
        else if (!pathOk(from)) err('extra-' + i + '-from', flat ? 'A field name: letters, digits and _ - . [ ].' : 'A path like lead.project.');
        else use(from, 'the line "' + label + '"', 'extra-' + i + '-from');
        if (extras.length >= 20) err('extra-' + i + '-label', 'At most 20 lines.');
        extras.push({label, from});
      });
    }
    const ignore = [];
    a.ignore.forEach((x, i) => {
      const field = String((x && x.field) || '').trim();
      const how = ['equals', 'in', 'empty'].includes(x && x.how) ? x.how : 'equals';
      const value = String((x && x.value) || '').trim();
      if (!field && !value) return;
      if (!field || !pathOk(field)) err('ignore-' + i + '-field', field ? (flat ? 'A field name.' : 'A path like type.') : 'Which field?');
      if (how === 'equals' && (!value || value.length > 100 || hasControl(value))) err('ignore-' + i + '-value', 'The value that marks it, at most 100 characters.');
      if (how === 'in' && (!list(value).length || list(value).length > 30)) err('ignore-' + i + '-value', 'The values, with a comma between them (at most 30).');
      ignore.push({field, how, value: how === 'in' ? list(value) : value});
    });
    if (ignore.length > 10) err('ignore-10-field', 'At most 10 rules.');
    const drop = words(a.drop);
    if (drop.length > 10) err('drop', 'At most 10 fields.');
    for (const d of drop) {
      if (!pathOk(d)) { err('drop', flat ? 'Field names, with a comma between them.' : 'Paths, with a comma between them.'); break; }
      if (used.some(([p]) => p === d || (!flat && (p.startsWith(d + '.') || d.startsWith(p + '.'))))) { err('drop', '"' + d + '" is read by the map: a field that is never kept can\'t also be read.'); break; }
    }

    // Who may send
    const settings = ctx.settings;
    const verify = {};
    let tokenLine = null;
    const check = ['address', 'query', 'header', 'signature', 'ringtrail'].includes(a.check) ? a.check : 'address';
    if (check !== a.check) err('check', 'Choose how Ringtrail knows it is from the service.');
    if (check === 'query' && !PARAM_RE.test(a.keyName)) err('keyName', 'The parameter\'s name: letters, digits, _ . and -.');
    if (check === 'header' && !HEADER_RE.test(a.keyName)) err('keyName', 'The header\'s name: letters, digits and -.');
    if (check === 'signature') {
      if (!HEADER_RE.test(a.sigHeader)) err('sigHeader', 'The header\'s name: letters, digits and -.');
      if (a.sigData === 'timestamp') {
        if (!HEADER_RE.test(a.sigTimestampHeader)) err('sigTimestampHeader', 'The header\'s name: letters, digits and -.');
        else if (a.sigTimestampHeader.toLowerCase() === a.sigHeader.toLowerCase()) err('sigTimestampHeader', 'The time comes in its own header.');
      }
      if (!['hex', 'base64'].includes(a.sigEncoding)) err('sigEncoding', 'Choose how the signature is written.');
      if (!['1m', '5m', '15m', '1h'].includes(a.sigWindow)) err('sigWindow', 'Choose how old a message may be.');
    }
    const fromService = a.secretFrom === 'service';
    if (check === 'query' || check === 'header') {
      const how = check === 'query'
        ? 'add it to the address you paste into ' + svc + ' (?' + a.keyName + '=…).'
        : svc + ' sends it in the ' + a.keyName + ' header.';
      settings.push(fromService
        ? {key: 'webhook_key', label: 'Webhook key', type: 'secret', required: true, help: 'From ' + svc + ': the key it adds to every message.'}
        : {key: 'webhook_key', label: 'Webhook key', type: 'secret', generate: true, help: 'Made when you connect and shown once: ' + how});
      tokenLine = check === 'query' ? {query: a.keyName, value: '{webhook_key}'} : {header: a.keyName, value: '{webhook_key}'};
    } else if (check === 'signature') {
      settings.push(fromService
        ? {key: 'signing_secret', label: 'Signing secret', type: 'secret', required: true, help: 'From ' + svc + ': the secret it signs each message with.'}
        : {key: 'signing_secret', label: 'Signing secret', type: 'secret', generate: true, help: 'Made when you connect and shown once: paste it into ' + svc + ' as the secret it signs with.'});
      Object.assign(verify, {hmac: 'sha256', key: '{signing_secret}', data: a.sigData === 'timestamp' ? '{timestamp}.{body}' : '{body}', header: a.sigHeader, encoding: a.sigEncoding});
      if (a.sigData === 'timestamp') Object.assign(verify, {timestamp_header: a.sigTimestampHeader, window: a.sigWindow});
      verify.required = true;
    } else if (check === 'ringtrail') {
      settings.push({key: 'signing_secret', label: 'Signing secret', type: 'secret', generate: true, help: 'Made when you connect and shown once. Sign each message with it (see the setup steps).'});
      Object.assign(verify, {hmac: 'sha256', key: '{signing_secret}', data: '{timestamp}.{body}', header: 'X-Ringtrail-Signature', encoding: 'hex',
        timestamp_header: 'X-Ringtrail-Timestamp', window: '5m', required: true});
    }
    const ranges = [];
    for (const r of words(a.senderRanges)) {
      const ip = ipv4(r);
      if (!ip) { err('senderRanges', '"' + r + '" isn\'t an IPv4 address or range like 203.0.113.0/24.'); break; }
      if (ip.n !== ip.net) { err('senderRanges', '"' + r + '": a range starts at its first address (' + ipText(ip.net) + '/' + ip.bits + ').'); break; }
      if (ip.bits < 8) { err('senderRanges', '"' + r + '" is far too wide.'); break; }
      ranges.push({text: r, ip});
    }
    if (ranges.length > 50) err('senderRanges', 'At most 50 ranges.');

    // Calls: numbers, agents, recordings
    const hosts = [];
    let recordingUrl = '';
    if (kind === 'calls') {
      if (a.askNumbers) settings.push({key: 'numbers', label: 'Your ' + svc + ' numbers', type: 'phones', max: 50, help: 'So a call the phone app also logs (from one of these numbers) isn\'t counted twice'});
      if (a.askAgents) settings.push({key: 'agents', label: 'Agents', type: 'user_map', advanced: true, help: 'Only agents whose ' + svc + ' number isn\'t their work number in Ringtrail: their number = the person'});
      if (specs.recording.paths.length) {
        const h = a.recordingHost.toLowerCase().replace(/^https:\/\//, '');
        const m = /^([^/]+)(\/.*)?$/.exec(h);
        if (!h) err('recordingHost', 'Needed with recordings: the host its recording links are on.');
        else if (!m || !HOST_RE.test(m[1]) || (m[2] && !/^\/[A-Za-z0-9._~\/-]*$/.test(m[2]))) {
          err('recordingHost', 'A host name like recordings.example.com, *.example.com or files.example.com/recordings/: no http://, no port, no address.');
        } else {
          const host = m[1] + (m[2] ? m[2].replace(/\/?$/, '/') : '');
          hosts.push(host);
          recordingUrl = 'https://' + m[1].replace(/^\*\./, 'rec.') + (m[2] ? m[2].replace(/\/?$/, '/') : '/recordings/') + 'CALL-1001.mp3';
        }
      }
    }
    if (a.askExtraFields && kind === 'leads') {
      settings.push({key: 'extra_fields', label: 'Extra fields', type: 'field_map', advanced: true, help: 'Your own fields to keep on the lead: their-field = the label it gets'});
    }
    if (a.ownRanges) settings.push({key: 'allowed_ips', label: 'Only from these addresses', type: 'ip_ranges', advanced: true, help: poss(svc) + ' addresses, if it gives you the list'});

    // ---- connector.yml
    const min = drop.length ? 2 : 1;
    const scopes = [kind === 'leads' ? 'leads.create' : 'calls.create'];
    const L = header(a, (a.name || 'This connector') + ': ' + (kind === 'leads' ? 'leads' : 'calls') + ' from ' + svc + ', as a webhook sends them.');
    L.push(...aboutLines(a, svc, min, scopes));
    L.push(...settingLines(settings));
    L.push('inbound:');
    L.push('  methods: ' + flow([a.format === 'query' ? 'GET' : 'POST']));
    L.push('  format: ' + (['json', 'form', 'query', 'form_json'].includes(a.format) ? a.format : 'json'));
    if (a.format === 'form_json') L.push('  field: ' + sc(a.formField));
    if (useItems) L.push('  items: ' + sc(a.items));
    if (tokenLine) L.push('  token: ' + flow(tokenLine));
    if (Object.keys(verify).length) { L.push('  verify:'); L.push(...block(verify, 4)); }
    const ips = {};
    if (ranges.length) { ips.list = ranges.map((r) => r.text); ips.required = true; }
    if (a.ownRanges) ips.setting = 'allowed_ips';
    if (Object.keys(ips).length) L.push('  ips: ' + flow(ips));
    L.push('  reply: {status: 200, body: "OK"}');
    if (hosts.length) { L.push('outbound:'); L.push('  hosts: ' + flow(hosts)); }
    L.push('map:');
    for (const f of fields) {
      const s = specs[f.key];
      if (!s.paths.length) continue;
      const from = s.paths.length === 1 ? s.paths[0] : s.paths;
      if (f.time) {
        const tf = TIME_FORMATS[s.format];
        const m = {from};
        const layout = s.format === 'custom' ? s.layout : tf.layout;
        if (layout) m.layout = layout;
        if (tf.zone) m.zone = s.zone;
        L.push('  ' + f.key + ': ' + (Object.keys(m).length === 1 ? flow(from) : flow(m)));
      } else if (f.words && (f.words.some((w) => s.words[w].length) || s.fallback)) {
        const values = {};
        for (const w of f.words) for (const x of s.words[w]) values[x] = w;
        for (const w of f.words) if (!(w in values)) values[w] = w;   // its own words still mean themselves
        const m = {from, values};
        if (s.fallback) m.default = s.fallback;
        L.push('  ' + f.key + ':');
        L.push('    from: ' + flow(from));
        L.push('    values: ' + flow(values));
        if (s.fallback) L.push('    default: ' + sc(s.fallback));
      } else {
        L.push('  ' + f.key + ': ' + flow(from));
      }
    }
    if (!fields.some((f) => specs[f.key].paths.length)) L.push('  external_id: id');
    if (extras.length) { L.push('extras:'); for (const x of extras) L.push('  - ' + flow({label: x.label || 'Label', from: x.from || 'field'})); }
    if (ignore.length) {
      L.push('ignore:');
      for (const r of ignore) {
        const o = {field: r.field || 'field'};
        if (r.how === 'equals') o.equals = r.value;
        else if (r.how === 'in') o.in = r.value;
        else o.empty = true;
        L.push('  - ' + flow(o));
      }
    }
    if (drop.length) L.push('drop: ' + flow(drop));
    const limits = {arrivals_per_min: a.arrivals, message_kb: a.messageKb};
    if (kind === 'calls') limits.recording_mb = a.recordingMb;
    if (hosts.length) limits.requests_per_min = a.requestsPerMin;
    L.push('limits: ' + flow(limits));
    L.push('budgets: ' + flow({[scopes[0]]: a.budget}));
    const summary = a.summary || defaultSummary(a, svc);
    ctx.summary = summary;
    ctx.steps = stepsText(a, inboundSteps(a, svc, check));
    ctx.hosts = hosts;
    ctx.check = check;
    ctx.ranges = ranges;
    L.push(...copyLines(a, summary, ctx.steps));
    const manifest = L.join('\n') + '\n';

    // ---- samples.yml
    const samples = inboundSamples(ctx, {fields, specs, extras, ignore, drop, check, ranges, recordingUrl, ex: ex.value, useItems});
    return {manifest, samples};
  }

  function inboundSteps(a, svc, check) {
    const where = a.format === 'query' ? 'the address it calls' : 'its webhook';
    const st = ['In ' + svc + ', open the settings for ' + where + ' (it may be called a webhook, callback URL or push URL).'];
    if (check === 'address') st.push('Paste this connection\'s address there, and save.');
    if (check === 'query') {
      st.push(a.secretFrom === 'service'
        ? 'Paste this connection\'s address there, add ?' + a.keyName + '= and ' + poss(svc) + ' key, and save. Here, enter the same key as Webhook key.'
        : 'Paste this connection\'s address there, add ?' + a.keyName + '= and the webhook key shown when you connected, and save.');
    }
    if (check === 'header') {
      st.push(a.secretFrom === 'service'
        ? 'Paste this connection\'s address there, and save. Here, enter the key ' + svc + ' sends in the ' + a.keyName + ' header as Webhook key.'
        : 'Paste this connection\'s address there. Add a header named ' + a.keyName + ', with the webhook key shown when you connected as its value, and save.');
    }
    if (check === 'signature') {
      st.push(a.secretFrom === 'service'
        ? 'Paste this connection\'s address there, and save. Copy ' + poss(svc) + ' signing secret and enter it here as Signing secret.'
        : 'Paste this connection\'s address there, paste the signing secret shown when you connected as its secret, and save.');
    }
    if (check === 'ringtrail') {
      st.push('Send each message to this connection\'s address. To sign it: HMAC-SHA256 of the Unix time, a dot and the exact body, with the signing secret shown when you connected, as hex in X-Ringtrail-Signature, and the same Unix time in X-Ringtrail-Timestamp.');
    }
    if (a.kind === 'calls' && a.askNumbers) {
      st.push('Here, enter your ' + svc + ' numbers.' + (a.askAgents ? ' Each telecaller\'s work number in Ringtrail should be their number on ' + svc + '; for anyone else, add them under More options › Agents.' : ''));
    }
    st.push('Send a test from ' + svc + '; real ' + (a.kind === 'leads' ? 'enquiries' : 'calls') + ' then show here under Recent as they come.');
    return st;
  }

  // The first ignore rule a message's item meets, or null.
  function ruleMet(item, rules, flat) {
    for (const r of rules) {
      if (!r.field) continue;
      const v = flat ? item[r.field] : getPath(item, r.field);
      const s = v === undefined || v === null ? '' : (typeof v === 'object' ? JSON.stringify(v) : String(v));
      if (r.how === 'empty' && s === '') return r;
      if (r.how === 'equals' && v !== undefined && v !== null && s === r.value) return r;
      if (r.how === 'in' && v !== undefined && v !== null && r.value.includes(s)) return r;
    }
    return null;
  }

  function inboundSamples(ctx, o) {
    const {a, svc, flat, err} = ctx;
    const kind = a.kind;
    const {fields, specs, extras, ignore, drop, check, ranges, recordingUrl, ex, useItems} = o;
    const mapOnly = check === 'header' || check === 'signature';   // a sample can't carry those headers
    const secretKey = check === 'query' || check === 'header' ? 'webhook_key' : (check === 'signature' || check === 'ringtrail' ? 'signing_secret' : '');
    const secret = 's3cret-sample-only';

    // The item of the example (or an empty one), and the message around it.
    let exItem = {};
    let exMessage = null;
    if (ex) {
      if (flat) exItem = clone(ex);
      else if (useItems) {
        const at = getPath(ex, a.items);
        if (Array.isArray(at) && isPlainObject(at[0])) exItem = clone(at[0]);
        else if (isPlainObject(at)) exItem = clone(at);
        else exItem = {};
        exMessage = clone(ex);
      } else exItem = clone(ex);
    }
    const put = (item, path, v) => { if (flat) item[path] = v === null ? '' : String(v); else setPath(item, path, v); };
    const del = (item, path) => { if (flat) delete item[path]; else delPath(item, path); };

    const t1 = {y: 2026, mo: 12, d: 10, h: 11, mi: 42, s: 5};
    const t2 = {y: 2026, mo: 12, d: 10, h: 11, mi: 43, s: 15};

    // The main message: every mapped field, made-up values.
    const item = clone(exItem);
    const want = {};
    for (const f of fields) {
      const s = specs[f.key];
      if (!s.paths.length) continue;
      for (const p of s.paths.slice(1)) del(item, p);
      const p = s.paths[0];
      if (f.time) {
        const ts = timeSample(s, f.key === 'ended_at' ? t2 : t1);
        put(item, p, ts.raw);
        want[f.key] = ts.want;
      } else if (f.words) {
        const w = f.key === 'status' ? 'answered' : 'inbound';
        put(item, p, s.words[w][0] || w);
        want[f.key] = w;
      } else if (f.key === 'recording') {
        if (recordingUrl) { put(item, p, recordingUrl); want.recording = recordingUrl; } else del(item, p);
      } else {
        put(item, p, f.value);
        want[f.key] = f.value;
      }
    }
    const answers = [];
    extras.forEach((x, i) => {
      if (!x.from || !x.label) return;
      const v = ['Green Acres', 'Second floor', 'Weekend visit', 'Home loan'][i % 4] + (i >= 4 ? ' ' + (i + 1) : '');
      put(item, x.from, v);
      answers.push({label: x.label, value: v});
    });
    if (answers.length) want.answers = answers;
    for (const r of ignore) {
      if (!r.field || specs && fields.some((f) => specs[f.key].paths.includes(r.field))) continue;
      if (r.how === 'empty') {
        const v = flat ? item[r.field] : getPath(item, r.field);
        if (v === undefined || v === null || v === '') put(item, r.field, 'yes');
      } else del(item, r.field);
    }
    for (const d of drop) put(item, d, 'test-key-not-real');
    const met = ruleMet(item, ignore, flat);
    if (met) err('ignore-' + ignore.indexOf(met) + '-field', 'This rule would also ignore a normal ' + (kind === 'leads' ? 'lead' : 'call') + ': it reads a field the map uses.');

    // A message around an item, encoded as the service sends it.
    const wrap = (it) => {
      if (flat || !useItems) return it;
      const m = exMessage ? clone(exMessage) : {};
      setPath(m, a.items, [it]);
      return m;
    };
    const encode = (msg) => {
      if (a.format === 'json') return {content_type: 'application/json', body: prettyJson(msg)};
      if (a.format === 'form_json') return {content_type: 'application/x-www-form-urlencoded', body: new URLSearchParams([[a.formField, JSON.stringify(msg)]]).toString()};
      if (a.format === 'form') return {content_type: 'application/x-www-form-urlencoded', body: new URLSearchParams(Object.entries(msg)).toString()};
      return {query: new URLSearchParams(Object.entries(msg)).toString()};
    };
    const insideIp = ranges.length ? ipText(ranges[0].ip.bits >= 31 ? ranges[0].ip.net : ranges[0].ip.net + 1) : '';
    const outsideIp = ['198.51.100.7', '192.0.2.77', '203.0.113.200', '100.64.0.9'].find((x) => !ranges.some((r) => inRange(ipv4(x).n, r.ip))) || '198.51.100.7';
    const method = a.format === 'query' ? 'GET' : 'POST';

    // A sample sent the way the service sends it. opts: {key: false|'wrong', sign: false|{...}, ip, settings}
    const direct = (name, it, wantV, opts) => {
      opts = opts || {};
      const s = {name, method};
      const enc = encode(wrap(it));
      let query = enc.query || '';
      if (check === 'query' && opts.key !== false) {
        const k = new URLSearchParams([[a.keyName, opts.key === 'wrong' ? 'not-the-key' : secret]]).toString();
        query = query ? k + '&' + query : k;
      }
      if (query) s.query = query;
      if (enc.content_type) { s.content_type = enc.content_type; s.body = enc.body; }
      const settings = Object.assign({}, secretKey ? {[secretKey]: secret} : {}, opts.settings || {});
      if (Object.keys(settings).length) s.settings = settings;
      if (check === 'ringtrail' && opts.sign !== false) s.sign = opts.sign || {secret};
      const ip = opts.ip || insideIp;
      if (ip) s.ip = ip;
      s.want = wantV;
      return s;
    };
    // A sample that tests the map only: an item, as a catch-up would bring it.
    const mapped = (name, it, wantV) => ({name, catch_up: true, body: prettyJson(it), want: wantV});
    const send = (name, it, wantV) => (mapOnly ? mapped(name + ' (the map only)', it, wantV) : direct(name, it, wantV));

    const word = kind === 'leads' ? 'lead' : 'call';
    const out = [];
    out.push(send(kind === 'leads' ? 'an enquiry, every field' : 'an answered call, every field', item, {[word]: want}));

    if (kind === 'leads') {
      const none = clone(item);
      for (const p of specs.phone.paths.concat(specs.email.paths)) del(none, p);
      put(none, specs.external_id.paths[0] || 'id', 'L-1002');
      if (!ruleMet(none, ignore, flat)) out.push(send('nothing to call or write to', none, {ignored: 'no phone number or email'}));
    } else {
      const missed = clone(item);
      put(missed, specs.external_id.paths[0] || 'id', 'CALL-1002');
      if (specs.customer.paths[0]) put(missed, specs.customer.paths[0], '9876543211');
      put(missed, specs.status.paths[0] || 'status', specs.status.words.missed[0] || 'missed');
      const w = {external_id: 'CALL-1002', customer: '9876543211', status: 'missed'};
      if (specs.direction.paths.length) { put(missed, specs.direction.paths[0], specs.direction.words.outbound[0] || 'outbound'); w.direction = 'outbound'; }
      if (specs.talk_s.paths.length) { put(missed, specs.talk_s.paths[0], 0); w.talk_s = 0; }
      if (specs.recording.paths.length) del(missed, specs.recording.paths[0]);
      if (!ruleMet(missed, ignore, flat)) out.push(send('a missed call', missed, {call: w}));
      const noid = clone(item);
      for (const p of specs.external_id.paths) del(noid, p);
      if (!ruleMet(noid, ignore, flat)) out.push(send('no call id', noid, {ignored: 'no call id'}));
    }

    ignore.forEach((r, i) => {
      if (!r.field) return;
      const it = clone(item);
      const v = r.how === 'equals' ? r.value : r.how === 'in' ? r.value[0] : '';
      put(it, r.field, v);
      const first = ruleMet(it, ignore, flat);
      if (first !== r) return;
      const what = r.how === 'empty' ? r.field + ' is empty' : r.field + ' is ' + v;
      out.push(send('ignored: ' + what + ' (rule ' + (i + 1) + ')', it, {ignored: 'ignored: ' + r.field}));
    });

    // Refusals, sent as the service sends.
    out.push(direct(method === 'POST' ? 'a GET isn\'t taken' : 'a POST isn\'t taken', item, {refused: 405},
      method === 'POST' ? {} : {}));
    const last = out[out.length - 1];
    last.method = method === 'POST' ? 'GET' : 'POST';
    if (method === 'POST') { delete last.body; delete last.content_type; } else { delete last.query; if (check === 'query') last.query = new URLSearchParams([[a.keyName, secret]]).toString(); }
    if (method === 'POST' && check === 'query') last.query = new URLSearchParams([[a.keyName, secret]]).toString();

    if (check === 'query') {
      out.push(direct('without the key, refused', item, {refused: 401}, {key: false}));
      out.push(direct('a wrong key is refused', item, {refused: 401}, {key: 'wrong'}));
    }
    if (check === 'header') out.push(direct('without the ' + a.keyName + ' header, refused', item, {refused: 401}));
    if (check === 'signature') out.push(direct('unsigned, refused', item, {refused: 401}));
    if (check === 'ringtrail') {
      out.push(direct('unsigned, refused', item, {refused: 401}, {sign: false}));
      out.push(direct('a wrong signature is refused', item, {refused: 401}, {sign: {secret: 'not-the-secret'}}));
      out.push(direct('an old signed time is refused', item, {refused: 401}, {sign: {secret, age: '10m'}}));
    }
    if (ranges.length) out.push(direct('from an address outside ' + poss(svc) + ' ranges, refused', item, {refused: 403}, {ip: outsideIp}));
    if (a.ownRanges) {
      // Only the admin's own ranges: an address in them (and in the service's, if listed) passes the
      // list; one outside them is refused.
      const own = ranges.length ? ranges[0].text : '203.0.113.0/24';
      const outside = ranges.length ? outsideIp : '198.51.100.7';
      if (ranges.length) {
        // the service's address, but not in the admin's own ranges
        const ownRange = ['192.0.2.0/24', '198.51.100.0/24', '203.0.113.0/24'].find((r) => !inRange(ipv4(insideIp).n, ipv4(r)));
        out.push(direct('from an address outside your own ranges, refused', item, {refused: 403}, {ip: insideIp, settings: {allowed_ips: ownRange}}));
      } else {
        out.push(direct('from an address outside your own ranges, refused', item, {refused: 403}, {ip: outside, settings: {allowed_ips: own}}));
      }
    }

    return samplesYaml(out, a);
  }

  function samplesYaml(out, a, head) {
    const L = head || [
      '# Samples for ' + (a.name || 'this connector') + ': messages with made-up names, numbers and ids, and what',
      '# each must give. Made by the builder from the map: compare each with a message from the',
      '# service\'s public documentation, and add one for every message type it sends.'
    ];
    for (const s of out) {
      L.push('- name: ' + sc(s.name));
      if (s.catch_up) L.push('  catch_up: true');
      if (s.method) L.push('  method: ' + s.method);
      if (s.query) L.push('  query: ' + dq(s.query));
      if (s.content_type) L.push('  content_type: ' + s.content_type);
      if (s.body !== undefined) {
        if (s.body.includes('\n') || s.content_type === 'application/json' || s.catch_up) L.push(...literal('body', s.body, 2));
        else L.push('  body: ' + dq(s.body));
      }
      if (s.settings) L.push('  settings: ' + flow(s.settings));
      if (s.event) { L.push('  event:'); L.push(...block(s.event, 4)); }
      if (s.sign) L.push('  sign: ' + flow(s.sign));
      if (s.ip) L.push('  ip: ' + s.ip);
      const w = s.want;
      if (Object.keys(w).every((k) => !isPlainObject(w[k]))) L.push('  want: ' + flow(w));
      else { L.push('  want:'); L.push(...block(w, 4)); }
    }
    return L.join('\n') + '\n';
  }

  // ---------------------------------------------------------------- events out

  const EVENT_DATA = {
    'lead.created': [
      {lead: {id: '6750a1b2c3d4e5f60', name: 'Asha Rao', phone: '+919876543210', email: 'asha@example.com', city: 'Pune',
        source: 'Portal', status: 'New', owner: 'Ravi', created_at: '2026-12-10T11:58:02Z'},
      want: {lead: {name: 'Asha Rao', phone: '+919876543210', city: 'Pune'}, call: null}, name: 'a new lead'},
      {lead: {id: '6750a1b2c3d4e5f61', name: 'Vikram Singh', email: 'vikram@example.com', source: 'Web Site', status: 'New',
        created_at: '2026-12-10T11:59:40Z'},
      want: {lead: {name: 'Vikram Singh', email: 'vikram@example.com'}}, name: 'a new lead with only an email'}
    ],
    'call.created': [
      {call: {id: '6750a1b2c3d4e5f98', number: '+919876543211', direction: 'Inbound', talk_s: 0, status: 'Not Held'},
        want: {lead: null, call: {direction: 'Inbound', talk_s: 0}}, name: 'a call filed'},
      {call: {id: '6750a1b2c3d4e5f97', lead_id: '6750a1b2c3d4e5f60', lead_name: 'Asha Rao', number: '+919876543210',
        direction: 'Outbound', talk_s: 95, status: 'Held', started_at: '2026-12-10T11:30:00Z', user: 'Ravi'},
      want: {call: {direction: 'Outbound', talk_s: 95}}, name: 'an outgoing call filed'}
    ],
    'call.analysed': [
      {call: {id: '6750a1b2c3d4e5f99', lead_id: '6750a1b2c3d4e5f60', lead_name: 'Asha Rao', number: '+919876543210',
        direction: 'Outbound', status: 'Held', outcome: 'interested', talk_s: 184, started_at: '2026-12-10T11:40:00Z',
        user: 'Ravi', summary: 'Wants a 2 BHK near the station; visit on Saturday.'},
      want: {lead: null, call: {outcome: 'interested', talk_s: 184, summary: 'Wants a 2 BHK near the station; visit on Saturday.'}}, name: 'a call analysed'},
      {call: {id: '6750a1b2c3d4e5f96', number: '+919876543212', direction: 'Inbound', status: 'Held', outcome: 'callback',
        talk_s: 41, user: 'Ravi', summary: 'Busy now; call back after 6.'},
      want: {call: {outcome: 'callback', talk_s: 41}}, name: 'another call analysed'}
    ]
  };

  function eventFiles(ctx) {
    const {a, svc, err} = ctx;
    const settings = ctx.settings;
    if (!a.events.length) err('events', 'Choose at least one event to send.');
    let host = '';
    let url = '';
    if (a.dest === 'fixed') {
      let u = null;
      try { u = new URL(a.url); } catch (e) { u = null; }
      if (!a.url) err('url', 'The address to send to, starting with https://.');
      else if (!u || u.protocol !== 'https:') err('url', 'An https:// address.');
      else if (u.username || u.password || u.port) err('url', 'No user, password or port in the address.');
      else if (!HOST_RE.test(u.hostname) || u.hostname.startsWith('*.')) err('url', 'A host name like api.example.com, not an IP address or localhost.');
      else if (/[{}"\s]/.test(a.url) || a.url.length > 300) err('url', 'At most 300 characters, without spaces, quotes or braces.');
      else { host = u.hostname; url = a.url; }
      if (a.destKey === 'header' && !HEADER_RE.test(a.destKeyName)) err('destKeyName', 'The header\'s name: letters, digits and -.');
      if (a.destKey === 'query' && !PARAM_RE.test(a.destKeyName)) err('destKeyName', 'The parameter\'s name: letters, digits, _ . and -.');
      if (a.destKey === 'header' && (a.destKeyPrefix.length > 20 || /[{}"\r\n]/.test(a.destKeyPrefix))) err('destKeyPrefix', 'At most 20 characters, like "Bearer ".');
    } else if (a.dest !== 'setting') err('dest', 'Choose where to send them.');
    const fixed = a.dest === 'fixed';
    const keyed = fixed && (a.destKey === 'header' || a.destKey === 'query');
    if (!fixed) settings.push({key: 'url', label: 'Send to', type: 'https_url', required: true, help: 'Your system\'s address: https only, a name, not an IP address.'});
    if (keyed) settings.push({key: 'api_key', label: 'API key', type: 'secret', required: true, help: 'Your ' + svc + ' API key: sent only to ' + (host || 'its host') + '.'});
    if (a.sign) settings.push({key: 'signing_secret', label: 'Signing secret', type: 'secret', generate: true, help: 'Made when you connect and shown once: check each message\'s X-Ringtrail-Signature with it.'});

    const evs = a.events.length ? a.events : ['lead.created'];
    const scopes = [];
    if (evs.includes('lead.created')) scopes.push('leads.read');
    if (evs.some((e) => e.startsWith('call.'))) scopes.push('calls.read');
    scopes.push('events.send');

    const L = header(a, (a.name || 'This connector') + ': Ringtrail\'s events sent to ' + (fixed ? svc : 'an address the admin gives') + '.');
    L.push(...aboutLines(a, svc, 2, scopes));
    L.push('on: ' + flow(evs));
    L.push(...settingLines(settings));
    L.push('outbound:');
    L.push('  hosts: ' + flow([fixed ? (host || 'api.example.com') : '{url.host}']));
    if (keyed && host) {
      const auth = {hosts: [host]};
      if (a.destKey === 'header') auth.header = {[a.destKeyName]: a.destKeyPrefix + '{api_key}'};
      else auth.query = {[a.destKeyName]: '{api_key}'};
      L.push('  auth:');
      L.push('    - ' + flow(auth));
    }
    L.push('send:');
    L.push('  method: POST');
    L.push('  url: ' + dq(fixed ? (url || 'https://api.example.com/') : '{url}'));
    L.push('  body:');
    L.push('    v: 1');
    L.push('    event: "{event.type}"');
    L.push('    id: "{event.id}"');
    L.push('    at: "{event.at}"');
    L.push('    lead: "{lead}"');
    L.push('    call: "{call}"');
    L.push('  headers: {Ringtrail-Event: "{event.id}"}');
    if (a.sign) {
      L.push('  sign: {hmac: sha256, key: "{signing_secret}", data: "{timestamp}.{body}", header: X-Ringtrail-Signature,');
      L.push('         timestamp_header: X-Ringtrail-Timestamp}');
    }
    L.push('limits: ' + flow({sends_per_min: a.sendsPerMin}));
    L.push('budgets: ' + flow({'events.send': a.budget}));
    const summary = a.summary || defaultSummary(a, svc);
    ctx.summary = summary;
    ctx.steps = stepsText(a, eventSteps(a, svc, evs));
    ctx.hosts = [fixed ? host : '{url.host}'];
    L.push(...copyLines(a, summary, ctx.steps));
    const manifest = L.join('\n') + '\n';

    // samples.yml
    const settingsFor = (u) => {
      const s = {};
      if (!fixed) s.url = u;
      if (keyed) s.api_key = 'test-key-not-real';
      if (a.sign) s.signing_secret = 'whsec_sample_only';
      return s;
    };
    const urls = ['https://hooks.example.com/ringtrail?from=crm', 'https://crm.example.org/in/rt', 'https://hooks.example.com/rt'];
    const out = [];
    let n = 41;
    const one = (type, d, u, withHeaders) => {
      const id = n++;
      const ev = {id, type};
      if (d.lead) ev.lead = d.lead;
      if (d.call) ev.call = d.call;
      const body = Object.assign({}, withHeaders ? {v: 1} : {}, {event: type, id: 'evt_' + id}, withHeaders ? {at: '2026-12-10T12:00:00Z'} : {}, d.want);
      const sent = {};
      if (!fixed || a.destKey !== 'query') sent.url = fixed ? url : u;
      sent.body = body;
      if (withHeaders) sent.headers = {'Ringtrail-Event': 'evt_' + id, 'Content-Type': 'application/json'};
      const s = {name: d.name, settings: settingsFor(u), event: ev, want: {sent}};
      out.push(s);
    };
    evs.forEach((e, i) => one(e, EVENT_DATA[e][0], urls[i % urls.length], i === 0));
    one(evs[0], EVENT_DATA[evs[0]][1], urls[2], false);
    if (!fixed) out.push({name: 'an inside address is never reached', settings: settingsFor('https://localhost/hook'), event: {id: n++, type: evs[0], [evs[0].startsWith('lead') ? 'lead' : 'call']: {id: 'x'}}, want: {not_allowed: true}});
    out.push({name: 'an event it doesn\'t send', settings: settingsFor(urls[2]), event: {id: n++, type: 'lead.updated', lead: {id: 'x'}}, want: {skipped: true}});
    const samples = samplesYaml(out, a, [
      '# Samples for ' + (a.name || 'this connector') + ': Ringtrail\'s events, with made-up people and numbers,',
      '# and what ' + (fixed ? svc : 'the address') + ' receives for each.'
    ]);
    return {manifest, samples};
  }

  function eventSteps(a, svc, evs) {
    const st = [];
    const what = eventWords(evs);
    const shape = '{"v": 1, "event": "' + evs[0] + '", "id": "evt_…", "at": "…", "lead": {…}, "call": {…}}';
    if (a.dest === 'fixed') {
      st.push((a.destKey !== 'none' ? 'Enter your ' + svc + ' API key. ' : '') + 'Ringtrail sends ' + svc + ' a POST with a JSON body for ' + what + ': ' + shape + '.');
    } else {
      st.push('Enter your system\'s address (https). Ringtrail sends it a POST with a JSON body for ' + what + ': ' + shape + '.');
    }
    if (a.sign) {
      st.push('Keep the signing secret shown when you connect. Each message has X-Ringtrail-Timestamp (Unix time) and X-Ringtrail-Signature: the HMAC-SHA256, as hex, of the timestamp, a dot and the exact body. Refuse a message whose signature doesn\'t match or whose time is more than 5 minutes off.');
    }
    st.push('Answer 2xx when you have it; anything else is sent again later. The same Ringtrail-Event header means the same event, so keep the first.');
    return st;
  }

  // ---------------------------------------------------------------- guide.md

  function guide(ctx) {
    const {a, svc} = ctx;
    const kind = a.kind;
    const md = [];
    md.push('# ' + (a.name || 'My connector'), '');
    md.push(ctx.summary || defaultSummary(a, svc), '');
    const kindWord = kind === 'events' ? 'Sends out: **events**' : 'Brings in: **' + kind + '**';
    md.push(kindWord + (a.maker ? ' · Made by **' + a.maker + '**' : ''), '');
    md.push('## Set it up', '');
    md.push(ctx.steps || '', '');
    md.push('## What it asks for', '');
    if (!ctx.settings.length) md.push('Nothing: press Connect.', '');
    else {
      md.push('| Setting | What it is | |', '|---|---|---|');
      for (const s of ctx.settings) {
        const what = {secret: 'a secret, kept encrypted', toggle: 'on or off', ip_ranges: 'address ranges', phones: 'phone numbers',
          user_map: 'people matched to your users', field_map: 'fields kept on the lead', https_url: 'an https address'}[s.type] || s.type;
        const notes = [];
        if (s.required) notes.push('required');
        if (s.advanced) notes.push('under More options');
        if (s.help) notes.push(s.help);
        md.push('| ' + s.label + ' | ' + what + ' | ' + notes.join('. ').replace(/\|/g, '\\|') + ' |');
      }
      md.push('');
    }
    if (kind !== 'events') {
      md.push('## Who may send', '');
      md.push('Every connection has its own secret address; a message to any other address is never read.');
      const c = ctx.check;
      if (c === 'query') md.push('- ' + svc + ' adds the webhook key to the address (`?' + a.keyName + '=…`).');
      if (c === 'header') md.push('- ' + svc + ' sends the webhook key in the `' + a.keyName + '` header.');
      if (c === 'signature') md.push('- A signature: HMAC-SHA256 in `' + a.sigHeader + '`, checked on every message' + (a.sigData === 'timestamp' ? ', no older than ' + ({'1m': '1 minute', '5m': '5 minutes', '15m': '15 minutes', '1h': 'an hour'}[a.sigWindow] || a.sigWindow) : '') + '.');
      if (c === 'ringtrail') md.push('- A signature: HMAC-SHA256 in `X-Ringtrail-Signature`, checked on every message, no older than 5 minutes.');
      if (ctx.ranges && ctx.ranges.length) md.push('- Only from ' + poss(svc) + ' own addresses: ' + ctx.ranges.map((r) => '`' + r.text + '`').join(', ') + '.');
      if (a.ownRanges) md.push('- Only from your own address ranges, when you list them under More options.');
      md.push('- Only ' + (a.format === 'query' ? 'GET' : 'POST') + ' requests.', '');
    }
    md.push('## What it reaches', '');
    if (kind === 'events') {
      md.push('- ' + (a.dest === 'fixed' ? '`' + (ctx.hosts[0] || 'its host') + '`' : 'the host of the address you give'), '');
      md.push('Over HTTPS only, never an address inside your network; for sending events.', '');
    } else if (ctx.hosts && ctx.hosts.length) {
      md.push(...ctx.hosts.map((h) => '- `' + h + '`'), '');
      md.push('Over HTTPS only, for call recordings.', '');
    } else {
      md.push('Nothing: it only receives.', '');
    }
    md.push('## Limits', '');
    if (kind === 'events') {
      md.push('- Up to ' + a.sendsPerMin + ' events sent a minute.');
      md.push('- ' + a.budget + ' events sent a day (Ringtrail can raise it for you).');
    } else {
      md.push('- Up to ' + a.arrivals + ' messages a minute, ' + a.messageKb + ' KB each.');
      if (kind === 'calls') md.push('- Recordings up to ' + a.recordingMb + ' MB.');
      md.push('- ' + a.budget + ' ' + kind + ' a day (Ringtrail can raise it for you).');
    }
    return md.join('\n') + '\n';
  }

  return {
    generate, normalize, slug, examplePaths, parseExample, layoutProblem, formatLayout, timeSample,
    FIELDS, ZONES, TIME_FORMATS, LEAD_SOURCES, STATUS, DIRECTION, EVENTS, DEFAULTS, LIMIT_DEFAULTS
  };
});
