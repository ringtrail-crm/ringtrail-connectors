/* The review code, and what the "Send it for review" form posts. Pure functions: the page
   passes gzip from CompressionStream, site/tests/run.mjs passes Node's zlib.

   A review code is "rtc1." + base64url, without padding, of the gzip of UTF-8 JSON:
     {"id": <id>, "version": <version>, "files": {"connector.yml": …, "samples.yml": …, "guide.md": …,
      "icon.svg": … (only with an SVG icon)}}
   Ringtrail's import reads exactly that: base64url (padding put back), gunzip, JSON. */
(function (root, factory) {
  'use strict';
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.RTReview = api;
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  const NAMES = ['connector.yml', 'samples.yml', 'guide.md', 'icon.svg'];
  const PIECE = 480;        // characters in one code_N field
  const PIECES = 30;        // code_N fields at most
  const BODY_MAX = 30 * 1024;
  const TOO_BIG = 'This connector is too big to send here: download the .zip and send it to your Ringtrail contact.';

  function b64url(bytes) {
    let bin = '';
    for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    const b64 = typeof btoa === 'function' ? btoa(bin) : Buffer.from(bin, 'binary').toString('base64');
    return b64.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }

  // The code's JSON: only the four names, in this order.
  function payload(id, version, files) {
    const byName = {};
    for (const f of files) byName[f.name] = f.text;
    const out = {};
    for (const n of NAMES) if (typeof byName[n] === 'string') out[n] = byName[n];
    return JSON.stringify({id: id, version: version, files: out});
  }

  // gzip: async (Uint8Array) -> Uint8Array
  async function makeCode(id, version, files, gzip) {
    const bytes = await gzip(new TextEncoder().encode(payload(id, version, files)));
    return 'rtc1.' + b64url(bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes));
  }

  // The browser's gzip, from CompressionStream.
  async function browserGzip(bytes) {
    const stream = new Blob([bytes]).stream().pipeThrough(new CompressionStream('gzip'));
    return new Uint8Array(await new Response(stream).arrayBuffer());
  }

  // {pieces} or {error}: the code cut into code_1…code_30 of at most 480 characters.
  function pieces(code) {
    const out = [];
    for (let i = 0; i < code.length; i += PIECE) out.push(code.slice(i, i + PIECE));
    if (out.length > PIECES) return {error: TOO_BIG};
    return {pieces: out};
  }

  // The JSON body the form posts, or {error}.
  function requestBody(form, id, version, code) {
    const p = pieces(code);
    if (p.error) return {error: p.error};
    const body = {
      name: form.name || '', phone: form.phone || '', email: form.email || '', account: form.account || '',
      message: form.message || '', connector: id, version: version, website: form.website || ''
    };
    p.pieces.forEach((s, i) => { body['code_' + (i + 1)] = s; });
    const text = JSON.stringify(body);
    if (new TextEncoder().encode(text).length >= BODY_MAX) return {error: TOO_BIG};
    return {body: body, text: text};
  }

  // What's wrong with what the visitor typed: {field: message}.
  function checkForm(form) {
    const e = {};
    const name = String(form.name || '').trim();
    const phone = String(form.phone || '').trim();
    const email = String(form.email || '').trim();
    const account = String(form.account || '').trim();
    const message = String(form.message || '');
    if (!name) e.name = 'Your name, so we know who to reply to.';
    else if (name.length > 100) e.name = 'At most 100 characters.';
    const digits = phone.replace(/\D/g, '');
    if (!phone) e.phone = 'A phone number we can call or message you on.';
    else if (!/^\+?[0-9 ().-]+$/.test(phone) || digits.length < 8 || digits.length > 15) e.phone = 'That doesn\'t look like a phone number: digits, with + and spaces if you like.';
    if (!email) e.email = 'Your email, for our reply.';
    else if (email.length > 200 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) e.email = 'That doesn\'t look like an email address.';
    if (!account) e.account = 'Your Ringtrail address (like acme.ringtrail.in) or your company\'s name.';
    else if (account.length > 200) e.account = 'At most 200 characters.';
    if (message.length > 2000) e.message = 'At most 2000 characters.';
    return e;
  }

  return {NAMES, PIECE, PIECES, BODY_MAX, TOO_BIG, payload, makeCode, browserGzip, b64url, pieces, requestBody, checkForm};
});
