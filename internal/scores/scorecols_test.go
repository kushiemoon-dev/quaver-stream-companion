package scores

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/kushiemoon-dev/quaver-stream-companion/internal/testutil"
)

func TestScoresWithoutOptionalScoreColumns(t *testing.T) {
	d := testutil.NewQuaverDirWithoutScoreColumns(t, "CountMarv", "JudgementBreakdown", "PerformanceRating")
	d.AddMap(t, testutil.MapRow{MD5: "m", Mode: 1, LastPlayedMS: 1})
	d.AddScore(t, testutil.ScoreRow{MapMD5: "m", Total: 100, Grade: 7})
	newest := d.AddScore(t, testutil.ScoreRow{MapMD5: "m", Total: 200, Grade: 7})
	st, ctx := open(t, d), context.Background()

	rs, err := st.Recent(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].Score.ID != newest {
		t.Fatalf("recent = %+v, want 2 results with %d first", rs, newest)
	}
	if r := rs[0]; r.Score.Judgments.Marv != 0 || r.Score.Rating != 0 || !r.IsPB || r.LocalRank != 1 {
		t.Fatalf("newest = %+v, want no marvelous, no rating, a personal best ranked 1", r)
	}
	r, err := st.NewestScore(ctx)
	if err != nil || r.Score.ID != newest || !r.IsPB {
		t.Fatalf("newest score = %+v, %v; want %d as a personal best", r, err, newest)
	}
	r, err = st.ScoreByID(ctx, newest)
	if err != nil || !r.IsPB || r.FirstPlay {
		t.Fatalf("score %d = %+v, %v; want a personal best that is not a first play", newest, r, err)
	}
	if _, err := st.Timeline(ctx, newest); !errors.Is(err, ErrNoTimeline) {
		t.Fatalf("timeline err = %v, want ErrNoTimeline", err)
	}
	if _, err := st.Timeline(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("timeline of an unknown score err = %v, want ErrNotFound", err)
	}
}

func TestScoresWithoutGradeAndMods(t *testing.T) {
	d := testutil.NewQuaverDirWithoutScoreColumns(t, "Grade", "Mods")
	d.AddMap(t, testutil.MapRow{MD5: "m", Mode: 1, LastPlayedMS: 1})
	d.AddScore(t, testutil.ScoreRow{MapMD5: "m", Total: 100})
	newest := d.AddScore(t, testutil.ScoreRow{MapMD5: "m", Total: 200})
	st, ctx := open(t, d), context.Background()

	r, err := st.ScoreByID(ctx, newest)
	if err != nil || !r.IsPB || r.Score.Grade != "-" {
		t.Fatalf("score %d = %+v, %v; want a personal best with grade -", newest, r, err)
	}
	rs, err := st.Recent(ctx, 10)
	if err != nil || len(rs) != 2 || rs[0].Score.ID != newest || !rs[0].IsPB || rs[0].Score.Grade != "-" {
		t.Fatalf("recent = %+v, %v; want %d first as a personal best with grade -", rs, err, newest)
	}
}

func TestScoresWithoutARequiredScoreColumn(t *testing.T) {
	d := testutil.NewQuaverDirWithoutScoreColumns(t, "MapMd5")
	d.AddMap(t, testutil.MapRow{MD5: "m", Mode: 1, LastPlayedMS: 1})
	d.AddScore(t, testutil.ScoreRow{MapMD5: "m", Total: 100})
	st, ctx := open(t, d), context.Background()

	const want = "quaver.db Score table lacks MapMd5"
	_, newestErr := st.NewestScore(ctx)
	_, recentErr := st.Recent(ctx, 10)
	_, byIDErr := st.ScoreByID(ctx, 1)
	_, maxErr := st.MaxScoreID(ctx)
	_, timelineErr := st.Timeline(ctx, 1)
	for name, err := range map[string]error{"NewestScore": newestErr, "Recent": recentErr, "ScoreByID": byIDErr, "MaxScoreID": maxErr, "Timeline": timelineErr} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s err = %v, want one containing %q", name, err, want)
		}
	}
	if m, err := st.LastPlayedMap(ctx); err != nil || m.MD5 != "m" {
		t.Fatalf("last played map = %+v, %v; want map m", m, err)
	}
}

func TestMissingScoreColumns(t *testing.T) {
	lacks, err := open(t, testutil.NewQuaverDirWithoutScoreColumns(t, "CountMarv", "JudgementBreakdown", "PerformanceRating")).MissingScoreColumns()
	if want := []string{"CountMarv", "JudgementBreakdown", "PerformanceRating"}; err != nil || !slices.Equal(lacks, want) {
		t.Fatalf("missing = %v, %v; want %v, nil", lacks, err, want)
	}
	if lacks, err := open(t, testutil.NewQuaverDir(t)).MissingScoreColumns(); lacks != nil || err != nil {
		t.Fatalf("full table: missing = %v, %v; want nil, nil", lacks, err)
	}
	if _, err := open(t, testutil.NewQuaverDirWithoutScoreColumns(t, "MapMd5")).MissingScoreColumns(); err == nil || !strings.Contains(err.Error(), "MapMd5") {
		t.Fatalf("err = %v, want one naming MapMd5", err)
	}
}

func TestScoreColumnNamesMatchInAnyCase(t *testing.T) {
	d := testutil.NewQuaverDir(t)
	d.Exec(t, "DROP TABLE Score")
	d.Exec(t, `CREATE TABLE Score (id integer primary key autoincrement not null, mapmd5 varchar, totalscore integer, grade integer)`)
	d.AddMap(t, testutil.MapRow{MD5: "m", Mode: 1, LastPlayedMS: 1})
	d.Exec(t, `INSERT INTO Score (mapmd5, totalscore, grade) VALUES ('m', 100, 7)`)
	st := open(t, d)

	lacks, err := st.MissingScoreColumns()
	if err != nil || slices.Contains(lacks, "TotalScore") || slices.Contains(lacks, "Grade") {
		t.Fatalf("missing = %v, %v; want no error and TotalScore and Grade present", lacks, err)
	}
	if rs, err := st.Recent(context.Background(), 10); err != nil || len(rs) != 1 || rs[0].Score.TotalScore != 100 || rs[0].Score.Grade != "SS" {
		t.Fatalf("recent = %+v, %v; want one SS score of 100", rs, err)
	}
}

func TestMissingScoreTableIsNamed(t *testing.T) {
	d := testutil.NewQuaverDir(t)
	d.Exec(t, "DROP TABLE Score")
	if _, err := open(t, d).MissingScoreColumns(); err == nil || err.Error() != "quaver.db has no Score table" {
		t.Fatalf("err = %v, want quaver.db has no Score table", err)
	}
}

func TestUnreadableScoreColumnsAreAssumedPresent(t *testing.T) {
	d := testutil.NewQuaverDir(t)
	d.AddMap(t, testutil.MapRow{MD5: "m", Mode: 1, LastPlayedMS: 1})
	d.AddScore(t, testutil.ScoreRow{MapMD5: "m", Total: 1})
	st := open(t, d)
	release := lockDatabase(t, d)
	st.score = readScoreTable(st.api) // as Open does when Quaver takes the lock right after the ping

	if _, err := st.MissingScoreColumns(); !IsBusy(err) {
		t.Fatalf("err = %v, want a busy error while Quaver holds the lock", err)
	}
	release()
	if rs, err := st.Recent(context.Background(), 10); err != nil || len(rs) != 1 {
		t.Fatalf("recent = %+v, %v; want the one score once the lock is gone", rs, err)
	}
}
