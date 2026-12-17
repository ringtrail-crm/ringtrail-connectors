"""Renders every page in a real browser and drives the builder, as a visitor would.

Run inside the Playwright image (it serves site/ itself, on a free port):

  docker run --rm --network host -u "$(id -u):$(id -g)" -e HOME=/work \
    -v "$PWD/site:/site:ro" -v <scratch>:/work -v <shots>:/shots \
    -v <folder with ringtrail-connect-linux-amd64>:/tool:ro \
    mcr.microsoft.com/playwright/python:v1.66.0-noble python3 /site/tests/browser.py

Checks: no console errors, no page errors, no Content Security Policy violations, no sideways scrolling
at 375 and 1280 pixels wide; the builder's .zip unzips to the files it shows and passes
`ringtrail-connect test`; its review code decodes to the same files; the send form posts the code in
pieces. Screenshots go to /shots. Exits 1 on any failure.
"""
import base64
import gzip
import json
import os
import socket
import subprocess
import sys
import time
import urllib.request
import zipfile

from playwright.sync_api import sync_playwright

SITE, WORK, SHOTS, TOOL = '/site', '/work', '/shots', '/tool/ringtrail-connect-linux-amd64'
PAGES = [('index', ''), ('build', 'build/'), ('go', 'go/'), ('download', 'download/')]
WIDTHS = [(375, 812), (1280, 900)]
CSP_WATCH = """
window.__csp = [];
document.addEventListener('securitypolicyviolation', (e) => {
  window.__csp.push(e.violatedDirective + ' ' + (e.blockedURI || '') + ' ' + (e.sourceFile || '') + ':' + (e.lineNumber || ''));
});
"""

failures = []


def fail(what, why):
    failures.append(what + ': ' + why)
    print('FAIL  ' + what + '\n      ' + why, flush=True)


def ok(what, note=''):
    print('ok    ' + what + ('  ' + note if note else ''), flush=True)


def free_port():
    s = socket.socket()
    s.bind(('127.0.0.1', 0))
    port = s.getsockname()[1]
    s.close()
    return port


def decode(code):
    assert code.startswith('rtc1.'), 'no rtc1. prefix'
    b = code[5:]
    return json.loads(gzip.decompress(base64.urlsafe_b64decode(b + '=' * (-len(b) % 4))))


def wait_until(page, js, timeout):
    """Polls a JavaScript expression from outside the page: the page's CSP rightly refuses eval."""
    end = time.time() + timeout / 1000
    while time.time() < end:
        if page.evaluate(js):
            return
        time.sleep(0.1)
    raise TimeoutError('still false after %d ms: %s' % (timeout, js))


def watch(page, log):
    page.on('console', lambda m: log.append('console ' + m.type + ': ' + m.text) if m.type in ('error', 'warning') else None)
    page.on('pageerror', lambda e: log.append('page error: ' + str(e)))
    page.on('requestfailed', lambda r: log.append('request failed: ' + r.url) if r.url.startswith(BASE) else None)


def settle(page):
    page.wait_for_load_state('networkidle')
    page.wait_for_timeout(400)


def check_clean(page, log, what):
    csp = page.evaluate('window.__csp')
    problems = log + ['CSP: ' + c for c in csp]
    wide = page.evaluate('[document.documentElement.scrollWidth, window.innerWidth]')
    if wide[0] > wide[1]:
        problems.append('scrolls sideways: %d px wide in %d' % (wide[0], wide[1]))
    if problems:
        fail(what, '\n'.join(problems))
    else:
        ok(what, 'no console errors, no CSP violations, no sideways scroll')


def preview_files(page):
    return page.evaluate("""() => [...document.querySelectorAll('#tabs [role=tab]')].map((b, i) =>
        [b.dataset.file, document.getElementById('file-' + i).textContent])""")


def run_tool(folder, what):
    if not os.path.exists(TOOL):
        ok(what + ': tool', 'skipped (no tool mounted)')
        return
    r = subprocess.run([TOOL, 'test', folder], capture_output=True, text=True, timeout=120)
    out = r.stdout + r.stderr
    bad = [l for l in out.splitlines() if l.startswith('FAIL') or 'problem:' in l or 'warning:' in l or l.startswith('ringtrail-connect:')]
    summary = [l.strip() for l in out.splitlines() if ' of ' in l and 'pass' in l]
    if r.returncode != 0 or bad or not summary:
        fail(what + ': ringtrail-connect test', 'exit %d\n%s' % (r.returncode, out[-3000:]))
    else:
        ok(what + ': ringtrail-connect test', summary[-1])


def download_and_test(page, name):
    files = dict(preview_files(page))
    with page.expect_download(timeout=15000) as dl:
        page.click('#download')
    d = dl.value
    path = os.path.join(WORK, d.suggested_filename)
    d.save_as(path)
    with zipfile.ZipFile(path) as z:
        if z.testzip() is not None:
            fail(name + ': zip', 'a file in it is damaged')
            return None
        names = z.namelist()
        folder = names[0].split('/')[0]
        got = {n.split('/', 1)[1]: z.read(n).decode('utf-8') for n in names}
        z.extractall(WORK)
    if got != files:
        fail(name + ': zip', 'unzips to other files than the preview shows: %s vs %s' % (sorted(got), sorted(files)))
        return None
    ok(name + ': zip', '%s unzips to the %d files shown (%s)' % (d.suggested_filename, len(got), ', '.join(sorted(got))))
    run_tool(os.path.join(WORK, folder), name)
    return folder, files


def review_code(page, name, files, folder):
    wait_until(page, "document.getElementById('send-code').value.startsWith('rtc1.')", 10000)
    page.click('#copy-code')
    page.wait_for_timeout(300)
    clip = page.evaluate('navigator.clipboard.readText()')
    shown = page.input_value('#send-code')
    if clip != shown:
        fail(name + ': review code', 'the copied code is not the one shown under "Send it for review"')
        return None
    data = decode(clip)
    if data['id'] != folder or data['files'] != files:
        fail(name + ': review code', 'decodes to other files')
        return None
    ok(name + ': review code', '%d characters, decodes to the same %d files' % (len(clip), len(files)))
    return clip


def main():
    global BASE
    os.makedirs(SHOTS, exist_ok=True)
    port = free_port()
    server = subprocess.Popen([sys.executable, '-m', 'http.server', str(port), '--bind', '127.0.0.1', '--directory', SITE],
                              stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    BASE = 'http://127.0.0.1:%d/' % port
    for _ in range(50):
        try:
            urllib.request.urlopen(BASE, timeout=2).read()
            break
        except OSError:
            time.sleep(0.2)
    try:
        txt = urllib.request.urlopen(BASE + 'llms.txt', timeout=5)
        body = txt.read().decode('utf-8')
        if txt.headers.get_content_type() != 'text/plain' or '{{TOOL_TAG}}' not in body:
            fail('llms.txt', 'not text/plain, or no {{TOOL_TAG}}')
        else:
            ok('llms.txt', 'text/plain, %d lines' % body.count('\n'))
        with sync_playwright() as p:
            browser = p.chromium.launch()
            pages(browser)
            builder(browser)
            browser.close()
    finally:
        server.terminate()
    print('\n' + ('all passed' if not failures else '%d failed' % len(failures)))
    sys.exit(1 if failures else 0)


def pages(browser):
    for scheme in ('light', 'dark'):
        for w, h in WIDTHS:
            if scheme == 'dark' and w != 1280:
                continue
            ctx = browser.new_context(viewport={'width': w, 'height': h}, color_scheme=scheme)
            ctx.add_init_script(CSP_WATCH)
            for name, path in PAGES:
                page = ctx.new_page()
                log = []
                watch(page, log)
                page.goto(BASE + path)
                settle(page)
                page.screenshot(path='%s/%s-%d%s.png' % (SHOTS, name, w, '-dark' if scheme == 'dark' else ''), full_page=True)
                check_clean(page, log, '%s at %d px%s' % (name, w, ' (dark)' if scheme == 'dark' else ''))
                if name == 'download' and scheme == 'light' and w == 1280:
                    here = page.evaluate("[...document.querySelectorAll('.os.here')].map((e) => e.dataset.os)")
                    tab = page.get_attribute('[data-os-tab][aria-selected=true]', 'data-os-tab')
                    ok('download: this computer', 'highlighted %s, tab %s' % (here, tab)) if here == ['linux-amd64'] and tab == 'linux' \
                        else fail('download: this computer', 'highlighted %s, tab %s' % (here, tab))
                    page.focus('[data-os-tab="linux"]')
                    page.keyboard.press('ArrowRight')
                    shown = page.evaluate("document.getElementById('r-darwin').hidden === false && document.activeElement.dataset.osTab")
                    ok('download: tabs by keyboard') if shown == 'darwin' else fail('download: tabs by keyboard', str(shown))
                page.close()
            ctx.close()
    # A Windows visitor sees the Windows file first.
    ctx = browser.new_context(viewport={'width': 1280, 'height': 900},
                              user_agent='Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36')
    page = ctx.new_page()
    page.goto(BASE + 'download/')
    settle(page)
    here = page.evaluate("[...document.querySelectorAll('.os.here')].map((e) => e.dataset.os)")
    tab = page.get_attribute('[data-os-tab][aria-selected=true]', 'data-os-tab')
    ok('download: a Windows visitor', 'highlighted %s, tab %s' % (here, tab)) if here == ['windows-amd64'] and tab == 'windows' \
        else fail('download: a Windows visitor', 'highlighted %s, tab %s' % (here, tab))
    page.screenshot(path=SHOTS + '/download-1280-windows.png')
    ctx.close()


def fill_map(page, paths):
    for key, value in paths.items():
        page.fill('#f-map-' + key, value)


def builder(browser):
    ctx = browser.new_context(viewport={'width': 1280, 'height': 900}, accept_downloads=True)
    ctx.grant_permissions(['clipboard-read', 'clipboard-write'], origin=BASE.rstrip('/'))
    ctx.add_init_script(CSP_WATCH)
    page = ctx.new_page()
    log = []
    watch(page, log)
    page.goto(BASE + 'build/')
    settle(page)

    # Inline checks: a needed field left empty shows its message once the visitor leaves it.
    page.fill('#f-name', 'Acme Leads')
    page.focus('#f-map-external_id')
    page.focus('#f-map-phone')
    page.wait_for_timeout(300)
    msg = page.text_content('#e-map-external_id')
    ok('builder: inline check', repr(msg)) if msg else fail('builder: inline check', 'no message next to an empty needed field')
    # Download with something to fix: the list of problems, and no download.
    page.click('#download')
    page.wait_for_timeout(300)
    if page.is_hidden('#problems') or not page.text_content('#problems-list'):
        fail('builder: blocked download', 'no list of what to fix')
    else:
        ok('builder: blocked download', page.text_content('#problems-list').strip()[:90])
    page.screenshot(path=SHOTS + '/build-1280-problems.png')

    # 1. Leads, JSON, a key in the address, with an example message.
    page.fill('#f-example', '{"lead": {"id": "EL-1", "full_name": "A", "mobile": "98765", "mail": "a@b.co", "project": "Green Acres", "type": "enquiry"}}')
    page.check('input[name="check"][value="query"]')
    fill_map(page, {'external_id': 'lead.id', 'name': 'lead.full_name', 'phone': 'lead.mobile', 'email': 'lead.mail'})
    page.click('#add-extra')
    page.fill('#f-extra-0-label', 'Project')
    page.fill('#f-extra-0-from', 'lead.project')
    page.click('#morefields summary')
    page.wait_for_timeout(400)
    if not page.is_hidden('#problems'):
        fail('builder: leads', 'still has problems: ' + page.text_content('#problems-list'))
    page.screenshot(path=SHOTS + '/build-1280-leads.png', full_page=True)
    got = download_and_test(page, 'builder: leads, key in the address')
    if got:
        review_code(page, 'builder: leads', got[1], got[0])

    # Answers are kept: a reload keeps them.
    page.reload()
    settle(page)
    kept = page.input_value('#f-map-phone')
    ok('builder: kept after reload') if kept == 'lead.mobile' else fail('builder: kept after reload', repr(kept))

    # 2. Calls, a form, a key in a header, a recording.
    page.check('input[name="kind"][value="calls"]')
    page.fill('#f-name', 'Tele Box')
    page.fill('#f-id', 'acme-telebox')
    page.check('input[name="format"][value="form"]')
    page.check('input[name="check"][value="header"]')
    page.fill('#f-keyName', 'X-Api-Key')
    fill_map(page, {'external_id': 'call_id', 'customer': 'caller', 'agent': 'agent_phone', 'started_at': 'start_time',
                    'status': 'status', 'recording': 'recording_url', 'direction': 'direction'})
    page.select_option('#f-map-started_at-format', 'custom')
    page.fill('#f-map-started_at-layout', '2006-01-02 15:04:05')
    page.fill('#f-map-status-answered', 'ANSWER, completed')
    page.fill('#f-map-status-missed', 'NOANSWER')
    page.fill('#f-recordingHost', 'recordings.telebox.example.com')
    page.wait_for_timeout(400)
    if not page.is_hidden('#problems'):
        fail('builder: calls', 'still has problems: ' + page.text_content('#problems-list'))
    page.screenshot(path=SHOTS + '/build-1280-calls.png', full_page=True)
    got = download_and_test(page, 'builder: calls, header key, recording')
    if got:
        review_code(page, 'builder: calls', got[1], got[0])

    # 3. Events out, to a fixed address with a key in a header, and an icon.
    page.check('input[name="kind"][value="events"]')
    page.fill('#f-name', 'Sheet Sync')
    page.fill('#f-id', 'acme-sheet-sync')
    page.check('input[name="dest"][value="fixed"]')
    page.fill('#f-url', 'https://hooks.sheetsync.example.com/ringtrail')
    page.select_option('#f-destKey', 'header')
    page.fill('#f-destKeyPrefix', 'Bearer ')
    page.set_input_files('#f-icon', SITE + '/tests/icon-sample.svg')
    page.wait_for_timeout(500)
    if page.is_hidden('#icon-img'):
        fail('builder: icon', 'no preview of the icon')
    if not page.is_hidden('#problems'):
        fail('builder: events', 'still has problems: ' + page.text_content('#problems-list'))
    page.screenshot(path=SHOTS + '/build-1280-events.png', full_page=True)
    got = download_and_test(page, 'builder: events, fixed address, icon')
    code = review_code(page, 'builder: events', got[1], got[0]) if got else None

    # The send section: with no address in send.json, no form, and the words to send it by hand.
    manual = page.is_visible('#send-manual') and page.is_hidden('#send-form')
    ok('send: no address set', 'copy-and-send words shown, no form') if manual else fail('send: no address set', 'the form shows, or the words don\'t')
    page.locator('#send').screenshot(path=SHOTS + '/build-1280-send.png')

    # Files made elsewhere (the repository's template, mounted at /template) give their own code.
    if os.path.isdir('/template'):
        names = ('connector.yml', 'samples.yml', 'guide.md')
        page.click('#send details.more summary')
        page.set_input_files('#send-files', ['/template/' + n for n in names])
        wait_until(page, "document.getElementById('send-code').value !== %s" % json.dumps(code or ''), 10000)
        data = decode(page.input_value('#send-code'))
        want = {n: open('/template/' + n, encoding='utf-8').read() for n in names}
        if data['id'] == 'example-leads' and data['version'] == '1.0.0' and data['files'] == want:
            ok('send: files picked by hand', 'the code holds the template\'s three files, id example-leads')
        else:
            fail('send: files picked by hand', 'decodes to %s %s %s' % (data['id'], data['version'], sorted(data['files'])))
        page.click('#send-use-builder')  # beside the file picker, in "Made the files yourself?"
        wait_until(page, "document.getElementById('send-code').value === %s" % json.dumps(code or ''), 10000)
        ok('send: back to the builder\'s files')
    # Start over, pressed twice, clears everything.
    page.click('#reset')
    page.click('#reset')
    page.wait_for_load_state('load')
    settle(page)
    cleared = page.input_value('#f-name') == '' and page.is_checked('input[name="kind"][value="leads"]')
    ok('builder: start over') if cleared else fail('builder: start over', 'answers are still there')
    check_clean(page, log, 'builder at 1280 px, after use')
    ctx.close()

    send_form(browser)
    small(browser)


def send_form(browser):
    """With an intake address in send.json, the form posts the code in pieces."""
    ctx = browser.new_context(viewport={'width': 1280, 'height': 900})
    ctx.add_init_script(CSP_WATCH)
    posts = []
    state = {'status': 200}
    ctx.route('**/assets/send.json', lambda r: r.fulfill(status=200, content_type='application/json',
              body=json.dumps({'url': 'https://trial.ringtrail.in/web-form/connector-review', 'crm_origin': 'https://trial.ringtrail.in'})))

    def intake(route):
        req = route.request
        cors = {'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': 'Content-Type', 'Access-Control-Allow-Methods': 'POST'}
        if req.method == 'OPTIONS':
            return route.fulfill(status=204, headers=cors)
        posts.append({'type': req.headers.get('content-type'), 'body': req.post_data})
        route.fulfill(status=state['status'], headers=cors, content_type='application/json', body='{}')
    ctx.route('https://trial.ringtrail.in/**', intake)
    page = ctx.new_page()
    log = []
    watch(page, log)
    page.goto(BASE + 'build/')
    settle(page)
    page.fill('#f-name', 'Acme Portal')
    fill_map(page, {'external_id': 'lead.id', 'phone': 'lead.mobile'})
    wait_until(page, "document.getElementById('send-code').value.startsWith('rtc1.')", 10000)
    if page.is_hidden('#send-form'):
        fail('send: form', 'not shown with an address in send.json')
        ctx.close()
        return
    page.click('#send-submit')
    page.wait_for_timeout(200)
    if not page.text_content('#se-phone') or posts:
        fail('send: form checks', 'sent with empty fields, or no message next to phone')
    else:
        ok('send: form checks', 'empty fields refused: ' + repr(page.text_content('#se-phone')))
    page.fill('#s-name', 'Asha Rao')
    page.fill('#s-phone', '+91 98765 43210')
    page.fill('#s-email', 'asha@example.com')
    page.fill('#s-account', 'acme.ringtrail.in')
    page.fill('#s-message', 'Our portal\'s leads.')
    # The intake fails first: what was typed stays, and it says so.
    state['status'] = 500
    page.click('#send-submit')
    wait_until(page, "document.getElementById('send-status').textContent.length > 0", 10000)
    err = page.text_content('#send-status')
    kept = page.input_value('#s-name') == 'Asha Rao' and page.input_value('#send-code').startswith('rtc1.')
    ok('send: intake fails', repr(err[:80])) if 'couldn' in err and kept else fail('send: intake fails', repr(err))
    # The browser logs the intake's 500 itself: that one was asked for.
    log[:] = [l for l in log if 'status of 500' not in l]
    state['status'] = 200
    page.click('#send-submit')
    wait_until(page, "document.getElementById('send-status').textContent.startsWith('Sent.')", 10000)
    page.locator('#send').screenshot(path=SHOTS + '/build-1280-send-form.png')
    last = posts[-1] if posts else None
    if not last:
        fail('send: post', 'nothing was posted')
    else:
        body = json.loads(last['body'])
        code = page.input_value('#send-code')
        pieces = sorted((k for k in body if k.startswith('code_')), key=lambda k: int(k[5:]))
        joined = ''.join(body[k] for k in pieces)
        want = {'name', 'phone', 'email', 'account', 'message', 'connector', 'version', 'website'}
        problems = []
        if last['type'] != 'application/json':
            problems.append('Content-Type ' + str(last['type']))
        if not want <= set(body) or body['website'] != '' or body['connector'] != 'acme-portal' or body['version'] != '1.0.0':
            problems.append('fields: ' + ', '.join(sorted(body)))
        if joined != code or any(len(body[k]) > 480 for k in pieces) or len(pieces) > 30:
            problems.append('the pieces don\'t make the code')
        if len(last['body'].encode()) >= 30 * 1024:
            problems.append('body is %d bytes' % len(last['body'].encode()))
        decode(joined)
        if problems:
            fail('send: post', '; '.join(problems))
        else:
            ok('send: post', 'JSON with %d fields, the code in %d pieces, %d bytes; "Sent." shown' % (len(body), len(pieces), len(last['body'].encode())))
    check_clean(page, log, 'builder with the send form')
    ctx.close()


def small(browser):
    """The builder on a phone, filled in, and keyboard focus that shows."""
    ctx = browser.new_context(viewport={'width': 375, 'height': 812}, accept_downloads=True)
    ctx.add_init_script(CSP_WATCH)
    page = ctx.new_page()
    log = []
    watch(page, log)
    page.goto(BASE + 'build/')
    settle(page)
    page.fill('#f-name', 'Acme Leads')
    fill_map(page, {'external_id': 'id', 'phone': 'mobile'})
    page.check('input[name="format"][value="form"]')
    page.wait_for_timeout(400)
    page.screenshot(path=SHOTS + '/build-375-filled.png', full_page=True)
    got = download_and_test(page, 'builder at 375 px: leads, form')
    page.keyboard.press('Tab')
    page.goto(BASE + 'build/')
    settle(page)
    page.keyboard.press('Tab')
    page.keyboard.press('Tab')
    outline = page.evaluate("(() => { const s = getComputedStyle(document.activeElement); return [document.activeElement.tagName, s.outlineStyle, s.outlineWidth, s.boxShadow]; })()")
    if outline[1] in ('none', '') and outline[3] in ('none', ''):
        fail('focus shows', str(outline))
    else:
        ok('focus shows', '%s: outline %s %s' % (outline[0], outline[1], outline[2]))
    check_clean(page, log, 'builder at 375 px, after use')
    ctx.close()


if __name__ == '__main__':
    main()
