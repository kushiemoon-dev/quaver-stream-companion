package scores

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// scoreColumnDefaults maps each optional Score column to the value read in its place when the table lacks it.
var scoreColumnDefaults = map[string]string{
	"Grade": "0", "Accuracy": "0", "MaxCombo": "0", "CountMarv": "0", "CountPerf": "0", "CountGreat": "0",
	"CountGood": "0", "CountOkay": "0", "CountMiss": "0", "TotalScore": "0", "Mods": "0", "PerformanceRating": "0",
	"DateTime": "''", "JudgementBreakdown": "''",
}

// requiredScoreColumns are the Score columns no read can do without.
var requiredScoreColumns = []string{"Id", "MapMd5"}

type scoreTable struct {
	missing  map[string]bool // optional columns the table lacks
	err      error           // names the required columns the table lacks
	checkErr error           // reading the columns failed: all are assumed present
}

// readScoreTable reads which Score columns quaver.db has.
func readScoreTable(db *sql.DB) scoreTable {
	rows, err := db.Query(`SELECT name FROM pragma_table_info('Score')`)
	if err != nil {
		return scoreTable{checkErr: err}
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return scoreTable{checkErr: err}
		}
		have[strings.ToLower(n)] = true // SQLite matches column names in any case
	}
	if err := rows.Err(); err != nil {
		return scoreTable{checkErr: err}
	}
	if len(have) == 0 {
		return scoreTable{err: errors.New("quaver.db has no Score table")}
	}
	t := scoreTable{missing: map[string]bool{}}
	for name := range scoreColumnDefaults {
		if !have[strings.ToLower(name)] {
			t.missing[name] = true
		}
	}
	var lacks []string
	for _, name := range requiredScoreColumns {
		if !have[strings.ToLower(name)] {
			lacks = append(lacks, name)
		}
	}
	if len(lacks) > 0 {
		t.err = fmt.Errorf("quaver.db Score table lacks %s", strings.Join(lacks, ", "))
	}
	return t
}

// col returns ref, a Score column with an optional alias (s.Grade), or its default when the table lacks it.
func (t scoreTable) col(ref string) string {
	if name := ref[strings.LastIndexByte(ref, '.')+1:]; t.missing[name] {
		return scoreColumnDefaults[name]
	}
	return ref
}

// MissingScoreColumns returns the optional Score columns quaver.db lacks, sorted, and an error
// naming the required ones it lacks. When the columns could not be read at Open (Quaver held the
// write lock), it returns that error instead, which IsBusy recognizes.
func (s *Store) MissingScoreColumns() ([]string, error) {
	if s.score.checkErr != nil {
		return nil, s.score.checkErr
	}
	return slices.Sorted(maps.Keys(s.score.missing)), s.score.err
}
