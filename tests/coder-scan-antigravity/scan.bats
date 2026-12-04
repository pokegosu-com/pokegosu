#!/usr/bin/env bats
#
# What every implementation has to make of Antigravity's databases.
#
#   moon run coder-scan-antigravity:go
#
# or, with any driver built:
#
#   CODER_SCAN_DRIVER=path/to/driver bats tests/coder-scan-antigravity/scan.bats
#
# The databases are written by make-cases.py, which says what each holds.
# The two calls most cases share spend 470 and 150 tokens. The first carries
# cache and reasoning, which Antigravity counts apart from input and output,
# so a parser that leaves them out lands on 140 instead of 470.

setup() {
    load helpers/driver
    load helpers/cases

    require_driver
    require_case_tools
}

# assert_case <case> — the driver's scan of that case is what it expects.
assert_case() {
    local logs expected actual
    logs=$(case_logs "$1") || return 1
    expected=$(case_expected "$1") || return 1
    actual=$(driver "$logs") || { echo "scan failed on $1: $actual" >&2; return 1; }

    assert_same_json "$expected" "$actual" || {
        echo "^ $1" >&2
        return 1
    }
}

@test "every case is run by a test here" {
    assert_every_case_is_named
}

# --- the shape of a scan ----------------------------------------------------

@test "a conversation counts each call once, cache and reasoning added" {
    assert_case normal-conversation
}

@test "a call with no time of its own takes the conversation's" {
    assert_case undated-call
}

@test "databases that are not conversations, or empty, count nothing" {
    assert_case not-a-conversation
}

# --- what counts as one call ------------------------------------------------

@test "a call in both gen_metadata and steps counts once" {
    assert_case step-and-generation
}

@test "a retry counts, the attempt it repeats does not" {
    # Antigravity's list of retries repeats the attempt that succeeded.
    assert_case retried-call
}

@test "a copy of a database is the same calls" {
    assert_case backup-copy
}
