package bankfiles

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"time"
)

// table is one CSV file, read a row at a time.
type table struct {
	path  string
	file  *os.File
	rows  *csv.Reader
	names []string
}

// row is {column: text}. A column the file does not have is empty.
type row map[string]string

func open(path string, needed ...string) (*table, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	rows := csv.NewReader(file)
	names, err := rows.Read()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s has no first line with the names of its columns: %w", path, err), file.Close())
	}
	for _, name := range needed {
		if !slices.Contains(names, name) {
			return nil, errors.Join(fmt.Errorf("%s has no column %s", path, name), file.Close())
		}
	}
	return &table{path, file, rows, names}, nil
}

// next gives io.EOF after the last row.
func (t *table) next() (row, error) {
	values, err := t.rows.Read()
	if errors.Is(err, io.EOF) {
		return nil, io.EOF
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.path, err)
	}
	found := row{}
	for i, name := range t.names {
		found[name] = values[i]
	}
	return found, nil
}

// wrong says in an error where the row is that was read last.
func (t *table) wrong(err error) error {
	if err == nil {
		return nil
	}
	line, _ := t.rows.FieldPos(0)
	return fmt.Errorf("%s, line %d: %w", t.path, line, err)
}

func (r row) moment(column string) (time.Time, error) {
	at, err := time.Parse(time.RFC3339, r[column])
	if err != nil {
		return at, fmt.Errorf("%s must be a time that says how far it is from UTC, not %q", column, r[column])
	}
	return at.UTC(), nil
}

func (r row) number(column string) (int64, error) {
	number, err := strconv.ParseInt(r[column], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number, not %q", column, r[column])
	}
	return number, nil
}

// day is a zero time when the bank does not know it.
func (r row) day(column string) (time.Time, error) {
	if r[column] == "" {
		return time.Time{}, nil
	}
	at, err := time.Parse(time.DateOnly, r[column])
	if err != nil {
		return at, fmt.Errorf("%s must be a date such as 2001-03-14, not %q", column, r[column])
	}
	return at, nil
}
