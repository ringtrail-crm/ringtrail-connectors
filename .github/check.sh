#!/bin/bash
# CI (workflows/check.yml): the checks Ringtrail's review starts from (README.md, "What CI checks").
# (The SDK and the example extensions: workflows/sdk.yml.)
# Every connector folder and the template: ringtrail-connect test (its samples, the engine level its
# keys need, keys being retired, every address it reaches one of its hosts; a Go extension's vet, tests,
# build and steps). makers.yml read. Each
# maker's signed package: their key for their name, and exactly their folder as it is now.
set -euo pipefail
rc=${1:?the ringtrail-connect binary}
fail=0
err() { echo "::error file=$1::$2"; fail=1; }

# What may be here, and nothing else (a private key, a build, a stray file).
while IFS= read -r f; do
    case "$f" in
    README.md | LICENSE | makers.yml | tool.lock | .gitignore | .github/*) ;;
    connectors/*/connector.yml | connectors/*/samples.yml | connectors/*/guide.md | connectors/*/icon.svg | connectors/*/icon.png) ;;
    connectors/*/*.go | connectors/*/go.mod | connectors/*/go.sum) ;;   # Ringtrail's own Go extensions
    template/connector.yml | template/samples.yml | template/guide.md) ;;
    signed/README.md | signed/*.rtcs) ;;
    AGENTS.md | docs/*.md) ;;
    site/*.html | site/*.css | site/*.js | site/*.json | site/*.svg | site/llms.txt) ;;   # connectors.ringtrail.in's pages
    site/tests/*.mjs | site/tests/*.js | site/tests/*.py | site/tests/*.svg) ;;          # and their tests
    sdk/go/go.mod | sdk/go/README.md | sdk/go/connect/*.go | sdk/go/connecttest/*.go) ;;
    examples/*/connector.yml | examples/*/guide.md | examples/*/icon.svg | examples/*/*.go | examples/*/go.mod | examples/*/go.sum) ;;
    *) err "$f" "not a file this repository holds (README.md, \"What's here\")" ;;
    esac
done < <(git ls-files)

"$rc" check-makers makers.yml || fail=1

for d in connectors/*/ template/; do
    d=${d%/}
    echo "== $d"
    id=$(sed -n 's/^id: *\([a-z0-9-]*\).*/\1/p' "$d/connector.yml" | head -1)
    [ "$d" = template ] || [ "$d" = "connectors/$id" ] || err "$d/connector.yml" "its id is $id: the folder is connectors/$id"
    "$rc" test "$d" || fail=1
done

declare -A seen=()
for f in signed/*.rtcs; do
    [ -e "$f" ] || continue
    echo "== $f"
    name=$(basename "$f" .rtcs) && id=${name%-*}
    if [ -n "${seen[$id]:-}" ]; then
        err "$f" "one signed package per connector: remove ${seen[$id]}"
        continue
    fi
    seen[$id]=$f
    [ -d "connectors/$id" ] || { err "$f" "no folder connectors/$id"; continue; }
    "$rc" check-signed "$f" --makers makers.yml --folder "connectors/$id" || fail=1
done
exit $fail
