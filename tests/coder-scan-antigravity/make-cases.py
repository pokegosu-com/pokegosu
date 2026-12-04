#!/usr/bin/env python3
"""Writes the cases' databases. Run it again after changing a case:

    python3 tests/coder-scan-antigravity/make-cases.py

Antigravity's databases are SQLite files of protobuf blobs, which cannot be
written by hand the way a JSON log can, so each case is described here and the
.db files are its output. The field numbers are those ccusage's tests use
(rust/adapters/antigravity/src/parser/test_support.rs).
"""

import json
import os
import shutil
import sqlite3
from datetime import datetime, timezone

CASES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "cases")


def varint(v):
    out = bytearray()
    while v >= 0x80:
        out.append((v & 0x7F) | 0x80)
        v >>= 7
    out.append(v)
    return bytes(out)


def f_int(n, v):
    return varint(n << 3) + varint(v)


def f_bytes(n, b):
    return varint(n << 3 | 2) + varint(len(b)) + b


def ts(iso):
    at = datetime.fromisoformat(iso.replace("Z", "+00:00"))
    return f_int(1, int(at.timestamp())) + f_int(2, at.microsecond * 1000)


def usage(input=0, total_output=0, cache_creation=0, cache_read=0, reasoning=0, visible=0, response_id=None, message_id=None):
    out = b""
    for n, v in ((2, input), (3, total_output), (4, cache_creation), (5, cache_read), (9, reasoning), (10, visible)):
        if v:
            out += f_int(n, v)
    if message_id:
        out += f_bytes(7, message_id.encode())
    if response_id:
        out += f_bytes(11, response_id.encode())
    return out


def generation(u=None, at=None, retries=(), steps=()):
    chat = b""
    if u is not None:
        chat += f_bytes(4, u)
    if at:
        chat += f_bytes(9, f_bytes(4, ts(at)))
    for r in retries:
        chat += f_bytes(17, f_bytes(2, r))
    chat += f_bytes(19, b"gemini-3-pro")
    out = f_bytes(1, chat)
    for s in steps:
        out += f_int(2, s)
    return out


def step(u=None, at=None):
    out = b""
    if at:
        out += f_bytes(8, ts(at))
    if u is not None:
        out += f_bytes(9, u)
    return out


def database(path, generations=(), steps=(), trajectory=None):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    db = sqlite3.connect(path)
    db.execute("CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB NOT NULL)")
    db.execute("CREATE TABLE steps (idx INTEGER PRIMARY KEY, metadata BLOB)")
    db.execute("CREATE TABLE trajectory_metadata_blob (data BLOB)")
    db.executemany("INSERT INTO gen_metadata VALUES (?, ?)", list(enumerate(generations)))
    db.executemany("INSERT INTO steps VALUES (?, ?)", list(enumerate(steps)))
    if trajectory:
        db.execute("INSERT INTO trajectory_metadata_blob VALUES (?)", (f_bytes(2, ts(trajectory)),))
    db.commit()
    db.close()


def case(name, expected):
    """Starts a case afresh and returns its logs directory."""
    root = os.path.join(CASES, name)
    shutil.rmtree(root, ignore_errors=True)
    logs = os.path.join(root, "logs")
    os.makedirs(logs)
    with open(os.path.join(root, "expected-rollups.json"), "w") as f:
        rollups = [{"provider": "antigravity", "hour_bucket": h, "tokens": t} for h, t in expected]
        json.dump({"rollups": rollups}, f, indent=2)
        f.write("\n")
    return logs


# The two calls most cases share: 470 tokens, with cache and reasoning that
# Antigravity counts apart from input and output, and 150.
FIRST = usage(input=100, cache_creation=20, cache_read=300, visible=40, reasoning=10, response_id="resp-1")
SECOND = usage(input=100, total_output=50, response_id="resp-2")

logs = case("normal-conversation", [("2026-11-20T14:00:00Z", 470), ("2026-11-20T15:00:00Z", 150)])
database(os.path.join(logs, "c1.db"), generations=[
    generation(FIRST, "2026-11-20T14:05:00Z"),
    generation(SECOND, "2026-11-20T15:10:00Z"),
])

logs = case("step-and-generation", [("2026-11-20T14:00:00Z", 150)])
plain = usage(input=100, total_output=50)
database(os.path.join(logs, "c1.db"),
         generations=[generation(plain, steps=[0])],
         steps=[step(plain, "2026-11-20T14:05:00Z")])

logs = case("retried-call", [("2026-11-20T14:00:00Z", 470 + 90)])
database(os.path.join(logs, "c1.db"), generations=[
    generation(FIRST, "2026-11-20T14:05:00Z", retries=[FIRST, usage(input=90, response_id="resp-0")]),
])

logs = case("backup-copy", [("2026-11-20T14:00:00Z", 470), ("2026-11-20T15:00:00Z", 150)])
for where in ("c1.db", os.path.join("backup", "c1.db")):
    database(os.path.join(logs, where), generations=[
        generation(FIRST, "2026-11-20T14:05:00Z"),
        generation(SECOND, "2026-11-20T15:10:00Z"),
    ])

logs = case("undated-call", [("2026-11-20T13:00:00Z", 7)])
database(os.path.join(logs, "c1.db"), generations=[generation(usage(input=7))],
         trajectory="2026-11-20T13:59:59Z")

logs = case("not-a-conversation", [])
db = sqlite3.connect(os.path.join(logs, "conversation_summaries.db"))
db.execute("CREATE TABLE summaries (id TEXT)")
db.commit()
db.close()
open(os.path.join(logs, "empty.db"), "w").close()
