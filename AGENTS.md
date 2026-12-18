# Working in this repository (for coding agents)

Ringtrail connectors bring leads and calls into Ringtrail, a CRM for telecalling teams, or send its events
out. This repository is where they are built, tested and submitted. Read [README.md](README.md) first; it is
the reference for everything below.

A connector for one customer's own Ringtrail server: start from https://ringtrail.in/integrations/llms.txt
(the steps and how to send it for review); https://ringtrail.in/integrations/build/builder/ writes a YAML connector's files.

## What's here

| Path | What it is |
|---|---|
| `connectors/<id>/` | One connector per folder: `connector.yml`, `samples.yml`, `guide.md`, optionally `icon.svg` or `icon.png`. The folder's name is its id. Ringtrail's own Go extensions also hold their `*.go` files and `go.mod` here. |
| `template/` | A commented leads connector to copy. |
| `signed/<id>-<version>.rtcs` | Makers' signed packages. Never edit one by hand. Ringtrail's own are on the releases (`<id>/v<version>`), never committed. |
| `makers.yml` | Makers' names and public keys. |
| `tool.lock` | The `ringtrail-connect` release CI uses. |
| `sdk/go/` | The Go SDK for extensions (module `github.com/ringtrail-crm/ringtrail-connectors/sdk/go`, package `connect`). |
| `examples/morning-quote/` | A complete Go extension to read. |
| `docs/extensions.md` | The guide to Go extensions. |

## Which to build

- **YAML connector** (the default): a service sends leads or calls, or Ringtrail's events go out to one.
  No code. Copy `template/`, follow README.md, *Make a connector*.
- **Go extension**: only when a manifest can't say it (a sign-in dance, several requests put together, a
  customer's own back office). A maker's is private to one customer's server and lives in their own
  repository, not in `connectors/`; only Ringtrail's own, for every server, are there. Follow
  [docs/extensions.md](docs/extensions.md).

## Build and test

YAML connector:

```sh
cp -r template connectors/<id>
./ringtrail-connect test connectors/<id>     # every sample, the engine level, hosts reached: what CI runs
./ringtrail-connect try connectors/<id>      # optional: the service's real messages, on your computer
```

Go extension (Go 1.25 or later):

```sh
./ringtrail-connect new --go <id>            # connector.yml, main.go, go.mod
./ringtrail-connect test <id>                # go vet, go test, then its steps against a pretend Ringtrail
```

Done means `ringtrail-connect test` passes with no problem and no warning you can't explain.

## Hard rules

- Build only from the service's **public documentation**. Samples use made-up names, numbers and ids:
  never a real person's data, never real keys.
- Never commit a private key, a token or a built program. Secrets are settings of type `secret`.
- Every address a connector reaches is in its `outbound.hosts`, HTTPS only, the narrowest host and path.
- Ask for the fewest scopes and settings that work. Every `text` setting has a `pattern`.
- Extensions: requests only through the SDK (`c.Get`, `c.Do`, `c.PostForm`, `c.PostJSON`); no `net/http`
  client, no sockets, no `os/exec`, no `unsafe`, no files outside `TMPDIR`; use `c.Now()`, never
  `time.Now()`; give every notification and task a `Key`; no dependencies beyond the SDK unless needed.
- `connector.yml`'s `program.steps` must match the steps the program takes exactly.
- Read [docs/extensions.md](docs/extensions.md), *Limits*, before designing an extension. In particular,
  a page it answers is sandboxed: up to 64 KB, no scripts, no forms, no images from elsewhere, never
  cached. Files are read whole, at most 10 MB. All connectors share a quarter of one CPU.
- Don't touch `.github/`, `makers.yml`, `tool.lock` or `signed/` unless the task is about them.
- Commits here are landed by Ringtrail: open a pull request; don't expect it to be merged as is.

## Where the answers are

- Manifest keys, samples, engine levels, signing: README.md.
- What an extension may use, and every limit in numbers: docs/extensions.md, *Limits*.
- A step's rules and each building block: the comments in `sdk/go/connect/steps.go` and `act.go`.
- A worked extension: `examples/morning-quote/main.go`.
