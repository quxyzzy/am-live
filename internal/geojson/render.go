package geojson

import "github.com/Quxyzzy/am-live/internal/domain"

type FeatureCollection struct {
	Type     string    `json:"type"`
	Features []Feature `json:"features"`
}

type Feature struct {
	Type       string                 `json:"type"`
	Geometry   Geometry               `json:"geometry"`
	Properties map[string]interface{} `json:"properties"`
}

type Geometry struct {
	Type        string      `json:"type"`
	Coordinates interface{} `json:"coordinates"`
}

func Vehicles(vehicles []domain.Vehicle) FeatureCollection {
	features := make([]Feature, 0, len(vehicles))
	for _, vehicle := range vehicles {
		features = append(features, Feature{
			Type: "Feature",
			Geometry: Geometry{
				Type:        "Point",
				Coordinates: []float64{vehicle.Longitude, vehicle.Latitude},
			},
			Properties: map[string]interface{}{
				"route_id":       vehicle.RouteID,
				"route_type":     vehicle.RouteType,
				"route_mode":     vehicle.RouteMode,
				"trip_id":        vehicle.TripID,
				"vehicle_id":     vehicle.VehicleID,
				"vehicle_label":  vehicle.VehicleLabel,
				"direction_id":   vehicle.DirectionID,
				"bearing":        vehicle.Bearing,
				"speed":          vehicle.Speed,
				"timestamp":      vehicle.Timestamp,
				"headsign":       vehicle.TripHeadsign,
				"current_status": vehicle.CurrentStatus,
			},
		})
	}
	return FeatureCollection{
		Type:     "FeatureCollection",
		Features: features,
	}
}

func People(people map[string]domain.PersonLocation) FeatureCollection {
	features := make([]Feature, 0, len(people))
	for _, person := range people {
		features = append(features, Feature{
			Type: "Feature",
			Geometry: Geometry{
				Type:        "Point",
				Coordinates: []float64{person.Longitude, person.Latitude},
			},
			Properties: map[string]interface{}{
				"id":               person.ID,
				"name":             person.Name,
				"entity_id":        person.EntityID,
				"source_entity_id": person.SourceEntityID,
				"state":            person.State,
				"accuracy_meters":  person.AccuracyMeters,
				"source_type":      person.SourceType,
				"zone_ids":         person.ZoneIDs,
				"last_updated":     person.LastUpdated,
			},
		})
	}
	return FeatureCollection{Type: "FeatureCollection", Features: features}
}

func Zones(zones []domain.Zone) FeatureCollection {
	features := make([]Feature, 0, len(zones))
	for _, zone := range zones {
		ring := make([][]float64, 0, len(zone.Polygon))
		for _, point := range zone.Polygon {
			ring = append(ring, point)
		}
		features = append(features, Feature{
			Type: "Feature",
			Geometry: Geometry{
				Type:        "Polygon",
				Coordinates: [][][]float64{ring},
			},
			Properties: map[string]interface{}{
				"id":                  zone.ID,
				"name":                zone.Name,
				"category":            zone.Category,
				"center_latitude":     zone.CenterLat,
				"center_longitude":    zone.CenterLng,
				"radius_meters":       zone.RadiusMeters,
				"enter_buffer_meters": zone.EnterBufferM,
				"exit_buffer_meters":  zone.ExitBufferM,
				"min_dwell_seconds":   zone.MinDwellSecs,
				"tags":                zone.Tags,
			},
		})
	}
	return FeatureCollection{Type: "FeatureCollection", Features: features}
}
