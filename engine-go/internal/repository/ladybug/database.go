// Package ladybug runs Cypher in a LadybugDB inside this program.
package ladybug

import (
	"context"
	"fmt"
	"strings"

	lbug "github.com/LadybugDB/go-ladybug"
)

// Database runs each query on one thread. A query is prepared once and used again.
type Database struct {
	db       *lbug.Database
	conn     *lbug.Connection
	prepared map[string]*lbug.PreparedStatement
}

// Open starts an empty database at path, or in memory when path is ":memory:".
func Open(path string) (*Database, error) {
	config := lbug.DefaultSystemConfig()
	config.MaxNumThreads = 1
	db, err := lbug.OpenDatabase(path, config)
	if err != nil {
		return nil, fmt.Errorf("open graph: %w", err)
	}
	conn, err := lbug.OpenConnection(db)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to graph: %w", err)
	}
	d := &Database{db: db, conn: conn, prepared: map[string]*lbug.PreparedStatement{}}
	for statement := range strings.SplitSeq(schema, ";") {
		result, err := conn.Query(statement)
		if err != nil {
			d.Close()
			return nil, fmt.Errorf("create graph tables: %w", err)
		}
		result.Close()
	}
	return d, nil
}

func (d *Database) Close() {
	for _, statement := range d.prepared {
		statement.Close()
	}
	d.conn.Close()
	d.db.Close()
}

func (d *Database) Run(ctx context.Context, query string, with map[string]any) error {
	result, err := d.execute(ctx, query, with)
	if err != nil {
		return err
	}
	result.Close()
	return nil
}

// IDs returns the first column of every row.
func (d *Database) IDs(ctx context.Context, query string, with map[string]any) ([]string, error) {
	result, err := d.execute(ctx, query, with)
	if err != nil {
		return nil, err
	}
	defer result.Close()
	var found []string
	for result.HasNext() {
		row, err := result.Next()
		if err != nil {
			return nil, fmt.Errorf("read graph row: %w", err)
		}
		value, err := row.GetValue(0)
		row.Close()
		if err != nil {
			return nil, fmt.Errorf("read graph value: %w", err)
		}
		id, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("graph returned %T, not an account", value)
		}
		found = append(found, id)
	}
	return found, nil
}

func (d *Database) execute(ctx context.Context, query string, with map[string]any) (*lbug.QueryResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	statement, err := d.prepare(query)
	if err != nil {
		return nil, err
	}
	result, err := d.conn.Execute(statement, with)
	if err != nil {
		return nil, fmt.Errorf("run %q: %w", query, err)
	}
	return result, nil
}

func (d *Database) prepare(query string) (*lbug.PreparedStatement, error) {
	if statement, ok := d.prepared[query]; ok {
		return statement, nil
	}
	statement, err := d.conn.Prepare(query)
	if err != nil {
		return nil, fmt.Errorf("prepare %q: %w", query, err)
	}
	d.prepared[query] = statement
	return statement, nil
}
