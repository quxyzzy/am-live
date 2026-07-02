package gtfs

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Quxyzzy/am-live/internal/domain"
)

type StaticData struct {
	Routes     map[string]domain.Route
	Stops      map[string]domain.Stop
	Trips      map[string]domain.Trip
	StopRoutes map[string][]string
}

type StaticLoader struct {
	client    *http.Client
	url       string
	userAgent string

	mu            sync.RWMutex
	data          StaticData
	lastRefreshAt *time.Time
}

func NewStaticLoader(client *http.Client, url, userAgent string) *StaticLoader {
	return &StaticLoader{
		client:    client,
		url:       url,
		userAgent: userAgent,
		data: StaticData{
			Routes:     map[string]domain.Route{},
			Stops:      map[string]domain.Stop{},
			Trips:      map[string]domain.Trip{},
			StopRoutes: map[string][]string{},
		},
	}
}

func (l *StaticLoader) Refresh(ctx context.Context) (StaticData, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.url, nil)
	if err != nil {
		return StaticData{}, err
	}
	req.Header.Set("User-Agent", l.userAgent)

	resp, err := l.client.Do(req)
	if err != nil {
		return StaticData{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return StaticData{}, fmt.Errorf("static GTFS returned %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return StaticData{}, err
	}

	data, err := parseStaticZip(body)
	if err != nil {
		return StaticData{}, err
	}

	now := time.Now().UTC()
	l.mu.Lock()
	l.data = data
	l.lastRefreshAt = &now
	l.mu.Unlock()
	return data, nil
}

func (l *StaticLoader) Current() (StaticData, *time.Time) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.data, l.lastRefreshAt
}

func parseStaticZip(body []byte) (StaticData, error) {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return StaticData{}, err
	}

	files := map[string]*zip.File{}
	for _, file := range reader.File {
		files[file.Name] = file
	}

	routes, err := parseRoutes(files["routes.txt"])
	if err != nil {
		return StaticData{}, err
	}
	stops, err := parseStops(files["stops.txt"])
	if err != nil {
		return StaticData{}, err
	}
	trips, err := parseTrips(files["trips.txt"])
	if err != nil {
		return StaticData{}, err
	}
	stopRoutes, err := parseStopRoutes(files["stop_times.txt"], trips)
	if err != nil {
		return StaticData{}, err
	}

	return StaticData{
		Routes:     routes,
		Stops:      stops,
		Trips:      trips,
		StopRoutes: stopRoutes,
	}, nil
}

func parseRoutes(file *zip.File) (map[string]domain.Route, error) {
	rows, err := readCSV(file)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.Route, len(rows))
	for _, row := range rows {
		id := row["route_id"]
		if id == "" {
			continue
		}
		routeType := atoiDefault(row["route_type"], 3)
		out[id] = domain.Route{
			ID:        id,
			ShortName: row["route_short_name"],
			LongName:  row["route_long_name"],
			Type:      routeType,
			Mode:      RouteMode(routeType),
			Groups:    routeGroups(id),
		}
	}
	return out, nil
}

func parseStops(file *zip.File) (map[string]domain.Stop, error) {
	rows, err := readCSV(file)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.Stop, len(rows))
	for _, row := range rows {
		id := row["stop_id"]
		if id == "" {
			continue
		}
		out[id] = domain.Stop{
			ID:        id,
			Code:      row["stop_code"],
			Name:      row["stop_name"],
			Latitude:  atofDefault(row["stop_lat"], 0),
			Longitude: atofDefault(row["stop_lon"], 0),
		}
	}
	return out, nil
}

func parseTrips(file *zip.File) (map[string]domain.Trip, error) {
	rows, err := readCSV(file)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.Trip, len(rows))
	for _, row := range rows {
		id := row["trip_id"]
		if id == "" {
			continue
		}
		var directionID *int
		if value := row["direction_id"]; value != "" {
			parsed := atoiDefault(value, 0)
			directionID = &parsed
		}
		out[id] = domain.Trip{
			ID:          id,
			RouteID:     row["route_id"],
			Headsign:    row["trip_headsign"],
			DirectionID: directionID,
		}
	}
	return out, nil
}

func parseStopRoutes(file *zip.File, trips map[string]domain.Trip) (map[string][]string, error) {
	rows, err := readCSV(file)
	if err != nil {
		return nil, err
	}
	return buildStopRoutes(rows, trips), nil
}

func buildStopRoutes(rows []map[string]string, trips map[string]domain.Trip) map[string][]string {
	index := make(map[string]map[string]struct{})
	for _, row := range rows {
		stopID := row["stop_id"]
		tripID := row["trip_id"]
		if stopID == "" || tripID == "" {
			continue
		}
		trip, ok := trips[tripID]
		if !ok || trip.RouteID == "" {
			continue
		}
		if _, ok := index[stopID]; !ok {
			index[stopID] = map[string]struct{}{}
		}
		index[stopID][trip.RouteID] = struct{}{}
	}

	out := make(map[string][]string, len(index))
	for stopID, routeSet := range index {
		routes := make([]string, 0, len(routeSet))
		for routeID := range routeSet {
			routes = append(routes, routeID)
		}
		sort.Strings(routes)
		out[stopID] = routes
	}
	return out
}

func readCSV(file *zip.File) ([]map[string]string, error) {
	if file == nil {
		return nil, fmt.Errorf("missing GTFS file")
	}
	handle, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer handle.Close()

	reader := csv.NewReader(handle)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	header := rows[0]
	out := make([]map[string]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		entry := make(map[string]string, len(header))
		for i, key := range header {
			if i < len(row) {
				entry[key] = strings.TrimSpace(row[i])
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func RouteMode(routeType int) string {
	switch routeType {
	case 0:
		return "tram"
	case 1, 2:
		return "train"
	case 3, 700, 701, 702, 704, 705, 712, 715:
		return "bus"
	default:
		return "other"
	}
}

func routeGroups(routeID string) []string {
	var groups []string
	for _, group := range domain.Groups {
		for _, candidate := range group.RouteIDs {
			if candidate == routeID {
				groups = append(groups, group.ID)
				break
			}
		}
	}
	return groups
}

func atoiDefault(value string, fallback int) int {
	if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
		return parsed
	}
	return fallback
}

func atofDefault(value string, fallback float64) float64 {
	if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
		return parsed
	}
	return fallback
}
