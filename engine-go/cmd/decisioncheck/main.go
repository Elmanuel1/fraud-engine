// Command decisioncheck replays a bank recorded from the Python engine, and compares every decision and every case.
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
	"fraudengine/internal/repository"
	"fraudengine/internal/repository/ladybug"
	"fraudengine/internal/service"
)

func main() {
	if err := check(os.Args[1], os.Getenv("FRAUD_SETTINGS_FILE"), "flyway"); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func check(path, settingsFile, migrations string) (err error) {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	s, err := choices.Load(settingsFile)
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
	timed := &timedGraph{GraphDatabase: connections}
	start := func() service.Services {
		return service.New(s, repository.New(db.Engine, timed))
	}
	ctx, c := context.Background(), newComparison(s, start, timed)
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if err := c.line(ctx, lines.Bytes()); err != nil {
			return fmt.Errorf("%s: %w", lines.Text(), err)
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	if err := c.saved.compare(ctx, db); err != nil {
		return err
	}
	return c.report(ctx, name)
}
