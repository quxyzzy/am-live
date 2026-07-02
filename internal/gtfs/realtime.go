package gtfs

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"

	gtfsrt "github.com/MobilityData/gtfs-realtime-bindings/golang/gtfs"
	"google.golang.org/protobuf/proto"

	"github.com/Quxyzzy/am-live/internal/domain"
)

type RealtimeSnapshot struct {
	Vehicles []domain.Vehicle
	Arrivals map[string][]domain.Arrival
}

func FetchVehiclePositions(ctx context.Context, client *http.Client, url, userAgent string, static StaticData) ([]domain.Vehicle, error) {
	feed, err := fetchFeed(ctx, client, url, userAgent)
	if err != nil {
		return nil, err
	}

	vehicles := make([]domain.Vehicle, 0, len(feed.Entity))
	for _, entity := range feed.Entity {
		if entity == nil || entity.Vehicle == nil {
			continue
		}
		record := vehicleFromEntity(entity.Vehicle, static)
		if record.VehicleID == "" {
			continue
		}
		vehicles = append(vehicles, record)
	}

	sort.Slice(vehicles, func(i, j int) bool {
		if vehicles[i].RouteID == vehicles[j].RouteID {
			return vehicles[i].VehicleID < vehicles[j].VehicleID
		}
		return vehicles[i].RouteID < vehicles[j].RouteID
	})
	return vehicles, nil
}

func FetchTripUpdates(ctx context.Context, client *http.Client, url, userAgent string, static StaticData, vehicles []domain.Vehicle) (map[string][]domain.Arrival, error) {
	feed, err := fetchFeed(ctx, client, url, userAgent)
	if err != nil {
		return nil, err
	}

	vehicleByTrip := map[string]domain.Vehicle{}
	for _, vehicle := range vehicles {
		if vehicle.TripID != "" {
			vehicleByTrip[vehicle.TripID] = vehicle
		}
	}

	arrivals := map[string][]domain.Arrival{}
	for _, entity := range feed.Entity {
		if entity == nil || entity.TripUpdate == nil {
			continue
		}

		trip := entity.TripUpdate.Trip
		tripID := trip.GetTripId()
		routeID := trip.GetRouteId()
		staticTrip, ok := static.Trips[tripID]
		if ok {
			if routeID == "" {
				routeID = staticTrip.RouteID
			}
		}
		route := static.Routes[routeID]

		var directionID *int
		if trip.DirectionId != nil {
			value := int(trip.GetDirectionId())
			directionID = &value
		} else if ok {
			directionID = staticTrip.DirectionID
		}

		var updateTimestamp *time.Time
		if ts := entity.TripUpdate.GetTimestamp(); ts > 0 {
			parsed := time.Unix(int64(ts), 0).UTC()
			updateTimestamp = &parsed
		}

		for _, stopTimeUpdate := range entity.TripUpdate.StopTimeUpdate {
			if stopTimeUpdate == nil {
				continue
			}

			stopID := stopTimeUpdate.GetStopId()
			if stopID == "" {
				continue
			}

			stop := static.Stops[stopID]
			arrival := domain.Arrival{
				StopID:              stopID,
				StopName:            stop.Name,
				RouteID:             routeID,
				RouteShortName:      route.ShortName,
				RouteLongName:       route.LongName,
				RouteType:           intPtr(route.Type, route.ID != ""),
				RouteMode:           route.Mode,
				TripID:              tripID,
				Headsign:            staticTrip.Headsign,
				DirectionID:         directionID,
				Status:              stopTimeStatus(stopTimeUpdate),
				StopSequence:        uint32Ptr(stopTimeUpdate.GetStopSequence(), stopTimeUpdate.StopSequence != nil),
				TripUpdateTimestamp: updateTimestamp,
			}

			if event := stopTimeUpdate.Arrival; event != nil {
				if value := event.GetTime(); value > 0 {
					t := time.Unix(value, 0).UTC()
					arrival.UpdatedArrivalTime = &t
				}
				if event.Delay != nil {
					delay := event.GetDelay()
					arrival.DelaySeconds = &delay
				}
			}
			if event := stopTimeUpdate.Departure; event != nil && arrival.UpdatedArrivalTime == nil {
				if value := event.GetTime(); value > 0 {
					t := time.Unix(value, 0).UTC()
					arrival.UpdatedArrivalTime = &t
				}
				if event.Delay != nil && arrival.DelaySeconds == nil {
					delay := event.GetDelay()
					arrival.DelaySeconds = &delay
				}
			}

			if arrival.UpdatedArrivalTime != nil && arrival.DelaySeconds != nil {
				scheduled := arrival.UpdatedArrivalTime.Add(-time.Duration(*arrival.DelaySeconds) * time.Second)
				arrival.ScheduledArrivalTime = &scheduled
			}

			if vehicle, ok := vehicleByTrip[tripID]; ok {
				arrival.VehicleID = vehicle.VehicleID
				arrival.VehicleLabel = vehicle.VehicleLabel
			}

			arrivals[stopID] = append(arrivals[stopID], arrival)
		}
	}

	for stopID := range arrivals {
		sort.Slice(arrivals[stopID], func(i, j int) bool {
			left := arrivals[stopID][i]
			right := arrivals[stopID][j]
			leftTime := arrivalSortTime(left)
			rightTime := arrivalSortTime(right)
			if leftTime.Equal(rightTime) {
				if left.RouteID == right.RouteID {
					return left.TripID < right.TripID
				}
				return left.RouteID < right.RouteID
			}
			return leftTime.Before(rightTime)
		})
	}
	return arrivals, nil
}

func fetchFeed(ctx context.Context, client *http.Client, url, userAgent string) (*gtfsrt.FeedMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GTFS-RT feed returned %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var message gtfsrt.FeedMessage
	if err := proto.Unmarshal(body, &message); err != nil {
		return nil, err
	}
	return &message, nil
}

func vehicleFromEntity(position *gtfsrt.VehiclePosition, static StaticData) domain.Vehicle {
	tripID := ""
	routeID := ""
	var directionID *int
	var headsign string

	if position.Trip != nil {
		tripID = position.Trip.GetTripId()
		routeID = position.Trip.GetRouteId()
		if position.Trip.DirectionId != nil {
			value := int(position.Trip.GetDirectionId())
			directionID = &value
		}
	}

	if trip, ok := static.Trips[tripID]; ok {
		if routeID == "" {
			routeID = trip.RouteID
		}
		if directionID == nil {
			directionID = trip.DirectionID
		}
		headsign = trip.Headsign
	}

	route := static.Routes[routeID]
	var routeType *int
	if route.ID != "" {
		routeType = intPtr(route.Type, true)
	}

	vehicleID := ""
	vehicleLabel := ""
	if position.Vehicle != nil {
		vehicleID = position.Vehicle.GetId()
		vehicleLabel = position.Vehicle.GetLabel()
	}
	if vehicleID == "" {
		vehicleID = tripID
	}

	var latitude float64
	var longitude float64
	if position.Position != nil {
		latitude = float64(position.Position.GetLatitude())
		longitude = float64(position.Position.GetLongitude())
	}

	var bearing *float64
	if position.Position != nil && position.Position.Bearing != nil {
		value := float64(position.Position.GetBearing())
		bearing = &value
	}

	var speed *float64
	if position.Position != nil && position.Position.Speed != nil {
		value := float64(position.Position.GetSpeed())
		speed = &value
	}

	var timestamp *time.Time
	if position.Timestamp != nil {
		value := time.Unix(int64(position.GetTimestamp()), 0).UTC()
		timestamp = &value
	}

	var currentStopSequence *uint32
	if position.CurrentStopSequence != nil {
		value := position.GetCurrentStopSequence()
		currentStopSequence = &value
	}

	var currentStatus string
	if position.CurrentStatus != nil {
		currentStatus = position.GetCurrentStatus().String()
	}

	return domain.Vehicle{
		VehicleID:           vehicleID,
		VehicleLabel:        vehicleLabel,
		TripID:              tripID,
		RouteID:             routeID,
		RouteType:           routeType,
		RouteMode:           route.Mode,
		RouteShortName:      route.ShortName,
		RouteLongName:       route.LongName,
		TripHeadsign:        headsign,
		DirectionID:         directionID,
		Latitude:            latitude,
		Longitude:           longitude,
		Bearing:             bearing,
		Speed:               speed,
		Timestamp:           timestamp,
		CurrentStopID:       position.GetStopId(),
		CurrentStopSequence: currentStopSequence,
		CurrentStatus:       currentStatus,
	}
}

func stopTimeStatus(stopTimeUpdate *gtfsrt.TripUpdate_StopTimeUpdate) string {
	if stopTimeUpdate == nil {
		return ""
	}
	if stopTimeUpdate.ScheduleRelationship != nil {
		return stopTimeUpdate.GetScheduleRelationship().String()
	}
	if stopTimeUpdate.Arrival != nil || stopTimeUpdate.Departure != nil {
		return "UPDATED"
	}
	return "SCHEDULED"
}

func intPtr(value int, ok bool) *int {
	if !ok {
		return nil
	}
	result := value
	return &result
}

func uint32Ptr(value uint32, ok bool) *uint32 {
	if !ok {
		return nil
	}
	result := value
	return &result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func arrivalSortTime(arrival domain.Arrival) time.Time {
	if arrival.UpdatedArrivalTime != nil {
		return *arrival.UpdatedArrivalTime
	}
	if arrival.ScheduledArrivalTime != nil {
		return *arrival.ScheduledArrivalTime
	}
	return time.Unix(1<<31-1, 0).UTC()
}
