// Package antigravity reads Antigravity's conversation databases.
//
// Antigravity keeps each conversation in a SQLite database of its own,
// conversations/<id>.db, under a directory per product: ~/.gemini/antigravity
// for the app, antigravity-cli for agy, and a few more. Usage is in protobuf
// blobs, in two tables that can both hold the same call:
//
//   - gen_metadata, one row per model call, always there.
//   - steps, one row per step of the conversation, in newer versions.
//
// A call is known by the ids Antigravity gives it (response, provider and
// message ids), and when it has none, by the step it belongs to; a call seen
// in both tables, or in a backup copy of the database, merges into one, the
// larger numbers winning. A call that was retried spent tokens on each
// attempt, and every attempt counts.
//
// Tokens are input, cache written, cache read and output, reasoning included:
// Antigravity counts cache apart from input, unlike Codex.
//
// A database only counts once all of it is read. One that is half decoded
// says nothing reliable, and it is counted as unreadable instead.
//
// These rules follow ccusage's Antigravity adapter
// (rust/adapters/antigravity), checked on 2026-12-04. Nothing about these
// files is documented by Google: when Antigravity changes them, check there
// first.
package antigravity

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	// A SQLite written in Go, so that the binary still builds without cgo
	// for every platform it is released for.
	_ "modernc.org/sqlite"

	"github.com/pokegosu-com/pokegosu/libs/go/coder/provider"
	"github.com/pokegosu-com/pokegosu/libs/go/coder/usage"
)

// ID is the providers.id value for Antigravity.
const ID = "antigravity"

// Parser reads Antigravity's databases.
type Parser struct{}

// New returns a Parser.
func New() Parser { return Parser{} }

// ID implements provider.Provider.
func (Parser) ID() string { return ID }

// dataDirs are where Antigravity's products keep their data, under the home
// directory. Each holds a conversations directory.
var dataDirs = []string{
	".gemini/antigravity",
	".gemini/antigravity-cli",
	".gemini/antigravity-ide",
	".gemini/antigravity-backup",
	".gemini/antigravity-acp",
	".config/antigravity",
}

// Roots implements provider.Provider.
//
// ANTIGRAVITY_DATA_DIR names other data directories, separated by commas, as
// it does for ccusage. Each may hold a conversations directory or be one.
func (Parser) Roots() ([]string, error) {
	if env := strings.TrimSpace(os.Getenv("ANTIGRAVITY_DATA_DIR")); env != "" {
		var roots []string
		for _, dir := range strings.Split(env, ",") {
			dir = strings.TrimSpace(dir)
			if dir == "" {
				continue
			}
			nested := filepath.Join(dir, "conversations")
			if info, err := os.Stat(nested); err == nil && info.IsDir() {
				dir = nested
			}
			roots = append(roots, dir)
		}
		return roots, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	roots := make([]string, len(dataDirs))
	for i, dir := range dataDirs {
		roots[i] = filepath.Join(home, filepath.FromSlash(dir), "conversations")
	}
	return roots, nil
}

// Parse implements provider.Provider.
//
// Every database is read before any call is emitted, so that a call written
// to two of them merges first; a copy under another root is merged by the
// aggregator, under the same id.
func (p Parser) Parse(root string, emit func(usage.Entry)) (provider.Stats, error) {
	var stats provider.Stats

	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			stats.Unreadable++
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() && strings.HasSuffix(path, ".db") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return stats, err
	}
	sort.Strings(files)

	var calls []*call
	for _, path := range files {
		found, fileStats := parseFile(path)
		stats.Add(fileStats)
		calls = append(calls, found...)
	}

	for _, c := range merge(calls) {
		stats.Entries++
		emit(c.entry())
	}
	return stats, nil
}

// call is one model call's usage, from one or more rows.
type call struct {
	at     time.Time
	atRank int // 3 for the call's own time, 1 for the conversation's

	input, cacheCreation, cacheRead uint64
	output, reasoning, totalOutput  uint64

	// identities are every id the call is known by.
	identities []string

	// id is the best of them Antigravity gave, and idRank how good: a
	// response id over a provider's, over a message id.
	id     string
	idRank int

	sources []string
}

// tokens is everything the call consumed.
func (c *call) tokens() int64 {
	return int64(c.input + c.cacheCreation + c.cacheRead + c.totalOutput)
}

// key is the id the call is deduplicated under. A call with no id of its
// own is known by its step, the smallest such name, so that every copy of
// the database picks the same one. A retry with neither has no key, and
// counts as it is, as in ccusage.
func (c *call) key() string {
	if c.id != "" {
		return c.id
	}
	if len(c.identities) == 0 {
		return ""
	}
	keys := append([]string(nil), c.identities...)
	sort.Strings(keys)
	return keys[0]
}

// entry is the call as the aggregator takes it.
//
// The key is both message and request id. An Antigravity id already says
// which call it is, wherever it was read, so the aggregator should match on
// it alone and not on session or time, which a backup copy may date
// differently.
func (c *call) entry() usage.Entry {
	k := c.key()
	e := usage.Entry{
		Provider:  ID,
		MessageID: k,
		RequestID: k,
		At:        c.at,
		Tokens:    c.tokens(),
	}
	if len(c.sources) > 0 {
		e.Source = c.sources[0]
	}
	return e
}

// absorb merges another copy of the same call into c.
func (c *call) absorb(d *call) {
	c.input = max(c.input, d.input)
	c.cacheCreation = max(c.cacheCreation, d.cacheCreation)
	c.cacheRead = max(c.cacheRead, d.cacheRead)
	c.output = max(c.output, d.output)
	c.reasoning = max(c.reasoning, d.reasoning)
	c.totalOutput = max(c.totalOutput, d.totalOutput, c.output+c.reasoning)
	if d.atRank > c.atRank || (d.atRank == c.atRank && d.at.Before(c.at)) {
		c.at, c.atRank = d.at, d.atRank
	}
	if d.idRank > c.idRank {
		c.id, c.idRank = d.id, d.idRank
	}
	for _, id := range d.identities {
		if !contains(c.identities, id) {
			c.identities = append(c.identities, id)
		}
	}
	for _, s := range d.sources {
		if !contains(c.sources, s) {
			c.sources = append(c.sources, s)
		}
	}
}

// merge folds calls that share any id into one, in the order first seen.
func merge(calls []*call) []*call {
	var slots []*call
	byID := map[string]int{}
	for _, c := range calls {
		var matches []int
		for _, id := range c.identities {
			if i, ok := byID[id]; ok && !containsInt(matches, i) {
				matches = append(matches, i)
			}
		}
		if len(matches) == 0 {
			for _, id := range c.identities {
				byID[id] = len(slots)
			}
			slots = append(slots, c)
			continue
		}
		sort.Ints(matches)
		target := slots[matches[0]]
		for _, i := range matches[1:] {
			if slots[i] != nil {
				target.absorb(slots[i])
				slots[i] = nil
			}
		}
		target.absorb(c)
		for _, id := range target.identities {
			byID[id] = matches[0]
		}
	}
	var out []*call
	for _, c := range slots {
		if c != nil {
			out = append(out, c)
		}
	}
	return out
}

// errSchema is a database that holds conversation tables but not the one
// usage is read from: an Antigravity this does not know yet.
var errSchema = errors.New("no gen_metadata table")

// parseFile reads one database's calls. A database that is not a
// conversation, such as conversation_summaries.db, or that is empty, has none
// and is no fault.
func parseFile(path string) ([]*call, provider.Stats) {
	var stats provider.Stats
	calls, rows, err := readDatabase(path)
	if err != nil {
		stats.Unreadable++
		return nil, stats
	}
	if calls == nil && rows == 0 {
		return nil, stats
	}
	stats.Files++
	stats.Lines += rows
	var dated []*call
	for _, c := range calls {
		if c.at.IsZero() {
			stats.BadRecords++
			continue
		}
		dated = append(dated, c)
	}
	return dated, stats
}

// readDatabase reads every call in one database, and how many rows it read.
func readDatabase(path string) ([]*call, int, error) {
	// Read only, and without immutable, so that what Antigravity has written
	// to the write-ahead log and not yet folded in is read too.
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() + "?mode=ro&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// One transaction, so that every table is read as of the same moment
	// while Antigravity goes on writing.
	tx, err := db.Begin()
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()

	var pages int
	if err := tx.QueryRow("PRAGMA page_count").Scan(&pages); err != nil {
		return nil, 0, err
	}
	if pages == 0 {
		return nil, 0, nil
	}
	tables, err := tableNames(tx)
	if err != nil {
		return nil, 0, err
	}
	if !tables["gen_metadata"] {
		if tables["steps"] || tables["trajectory_metadata_blob"] {
			return nil, 0, errSchema
		}
		return nil, 0, nil
	}

	session := strings.TrimSuffix(filepath.Base(path), ".db")
	rows := 0

	var conversationStart time.Time
	if tables["trajectory_metadata_blob"] {
		blobs, err := readBlobs(tx, "SELECT data FROM trajectory_metadata_blob ORDER BY rowid")
		if err != nil {
			return nil, 0, err
		}
		rows += len(blobs)
		for _, b := range blobs {
			at, err := parseTrajectory(b.data)
			if err != nil {
				return nil, 0, err
			}
			if conversationStart.IsZero() {
				conversationStart = at
			}
		}
	}

	generations, err := readRows(tx, "SELECT idx, data FROM gen_metadata ORDER BY idx", parseGeneration)
	if err != nil {
		return nil, 0, err
	}
	rows += len(generations)
	var steps []row
	if tables["steps"] {
		if steps, err = readRows(tx, "SELECT idx, metadata FROM steps WHERE metadata IS NOT NULL ORDER BY idx", parseStep); err != nil {
			return nil, 0, err
		}
		rows += len(steps)
	}

	r := reader{session: session, path: path, start: conversationStart, times: map[string]time.Time{}}
	r.learnTimes(steps, generations)
	for _, s := range steps {
		r.add(s.meta, []string{r.stepID(s.idx)})
	}
	for _, g := range generations {
		r.add(g.meta, r.generationIDs(g))
	}
	return r.calls, rows, nil
}

// reader turns one database's rows into calls.
type reader struct {
	session, path string
	start         time.Time

	// times is the best time known for each id, so that a row with none
	// takes the time of another row that is the same call.
	times map[string]time.Time

	calls []*call
}

func (r *reader) stepID(idx int64) string {
	return fmt.Sprintf("step:%s:%d", r.session, idx)
}

// generationIDs names a generation row by the steps it belongs to, so that it
// meets the steps table's copy, or by itself when it names none.
func (r *reader) generationIDs(g row) []string {
	if len(g.meta.steps) == 0 {
		return []string{fmt.Sprintf("gen:%s:%d", r.session, g.idx)}
	}
	ids := make([]string, len(g.meta.steps))
	for i, s := range g.meta.steps {
		ids[i] = r.stepID(s)
	}
	return ids
}

// learnTimes records the earliest time each dated row gives its ids.
func (r *reader) learnTimes(steps, generations []row) {
	learn := func(at time.Time, ids []string, m metadata) {
		if at.IsZero() {
			return
		}
		if m.usage != nil {
			ids = append(ids, m.usage.identities()...)
		}
		for _, u := range m.retries {
			ids = append(ids, u.identities()...)
		}
		for _, id := range ids {
			if t, ok := r.times[id]; !ok || at.Before(t) {
				r.times[id] = at
			}
		}
	}
	for _, s := range steps {
		learn(s.meta.at, []string{r.stepID(s.idx)}, s.meta)
	}
	for _, g := range generations {
		learn(g.meta.at, r.generationIDs(g), g.meta)
	}
}

// add records a row's usage and its retries'. A retry is known only by its
// own ids: the row's step names the attempt that succeeded.
func (r *reader) add(m metadata, rowIDs []string) {
	if m.usage != nil {
		r.addUsage(*m.usage, m.at, rowIDs)
	}
	for _, u := range m.retries {
		r.addUsage(u, m.at, nil)
	}
}

func (r *reader) addUsage(u modelUsage, at time.Time, rowIDs []string) {
	if !u.spent() {
		return
	}
	ids := u.identities()
	if len(ids) == 0 {
		ids = append(ids, rowIDs...)
	}
	c := &call{identities: ids, sources: []string{r.path}}
	switch {
	case !at.IsZero():
		c.at, c.atRank = at, 3
	default:
		for _, id := range append(append([]string(nil), ids...), rowIDs...) {
			if t, ok := r.times[id]; ok {
				c.at, c.atRank = t, 3
				break
			}
		}
		if c.at.IsZero() && !r.start.IsZero() {
			c.at, c.atRank = r.start, 1
		}
	}
	if !c.at.IsZero() {
		for _, id := range ids {
			if t, ok := r.times[id]; !ok || c.at.Before(t) {
				r.times[id] = c.at
			}
		}
	}

	c.totalOutput = max(u.totalOutput, u.visibleOutput+u.reasoning)
	c.output = max(u.visibleOutput, c.totalOutput-min(u.reasoning, c.totalOutput))
	c.reasoning = max(u.reasoning, c.totalOutput-min(c.output, c.totalOutput))
	c.input, c.cacheCreation, c.cacheRead = u.input, u.cacheCreation, u.cacheRead

	switch {
	case u.responseID != "":
		c.id, c.idRank = "response:"+u.responseID, 3
	case u.providerAssignedID != "":
		c.id, c.idRank = "provider:"+u.providerAssignedID, 2
	case u.messageID != "":
		c.id, c.idRank = "message:"+u.messageID, 1
	}
	r.calls = append(r.calls, c)
}

type row struct {
	idx  int64
	meta metadata
}

type blobRow struct {
	data []byte
}

func readRows(tx *sql.Tx, query string, parse func([]byte) (metadata, error)) ([]row, error) {
	rows, err := tx.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		var data []byte
		if err := rows.Scan(&r.idx, &data); err != nil {
			return nil, err
		}
		if r.meta, err = parse(data); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func readBlobs(tx *sql.Tx, query string) ([]blobRow, error) {
	rows, err := tx.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []blobRow
	for rows.Next() {
		var b blobRow
		if err := rows.Scan(&b.data); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func tableNames(tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names[name] = true
	}
	return names, rows.Err()
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}
