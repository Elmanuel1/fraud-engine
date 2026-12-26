// Command trainingfacts plays a bank's files through the engine, and writes the facts that fraudengine.train learns from.
// Run it from engine-go: it starts a PostgreSQL of its own with the migrations in flyway.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"fraudengine/internal/bankfiles"
	"fraudengine/internal/logic/choices"
	"fraudengine/internal/model/settings"
	"fraudengine/internal/postgrestest"
	"fraudengine/internal/repository"
	"fraudengine/internal/repository/ladybug"
	"fraudengine/internal/service"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: trainingfacts <bank folder>")
		os.Exit(2)
	}
	bank := os.Args[1]
	if err := write(bank, filepath.Join(bank, "facts.jsonl"), os.Getenv("FRAUD_SETTINGS_FILE"), "flyway"); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// write leaves an earlier file as it is until the new one is complete.
func write(bank, path, settingsFile, migrations string) error {
	s, err := choices.Load(settingsFile)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".unfinished-*") // two runs must not share a file
	if err != nil {
		return err
	}
	err = postgrestest.Run(migrations, func(db postgrestest.Database) error { return play(bank, newFactsFile(file), s, db) })
	err = errors.Join(err, file.Close())
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	return nil
}

func play(bank string, to *factsFile, s settings.Settings, db postgrestest.Database) error {
	connections, err := ladybug.Open(":memory:")
	if err != nil {
		return err
	}
	defer connections.Close()
	files, err := bankfiles.Fingerprints(bank)
	if err != nil {
		return err
	}
	if err := to.start(s, files); err != nil {
		return err
	}
	engine := service.New(s, repository.New(db.Engine, connections), nil)
	if err := bankfiles.Play(context.Background(), bank, listener{engine, to}); err != nil {
		return err
	}
	fmt.Printf("%s: %d payments\n", bank, to.payments)
	return to.finish()
}
