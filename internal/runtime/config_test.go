package runtime

import (
	"testing"
	"time"

	"github.com/Quxyzzy/am-live/internal/domain"
)

func TestBuildBoardSummariesAndTriggers(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	stopSequence := uint32(10)
	currentStopSequence := uint32(8)
	direction := 0
	arrivalTime := now.Add(4 * time.Minute)

	snapshot := domain.Snapshot{
		Stops: map[string]domain.Stop{
			"3826": {ID: "3826", Name: "Richmond"},
		},
		Arrivals: map[string][]domain.Arrival{
			"3826": {{
				StopID:             "3826",
				RouteID:            "167",
				Headsign:           "City",
				DirectionID:        &direction,
				VehicleID:          "veh-1",
				StopSequence:       &stopSequence,
				UpdatedArrivalTime: &arrivalTime,
			}},
		},
		Vehicles: []domain.Vehicle{{
			VehicleID:           "veh-1",
			RouteID:             "167",
			CurrentStopSequence: &currentStopSequence,
		}},
	}

	boards := []BoardConfig{{
		ID:          "home_connector_city",
		Name:        "Home Connector City",
		StopID:      "3826",
		RouteIDs:    []string{"167", "168"},
		Headsign:    "City",
		DirectionID: &direction,
		Triggers: []TriggerConfig{{
			ID:        "home_connector_city_3_stops",
			Name:      "Home Connector 3 Stops",
			Type:      "stops_away",
			Threshold: 3,
		}},
	}}

	summaries := BuildBoardSummaries(snapshot, boards, now)
	board := summaries["home_connector_city"]
	if len(board.Upcoming) != 1 {
		t.Fatalf("expected one upcoming arrival, got %#v", board.Upcoming)
	}
	if board.Upcoming[0].StopsAway == nil || *board.Upcoming[0].StopsAway != 2 {
		t.Fatalf("expected stops away=2, got %#v", board.Upcoming[0].StopsAway)
	}

	snapshot.Boards = summaries
	triggers := BuildTriggerStates(snapshot, boards, summaries, now)
	trigger := triggers["home_connector_city_3_stops"]
	if !trigger.Active {
		t.Fatalf("expected stops-away trigger to be active: %#v", trigger)
	}
}

func TestBuildPersonContextsUsesZoneHysteresis(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	person := domain.PersonLocation{
		ID:        "alice",
		Name:      "Alice",
		Latitude:  -34.80771,
		Longitude: 138.71530,
	}
	zones := Zones([]ZoneConfig{{
		ID:           "home",
		Name:         "Home",
		Latitude:     -34.80771,
		Longitude:    138.71530,
		RadiusMeters: 45,
		EnterBufferM: 10,
		ExitBufferM:  30,
	}})

	snapshot := domain.Snapshot{
		People: map[string]domain.PersonLocation{"alice": person},
		Stops:  map[string]domain.Stop{},
		Boards: map[string]domain.BoardSummary{},
	}
	first := BuildPersonContexts(snapshot, nil, nil, zones, now)
	if len(first["alice"].Memberships) != 1 || !first["alice"].Memberships[0].Inside {
		t.Fatalf("expected home membership to be inside: %#v", first["alice"].Memberships)
	}

	shifted := snapshot
	shifted.People = map[string]domain.PersonLocation{
		"alice": {
			ID:        "alice",
			Name:      "Alice",
			Latitude:  -34.80720,
			Longitude: 138.71530,
		},
	}
	second := BuildPersonContexts(shifted, first, nil, zones, now.Add(30*time.Second))
	if !second["alice"].Memberships[0].Inside {
		t.Fatalf("expected hysteresis to keep membership inside: %#v", second["alice"].Memberships[0])
	}
}
