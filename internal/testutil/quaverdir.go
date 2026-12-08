// Package testutil builds a fake Quaver folder for tests.
package testutil

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

const (
	mapTable   = `CREATE TABLE Map (Id integer primary key autoincrement not null, Md5Checksum varchar, Artist varchar, Title varchar, DifficultyName varchar, LastTimePlayed integer, Mode integer, Difficulty10X float, Difficulty09X float, Difficulty115X float, HasScratchKey integer, Creator varchar, Bpm float, SongLength integer, RegularNoteCount integer, LongNoteCount integer, MineCount integer, RankedStatus integer, TimesPlayed integer, MapId integer, MapSetId integer)`
	scoreTable = `CREATE TABLE Score (Id integer primary key autoincrement not null, MapMd5 varchar, TotalScore integer, Grade integer, Accuracy float, MaxCombo integer, CountMarv integer, CountPerf integer, CountGreat integer, CountGood integer, CountOkay integer, CountMiss integer, Mods integer, DateTime varchar, PerformanceRating float, JudgementBreakdown varchar, LocalProfileId integer)`
)

// FakeDir is a temporary Quaver folder with a synthetic quaver.db.
type FakeDir struct {
	Path      string
	noScratch bool
	noScore   map[string]bool // Score columns the table lacks
}

// MapRow is a row of the fake Map table.
type MapRow struct {
	MD5, Artist, Title, DiffName string
	Mode                         int
	Scratch                      bool
	LastPlayedMS                 int64
	Difficulty                   float64
}

// ScoreRow is a row of the fake Score table.
type ScoreRow struct {
	MapMD5                                        string
	Total                                         int64
	Grade                                         int
	Accuracy, Rating                              float64
	MaxCombo, Marv, Perf, Great, Good, Okay, Miss int
	Mods                                          int64
	Breakdown                                     string
	// Profile is the LocalProfileId of the play.
	Profile int
}

// NewQuaverDir creates Quaver.exe, an empty Logs/runtime.log and quaver.db.
func NewQuaverDir(t testing.TB) *FakeDir { return newDir(t, mapTable, scoreTable) }

// NewNoScratchQuaverDir is like NewQuaverDir but its Map table has no HasScratchKey column.
func NewNoScratchQuaverDir(t testing.TB) *FakeDir {
	d := newDir(t, strings.Replace(mapTable, ", HasScratchKey integer", "", 1), scoreTable)
	d.noScratch = true
	return d
}

// NewOldMapQuaverDir is like NewQuaverDir but its Map table has none of the optional columns after HasScratchKey.
func NewOldMapQuaverDir(t testing.TB) *FakeDir {
	schema, _, _ := strings.Cut(mapTable, ", Creator varchar")
	return newDir(t, schema+")", scoreTable)
}

// NewLegacyQuaverDir is like NewQuaverDir but its Score table has no JudgementBreakdown column.
func NewLegacyQuaverDir(t testing.TB) *FakeDir {
	return newDir(t, mapTable, strings.Replace(scoreTable, ", JudgementBreakdown varchar", "", 1))
}

// NewQuaverDirWithoutScoreColumns is like NewQuaverDir but its Score table lacks the named columns.
func NewQuaverDirWithoutScoreColumns(t testing.TB, cols ...string) *FakeDir {
	t.Helper()
	schema, missing := scoreTable, map[string]bool{}
	for _, name := range cols {
		re := regexp.MustCompile(", " + name + " [a-z]+")
		if !re.MatchString(schema) {
			t.Fatalf("the fake Score table has no removable column %q", name)
		}
		schema, missing[name] = re.ReplaceAllString(schema, ""), true
	}
	d := newDir(t, mapTable, schema)
	d.noScore = missing
	return d
}

func newDir(t testing.TB, mapSchema, scoreSchema string) *FakeDir {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Quaver.exe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "Logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &FakeDir{Path: dir}
	if err := os.WriteFile(d.LogPath(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d.Exec(t, mapSchema)
	d.Exec(t, scoreSchema)
	return d
}

// LogPath returns the path of the fake runtime log.
func (d *FakeDir) LogPath() string { return filepath.Join(d.Path, "Logs", "runtime.log") }

// AppendLog appends lines to the fake runtime log.
func (d *FakeDir) AppendLog(t testing.TB, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(d.LogPath(), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, l := range lines {
		if _, err := f.WriteString(l + "\n"); err != nil {
			t.Fatal(err)
		}
	}
}

// dsn builds the database URL with net/url, so a temp path with odd characters still works, and a
// generous busy timeout: a running qsc reads the same file and a writer must wait for its short locks.
func (d *FakeDir) dsn() string {
	p := filepath.ToSlash(filepath.Join(d.Path, "quaver.db"))
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	q := url.Values{"_pragma": {"busy_timeout(10000)"}}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: q.Encode()}).String()
}

func isBusy(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "SQLITE_BUSY") || strings.Contains(err.Error(), "database is locked"))
}

func (d *FakeDir) exec(t testing.TB, query string, args ...any) sql.Result {
	t.Helper()
	db, err := sql.Open("sqlite", d.dsn())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var res sql.Result
	for attempt := 0; attempt < 5; attempt++ {
		if res, err = db.Exec(query, args...); !isBusy(err) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
	return res
}

// Exec runs an arbitrary statement against the fake quaver.db.
func (d *FakeDir) Exec(t testing.TB, query string, args ...any) { d.exec(t, query, args...) }

// AddMap inserts a map row.
func (d *FakeDir) AddMap(t testing.TB, m MapRow) {
	t.Helper()
	cols, vals, args := "", "", []any{m.MD5, m.Artist, m.Title, m.DiffName, m.LastPlayedMS, m.Mode, m.Difficulty}
	if !d.noScratch {
		cols, vals, args = ", HasScratchKey", ",?", append(args, m.Scratch)
	}
	d.exec(t, `INSERT INTO Map (Md5Checksum, Artist, Title, DifficultyName, LastTimePlayed, Mode, Difficulty10X`+cols+`) VALUES (?,?,?,?,?,?,?`+vals+`)`, args...)
}

// AddScore inserts a score row and returns its id.
func (d *FakeDir) AddScore(t testing.TB, s ScoreRow) int64 {
	t.Helper()
	pairs := []struct {
		col string
		val any
	}{
		{"MapMd5", s.MapMD5}, {"TotalScore", s.Total}, {"Grade", s.Grade}, {"Accuracy", s.Accuracy},
		{"MaxCombo", s.MaxCombo}, {"CountMarv", s.Marv}, {"CountPerf", s.Perf}, {"CountGreat", s.Great},
		{"CountGood", s.Good}, {"CountOkay", s.Okay}, {"CountMiss", s.Miss}, {"Mods", s.Mods},
		{"DateTime", "2026-10-12 13:06:06"}, {"PerformanceRating", s.Rating},
		{"JudgementBreakdown", s.Breakdown}, {"LocalProfileId", s.Profile},
	}
	var cols, marks []string
	var args []any
	for _, p := range pairs {
		if !d.noScore[p.col] {
			cols, marks, args = append(cols, p.col), append(marks, "?"), append(args, p.val)
		}
	}
	res := d.exec(t, `INSERT INTO Score (`+strings.Join(cols, ", ")+`) VALUES (`+strings.Join(marks, ",")+`)`, args...)
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// LockDatabase holds an exclusive lock on quaver.db until the test ends, as Quaver does while writing.
func (d *FakeDir) LockDatabase(t testing.TB) {
	t.Helper()
	db, err := sql.Open("sqlite", d.dsn())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("ROLLBACK"); db.Close() })
}
