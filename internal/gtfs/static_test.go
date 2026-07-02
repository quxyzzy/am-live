package gtfs

import (
	"testing"

	"github.com/Quxyzzy/am-live/internal/domain"
)

func TestRouteMode(t *testing.T) {
	tests := map[int]string{
		0:   "tram",
		2:   "train",
		3:   "bus",
		712: "bus",
		999: "other",
	}
	for routeType, want := range tests {
		if got := RouteMode(routeType); got != want {
			t.Fatalf("routeType=%d got=%q want=%q", routeType, got, want)
		}
	}
}

func TestBuildStopRoutes(t *testing.T) {
	rows := []map[string]string{
		{"stop_id": "100", "trip_id": "trip-a"},
		{"stop_id": "100", "trip_id": "trip-b"},
		{"stop_id": "100", "trip_id": "trip-a"},
		{"stop_id": "200", "trip_id": "trip-c"},
	}
	trips := map[string]domain.Trip{
		"trip-a": {ID: "trip-a", RouteID: "541X"},
		"trip-b": {ID: "trip-b", RouteID: "J1"},
		"trip-c": {ID: "trip-c", RouteID: "GL"},
	}

	got := buildStopRoutes(rows, trips)
	if len(got["100"]) != 2 || got["100"][0] != "541X" || got["100"][1] != "J1" {
		t.Fatalf("unexpected routes for stop 100: %#v", got["100"])
	}
	if len(got["200"]) != 1 || got["200"][0] != "GL" {
		t.Fatalf("unexpected routes for stop 200: %#v", got["200"])
	}
}
