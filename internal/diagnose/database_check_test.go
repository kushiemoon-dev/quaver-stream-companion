package diagnose

import (
	"context"
	"strings"
	"testing"

	"github.com/kushiemoon-dev/quaver-stream-companion/internal/testutil"
)

func TestDatabaseCheckFailsWhenTheMapTableIsMissing(t *testing.T) {
	d := testutil.NewQuaverDir(t)
	d.Exec(t, "DROP TABLE Map")

	for _, c := range Run(context.Background(), Options{QuaverDir: d.Path, Port: freePort(t)}) {
		if c.ID == "database" && (c.OK || c.Detail == "") {
			t.Fatalf("database check = %+v, want a failure with a reason", c)
		}
	}
}

func databaseCheckOf(t *testing.T, d *testutil.FakeDir) Check {
	t.Helper()
	for _, c := range Run(context.Background(), Options{QuaverDir: d.Path, Port: freePort(t)}) {
		if c.ID == "database" {
			return c
		}
	}
	t.Fatal("no database check")
	return Check{}
}

func TestDatabaseCheckNamesMissingOptionalScoreColumns(t *testing.T) {
	d := testutil.NewQuaverDirWithoutScoreColumns(t, "PerformanceRating", "CountMarv", "JudgementBreakdown")
	d.AddMap(t, testutil.MapRow{MD5: "m", Mode: 1, LastPlayedMS: 1})

	c := databaseCheckOf(t, d)
	if want := "readable (Score lacks: CountMarv, JudgementBreakdown, PerformanceRating)"; !c.OK || c.Detail != want {
		t.Fatalf("database check = %+v, want OK with detail %q", c, want)
	}
}

func TestDatabaseCheckFailsWithoutARequiredScoreColumn(t *testing.T) {
	d := testutil.NewQuaverDirWithoutScoreColumns(t, "MapMd5")
	d.AddMap(t, testutil.MapRow{MD5: "m", Mode: 1, LastPlayedMS: 1})

	if c := databaseCheckOf(t, d); c.OK || !strings.Contains(c.Detail, "MapMd5") {
		t.Fatalf("database check = %+v, want a failure naming MapMd5", c)
	}
}

func TestCutRunesToZeroBytesNeverIndexesBelowTheStart(t *testing.T) {
	if got := cutRunes("\x80abc", 0); got != " [cut]" {
		t.Fatalf("got %q, want only the cut marker", got)
	}
}
