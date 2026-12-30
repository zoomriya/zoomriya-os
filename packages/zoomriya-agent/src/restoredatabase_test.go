package main

// The dump and restore commands on a real PostgreSQL, with an extension only
// its own account may make (pgvector). Set ZOOMRIYA_TEST_PG to run it: the
// socket folder, port and superuser of a throwaway server, "/tmp/pg 5433 ci".

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestADatabaseWithAnExtensionComesBack(t *testing.T) {
	server := strings.Fields(os.Getenv("ZOOMRIYA_TEST_PG"))
	if len(server) != 3 {
		t.Skip("no ZOOMRIYA_TEST_PG")
	}
	run := func(name string, args ...string) ([]byte, error) {
		if name != "runuser" { // as postgres: here, the server's superuser
			return nil, nil
		}
		cmd := exec.Command(args[3], args[4:]...)
		cmd.Env = append(os.Environ(), "PGHOST="+server[0], "PGPORT="+server[1], "PGUSER="+server[2], "PGDATABASE=postgres")
		out, err := cmd.Output()
		if exit, ok := err.(*exec.ExitError); ok {
			t.Logf("%v: %s", args[3:], exit.Stderr)
		}
		return out, err
	}
	psql := func(db, sql string) string {
		out, err := run("runuser", "-u", "postgres", "--", "psql", "-v", "ON_ERROR_STOP=1", "-d", db, "-qtAc", sql)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	const db = "agent_test_photos"
	psql("postgres", "DROP DATABASE IF EXISTS "+db)
	psql("postgres", "DO $$ BEGIN CREATE ROLE agent_test_owner LOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$")
	psql("postgres", "CREATE DATABASE "+db+" OWNER agent_test_owner")
	defer psql("postgres", "DROP DATABASE IF EXISTS "+db)
	psql(db, "CREATE EXTENSION vector")
	psql(db, "SET ROLE agent_test_owner; CREATE TABLE e (id int, v vector(3)); INSERT INTO e VALUES (1, '[1,2,3]')")

	a := &Agent{Root: t.TempDir(), Run: run}
	a.ensureBackupRole()
	dump := filepath.Join(t.TempDir(), "e.dump")
	if _, err := run("runuser", "-u", "postgres", "--", "env", "PGOPTIONS=-c zoomriya.backup=on",
		"pg_dump", "-Fc", "--enable-row-security", "--role="+backupRole, "-f", dump, db); err != nil {
		t.Fatal(err)
	}
	psql(db, "DELETE FROM e")
	if err := a.restoreDatabase(db, dump); err != nil {
		t.Fatal(err)
	}
	if got := psql(db, "SELECT id || ' ' || v || ' ' || (SELECT tableowner FROM pg_tables WHERE tablename = 'e') FROM e"); got != "1 [1,2,3] agent_test_owner" {
		t.Errorf("came back as %q", got)
	}

	// A dump cut short: refused, and the database there stays, whole.
	psql(db, "INSERT INTO e VALUES (2, '[4,5,6]')")
	data, err := os.ReadFile(dump)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dump, data[:len(data)*2/3], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.restoreDatabase(db, dump); err == nil {
		t.Error("a dump cut short was restored")
	}
	if got := psql(db, "SELECT count(*) FROM e"); got != "2" {
		t.Errorf("the database there has %s rows", got)
	}
	if got := psql("postgres", "SELECT count(*) FROM pg_database WHERE datname LIKE '"+db+"%'"); got != "1" {
		t.Errorf("%s databases left", got)
	}
}
