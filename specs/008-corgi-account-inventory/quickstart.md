# Quickstart: Export Targets

Runnable validation for spec 008. Everything runs against a throwaway `HOME` (the test suite's
tem-home convention; here `APROFILE_*` XDG overrides), with a stub adapter that copies its
stdin to a file. No real Corgi, no real credentials.

## Prerequisites

- `go build ./cmd/aprofile` (or `make`), binary on `PATH` as `aprofile`
- A stub harness or a real one available to `add` (the existing test harness works)
- `/bin/sh`

## Setup

```sh
export T="$(mktemp -d)"                       # throwaway home
export XDG_CONFIG_HOME="$T/config" XDG_DATA_HOME="$T/data" XDG_STATE_HOME="$T/state"
export PATH="$T/bin:$PATH"
aprofile sync                                  # first run: PATH, empty registry

mkdir -p "$T/bin" "$T/target"
cat >"$T/bin/stub-adapter" <<'EOF'
#!/bin/sh
cat > "${STUB_OUT:?}/document.json"
EOF
chmod +x "$T/bin/stub-adapter"

aprofile add claude/work --share none >/dev/null   # or your preferred harness/profile
aprofile flavor add claude/work deep --model opus --effort high
aprofile edit claude/work --export-to corgi

mkdir -p "$T/settings"   # settings.yaml lives in $XDG_CONFIG_HOME/aprofile
cat >"$T/config/aprofile/settings.yaml" <<EOF
exports:
  corgi:
    - "$T/bin/stub-adapter"
EOF

export STUB_OUT="$T/target"
```

## Validate

1. **US1, the core push**

   ```sh
   aprofile sync
   diff <(cat "$T/target/document.json") <(aprofile export corgi)   # identical bytes
   jq '.profiles | length' "$T/target/document.json"                # 1
   jq '.profiles[0].flavors[0]' "$T/target/document.json"           # name deep, no model
   ```

   The document contains `claude/work` only (mark a second profile and see it appear; an
   unmarked one never does).

2. **US2, no-op sync still pushes; dry-run never does**

   ```sh
   before=$(md5 -q "$T/target/document.json" || md5sum ...)
   aprofile sync
   after=$(...)
   [ "$before" = "$after" ]          # byte-identical document (US2 AS2)
   rm "$T/target/document.json"
   aprofile sync --dry-run           # writes nothing
   [ ! -f "$T/target/document.json" ]  # no target ran (US2 AS6)
   ```

3. **US2, removal and empty documents**

   ```sh
   aprofile remove claude/work && aprofile sync
   jq '.profiles' "$T/target/document.json"      # []
   ```

4. **US3, a failing target never breaks aprofile**

   ```sh
   aprofile add claude/scratch --share none >/dev/null
   aprofile edit claude/scratch --export-to corgi
   aprofile sync; echo "exit=$?"                    # 0, warning on stderr about the target
   cat >"$T/config/aprofile/settings.yaml" <<EOF
exports:
  corgi: ["/nonexistent/adapter"]
EOF
   aprofile sync; echo "exit=$?"                    # 0, "not runnable" warning
   ```

5. **US4, one target by hand**

   ```sh
   # configure two targets (second copies to $STUB_OUT/second.json), then:
   aprofile sync --export corgi
   [ -f "$T/target/document.json" ] && [ ! -f "$T/target/second.json" ]
   aprofile sync --export missing; echo "exit=$?"   # non-zero, names configured targets
   ```

6. **US5, doctor and show**

   ```sh
   aprofile edit claude/scratch --export-to herdr
   aprofile doctor | grep -i "exports.*herdr"       # names the settings key
   aprofile show claude/scratch | grep -i export    # lists both targets
   ```

## Expected outcomes

- Every `aprofile` command exits 0 when its own work succeeds, whatever the target did (SC-002).
- Documents and `aprofile export` output are byte-stable for unchanged state (US1 AS5).
- Unmarked profiles never appear (SC-003); no secret ever appears (SC-004).

The full automated matrix lives in the test suite (`internal/export`, `internal/cli`,
`tests/integration`), which runs these scenarios per the constitution's hermetic-home rule.
