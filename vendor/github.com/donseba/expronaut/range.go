package expronaut

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

// maxRangeCells limits the size of a range, because every cell is looked up.
const maxRangeCells = 100000

var cellPattern = regexp.MustCompile(`^([A-Z]{1,3}|[a-z]{1,3})([1-9][0-9]{0,6})$`)

// RangeNode represents a range of cells such as A1:B3 in the AST. The cells are
// variables, named after their column and row.
type RangeNode struct {
	First string
	Last  string
}

type cellRange struct {
	left, right, top, bottom int
	lower                    bool // columns are written in lower case
}

func parseCell(name string) (column, row int, lower, ok bool) {
	parts := cellPattern.FindStringSubmatch(name)
	if parts == nil {
		return 0, 0, false, false
	}

	for _, letter := range strings.ToUpper(parts[1]) {
		column = column*26 + int(letter-'A') + 1
	}
	row, _ = strconv.Atoi(parts[2]) // always valid, the pattern limits it to 7 digits

	return column, row, name[0] >= 'a', true
}

func columnName(column int, lower bool) string {
	first := byte('A')
	if lower {
		first = 'a'
	}

	var name string
	for ; column > 0; column = (column - 1) / 26 {
		name = string(rune(first+byte((column-1)%26))) + name
	}
	return name
}

// cells returns the bounds of the range, the corners can be in any order.
func (n *RangeNode) cells() (cellRange, error) {
	column1, row1, lower1, ok1 := parseCell(n.First)
	column2, row2, lower2, ok2 := parseCell(n.Last)
	if !ok1 || !ok2 || lower1 != lower2 {
		return cellRange{}, newError(CodeInvalidRange, "%s is not a valid range of cells", n)
	}

	r := cellRange{
		left:   min(column1, column2),
		right:  max(column1, column2),
		top:    min(row1, row2),
		bottom: max(row1, row2),
		lower:  lower1,
	}
	if (r.right-r.left+1)*(r.bottom-r.top+1) > maxRangeCells {
		return cellRange{}, newError(CodeRangeTooLarge, "range %s has more than %d cells", n, maxRangeCells)
	}

	return r, nil
}

// Evaluate returns the values of the cells as an array, row by row. Cells that
// are not defined or nil are empty and left out.
func (n *RangeNode) Evaluate(ctx context.Context) (any, error) {
	r, err := n.cells()
	if err != nil {
		return nil, err
	}

	values := []any{}
	if ctx == nil {
		return values, nil
	}
	vars, _ := ctx.Value(ContextKey).(map[string]any)

	columns := make([]string, 0, r.right-r.left+1)
	for column := r.left; column <= r.right; column++ {
		columns = append(columns, columnName(column, r.lower))
	}

	for row := r.top; row <= r.bottom; row++ {
		suffix := strconv.Itoa(row)
		for _, column := range columns {
			if value := vars[column+suffix]; value != nil {
				values = append(values, value)
			}
		}
	}

	return values, nil
}

func (n *RangeNode) String() string { return n.First + ":" + n.Last }

// GoTemplate returns the range as it is written, Go templates have no ranges of cells.
func (n *RangeNode) GoTemplate() string { return n.String() }
