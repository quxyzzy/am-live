package geojson

import (
	"testing"
	"time"

	"github.com/Quxyzzy/am-live/internal/domain"
)

func TestVehicles(t *testing.T) {
	now := time.Unix(100, 0).UTC()
	direction := 1
	collection := Vehicles([]domain.Vehicle{{
		VehicleID:    "veh-1",
		RouteID:      "541X",
		RouteMode:    "bus",
		DirectionID:  &direction,
		Latitude:     -34.9,
		Longitude:    138.6,
		Timestamp:    &now,
		TripHeadsign: "Tea Tree Plaza",
	}})

	if collection.Type != "FeatureCollection" || len(collection.Features) != 1 {
		t.Fatalf("unexpected collection: %#v", collection)
	}
	if collection.Features[0].Properties["route_id"] != "541X" {
		t.Fatalf("missing route property: %#v", collection.Features[0].Properties)
	}
}

func TestPeopleAndZones(t *testing.T) {
	people := People(map[string]domain.PersonLocation{
		"alice": {ID: "alice", Name: "Alice", Latitude: -34.8, Longitude: 138.7},
	})
	if len(people.Features) != 1 || people.Features[0].Geometry.Type != "Point" {
		t.Fatalf("unexpected people geojson: %#v", people)
	}

	zones := Zones([]domain.Zone{{
		ID:      "home",
		Name:    "Home",
		Polygon: [][]float64{{138.7, -34.8}, {138.71, -34.8}, {138.71, -34.81}, {138.7, -34.8}},
	}})
	if len(zones.Features) != 1 || zones.Features[0].Geometry.Type != "Polygon" {
		t.Fatalf("unexpected zones geojson: %#v", zones)
	}
}
