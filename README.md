# Ringtrail connectors

A **connector** brings leads or calls from another service into [Ringtrail](https://ringtrail.in), the CRM
for telecalling teams: a lead portal, a marketplace like IndiaMART, a phone system like Exotel, a
website form. Or it sends Ringtrail's own events (a new lead, a call) out to another system.

A connector is **data, not code**: a manifest (`connector.yml`) that says what it receives, how each message
becomes a Ringtrail lead or call, who may send it, and the only hosts it may reach; and samples
(`samples.yml`) that prove it. Ringtrail reviews and signs every connector before any Ringtrail server will
run it.

This repository holds the connectors every Ringtrail server can install, Ringtrail's own and our partners':
they are the examples to learn from. **A connector for your own Ringtrail server** doesn't come here: see
[Your own connector](#your-own-connector). The step-by-step guide, a builder that needs no Git and the
tool's downloads are at **[ringtrail.in/integrations/build](https://ringtrail.in/integrations/build/)**.

## What's here

| | |
|---|---|
| `connectors/<id>/` | One folder per connector: `connector.yml`, `samples.yml`, `guide.md` (how a customer sets it up), and optionally `icon.svg` or `icon.png`. Nothing else. Ringtrail's own [Go extensions](#go-extensions), for every Ringtrail server, are here too: their folders also hold their Go code, its tests and `go.mod`. |
| `template/` | A small leads connector to start from. Every line is commented. |
| `signed/<id>-<version>.rtcs` | Each maker's connector, signed with their own key. Ringtrail's own aren't here: see [Releases](#releases). |
| `makers.yml` | The developer key list: each maker's name and the public keys registered to it. |
| `tool.lock` | The `ringtrail-connect` release that CI uses. |
| `sdk/go/` | The Go SDK for [Go extensions](#go-extensions). |
| `examples/morning-quote/` | A complete Go extension to read. |
| `docs/extensions.md` | The guide to Go extensions. |
| `AGENTS.md` | A short brief for coding agents working here. |
| `site/` | The builder's code and its tests (`site/tests/`), and `llms.txt` for agents. The pages people read are at [ringtrail.in/integrations/build](https://ringtrail.in/integrations/build/), built from these files; connectors.ringtrail.in's old pages forward there. |

## How a connector reaches every server

These are Ringtrail's own and our partners' (by agreement with us, below), for every customer.

1. **The maker** builds it in a folder here, tests it with `ringtrail-connect`, signs it with their key, and
   opens a pull request.
2. **CI** runs every sample, works out the engine level it needs, warns about anything being retired,
   checks that every address it reaches is one of its hosts, and checks your signature against
   `makers.yml` (see [What CI checks](#what-ci-checks)).
3. **We review it**: what data it takes in, where it sends anything, how it treats secrets, and that it
   follows the service's public documentation. Then Ringtrail Bot lands it on `main` as one commit, "From
   pull request #N by <maker>", and we close the pull request: every commit here is Ringtrail Bot's.
4. **We sign and publish it.** Ringtrail's signature goes on the package and on the catalogue that
   Ringtrail servers fetch from `connectors.ringtrail.in`. A server installs only what Ringtrail has
   signed, and runs each connector's samples again before it does.
5. **A customer's admin** installs and connects it under Administration › Integrations. Its card says who made it:
   "Acme Telecom · reviewed by Ringtrail".

### Releases

Everything here is on `main`; there is a branch for no connector. Each connector is released on its own,
when its `version:` goes up: Ringtrail Bot tags the commit `<id>/v<version>` (for example
`morning-quote/v1.2.0`) and puts its signed package on that tag's
[release](https://github.com/ringtrail-crm/ringtrail-connectors/releases): `<id>-<version>.rtcs`, or for a Go
extension one per architecture, `<id>-<version>-amd64.rtcs` and `-arm64.rtcs`. Built packages are never
committed. The catalogue on `connectors.ringtrail.in` names each connector's latest release and its
checksum. A Ringtrail server carries no connectors of its own: its admin installs each from the catalogue
under Administration › Integrations › More integrations, approving who made it and what it may do (an
offline server's admin installs a connector's file there instead). The Go SDK has tags of its own,
`sdk/go/v<x.y.z>`. CI here tests every folder; only Ringtrail
releases.

## Get the tool

Download `ringtrail-connect` for your computer from this repository's
[Releases](https://github.com/ringtrail-crm/ringtrail-connectors/releases) (Linux, macOS, Windows), check it
against the release's `SHA256SUMS`, and make it executable:

```sh
sha256sum ringtrail-connect-linux-amd64    # macOS: shasum -a 256 ringtrail-connect-darwin-arm64
grep linux-amd64 SHA256SUMS                # the same checksum, or don't use it
chmod +x ringtrail-connect-linux-amd64 && mv ringtrail-connect-linux-amd64 ringtrail-connect
./ringtrail-connect version
```

| Command | What it does |
|---|---|
| `ringtrail-connect new --go <id>` | Starts a [Go extension](#go-extensions) in `<id>/`: `connector.yml`, `main.go` and `go.mod`, which `test` passes as they are. From `tool-v3.1`. |
| `ringtrail-connect test <folder>` | Runs the samples and prints what each gives; then the engine level its keys need, what it reaches, and any warning or problem. The same check CI runs. For a Go extension, it vets, tests and builds it and runs its steps against a pretend Ringtrail (`tool-v3.1` and later). |
| `ringtrail-connect try <folder>` | Gives the connector an address on your computer for the service's real messages, and prints what each one gives. `--check` runs Test connection and `--catch-up` one catch-up, for real. From `tool-v3.0`; see [Try it with real messages](#try-it-with-real-messages). |
| `ringtrail-connect keygen` | Makes your signing key: a private half (yours alone) and a public half (for `makers.yml`). |
| `ringtrail-connect sign <folder> --key <file> --author "<name>" --out signed` | Packs the folder (the same bytes every time) and signs it: `signed/<id>-<version>.rtcs`. |
| `ringtrail-connect check-signed <file.rtcs> --makers makers.yml --folder <folder>` | Checks your signature, your key for your name, and that it's the folder as it is now. |
| `ringtrail-connect check-makers makers.yml` | Checks the key list reads. |
| `ringtrail-connect pack <folder>` | Just the package (`<id>-<version>.rtc`), unsigned. |
| `ringtrail-connect verify <file.rtcs>` | Checks a published package: your signature and Ringtrail's review. |

## Make a connector

```sh
cp -r template connectors/acme-leads        # the folder's name is the connector's id
# edit connectors/acme-leads/connector.yml, samples.yml and guide.md
./ringtrail-connect test connectors/acme-leads
```

Build only from the service's **public documentation**: its message formats, its addresses, its API.
Samples are messages shaped exactly as that documentation shows them, with **made-up names, numbers and
ids**: never a real person's data, never real keys. Ringtrail's own connectors in `connectors/` show the
patterns: a push with a catch-up (IndiaMART), calls with recordings (Exotel, Smartflo), a token in a header
(MyOperator), a key the sender puts in every message that must never be kept (Ozonetel's `drop:`), events
out (Webhook out).

### Try it with real messages

Samples prove what the documentation says. Before you submit, check it against what the service really
sends (`tool-v3.0` and later):

```sh
./ringtrail-connect try connectors/acme-leads --secret webhook_key=@key.txt --save arrivals.yml
```

It prints an address on your computer (`http://127.0.0.1:8080/`, any path). Send it messages with `curl`,
or point the service's webhook at a tunnel to that port. Each message goes through the same checks and map
as on a Ringtrail server, and it prints what it gives: the lead or call, "ignored" and why, or
"refused 401" and why. Nothing is kept, and nothing reaches a Ringtrail server. Ctrl-C stops it.

- Settings as the connect form takes them: `--set key=value`, again for each one. Keys only from a file:
  `--secret key=@file`, never on the command line, never printed.
- `--check` runs Test connection and `--catch-up [--since 2h]` one catch-up, against the service's real
  hosts with your own keys, under the same rules as a server.
- `--save <file>` (outside the connector's folder) writes each message as a sample that passes `test`, its
  keys already replaced by made-up ones. **Its names, numbers and ids are still real people's**: replace
  them with made-up ones, and its `want` to match, before it goes in `samples.yml`. A signature or token
  sent in a header can't be in a sample: `try` says when a message had one.

### The manifest

Unknown keys are errors, never skipped: a typo can't quietly drop a check.

| Key | |
|---|---|
| `id` | Lower-case letters, digits and `-`, 2 to 41 characters. The folder's name. |
| `version` | `1.0.0`. Raise it with every change: a fix `1.0.1`, something new `1.1.0`, a big change `2.0.0`. |
| `engine` | `{min: 1, target: 2}`. See [Engine levels](#engine-levels). |
| `name` | As the card shows it, up to 60 characters. |
| `kind` | `leads`, `calls`, or `events` (sends Ringtrail's events out). |
| `setup` | `self` (the customer sets it up), `portal` (the service's support switches it on) or `custom`. |
| `scopes` | What it may do. Leads: `[leads.create]`. Calls: `[calls.create]`. Events: `leads.read`, `calls.read`, `events.send`. |
| `lead_source` | Leads only: `Portal`, `Web Site`, `Partner`, `Campaign` or `Other`. |
| `settings` | What the connect form asks for (below). |
| `check` | Test connection: `{get: <address>, expect: 200, show: <path in the JSON reply>}`. |
| `inbound` | How messages come and who may send them (below). |
| `outbound` | Every host it may reach, and the credentials for each (below). |
| `map` | Each standard field, and where it is in the message (below). |
| `extras` | Leads: lines on the lead for what has no field: `[{label: Product, from: QUERY_PRODUCT_NAME}]`. |
| `ignore` | Messages that are never a lead or call: `[{field: type, equals: test}]`; also `matches` (a regular expression), `in` (a list) or `empty: true`. |
| `drop` | Fields never kept or read, at most 10 (a key the sender puts in every message). Level 2. |
| `catch_up` | Fetches what a push may have missed: `every` (at least `5m`), `get` (an address with `{since}` and `{until}`), `since_layout`, `zone`, `items`, and its own `map` and `ignore` if the list's names differ. Needs `limits.poll_every`. |
| `on`, `send` | Events: which events (`lead.created`, `call.created`, `call.analysed`) and how they're sent (`method`, `url`, `body`, `headers`, `sign`). Level 2. |
| `limits` | What it may use. `arrivals_per_min` (1–3000) and `message_kb` (1–1024); calls `recording_mb` (1–200); with hosts `requests_per_min` (1–600); with a catch-up `poll_every`; events `sends_per_min` (1–600). |
| `budgets` | A day's most for each scope it writes with: `{leads.create: 1000}` (up to 100000). |
| `ceilings` | How far a customer may raise a budget or limit. |
| `copy` | The card's words: `summary` (one line) and `steps` (how to set it up). Plain words for the customer. |
| `plans` | Leave it out (every plan) unless we've agreed otherwise. |

**Settings**: `{key, label, type, help, required, default, advanced, …}`. Types: `text` (with `pattern`),
`secret` (kept encrypted; `generate: true` makes one at connect and shows it once), `number` (`min`, `max`),
`duration`, `choice` (`options`), `toggle`, `https_url`, `phones` (the service's numbers), `ip_ranges`,
`user_map` (the service's agents to Ringtrail users), `field_map` (the sender's own fields kept on the lead),
`assign`. `advanced: true` puts it under More options. `was: <old key>` renames a setting in an update and
moves its value across.

**Inbound**: `methods` (`GET`, `POST`), `format` (`query`, `form`, `json`, or `form_json` with `field`),
`items` (a list in the message: each item is one lead or call), `reply` (`{status: 200, body: "OK"}`), and
who may send, as strongly as the service allows. Every connection has its own secret address anyway.

- `verify`: the sender's signature, an HMAC (`hmac: sha256`, `key: "{secret_setting}"`, `header`,
  `data` over `{body}` and `{timestamp}`, `timestamp_header`, `window` up to `1h`, `required`).
- `token`: a value the sender adds, in a `header`, a `query` parameter or `basic` auth.
- `ips`: the sender's published ranges (`list` with `required: true`), and the customer's own
  (`setting`: an `ip_ranges` setting).

**Outbound**: `hosts` lists every host it reaches, over HTTPS: `api.example.com`, `*.example.com`, or a
host with a path (`bucket.example.com/recordings/`) so a shared host isn't opened whole; at level 2,
`"{url_setting.host}"` for an address the customer gives. Never an address, never a port. `auth` binds
credentials to hosts (`basic`, `header` or `query`, from settings): they're never sent anywhere else,
redirects included. Nothing outside `hosts` is reachable, and nothing inside the customer's network.

**Map**: each field is a path (`RESPONSE.SENDER_MOBILE`, `payload.legs.0.type`), a list of paths (the first
one filled in), or `{from, join + sep, value, zone, layout, values, default, regex, cases}`. `value` may be a
setting (`"{region}"`); `values` renames (`{no-answer: missed}`); times without a zone are in `zone`
(default `Asia/Kolkata`).

| Kind | Fields | Needed |
|---|---|---|
| leads | `external_id`, `name`, `phone`, `email`, `city`, `message`, `requirement`, `listing_ref`, `campaign`, `submitted_at`, `agent` | `external_id`, and `phone` or `email` |
| calls | `external_id`, `customer`, `virtual_number`, `agent`, `direction` (`inbound`, `outbound`), `started_at`, `ended_at`, `talk_s`, `status` (`answered`, `missed`, `busy`, `failed`, `voicemail`), `recording` | `external_id`, `customer`, `started_at`, `status` |

### Samples

At least 3, each with what it must give. `ringtrail-connect test` runs them at a fixed clock
(2026-12-10 12:00 UTC), so they give the same result everywhere.

```yaml
- name: an enquiry
  method: POST                     # or GET; catch_up: true for an item of the catch-up list
  query: "key=s3cret"
  content_type: application/json
  body: '{"lead": {"id": "EL-1001", "mobile": "98765 43210"}}'
  settings: {webhook_key: s3cret}  # the connection's settings for this message
  want:
    lead: {external_id: EL-1001, phone: "98765 43210"}   # or leads: [...], call: {...}
- name: a test message is no lead
  …
  want: {ignored: "ignored: type"}
- name: without the key, refused
  …
  want: {refused: 401}
```

Cover what the service really sends: each message type, the ones to ignore, and a refusal for each check
on who may send. For calls, sample a recording link so CI can check its host; for a catch-up, an item of
its list.

### Engine levels

The engine that runs connectors has a **level**; each Ringtrail release says which it has, and every key
belongs to the level that added it. Level 2 added events out, `drop`, and `{setting.host}` in hosts.

- `engine.min` is the level its keys need: `ringtrail-connect test` works it out ("its keys need level 1").
  Lower is refused; higher only narrows the servers that offer it, so CI warns.
- `engine.target` is the level you tested with, and the behaviour it gets when a level changes a default.
  New versions target one of the two newest levels.
- A key being retired still works; CI warns and says what to use instead, and it's removed no sooner than
  12 months later.

## Your own connector

A connector made for your Ringtrail server only (your website's form, your own back office, a service we
don't have yet) is never published. You make it; we review it, sign it for your server, and give it to you.

1. **Make it.** On [ringtrail.in/integrations/build](https://ringtrail.in/integrations/build/): the guide step by step, and
   a builder that writes the files from what you fill in, with a **review code** to send us. Or with the
   tool, from [`template/`](template) (YAML) or `ringtrail-connect new --go` ([Go extensions](#go-extensions)).
2. **Send it for review.** Without Git: send the review code to your Ringtrail contact (or with the site's
   form, where it's shown); we open the pull request for you. With Git: ask us for your private repository,
   `ringtrail-crm/ext-<your name>`, and give us your developer's GitHub account. They're invited to that
   repository alone (nothing else of Ringtrail's, and no other customer's); open a pull request there with
   `connectors/<id>/`, as in this repository.
3. **We review it** on the pull request, as any connector here. Once we approve, we build it ourselves (a Go
   extension twice, from scratch; signed only when both builds are the same), sign it for your server and
   no other, and put the signed file on a release in your repository.
4. **Install it**: your admin, under Administration › Integrations › Install a connector file (or we put it
   on your server). An update: change it, raise `version:`, and send it again.

Signing covers exactly what we reviewed: a change after our approval is a new review. The signed file
installs on your server only (a YAML connector's file is only ever given to you).

## Partners

A partner makes connectors for every Ringtrail customer, by agreement with us (write to us first). A
partner registers a key:

```sh
./ringtrail-connect keygen
```

It prints a `private:` line and a `public:` line. Keep the private half in a file only you can read
(`chmod 600`), outside this repository, and back it up: it is what makes a connector yours. Send us your
name exactly as cards should show it (a person or a company), your GitHub account and your public key; we
add you to `makers.yml`. Ringtrail's review refuses a maker's name signed with any other key, so no one else
can publish as you. A new computer: register another key the same way. A lost or leaked key: tell us at
once (privately, as for a security problem) and we take it off the list.

### Sign and submit

```sh
./ringtrail-connect sign connectors/acme-leads --key ~/acme.key --author "Acme Telecom" --out signed
./ringtrail-connect check-signed signed/acme-leads-1.0.0.rtcs --makers makers.yml --folder connectors/acme-leads
```

Open a pull request with the folder and the signed package. Signing covers the exact bytes of the folder,
so sign again after any change.

**An update**: change the folder, raise `version`, sign again, and remove the old `.rtcs`. On servers:

- A fix (same scopes and hosts) installs by itself where Auto-update is on, and can be rolled back.
- These wait for the customer's admin to approve: a new major version, new scopes, new hosts, another kind,
  weaker checks on who may send, a new required setting, a removed setting (its value is deleted), a secret
  setting made visible, and **any update from a different maker** than the version installed.
- `was:` moves a renamed setting's value across, secrets included.

A connector is its maker's: an update to someone else's connector isn't accepted here. If one you rely on
is abandoned, open an issue.

## Go extensions

When a manifest can't say it (a sign-in dance, several requests put together, your own back office), a
customer can have a **Go extension**: a connector whose steps are their own Go code, made for their
Ringtrail server only and never published. Ringtrail's own extensions for every server (MyOperator,
Smartflo, Records inbox and the team apps by Chai Break Labs) are in `connectors/`, built the same way and
released like any connector here. You write it with the SDK in [`sdk/go`](sdk/go), test it with
`ringtrail-connect test`, and send us the source as in [Your own connector](#your-own-connector): we
review it, build it, and sign it for your server.

```sh
./ringtrail-connect new --go acme-backoffice
./ringtrail-connect test acme-backoffice
```

The guide is [docs/extensions.md](docs/extensions.md); a complete one to read is
[examples/morning-quote](examples/morning-quote).

## What CI checks

On every pull request, on GitHub's own runners, with the `ringtrail-connect` release in `tool.lock`:

- The repository holds only what's listed in [What's here](#whats-here) (no keys, no builds).
- `makers.yml` reads: every name and key once.
- Every folder in `connectors/` and `template/`: its id is its folder's name, every sample gives what it
  says, its `engine.min` is what its keys need, nothing being retired is used without a warning, and its Test
  connection, catch-up and recording addresses are all within its `hosts`. A Go extension's folder: it uses
  the standard library and the SDK only, `go vet` and its tests pass, and its program builds, starts and
  takes the steps its manifest says.
- Every `signed/<id>-<version>.rtcs`: signed by a maker in `makers.yml` with one of their keys, and exactly
  the folder `connectors/<id>` as it is now. One per connector.

Our review then reads the diff. Ringtrail's signing keys are never in this repository or its CI.

## Security

Never commit a private key (`.gitignore` keeps out `*.key`). Report a security problem privately, as
[our security policy](https://github.com/ringtrail-crm/.github/blob/main/SECURITY.md) says, never in an
issue or pull request.

## License

The files in this repository are open source under the [MIT License](LICENSE). It covers this repository
only: Ringtrail's server, CRM and Android app, and the `ringtrail-connect` program on the releases page, are
not part of it. Names and logos, ours and those of the services connected here, belong to their owners and
aren't licensed.
