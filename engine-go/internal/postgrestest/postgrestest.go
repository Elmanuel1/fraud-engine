// Package postgrestest gives tests and the replay commands a PostgreSQL of their own, with our migrations in it.
package postgrestest

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Database has two users, as in production. The migrations run as Migrator, and everything under test as Engine.
type Database struct {
	Migrator, Engine *pgxpool.Pool
}

// Main runs a package's tests against a new database that is gone afterwards. Call it from TestMain.
func Main(m *testing.M, migrations string, db *Database) {
	code := 0
	err := Run(migrations, func(started Database) error {
		*db = started
		code = m.Run()
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(code)
}

// Run gives work a new database that is gone afterwards.
func Run(migrations string, work func(Database) error) (err error) {
	folder, err := os.MkdirTemp("", "pg")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(folder)) }()
	port, err := freePort()
	if err != nil {
		return err
	}
	data := filepath.Join(folder, "data")
	if err := run(postgres("initdb"), "-D", data, "-U", "migrator", "-A", "trust", "-E", "UTF8", "--no-sync"); err != nil {
		return err
	}
	options := fmt.Sprintf("-p %d -c listen_addresses=127.0.0.1 -c unix_socket_directories='' -c fsync=off", port)
	if err := run(postgres("pg_ctl"), "-D", data, "-o", options, "-l", filepath.Join(folder, "log"), "-w", "start"); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, run(postgres("pg_ctl"), "-D", data, "-m", "immediate", "-w", "stop")) }()
	return migrated(migrations, port, work)
}

// OneConnection is the engine's user with a single connection. Two transactions at once wait for each other forever.
func (d Database) OneConnection(ctx context.Context) (*pgxpool.Pool, error) {
	config := d.Engine.Config()
	config.MaxConns = 1
	return pgxpool.NewWithConfig(ctx, config)
}

// Unreachable is the engine's connection when the database is down.
func (d Database) Unreachable(ctx context.Context) (*pgxpool.Pool, error) {
	pool, err := pgxpool.NewWithConfig(ctx, d.Engine.Config())
	if err != nil {
		return nil, err
	}
	pool.Close()
	return pool, nil
}

func migrated(migrations string, port int, work func(Database) error) (err error) {
	ctx, db := context.Background(), Database{}
	if db.Migrator, err = connect(ctx, "migrator", port); err != nil {
		return err
	}
	defer db.Migrator.Close()
	if _, err := db.Migrator.Exec(ctx, `CREATE ROLE engine LOGIN`); err != nil {
		return err
	}
	if err := run("flyway", "-locations=filesystem:"+migrations, "-user=migrator", "-password=",
		fmt.Sprintf("-url=jdbc:postgresql://127.0.0.1:%d/postgres", port), "-placeholders.engine_role=engine", "migrate"); err != nil {
		return err
	}
	if db.Engine, err = connect(ctx, "engine", port); err != nil {
		return err
	}
	defer db.Engine.Close()
	return work(db)
}

func connect(ctx context.Context, user string, port int) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, fmt.Sprintf("postgres://%s@127.0.0.1:%d/postgres?sslmode=disable", user, port))
}

// postgres finds a server program. make build says where they are.
func postgres(program string) string { return filepath.Join(os.Getenv("POSTGRES_BIN"), program) }

func run(program string, arguments ...string) (err error) {
	command := exec.Command(program, arguments...)
	output, err := os.CreateTemp("", "output")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.Remove(output.Name())) }()
	command.Env = append(os.Environ(), "LC_ALL=C")  // without a language, PostgreSQL does not start on a Mac
	command.Stdout, command.Stderr = output, output // a pipe would wait for the server to end
	if err := command.Run(); err != nil {
		said, unread := os.ReadFile(output.Name())
		return errors.Join(fmt.Errorf("%s: %w\n%s", program, err, said), unread)
	}
	return nil
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	return listener.Addr().(*net.TCPAddr).Port, listener.Close()
}
