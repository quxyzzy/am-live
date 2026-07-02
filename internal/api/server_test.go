package api

import (
	"embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Quxyzzy/am-live/internal/domain"
	"github.com/Quxyzzy/am-live/internal/store"
)

//go:embed testdata/*
var testWebFS embed.FS

func TestFilterVehicles(t *testing.T) {
	inbound := 0
	vehicles := []domain.Vehicle{
		{VehicleID: "1", RouteID: "541X", RouteMode: "bus", DirectionID: &inbound},
		{VehicleID: "2", RouteID: "106", RouteMode: "bus"},
		{VehicleID: "3", RouteID: "GLNELG", RouteMode: "tram"},
	}

	req := httptest.NewRequest("GET", "/api/vehicles?group=outer-north-east&mode=bus&direction=0", nil)
	got := filterVehicles(vehicles, filtersFromRequest(req, ""))
	if len(got) != 1 || got[0].VehicleID != "1" {
		t.Fatalf("unexpected vehicles: %#v", got)
	}
}

func TestMatchesGroupModeOnly(t *testing.T) {
	if !matchesGroup("trams", "GLNELG", "tram") {
		t.Fatal("expected tram route to match tram group")
	}
	if matchesGroup("trains", "541X", "bus") {
		t.Fatal("did not expect bus route to match train group")
	}
}

func TestBuildStopMatches(t *testing.T) {
	snapshot := domain.Snapshot{
		Stops: map[string]domain.Stop{
			"100": {ID: "100", Name: "Stop 54 Cronulla Drive West Side Redwood Park", Code: "100"},
			"200": {ID: "200", Name: "Tea Tree Plaza Interchange", Code: "200"},
		},
		Routes: map[string]domain.Route{
			"541X": {ID: "541X", Mode: "bus"},
			"J1":   {ID: "J1", Mode: "bus"},
			"GL":   {ID: "GL", Mode: "tram"},
		},
		StopRoutes: map[string][]string{
			"100": {"541X", "J1"},
			"200": {"GL"},
		},
	}

	got := buildStopMatches(snapshot, "redwood", 5)
	if len(got) != 1 || got[0].ID != "100" {
		t.Fatalf("unexpected stop matches: %#v", got)
	}
	if !reflect.DeepEqual(got[0].RouteIDs, []string{"541X", "J1"}) {
		t.Fatalf("unexpected route ids: %#v", got[0].RouteIDs)
	}
	if !reflect.DeepEqual(got[0].Modes, []string{"bus"}) {
		t.Fatalf("unexpected modes: %#v", got[0].Modes)
	}
}

func TestPeopleAndBoardsEndpoints(t *testing.T) {
	snapshotStore := store.NewSnapshotStore()
	snapshotStore.Update(domain.Snapshot{
		People: map[string]domain.PersonLocation{
			"alice": {ID: "alice", Name: "Alice", EntityID: "device_tracker.hsdroid_2", Latitude: -34.8, Longitude: 138.7},
		},
		FocusTargets:          []domain.FocusTarget{{ID: "alice", Name: "Alice", Selected: true}},
		SelectedFocusTargetID: "alice",
		Boards: map[string]domain.BoardSummary{
			"home_connector_city": {ID: "home_connector_city", Name: "Home Connector City"},
		},
		Triggers: map[string]domain.TriggerState{
			"home_connector_city_3_stops": {ID: "home_connector_city_3_stops", Name: "Home Connector 3 Stops", Active: true},
		},
	})

	server := New(snapshotStore, testWebFS)

	req := httptest.NewRequest(http.MethodGet, "/api/people", nil)
	res := httptest.NewRecorder()
	server.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("unexpected status from /api/people: %d", res.Code)
	}
	var peoplePayload struct {
		SelectedID string                  `json:"selected_id"`
		People     []domain.PersonLocation `json:"people"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &peoplePayload); err != nil {
		t.Fatal(err)
	}
	if peoplePayload.SelectedID != "alice" || len(peoplePayload.People) != 1 {
		t.Fatalf("unexpected people payload: %#v", peoplePayload)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/boards/home_connector_city", nil)
	res = httptest.NewRecorder()
	server.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("unexpected status from /api/boards/{id}: %d", res.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/triggers/home_connector_city_3_stops", nil)
	res = httptest.NewRecorder()
	server.Handler().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("unexpected status from /api/triggers/{id}: %d", res.Code)
	}
}
