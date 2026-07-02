package runtime

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Quxyzzy/am-live/internal/domain"
)

const earthRadiusMeters = 6371000.0

type PersonConfig struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	EntityID       string   `json:"entity_id"`
	SourceEntityID string   `json:"source_entity_id,omitempty"`
	HelperValues   []string `json:"helper_values,omitempty"`
}

type ZoneConfig struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Category     string   `json:"category,omitempty"`
	Latitude     float64  `json:"latitude"`
	Longitude    float64  `json:"longitude"`
	RadiusMeters float64  `json:"radius_meters"`
	EnterBufferM float64  `json:"enter_buffer_meters,omitempty"`
	ExitBufferM  float64  `json:"exit_buffer_meters,omitempty"`
	MinDwellSecs int      `json:"min_dwell_seconds,omitempty"`
	Tags         []string `json:"tags,omitempty"`
}

type TriggerConfig struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Threshold int    `json:"threshold"`
}

type BoardConfig struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	StopID      string          `json:"stop_id"`
	RouteIDs    []string        `json:"route_ids,omitempty"`
	Headsign    string          `json:"headsign,omitempty"`
	DirectionID *int            `json:"direction_id,omitempty"`
	ZoneIDs     []string        `json:"zone_ids,omitempty"`
	Triggers    []TriggerConfig `json:"triggers,omitempty"`
}

type PeopleFile struct {
	People []PersonConfig `json:"people"`
}

type ZonesFile struct {
	Zones []ZoneConfig `json:"zones"`
}

type BoardsFile struct {
	Boards []BoardConfig `json:"boards"`
}

type RuntimeConfig struct {
	People []PersonConfig
	Zones  []ZoneConfig
	Boards []BoardConfig
}

func LoadConfig(peoplePath, zonesPath, boardsPath string) (RuntimeConfig, error) {
	var cfg RuntimeConfig
	var errs []error

	if peoplePath != "" {
		people, err := loadPeople(peoplePath)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.People = people
		}
	}

	if zonesPath != "" {
		zones, err := loadZones(zonesPath)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Zones = zones
		}
	}

	if boardsPath != "" {
		boards, err := loadBoards(boardsPath)
		if err != nil {
			errs = append(errs, err)
		} else {
			cfg.Boards = boards
		}
	}

	return cfg, errors.Join(errs...)
}

func loadPeople(path string) ([]PersonConfig, error) {
	var payload PeopleFile
	if err := loadJSON(path, &payload); err != nil {
		return nil, err
	}
	return payload.People, nil
}

func loadZones(path string) ([]ZoneConfig, error) {
	var payload ZonesFile
	if err := loadJSON(path, &payload); err != nil {
		return nil, err
	}
	return payload.Zones, nil
}

func loadBoards(path string) ([]BoardConfig, error) {
	var payload BoardsFile
	if err := loadJSON(path, &payload); err != nil {
		return nil, err
	}
	return payload.Boards, nil
}

func loadJSON(path string, dst interface{}) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func Zones(zones []ZoneConfig) []domain.Zone {
	out := make([]domain.Zone, 0, len(zones))
	for _, zone := range zones {
		out = append(out, domain.Zone{
			ID:           zone.ID,
			Name:         zone.Name,
			Category:     zone.Category,
			CenterLat:    zone.Latitude,
			CenterLng:    zone.Longitude,
			RadiusMeters: zone.RadiusMeters,
			EnterBufferM: zone.EnterBufferM,
			ExitBufferM:  zone.ExitBufferM,
			MinDwellSecs: zone.MinDwellSecs,
			Tags:         append([]string(nil), zone.Tags...),
			Polygon:      circlePolygon(zone.Latitude, zone.Longitude, zone.RadiusMeters, 24),
		})
	}
	return out
}

func BuildBoardSummaries(snapshot domain.Snapshot, boards []BoardConfig, now time.Time) map[string]domain.BoardSummary {
	out := make(map[string]domain.BoardSummary, len(boards))
	for _, board := range boards {
		arrivals := snapshot.Arrivals[board.StopID]
		summaries := make([]domain.ArrivalSummary, 0, len(arrivals))
		for _, arrival := range arrivals {
			if !matchesBoard(board, arrival) {
				continue
			}
			summaries = append(summaries, arrivalSummary(snapshot, arrival, now))
		}
		sort.Slice(summaries, func(i, j int) bool {
			return arrivalSortTime(summaries[i]).Before(arrivalSortTime(summaries[j]))
		})
		if len(summaries) > 3 {
			summaries = summaries[:3]
		}

		stop := snapshot.Stops[board.StopID]
		out[board.ID] = domain.BoardSummary{
			ID:          board.ID,
			Name:        board.Name,
			StopID:      board.StopID,
			StopName:    stop.Name,
			RouteIDs:    append([]string(nil), board.RouteIDs...),
			Headsign:    board.Headsign,
			DirectionID: board.DirectionID,
			ZoneIDs:     append([]string(nil), board.ZoneIDs...),
			Upcoming:    summaries,
			UpdatedAt:   snapshot.Metadata.LastRefreshAt,
		}
	}
	return out
}

func BuildTriggerStates(snapshot domain.Snapshot, boards []BoardConfig, boardSummaries map[string]domain.BoardSummary, now time.Time) map[string]domain.TriggerState {
	out := map[string]domain.TriggerState{}
	for _, board := range boards {
		summary, ok := boardSummaries[board.ID]
		if !ok {
			continue
		}
		for _, trigger := range board.Triggers {
			state := domain.TriggerState{
				ID:        trigger.ID,
				Name:      trigger.Name,
				Type:      trigger.Type,
				BoardID:   board.ID,
				Threshold: trigger.Threshold,
				UpdatedAt: timePtr(now),
			}
			if len(summary.Upcoming) > 0 {
				state.Board = &summary
			}
			switch trigger.Type {
			case "stops_away":
				arrival, message, active := matchStopsAway(summary, trigger.Threshold)
				state.Active = active
				state.Message = message
				if arrival != nil {
					clone := summary
					clone.Upcoming = []domain.ArrivalSummary{*arrival}
					state.Board = &clone
				}
			case "eta_minutes":
				arrival, message, active := matchETAMinutes(summary, trigger.Threshold)
				state.Active = active
				state.Message = message
				if arrival != nil {
					clone := summary
					clone.Upcoming = []domain.ArrivalSummary{*arrival}
					state.Board = &clone
				}
			}
			out[state.ID] = state
		}
	}
	return out
}

func BuildPersonContexts(snapshot domain.Snapshot, previous map[string]domain.PersonContext, boards []BoardConfig, zones []domain.Zone, now time.Time) map[string]domain.PersonContext {
	relevantByZone := map[string][]domain.BoardSummary{}
	for _, board := range boards {
		summary, ok := snapshot.Boards[board.ID]
		if !ok {
			continue
		}
		for _, zoneID := range board.ZoneIDs {
			relevantByZone[zoneID] = append(relevantByZone[zoneID], summary)
		}
	}

	out := map[string]domain.PersonContext{}
	for id, person := range snapshot.People {
		memberships := membershipsForPerson(person, zones, previous[id], now)
		var nearest *domain.BoardSummary
		var relevant []domain.BoardSummary
		for _, membership := range memberships {
			if membership.Inside {
				relevant = append(relevant, relevantByZone[membership.ZoneID]...)
			}
		}
		if len(relevant) == 0 {
			relevant = nearestBoards(person, snapshot.Boards, snapshot.Stops, 3)
		}
		if len(relevant) > 0 {
			nearest = &relevant[0]
		}
		person.ZoneIDs = nil
		for _, membership := range memberships {
			if membership.Inside {
				person.ZoneIDs = append(person.ZoneIDs, membership.ZoneID)
			}
		}
		out[id] = domain.PersonContext{
			Person:        &person,
			Memberships:   memberships,
			NearestBoard:  nearest,
			RelevantStops: relevant,
			UpdatedAt:     timePtr(now),
		}
	}
	return out
}

func membershipsForPerson(person domain.PersonLocation, zones []domain.Zone, previous domain.PersonContext, now time.Time) []domain.ZoneMembership {
	prevByZone := map[string]domain.ZoneMembership{}
	for _, membership := range previous.Memberships {
		prevByZone[membership.ZoneID] = membership
	}
	out := make([]domain.ZoneMembership, 0, len(zones))
	for _, zone := range zones {
		distance := haversineMeters(person.Latitude, person.Longitude, zone.CenterLat, zone.CenterLng)
		thresholdIn := zone.RadiusMeters + zone.EnterBufferM
		thresholdOut := zone.RadiusMeters + zone.ExitBufferM
		prev := prevByZone[zone.ID]

		inside := distance <= thresholdIn
		if prev.Inside {
			inside = distance <= thresholdOut
		}

		membership := domain.ZoneMembership{
			ZoneID:    zone.ID,
			Inside:    inside,
			State:     "outside",
			UpdatedAt: timePtr(now),
			DistanceM: distance,
		}
		switch {
		case inside && prev.Inside:
			membership.State = "inside"
			membership.EnteredAt = prev.EnteredAt
		case inside && !prev.Inside:
			membership.State = "entering"
			membership.EnteredAt = timePtr(now)
		case !inside && prev.Inside:
			membership.State = "exiting"
			membership.EnteredAt = prev.EnteredAt
		default:
			membership.State = "outside"
		}
		if membership.EnteredAt != nil {
			dwell := int(now.Sub(*membership.EnteredAt).Seconds())
			if dwell < 0 {
				dwell = 0
			}
			membership.DwellSecs = dwell
			if zone.MinDwellSecs > 0 && membership.State == "entering" && dwell >= zone.MinDwellSecs {
				membership.State = "inside"
			}
		}
		out = append(out, membership)
	}
	return out
}

func nearestBoards(person domain.PersonLocation, boards map[string]domain.BoardSummary, stops map[string]domain.Stop, limit int) []domain.BoardSummary {
	type candidate struct {
		board    domain.BoardSummary
		distance float64
	}
	candidates := make([]candidate, 0, len(boards))
	for _, board := range boards {
		stop, ok := stops[board.StopID]
		if !ok {
			continue
		}
		candidates = append(candidates, candidate{
			board:    board,
			distance: haversineMeters(person.Latitude, person.Longitude, stop.Latitude, stop.Longitude),
		})
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].distance < candidates[j].distance
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	out := make([]domain.BoardSummary, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, candidate.board)
	}
	return out
}

func matchesBoard(board BoardConfig, arrival domain.Arrival) bool {
	if board.Headsign != "" && !strings.EqualFold(strings.TrimSpace(arrival.Headsign), strings.TrimSpace(board.Headsign)) {
		return false
	}
	if board.DirectionID != nil {
		if arrival.DirectionID == nil || *arrival.DirectionID != *board.DirectionID {
			return false
		}
	}
	if len(board.RouteIDs) == 0 {
		return true
	}
	for _, routeID := range board.RouteIDs {
		if routeID == arrival.RouteID {
			return true
		}
	}
	return false
}

func arrivalSummary(snapshot domain.Snapshot, arrival domain.Arrival, now time.Time) domain.ArrivalSummary {
	summary := domain.ArrivalSummary{Arrival: arrival}
	if when := arrivalTime(arrival); when != nil {
		eta := int64(when.Sub(now).Seconds())
		summary.ETASeconds = &eta
		minutes := int(math.Round(float64(eta) / 60))
		summary.ETAMinutes = &minutes
	}
	if arrival.VehicleID != "" {
		for _, vehicle := range snapshot.Vehicles {
			if vehicle.VehicleID != arrival.VehicleID {
				continue
			}
			if vehicle.CurrentStopSequence != nil && arrival.StopSequence != nil && *arrival.StopSequence >= *vehicle.CurrentStopSequence {
				stopsAway := int(*arrival.StopSequence - *vehicle.CurrentStopSequence)
				summary.StopsAway = &stopsAway
			}
			break
		}
	}
	return summary
}

func matchStopsAway(board domain.BoardSummary, threshold int) (*domain.ArrivalSummary, string, bool) {
	for _, arrival := range board.Upcoming {
		if arrival.StopsAway != nil && *arrival.StopsAway <= threshold {
			return &arrival, board.Name + " is " + strconvItoa(*arrival.StopsAway) + " stop(s) away", true
		}
	}
	return nil, "", false
}

func matchETAMinutes(board domain.BoardSummary, threshold int) (*domain.ArrivalSummary, string, bool) {
	for _, arrival := range board.Upcoming {
		if arrival.ETAMinutes != nil && *arrival.ETAMinutes <= threshold {
			return &arrival, board.Name + " arrives in " + strconvItoa(*arrival.ETAMinutes) + " minute(s)", true
		}
	}
	return nil, "", false
}

func arrivalSortTime(arrival domain.ArrivalSummary) time.Time {
	if when := arrivalTime(arrival.Arrival); when != nil {
		return *when
	}
	return time.Unix(1<<62, 0)
}

func arrivalTime(arrival domain.Arrival) *time.Time {
	if arrival.UpdatedArrivalTime != nil {
		return arrival.UpdatedArrivalTime
	}
	return arrival.ScheduledArrivalTime
}

func circlePolygon(lat, lng, radiusMeters float64, points int) [][]float64 {
	if points < 8 {
		points = 8
	}
	out := make([][]float64, 0, points+1)
	latRad := lat * math.Pi / 180
	for i := 0; i <= points; i++ {
		angle := 2 * math.Pi * float64(i) / float64(points)
		dLat := (radiusMeters / earthRadiusMeters) * math.Sin(angle)
		dLng := (radiusMeters / (earthRadiusMeters * math.Cos(latRad))) * math.Cos(angle)
		out = append(out, []float64{
			lng + dLng*180/math.Pi,
			lat + dLat*180/math.Pi,
		})
	}
	return out
}

func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	lat1Rad := lat1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusMeters * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func timePtr(value time.Time) *time.Time {
	value = value.UTC()
	return &value
}

func strconvItoa(value int) string {
	return strconv.Itoa(value)
}
