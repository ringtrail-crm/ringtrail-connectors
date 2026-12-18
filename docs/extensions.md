# Go extensions

A **Go extension** is a connector whose steps are your own Go code: a sign-in dance, several requests put
together, your own back office, anything a manifest can't say. It is made for **your Ringtrail server
only**. You write it with the SDK in this repository, we review it, build it and sign it for your server,
and it runs there beside Ringtrail's own connectors. It is never published: not in the catalogue, not on
ringtrail.in, not on anyone else's server.

Most connectors don't need one. If what you need is "this service sends us leads or calls, and this field
is the phone number", write a YAML connector instead ([Make a connector](../README.md#make-a-connector)):
no code, nothing to build, and anyone can use it.

| | YAML connector | Go extension |
|---|---|---|
| What you write | `connector.yml`, `samples.yml` | `connector.yml` and a Go program |
| Who can install it | any Ringtrail customer, from the catalogue | your server only |
| Who signs it | you, then Ringtrail's review | Ringtrail, after we review and build your source |
| What it may reach | its manifest's hosts and scopes | the same: the manifest still decides |

Extensions need Ringtrail server 0.1.76 or later.

## How it runs

Your extension is one small program. The connect service (the part of Ringtrail that runs connectors)
starts it when one of its connections needs it, and the two talk over the program's standard input and
output:

```
  connect service                          your program
  ───────────────                          ────────────
  a step: "scheduled, morning",   ──────▶  Scheduled(c, "morning") runs
  for one connection                         │
                                             │ c.Notify(...)
  checks it against the manifest  ◀──────  a block: "notify"
  and the admin's choices, does it,
  and answers                     ──────▶  Notify returns
                                             │
                                  ◀──────  done
```

- **Steps in, blocks out.** Ringtrail sends your program steps (a schedule's time, an admin opening its
  card, Test connection). Everything your code asks for (a request to your service's API, a value kept,
  a notification) goes back to the connect service as a block, which does it for that connection with its
  manifest's hosts, scopes, budgets and limits. Your code can't act for a connection it wasn't asked
  about, or after its step's time.
- **The SDK does the talking.** You write ordinary Go against `connect.Ctx`; `connect.Serve` handles the
  protocol. Standard output is the protocol, so anything you print goes to your log instead.
- **Started and watched.** One program for all your connections of that connector. If it stops, it is
  started again after 1 second, then 2, 4… up to 5 minutes. Five stops in 10 minutes and it rests for an
  hour; its card says so. A program that doesn't say hello within 10 seconds, or whose steps don't match
  its manifest, doesn't run.

## Start

Get `ringtrail-connect` ([Get the tool](../README.md#get-the-tool)) and Go 1.25 or later, then:

```sh
./ringtrail-connect new --go acme-backoffice      # makes acme-backoffice/: connector.yml, main.go, go.mod
cd acme-backoffice
../ringtrail-connect test .
```

`new --go` makes a small working extension: a team app with one schedule and a card, which you then
change into yours. With Go installed it also fetches the SDK
(`go get github.com/ringtrail-crm/ringtrail-connectors/sdk/go@latest`). `--out <dir>` puts the folder
somewhere else.

A complete one to read: [examples/morning-quote](../examples/morning-quote), a short quote on the team's
phones each workday morning, with a card and a "Send a quote now" button.

Keep your extension in your own repository, private if you like. It doesn't go in `connectors/` here.

## The folder

| File | What it is |
|---|---|
| `connector.yml` | The manifest, as for any connector, plus `code:` and `program:` |
| `*.go`, `go.mod`, `go.sum` | Your program: package `main`, built with the SDK |
| `guide.md` | Optional: how an admin sets it up |
| `icon.svg` or `icon.png` | Optional: its logo on the card |
| `samples.yml` | Optional for an extension |

## The manifest

Everything a connector's manifest has (id, version, kind, scopes, settings, `outbound`, limits, budgets,
`copy`: see [The manifest](../README.md#the-manifest)), and:

```yaml
code: acme-backoffice          # the code's name: the same as id
program:
  steps: [check, scheduled, render]   # exactly the steps your program takes
  every: 15m                          # only with tick: how often, 5m at least
```

- `program.steps` names the steps your code takes, from this list: `link`, `check`, `receive`, `tick`,
  `scheduled`, `event`, `poll`, `render`, `act`. Ringtrail needs them before your program starts (whether
  the connector answers an address, draws a card…), and checks them against what your program says it
  takes. Change one, change the other.
- What starts a step is in the manifest too: `schedules:` for `scheduled` (cron lines, India time; a
  setting of type `schedule` lets the admin change it), `on:` for `event` (Ringtrail's events, each with
  its read scope), `inbound` with `methods` for `receive`, `catch_up: {every: …}` for `poll`.
- Ask only for the scopes your code uses. The team, notification, task, record, email and document scopes
  are for code only (a YAML connector can't have them).
- `maker:` isn't for extensions: the card says who it's from when we sign it.

## The code

```go
package main

import (
	"errors"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

type standup struct{}

func main() { connect.Serve(standup{}) }

// Check is Test connection. Here only requests, the clock and the schedule answer.
func (standup) Check(c *connect.Ctx) (bool, string) {
	return true, "Ready: a reminder at " + c.When("morning") + "."
}

// Scheduled runs at connector.yml's schedule, India time.
func (standup) Scheduled(c *connect.Ctx, name string) error {
	_, err := c.Notify(connect.Notice{
		To:    connect.To{Everyone: true}, // the admin's "Who gets it"
		Title: "Stand-up in 10 minutes",
		Body:  "Bring today's top three follow-ups.",
		Key:   "standup-" + c.Now().Format("2006-01-02"), // never twice in a day
	})
	var later *connect.LaterError
	if errors.As(err, &later) {
		c.Log("not today", "why", later.Error())
		return nil // night, or today's notifications used up: skip today
	}
	return err
}
```

With this manifest:

```yaml
id: daily-standup
version: 1.0.0
engine: {min: 3, target: 3}
code: daily-standup
program:
  steps: [check, scheduled]
name: Daily stand-up
kind: app
setup: self
scopes: [notify.send]
settings:
  - {key: reach, label: "Who gets it", type: audience, default: everyone}
  - {key: when, label: "When", type: schedule, advanced: true, help: "India time."}
schedules:
  - {name: morning, cron: "50 9 * * 1-6", setting: when}   # 09:50, Monday to Saturday
budgets: {notify.send: 500}
ceilings: {notify.send: 5000}
copy:
  summary: "A reminder on everyone's phone ten minutes before the morning stand-up."
```

`connect.Serve(code)` checks your type at start (the steps it takes, a tick no faster than 5 minutes, no
`Act` without `Render`) and then serves steps until Ringtrail stops it.

### Steps

Each step is an interface (its rules are in its comment in `sdk/go/connect/steps.go`). A step past its time
is told to stop; if it doesn't within 2 seconds, the program is stopped and started again.

| Step | Method | Runs | Time |
|---|---|---|---|
| `check` | `Check(c) (bool, string)` | Test connection | 20 s |
| `link` | `RecordingLink(c, ref) (string, error)` | a call names its recording; you give its address | |
| `receive` | `Receive(c, in *Incoming) Page` | its own address is called (`kind: app`) | 20 s |
| `tick` | `Every() time.Duration`, `Tick(c) error` | every `Every()`, 5 minutes at least | 2 min |
| `scheduled` | `Scheduled(c, name) error` | at its schedules' times | 2 min |
| `event` | `Event(c, e *OutEvent) error` | Ringtrail's events its `on:` names | 30 s |
| `poll` | `Poll(c, since, until) ([]map[string]any, error)` | every `catch_up.every`; each item goes through `map` | |
| `render` | `Render(c) View` | an admin opens its card: pieces, never HTML | 3 s |
| `act` | `Act(c, action, in) Result` | an admin presses its card's button or sends its form | 20 s |

`Check` runs before a connection is running: only requests (`c.Get`, `c.Do`…), `c.Now`, `c.When` and the
settings answer there; storage, the team and the rest answer `ErrNotRunning`.

### What your code may use

Everything goes through `c *connect.Ctx`, for the step's own connection only:

- **Requests:** `c.Get`, `c.Do`, `c.PostForm`, `c.PostJSON`. Only the manifest's `outbound.hosts`, HTTPS,
  never an inside address, `requests_per_min`. Keys in `outbound.auth` are added on their own hosts, so
  your code never sees them.
- **Its settings and storage:** `c.Setting(key)`; `c.Load`, `c.LoadAll`, `c.Save` (`""` removes; 50 keys,
  16 KB each, kept sealed, removed with the connection).
- **Its time:** `c.Now()` (never `time.Now()`: tests set the clock), `c.When(name)` and `c.NextRun(name)`
  for its schedules.
- **Ringtrail**, each with its scope: `c.Team`, `c.Teams`, `c.Lead`, `c.LeadByPhone`, `c.Task`, `c.Visit`,
  `c.Visits`, `c.Asset`, `c.Notify`, `c.AddTask`, `c.Records(type)`, `c.ConvertLead`, `c.Calendar`,
  `c.SendInvitations`, `c.SendCancellations`, `c.History`, `c.Post`, `c.Emails`, `c.SendEmail`,
  `c.Documents`, `c.Folders`, `c.Files`, `c.File`, `c.AddDocument`, `c.ChangeDocument`,
  `c.DeleteDocument`, `c.AttachFile`. Ringtrail holds each to the manifest and the admin's choices: the
  audience, no notifications from 21:00 to 08:00, budgets, Undo for every record change.
- **Its log:** `c.Log(msg, key, value, …)`, in plain words.

### Errors

A step's error is tried again later (the next tick, the next run, an event up to 5 more times over about 12
hours) unless it is `connect.ErrNoRetry` (another try won't change it: a refused key; `connect.NoRetry`
makes one) or `connect.ErrNoCredentials` (an optional key left out). "Not now" from Ringtrail (night,
today's share used up) is a `*connect.LaterError`: keep what you meant to send, or let it go. Give every
notification and task a `Key`, so a step tried again never tells anyone twice.

## Test it

```sh
./ringtrail-connect test acme-backoffice
```

For an extension, `test`:

1. runs `go vet` and `go test` in the folder,
2. builds your program for your computer, starts it, and checks what it says it takes against
   `program:` in `connector.yml`,
3. runs `check`, each schedule, `tick` and `render` against a pretend Ringtrail: two people, storage in
   memory, notifications printed, nothing sent to any other host. It prints every request your code makes.
   `check` runs as Test connection does on a server, before the connection runs: storage, the team and
   the rest answer `ErrNotRunning` there too.

Write Go tests for the rest, with your own fake `connect.Backend` (`connect.NewCtx(ctx, backend)` gives a
`Ctx` over it) and a fixed clock.

## The rules we review against

We read every line before we build it. An extension is refused, or sent back, when it:

- makes requests any way but the SDK's (`c.Get`, `c.Do`, `c.PostForm`, `c.PostJSON`), or to a host not in
  `outbound.hosts`: no `net/http` client, no sockets of its own,
- runs other programs (`os/exec`), uses `unsafe` or cgo, or touches files outside `TMPDIR`,
- has a key, token or password in its code: those are settings of type `secret`,
- sends a notification or task without a `Key`, or loops without an end,
- depends on code we can't read. No dependencies beyond the SDK and Go's standard library is best; each
  one is reviewed as your own code.

## Where it runs

On your server, inside the connect service's own sandbox, with its own user and limits:

- an empty environment but `PATH`, `HOME`, `TMPDIR`, `LANG` and `TZ` (India time); `GOMEMLIMIT` 48 MiB,
- a folder of its own as `HOME`, and `TMPDIR` inside it for scratch files,
- no database, no Ringtrail settings or keys, no recordings, no CRM files: what it needs, it asks for,
- its log: what it writes to standard error (or prints), a line at most 1 KB and 100 lines a minute. We
  read it with you when something's wrong.

## Limits

What your program gets, in numbers. Design around them before you write code: a page that needs a
form, or a file bigger than 10 MB, won't work, however it is written.

**Its address** (`kind: app` with a `receive` step; `c.Address()`):

| | |
|---|---|
| Address | one per connection: `https://<the CRM>/rt/connect/<connection>/<secret>`. Other pages are `?…` on it. Anyone with the address can call it: an admin can give the connection a new one |
| Requests it takes | GET and POST only. The body up to `limits.message_kb` (1 to 1024), up to `limits.arrivals_per_min` (1 to 3000): both are required |
| What `Receive` gets | the method, the query, the content type, the body and the sender's address. Never the headers (they can carry keys) |
| Time to answer | 20 seconds |
| What it answers | `Page`: `Text` (plain text) or `HTML`, up to **64 KB**, with a status from 200 to 599; or a `Redirect` to an address on one of its `outbound.hosts` (302, 303 or 307) |
| How a page is shown | **sandboxed** on the CRM's own site: no scripts, **no forms**, no cookies, nothing loaded from anywhere else. Images only inside the page (`data:` addresses); CSS only inline. **Never cached**, and no referrer is sent on |

So a page is something to read: a status, a list, a short report, a "Thanks". To let people choose
something, use links back to the address (`?pick=12&ans=yes`). Each one is a GET your code answers, so
make them safe to open twice. A page meant for one person carries a token you sign, so changing the
link doesn't show someone else's.

**Requests out:**

| | |
|---|---|
| Where | only its `outbound.hosts`, HTTPS, never an inside address |
| How many | up to `limits.requests_per_min` (at most 600) |
| How much it reads | `c.Get(url, maxBytes)` and `Out.MaxBytes`: 1 MB by default, at most **20 MB** of an answer |
| Keys | Ringtrail puts a `secret` setting into a request itself, where `outbound.auth` says or where your code writes `{{secret:<key>}}`. Your code never sees the value. One it needs as it is (to sign a request) is marked `expose: program`: say why when you send it to us |

**Ringtrail's data and files:**

| | |
|---|---|
| Records | only the kinds its `scopes` name. Each write scope needs a daily budget in `budgets:` (up to 100000), and every change has Undo |
| Chains | a change made while handling an event counts one more hop than the event. Past **3** hops it is refused (`connect.ErrChain`), so connections reacting to each other stop |
| Files | `c.File` gives a whole file, at most **10 MB**. Reading any record's files, an asset's photos too, needs `documents.read`; an email's attachments need `emails.read`. `c.Files` lists at most 500 of a record's files, `c.Documents` 100 at a time |
| Files in | `c.AddDocument` and `c.AttachFile`: 10 MB each. They count towards the plan's storage and the daily `budgets.documents.write`, in MB |
| Email | `c.Emails` gives each email's text up to 64 KB (HTML turned into text) |
| Storage | `c.Save`: 50 keys, 16 KB each |
| Notifications | none from 21:00 to 08:00 India time, and only to the audience the admin chose |
| Its card | `Render`: at most 12 pieces, 6 stat tiles, lists of 10 lines, forms of 8 fields; never HTML |

**The program:**

| | |
|---|---|
| Size | at most 10 MB for each architecture we build |
| Memory | `GOMEMLIMIT` 48 MiB. All connectors on a server share the connect service's memory (sized from the programs installed) |
| CPU | `GOMAXPROCS` 2. All connectors on a server share a quarter of one CPU: nothing heavy (no video or image conversion of big files, no long loops) |
| Steps | each step's time is in [Steps](#steps). Past it, the step is told to stop, and 2 seconds later the program is restarted |
| Log | a line at most 1 KB, 100 lines a minute |

## Send it to us

1. Send us the **source**: add us to its private repository, or send a tarball. Never a program you
   built: we only run what we built ourselves from source we've read.
2. We review it against the rules above.
3. We build it (static, for your server's architecture, the same bytes every time from the same source)
   and sign it for **your server only**: your account's name and its architecture are part of the
   signature, so no other server will install it.
4. We install it on your server, or send you the `.rtcs` file to install in Administration › Integrations
   › Install a connector file. Then connect it there as any connector.

**An update:** change it, raise `version:` in `connector.yml`, and send it again. Roll back on its card
goes back to the version before. We keep the reviewed source, so we can build it again when Ringtrail
changes.
