// Command graphcheck replays the graph questions recorded from the Python engine and compares every answer.
// Run it from engine-go: it starts a PostgreSQL of its own with the migrations in flyway.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/postgrestest"
	"fraudengine/internal/repository/ladybug"
)

func main() {
	if err := check(os.Args[1], "flyway"); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func check(path, migrations string) (err error) {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	s, err := choices.Default()
	if err != nil {
		return err
	}
	return postgrestest.Run(migrations, func(db postgrestest.Database) error { return replay(file, filepath.Base(path), s, db) })
}

func replay(file io.Reader, name string, s settings.Settings, db postgrestest.Database) error {
	connections, err := ladybug.Open(":memory:")
	if err != nil {
		return err
	}
	defer connections.Close()
	c := comparison{bank: newBank(s, db, connections)}
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if err := c.line(context.Background(), lines.Bytes()); err != nil {
			return fmt.Errorf("%s: %w", lines.Text(), err)
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	return c.report(name)
}
