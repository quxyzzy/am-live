package ha

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Quxyzzy/am-live/internal/runtime"
)

func TestReadPeopleAndFocusTargets(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "home-assistant_v2.db")
	db, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	schema := []string{
		`create table states_meta (metadata_id integer primary key, entity_id text);`,
		`create table state_attributes (attributes_id integer primary key, shared_attrs text);`,
		`create table states (state_id integer primary key, state text, last_updated_ts float, attributes_id integer, metadata_id integer);`,
		`insert into states_meta(metadata_id, entity_id) values
		 (1, 'device_tracker.hsdroid_2'),
		 (2, 'device_tracker.annapixel'),
		 (3, 'input_select.transit_map_focus_target');`,
		`insert into state_attributes(attributes_id, shared_attrs) values
		 (1, '{"latitude":-34.8,"longitude":138.7,"gps_accuracy":11.0,"friendly_name":"HSPixel"}'),
		 (2, '{"latitude":-34.9,"longitude":138.6,"gps_accuracy":9.0,"friendly_name":"Annaleise-Pixel"}'),
		 (3, '{"options":["HSPixel","Annaleise-Pixel"]}');`,
	}
	for _, statement := range schema {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	now := float64(time.Now().Unix())
	if _, err := db.Exec(`insert into states(state_id, state, last_updated_ts, attributes_id, metadata_id) values
		(1, 'home', ?, 1, 1),
		(2, 'home', ?, 2, 2),
		(3, 'HSPixel', ?, 3, 3)`, now, now, now); err != nil {
		t.Fatal(err)
	}

	reader := NewReader(dbPath)
	cfg := runtime.RuntimeConfig{
		People: []runtime.PersonConfig{
			{ID: "alice", Name: "Alice", EntityID: "device_tracker.hsdroid_2", HelperValues: []string{"HSPixel"}},
			{ID: "annaleise", Name: "Annaleise", EntityID: "device_tracker.annapixel", HelperValues: []string{"Annaleise-Pixel"}},
		},
	}
	people, targets, selectedID, updatedAt, err := reader.Read(context.Background(), cfg, "input_select.transit_map_focus_target")
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 2 {
		t.Fatalf("expected two people, got %#v", people)
	}
	if selectedID != "alice" {
		t.Fatalf("expected selected focus target to be alice, got %q", selectedID)
	}
	if len(targets) != 2 || !targets[0].Selected {
		t.Fatalf("unexpected focus targets: %#v", targets)
	}
	if updatedAt == nil {
		t.Fatalf("expected helper updated timestamp")
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatal(err)
	}
}
