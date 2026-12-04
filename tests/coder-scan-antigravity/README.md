# coder: reading Antigravity's databases

Every client reads the same agent logs into the same hourly totals, whatever language it is written in. The cases here are how that is checked for Antigravity: one harness, one set of cases, and a small driver per language. It works as [the Codex suite](../coder-scan-codex/README.md) does, and its driver protocol is the same, with a directory of conversation databases where Codex's has logs.

The rules they encode came from [ccusage](https://github.com/ccusage/ccusage)'s Antigravity adapter, not from first principles. Google does not document these files.

## Running

```sh
moon run coder-scan-antigravity:go
```

## Cases

`cases/<name>/` holds `logs/`, the directory handed to the driver, and `expected-rollups.json`. Antigravity keeps each conversation in a SQLite database of protobuf blobs, which cannot be written by hand, so `make-cases.py` writes every case's databases and expected totals. To change a case, change it there and run it:

```sh
python3 tests/coder-scan-antigravity/make-cases.py
```

Every case must be named by a test in `scan.bats`; a test fails if one is not.
