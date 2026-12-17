// The builder's own test (not linked from any page): each case below goes through the same
// generate() the page uses, into a folder, and `ringtrail-connect test` must pass it with every
// sample and no problem or warning. Then its .zip must unzip to the same files, and its review
// code must decode (with python3 -I, as Ringtrail's import does) to the same files.
//
//   node site/tests/run.mjs /path/to/ringtrail-connect [case-name …]
//
// Scratch folders go under $TMPDIR.
import {createRequire} from 'node:module';
import {execFileSync, spawnSync} from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import zlib from 'node:zlib';
import {fileURLToPath} from 'node:url';

const require = createRequire(import.meta.url);
const here = path.dirname(fileURLToPath(import.meta.url));
const RTGen = require('../assets/generate.js');
const RTZip = require('../assets/zip.js');
const RTReview = require('../assets/review.js');
const {cases, invalid} = require('./cases.js');

const tool = process.argv[2] || process.env.RINGTRAIL_CONNECT;
if (!tool) {
  console.error('usage: node site/tests/run.mjs <ringtrail-connect binary> [case …]');
  process.exit(2);
}
const only = process.argv.slice(3);
const scratch = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-builder-'));
const icon = fs.readFileSync(path.join(here, 'icon-sample.svg'), 'utf8');

const DECODE = [
  'import base64, gzip, json, sys',
  'code = sys.stdin.read().strip()',
  'assert code.startswith("rtc1."), "no rtc1. prefix"',
  'b = code[5:]',
  'data = json.loads(gzip.decompress(base64.urlsafe_b64decode(b + "=" * (-len(b) % 4))))',
  'json.dump(data, sys.stdout)'
].join('\n');

let failed = 0;
const fail = (name, why) => { failed++; console.log('FAIL  ' + name + '\n      ' + why.replace(/\n/g, '\n      ')); };

for (const c of cases) {
  if (only.length && !only.includes(c.name)) continue;
  const answers = Object.assign({}, c.answers, c.icon ? {icon, iconName: 'icon.svg'} : {});
  const g = RTGen.generate(answers);
  if (g.errors.length) { fail(c.name, 'the builder says: ' + JSON.stringify(g.errors)); continue; }
  const dir = path.join(scratch, c.name, g.id);
  fs.mkdirSync(dir, {recursive: true});
  for (const f of g.files) fs.writeFileSync(path.join(dir, f.name), f.text);

  // ringtrail-connect test
  const r = spawnSync(tool, ['test', dir], {encoding: 'utf8', timeout: 120000});
  const out = (r.stdout || '') + (r.stderr || '');
  const m = /: (\d+) of (\d+) samples pass/.exec(out);
  const bad = out.split('\n').filter((l) => /^(FAIL|problem:|warning:)/.test(l) || /^ringtrail-connect:/.test(l));
  if (r.status !== 0 || !m || m[1] !== m[2] || bad.length) {
    fail(c.name, 'ringtrail-connect test (exit ' + r.status + '):\n' + out.trim() + '\n(files in ' + dir + ')');
    continue;
  }

  // The .zip unzips to the same files, in a folder named after the id.
  const zipPath = path.join(scratch, c.name, g.id + '.zip');
  fs.writeFileSync(zipPath, RTZip.zip(g.files.map((f) => ({name: g.id + '/' + f.name, text: f.text})), new Date(2026, 11, 10, 12, 0, 0)));
  const unz = path.join(scratch, c.name, 'unzipped');
  try {
    execFileSync('unzip', ['-q', '-o', zipPath, '-d', unz], {stdio: 'pipe'});
    execFileSync('unzip', ['-tq', zipPath], {stdio: 'pipe'});
  } catch (e) { fail(c.name, 'unzip: ' + (e.stderr || e.message)); continue; }
  const got = fs.readdirSync(path.join(unz, g.id)).sort();
  const names = g.files.map((f) => f.name).sort();
  if (JSON.stringify(got) !== JSON.stringify(names)) { fail(c.name, 'the zip holds ' + got + ', not ' + names); continue; }
  const diff = g.files.find((f) => fs.readFileSync(path.join(unz, g.id, f.name), 'utf8') !== f.text);
  if (diff) { fail(c.name, 'the zip\'s ' + diff.name + ' differs'); continue; }

  // The review code decodes to the same files.
  const code = await RTReview.makeCode(g.id, answers.version || '1.0.0', g.files, async (b) => zlib.gzipSync(b));
  const py = spawnSync('python3', ['-I', '-c', DECODE], {input: code, encoding: 'utf8', timeout: 30000});
  if (py.status !== 0) { fail(c.name, 'python3 couldn\'t decode the review code: ' + py.stderr); continue; }
  const decoded = JSON.parse(py.stdout);
  const want = {};
  for (const f of g.files) want[f.name] = f.text;
  if (decoded.id !== g.id || decoded.version !== (answers.version || '1.0.0') || JSON.stringify(decoded.files) !== JSON.stringify(want)) {
    fail(c.name, 'the review code decodes to something else');
    continue;
  }
  const body = RTReview.requestBody({name: 'Test', phone: '+91 98765 43210', email: 'test@example.com', account: 'acme.ringtrail.in'}, g.id, '1.0.0', code);
  if (body.error) { fail(c.name, 'the form would refuse it: ' + body.error); continue; }
  const joined = Object.keys(body.body).filter((k) => /^code_\d+$/.test(k)).sort((x, y) => Number(x.slice(5)) - Number(y.slice(5))).map((k) => body.body[k]).join('');
  if (joined !== code || Object.keys(body.body).filter((k) => k.startsWith('code_')).some((k) => body.body[k].length > RTReview.PIECE)) {
    fail(c.name, 'the code\'s pieces don\'t put back together');
    continue;
  }
  console.log('ok    ' + c.name.padEnd(30) + ' ' + m[0].slice(2) + ', zip ok, review code ok (' + code.length + ' chars, ' +
    Math.ceil(code.length / RTReview.PIECE) + ' pieces)');
}

// Answers the builder must refuse, each with a message on the right field.
for (const c of invalid) {
  if (only.length && !only.includes(c.name)) continue;
  const g = RTGen.generate(c.answers);
  const hit = g.errors.find((e) => e.field === c.field);
  if (!hit) fail(c.name, 'expected a message on ' + c.field + ', got ' + JSON.stringify(g.errors));
  else console.log('ok    ' + c.name.padEnd(30) + ' refused: ' + c.field + ': ' + hit.message);
}

// The form's limits: a code over 30 pieces is refused with the message to send the .zip.
{
  const long = 'rtc1.' + 'A'.repeat(RTReview.PIECE * RTReview.PIECES);
  const r = RTReview.requestBody({name: 'x'}, 'x', '1.0.0', long);
  if (r.error !== RTReview.TOO_BIG) fail('too-big-code', 'a code of 31 pieces wasn\'t refused');
  else console.log('ok    too-big-code                   refused: ' + r.error);
  const fine = 'rtc1.' + 'A'.repeat(RTReview.PIECE * 3);
  const r2 = RTReview.requestBody({name: 'x'}, 'x', '1.0.0', fine);
  if (r2.error || !r2.body.code_4 || r2.body.code_5) fail('pieces', 'expected 4 pieces');
  else console.log('ok    pieces                         a code of ' + fine.length + ' characters is code_1 to code_4');
  const e = RTReview.checkForm({name: 'A', phone: '12ab', email: 'nope', account: ''});
  if (!e.phone || !e.email || !e.account || e.name) fail('form-checks', JSON.stringify(e));
  else console.log('ok    form-checks                    phone, email and account refused');
  const e2 = RTReview.checkForm({name: 'A', phone: '+91 98765-43210', email: 'a@example.com', account: 'acme.ringtrail.in'});
  if (Object.keys(e2).length) fail('form-checks-ok', JSON.stringify(e2));
}

console.log(failed ? '\n' + failed + ' failed (scratch: ' + scratch + ')' : '\nall passed (scratch: ' + scratch + ')');
process.exit(failed ? 1 : 0);
