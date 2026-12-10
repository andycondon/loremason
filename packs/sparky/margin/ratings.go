package margin

import (
	"fmt"
	"slices"

	"github.com/andycondon/loremason/internal/graph"
)

// The part record's ratings, as its template writes them: the section, and the
// columns of its table. This is the one place the package names them.
const (
	ratingsSection  = "Ratings"
	itemColumn      = "Item"
	valueColumn     = "Value"
	conditionColumn = "Condition"
)

// Rating is one row of a part's Ratings table.
type Rating struct{ Item, Value, Condition string }

// ratingsOf returns the part's rows, in order, and false when it has no
// Ratings table. A table with no rows is (nil, true). A table missing one of
// the columns is an error that names it.
func ratingsOf(part *graph.Node) ([]Rating, bool, error) {
	t, ok := part.Table(ratingsSection)
	if !ok {
		return nil, false, nil
	}
	for _, col := range []string{itemColumn, valueColumn, conditionColumn} {
		if !slices.Contains(t.Columns, col) {
			return nil, true, fmt.Errorf("%s's Ratings table has no `%s` column", part.ID, col)
		}
	}
	var rows []Rating
	for _, row := range t.Rows {
		rows = append(rows, Rating{
			Item:      t.Cell(row, itemColumn),
			Value:     t.Cell(row, valueColumn),
			Condition: t.Cell(row, conditionColumn),
		})
	}
	return rows, true, nil
}
