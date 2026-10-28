package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectFutureDatabaseBeforeMigration(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zero.db")
	db, e := sql.Open("sqlite", p)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec("CREATE TABLE migrations(version INTEGER PRIMARY KEY); INSERT INTO migrations VALUES(999)")
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	opened, e := Open(p)
	if e == nil {
		opened.Close()
		t.Fatal("opened future database")
	}
	db, _ = sql.Open("sqlite", p)
	defer db.Close()
	var n int
	db.QueryRow("SELECT count(*) FROM migrations").Scan(&n)
	if n != 1 {
		t.Fatal("modified future schema")
	}
}

func TestCheckpointTruncatesWriteAheadLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zero.db")
	db, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	blob := make([]byte, 2048)
	for i := 0; i < 4000; i++ {
		if _, e = tx.Exec("INSERT INTO events(id,kind,data,time) VALUES(?,?,?,?)", fmt.Sprint("e", i), "k", blob, "t"); e != nil {
			t.Fatal(e)
		}
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	wal := p + "-wal"
	before, e := os.Stat(wal)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); e != nil {
		t.Fatal(e)
	}
	after, e := os.Stat(wal)
	if e != nil {
		t.Fatal(e)
	}
	if after.Size() >= before.Size() {
		t.Fatalf("WAL not truncated: before=%d after=%d", before.Size(), after.Size())
	}
}

const legacyV2 = `
CREATE TABLE migrations(version INTEGER PRIMARY KEY);
INSERT INTO migrations VALUES(1);
CREATE TABLE commands(id TEXT PRIMARY KEY, principal TEXT NOT NULL, hash TEXT NOT NULL,response BLOB NOT NULL);
CREATE TABLE events(seq INTEGER PRIMARY KEY AUTOINCREMENT,id TEXT UNIQUE NOT NULL, kind TEXT NOT NULL, data BLOB NOT NULL, time TEXT NOT NULL);
CREATE TABLE state_values(key TEXT PRIMARY KEY,value BLOB NOT NULL,revision INTEGER NOT NULL);
CREATE TABLE nodes(id TEXT PRIMARY KEY,fingerprint TEXT UNIQUE NOT NULL,revoked INTEGER NOT NULL DEFAULT 0,capabilities BLOB NOT NULL,last_seen TEXT);
CREATE TABLE grants(principal TEXT NOT NULL,capability TEXT NOT NULL,target TEXT NOT NULL,state TEXT NOT NULL,expires TEXT NOT NULL DEFAULT '',PRIMARY KEY(principal,capability,target));
CREATE TABLE invocations(id TEXT PRIMARY KEY,principal TEXT NOT NULL,node TEXT NOT NULL,capability TEXT NOT NULL,input BLOB NOT NULL,hash TEXT NOT NULL,status TEXT NOT NULL,approved INTEGER NOT NULL DEFAULT 0,deadline TEXT NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,result BLOB);
CREATE TABLE outbox(id TEXT PRIMARY KEY REFERENCES invocations(id),next_at TEXT NOT NULL);
CREATE TABLE desired(node TEXT NOT NULL,capability TEXT NOT NULL,input BLOB NOT NULL,principal TEXT NOT NULL,PRIMARY KEY(node,capability));
CREATE TABLE audit_entries(seq INTEGER PRIMARY KEY AUTOINCREMENT,principal TEXT NOT NULL,action TEXT NOT NULL,target TEXT NOT NULL,decision TEXT NOT NULL,correlation TEXT NOT NULL,time TEXT NOT NULL,previous_hash TEXT NOT NULL,hash TEXT NOT NULL);
CREATE TABLE entities(kind TEXT NOT NULL,key TEXT NOT NULL,value BLOB NOT NULL,PRIMARY KEY(kind,key));
INSERT INTO migrations VALUES(2);
INSERT INTO events(id,kind,data,time) VALUES('e1','k',x'01','t');
INSERT INTO entities VALUES('project','p1',x'02');
`

func TestMigrationThreeAddsAgentTablesPreservingData(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zero.db")
	old, e := sql.Open("sqlite", p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = old.Exec(legacyV2); e != nil {
		t.Fatal(e)
	}
	old.Close()
	db, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var v, n int
	if e = db.QueryRow("SELECT MAX(version) FROM migrations").Scan(&v); e != nil || v != 3 {
		t.Fatalf("version %d %v", v, e)
	}
	for _, name := range []string{"agent_sessions", "agent_events"} {
		db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", name).Scan(&n)
		if n != 1 {
			t.Fatalf("missing table %s", name)
		}
	}
	db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='index' AND name='agent_sessions_updated'").Scan(&n)
	if n != 1 {
		t.Fatal("missing index")
	}
	var id string
	if e = db.QueryRow("SELECT id FROM events").Scan(&id); e != nil || id != "e1" {
		t.Fatalf("event row %q %v", id, e)
	}
	var key string
	if e = db.QueryRow("SELECT key FROM entities").Scan(&key); e != nil || key != "p1" {
		t.Fatalf("entity row %q %v", key, e)
	}
}

func TestRejectVersionFour(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zero.db")
	db, e := sql.Open("sqlite", p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("CREATE TABLE migrations(version INTEGER PRIMARY KEY); INSERT INTO migrations VALUES(4)"); e != nil {
		t.Fatal(e)
	}
	db.Close()
	opened, e := Open(p)
	if e == nil {
		opened.Close()
		t.Fatal("opened version 4 database")
	}
	if !strings.HasPrefix(e.Error(), "CONFLICT:") {
		t.Fatalf("error %v", e)
	}
}

func TestAgentEventsCascadeOnSessionDelete(t *testing.T) {
	db, e := Open(filepath.Join(t.TempDir(), "zero.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec(`INSERT INTO agent_sessions(id,adapter,cwd,status,created,updated) VALUES('s1','claude','/tmp','idle','t','t');
INSERT INTO agent_events(session,seq,kind,data,time) VALUES('s1',1,'user',x'7b7d','t'),('s1',2,'agent',x'7b7d','t')`); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("DELETE FROM agent_sessions WHERE id='s1'"); e != nil {
		t.Fatal(e)
	}
	var n int
	db.QueryRow("SELECT count(*) FROM agent_events").Scan(&n)
	if n != 0 {
		t.Fatalf("%d events remain", n)
	}
}
