package antigravity

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pokegosu-com/pokegosu/libs/go/coder/usage"
)

// The blobs are built the way ccusage's tests build them
// (rust/adapters/antigravity/src/parser/test_support.rs), from the field
// numbers real databases use.

type fixtureUsage struct {
	modelID                                    uint64
	input, totalOutput, cacheCreation, cacheRd uint64
	reasoning, visible                         uint64
	messageID, responseID, providerID          string
}

func pbVarint(v uint64) []byte {
	var out []byte
	for v >= 0x80 {
		out = append(out, byte(v)|0x80)
		v >>= 7
	}
	return append(out, byte(v))
}

func pbInt(n, v uint64) []byte { return append(pbVarint(n<<3), pbVarint(v)...) }

func pbBytes(n uint64, b []byte) []byte {
	out := append(pbVarint(n<<3|2), pbVarint(uint64(len(b)))...)
	return append(out, b...)
}

func (u fixtureUsage) blob() []byte {
	var out []byte
	if u.modelID != 0 {
		out = append(out, pbInt(1, u.modelID)...)
	}
	for _, f := range []struct{ n, v uint64 }{
		{2, u.input}, {3, u.totalOutput}, {4, u.cacheCreation}, {5, u.cacheRd}, {9, u.reasoning}, {10, u.visible},
	} {
		if f.v > 0 {
			out = append(out, pbInt(f.n, f.v)...)
		}
	}
	for _, f := range []struct {
		n uint64
		v string
	}{{7, u.messageID}, {11, u.responseID}, {12, u.providerID}} {
		if f.v != "" {
			out = append(out, pbBytes(f.n, []byte(f.v))...)
		}
	}
	return out
}

func pbTime(at time.Time) []byte {
	return append(pbInt(1, uint64(at.Unix())), pbInt(2, uint64(at.Nanosecond()))...)
}

func generation(u *fixtureUsage, at time.Time, retries []fixtureUsage, steps ...int64) []byte {
	var chat []byte
	if u != nil {
		chat = append(chat, pbBytes(4, u.blob())...)
	}
	if !at.IsZero() {
		chat = append(chat, pbBytes(9, pbBytes(4, pbTime(at)))...)
	}
	for _, r := range retries {
		chat = append(chat, pbBytes(17, pbBytes(2, r.blob()))...)
	}
	chat = append(chat, pbBytes(19, []byte("gemini-3-pro"))...)
	out := pbBytes(1, chat)
	for _, s := range steps {
		out = append(out, pbInt(2, uint64(s))...)
	}
	return out
}

func step(u *fixtureUsage, at time.Time, retries ...fixtureUsage) []byte {
	var out []byte
	if !at.IsZero() {
		out = append(out, pbBytes(8, pbTime(at))...)
	}
	if u != nil {
		out = append(out, pbBytes(9, u.blob())...)
	}
	for _, r := range retries {
		out = append(out, pbBytes(28, pbBytes(2, r.blob()))...)
	}
	return out
}

type fixtureDB struct {
	generations [][]byte
	steps       [][]byte
	trajectory  []byte
	noGen       bool
}

func writeDB(t *testing.T, path string, f fixtureDB) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if !f.noGen {
		exec("CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB NOT NULL)")
	}
	exec("CREATE TABLE steps (idx INTEGER PRIMARY KEY, metadata BLOB)")
	exec("CREATE TABLE trajectory_metadata_blob (data BLOB)")
	for i, g := range f.generations {
		exec("INSERT INTO gen_metadata VALUES (?, ?)", i, g)
	}
	for i, s := range f.steps {
		exec("INSERT INTO steps VALUES (?, ?)", i, s)
	}
	if f.trajectory != nil {
		exec("INSERT INTO trajectory_metadata_blob VALUES (?)", f.trajectory)
	}
}

func parse(t *testing.T, root string) ([]usage.Entry, int64) {
	t.Helper()
	var entries []usage.Entry
	var total int64
	_, err := New().Parse(root, func(e usage.Entry) {
		entries = append(entries, e)
		total += e.Tokens
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries, total
}

var t0 = time.Date(2026, 11, 20, 14, 5, 0, 0, time.UTC)

func TestCountsCacheAndReasoning(t *testing.T) {
	root := t.TempDir()
	writeDB(t, filepath.Join(root, "c1.db"), fixtureDB{generations: [][]byte{
		generation(&fixtureUsage{input: 100, cacheCreation: 20, cacheRd: 300, visible: 40, reasoning: 10, responseID: "r1"}, t0, nil),
	}})
	entries, total := parse(t, root)
	if len(entries) != 1 || total != 100+20+300+50 {
		t.Fatalf("entries %d, total %d; want 1, 470", len(entries), total)
	}
	if entries[0].MessageID != "response:r1" || !entries[0].At.Equal(t0) {
		t.Errorf("entry %+v", entries[0])
	}
}

func TestStepAndGenerationAreOneCall(t *testing.T) {
	root := t.TempDir()
	u := fixtureUsage{input: 100, totalOutput: 50}
	writeDB(t, filepath.Join(root, "c1.db"), fixtureDB{
		generations: [][]byte{generation(&u, time.Time{}, nil, 0)},
		steps:       [][]byte{step(&u, t0)},
	})
	entries, total := parse(t, root)
	if len(entries) != 1 || total != 150 {
		t.Fatalf("entries %d, total %d; want 1, 150", len(entries), total)
	}
	if !entries[0].At.Equal(t0) {
		t.Errorf("at %v, want the step's %v", entries[0].At, t0)
	}
}

func TestRetriesCountButNotTheirMirror(t *testing.T) {
	root := t.TempDir()
	primary := fixtureUsage{input: 100, totalOutput: 10, responseID: "r1"}
	retry := fixtureUsage{input: 90, totalOutput: 0, responseID: "r0"}
	writeDB(t, filepath.Join(root, "c1.db"), fixtureDB{generations: [][]byte{
		generation(&primary, t0, []fixtureUsage{primary, retry}),
	}})
	_, total := parse(t, root)
	if total != 110+90 {
		t.Errorf("total %d, want 200", total)
	}
}

func TestBackupCopyCountsOnce(t *testing.T) {
	home := t.TempDir()
	g := generation(&fixtureUsage{input: 100, totalOutput: 5}, t0, nil)
	main := filepath.Join(home, "main")
	backup := filepath.Join(home, "backup")
	writeDB(t, filepath.Join(main, "c1.db"), fixtureDB{generations: [][]byte{g}})
	writeDB(t, filepath.Join(backup, "c1.db"), fixtureDB{generations: [][]byte{g}})

	agg := usage.NewAggregator()
	for _, root := range []string{main, backup} {
		if _, err := New().Parse(root, agg.Add); err != nil {
			t.Fatal(err)
		}
	}
	if rs := agg.Rollups(time.Time{}); len(rs) != 1 || rs[0].Tokens != 105 {
		t.Errorf("rollups %+v, want one of 105", rs)
	}
}

func TestTrajectoryDatesAnUndatedCall(t *testing.T) {
	root := t.TempDir()
	writeDB(t, filepath.Join(root, "c1.db"), fixtureDB{
		generations: [][]byte{generation(&fixtureUsage{input: 7}, time.Time{}, nil)},
		trajectory:  pbBytes(2, pbTime(t0)),
	})
	entries, _ := parse(t, root)
	if len(entries) != 1 || !entries[0].At.Equal(t0) {
		t.Errorf("entries %+v", entries)
	}
}

func TestUndatedCallIsABadRecord(t *testing.T) {
	root := t.TempDir()
	writeDB(t, filepath.Join(root, "c1.db"), fixtureDB{
		generations: [][]byte{generation(&fixtureUsage{input: 7}, time.Time{}, nil)},
	})
	stats, err := New().Parse(root, func(usage.Entry) { t.Error("emitted an undated call") })
	if err != nil {
		t.Fatal(err)
	}
	if stats.BadRecords != 1 {
		t.Errorf("bad records %d, want 1", stats.BadRecords)
	}
}

func TestOtherDatabasesAreSkipped(t *testing.T) {
	root := t.TempDir()
	// A summaries database: no conversation tables at all.
	db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE summaries (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	// An empty file.
	if err := os.WriteFile(filepath.Join(root, "empty.db"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	stats, err := New().Parse(root, func(usage.Entry) {})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Unreadable != 0 || stats.Files != 0 {
		t.Errorf("stats %+v, want nothing read and nothing unreadable", stats)
	}
}

func TestUnknownSchemaAndDamageAreUnreadable(t *testing.T) {
	root := t.TempDir()
	writeDB(t, filepath.Join(root, "steps-only.db"), fixtureDB{noGen: true})
	writeDB(t, filepath.Join(root, "damaged.db"), fixtureDB{generations: [][]byte{{0xff, 0xff}}})
	writeDB(t, filepath.Join(root, "good.db"), fixtureDB{generations: [][]byte{
		generation(&fixtureUsage{input: 3}, t0, nil),
	}})
	var total int64
	stats, err := New().Parse(root, func(e usage.Entry) { total += e.Tokens })
	if err != nil {
		t.Fatal(err)
	}
	if stats.Unreadable != 2 || total != 3 {
		t.Errorf("unreadable %d, total %d; want 2, 3", stats.Unreadable, total)
	}
}

func TestRootsFromTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a")
	if err := os.MkdirAll(filepath.Join(nested, "conversations"), 0o755); err != nil {
		t.Fatal(err)
	}
	direct := filepath.Join(dir, "b")
	t.Setenv("ANTIGRAVITY_DATA_DIR", nested+", "+direct)
	roots, err := New().Roots()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(nested, "conversations"), direct}
	if len(roots) != 2 || roots[0] != want[0] || roots[1] != want[1] {
		t.Errorf("roots %v, want %v", roots, want)
	}
}

func TestDefaultRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ANTIGRAVITY_DATA_DIR", "")
	roots, err := New().Roots()
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 6 || roots[0] != filepath.Join(home, ".gemini", "antigravity", "conversations") ||
		roots[1] != filepath.Join(home, ".gemini", "antigravity-cli", "conversations") {
		t.Errorf("roots %v", roots)
	}
}
