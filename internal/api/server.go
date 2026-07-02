package api

import (
	"embed"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Quxyzzy/am-live/internal/domain"
	"github.com/Quxyzzy/am-live/internal/geojson"
	"github.com/Quxyzzy/am-live/internal/store"
)

type Server struct {
	store *store.SnapshotStore
	web   http.FileSystem
	mux   *http.ServeMux
}

func New(snapshotStore *store.SnapshotStore, webFS embed.FS) *Server {
	server := &Server{
		store: snapshotStore,
		web:   http.FS(webFS),
		mux:   http.NewServeMux(),
	}
	server.routes()
	return server
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) routes() {
	s.mux.Handle("/", http.FileServer(s.web))
	s.mux.HandleFunc("/healthz", s.handleHealthz)
	s.mux.HandleFunc("/api/groups", s.handleGroups)
	s.mux.HandleFunc("/api/focus-targets", s.handleFocusTargets)
	s.mux.HandleFunc("/api/people", s.handlePeople)
	s.mux.HandleFunc("/api/people.geojson", s.handlePeopleGeoJSON)
	s.mux.HandleFunc("/api/routes", s.handleRoutes)
	s.mux.HandleFunc("/api/stops", s.handleStopsSearch)
	s.mux.HandleFunc("/api/vehicles", s.handleVehicles)
	s.mux.HandleFunc("/api/vehicles.geojson", s.handleVehiclesGeoJSON)
	s.mux.HandleFunc("/api/zones", s.handleZones)
	s.mux.HandleFunc("/api/zones.geojson", s.handleZonesGeoJSON)
	s.mux.HandleFunc("/api/boards", s.handleBoards)
	s.mux.HandleFunc("/api/boards/", s.handleBoard)
	s.mux.HandleFunc("/api/triggers", s.handleTriggers)
	s.mux.HandleFunc("/api/triggers/", s.handleTrigger)
	s.mux.HandleFunc("/api/people/", s.handlePersonContext)
	s.mux.HandleFunc("/api/routes/", s.handleRouteGeoJSON)
	s.mux.HandleFunc("/api/groups/", s.handleGroupGeoJSON)
	s.mux.HandleFunc("/api/stops/", s.handleStopArrivals)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	status := http.StatusOK
	if snapshot.Metadata.LastRefreshAt == nil {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, map[string]interface{}{
		"ok":       status == http.StatusOK,
		"metadata": snapshot.Metadata,
		"counts": map[string]int{
			"vehicles": len(snapshot.Vehicles),
			"routes":   len(snapshot.Routes),
			"stops":    len(snapshot.Stops),
			"arrivals": len(snapshot.Arrivals),
			"people":   len(snapshot.People),
			"zones":    len(snapshot.Zones),
			"boards":   len(snapshot.Boards),
			"triggers": len(snapshot.Triggers),
		},
	})
}

func (s *Server) handleGroups(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"groups": domain.Groups})
}

func (s *Server) handleFocusTargets(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"selected_id": snapshot.SelectedFocusTargetID,
		"targets":     snapshot.FocusTargets,
		"metadata":    snapshot.Metadata,
	})
}

func (s *Server) handlePeople(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	people := make([]domain.PersonLocation, 0, len(snapshot.People))
	for _, person := range snapshot.People {
		people = append(people, person)
	}
	sort.Slice(people, func(i, j int) bool {
		return people[i].Name < people[j].Name
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"selected_id": snapshot.SelectedFocusTargetID,
		"people":      people,
		"metadata":    snapshot.Metadata,
	})
}

func (s *Server) handlePeopleGeoJSON(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	writeJSON(w, http.StatusOK, geojson.People(snapshot.People))
}

func (s *Server) handleRoutes(w http.ResponseWriter, r *http.Request) {
	snapshot := s.store.Current()
	vehicles := filterVehicles(snapshot.Vehicles, filtersFromRequest(r, ""))
	activeRouteIDs := map[string]struct{}{}
	for _, vehicle := range vehicles {
		if vehicle.RouteID != "" {
			activeRouteIDs[vehicle.RouteID] = struct{}{}
		}
	}

	routes := make([]domain.Route, 0, len(snapshot.Routes))
	for id, route := range snapshot.Routes {
		if _, ok := activeRouteIDs[id]; len(activeRouteIDs) > 0 && !ok {
			continue
		}
		routes = append(routes, route)
	}
	sort.Slice(routes, func(i, j int) bool {
		return routes[i].ID < routes[j].ID
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{"routes": routes})
}

func (s *Server) handleVehicles(w http.ResponseWriter, r *http.Request) {
	snapshot := s.store.Current()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"vehicles": filterVehicles(snapshot.Vehicles, filtersFromRequest(r, "")),
		"metadata": snapshot.Metadata,
	})
}

func (s *Server) handleVehiclesGeoJSON(w http.ResponseWriter, r *http.Request) {
	snapshot := s.store.Current()
	writeJSON(w, http.StatusOK, geojson.Vehicles(filterVehicles(snapshot.Vehicles, filtersFromRequest(r, ""))))
}

func (s *Server) handleZones(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"zones":    snapshot.Zones,
		"metadata": snapshot.Metadata,
	})
}

func (s *Server) handleZonesGeoJSON(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	writeJSON(w, http.StatusOK, geojson.Zones(snapshot.Zones))
}

func (s *Server) handleBoards(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	boards := make([]domain.BoardSummary, 0, len(snapshot.Boards))
	for _, board := range snapshot.Boards {
		boards = append(boards, board)
	}
	sort.Slice(boards, func(i, j int) bool {
		return boards[i].Name < boards[j].Name
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"boards":   boards,
		"metadata": snapshot.Metadata,
	})
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	boardID := strings.TrimPrefix(r.URL.Path, "/api/boards/")
	if boardID == "" {
		http.NotFound(w, r)
		return
	}
	snapshot := s.store.Current()
	board, ok := snapshot.Boards[boardID]
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"board":    board,
		"metadata": snapshot.Metadata,
	})
}

func (s *Server) handleTriggers(w http.ResponseWriter, _ *http.Request) {
	snapshot := s.store.Current()
	triggers := make([]domain.TriggerState, 0, len(snapshot.Triggers))
	for _, trigger := range snapshot.Triggers {
		triggers = append(triggers, trigger)
	}
	sort.Slice(triggers, func(i, j int) bool {
		return triggers[i].Name < triggers[j].Name
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"triggers": triggers,
		"metadata": snapshot.Metadata,
	})
}

func (s *Server) handleTrigger(w http.ResponseWriter, r *http.Request) {
	triggerID := strings.TrimPrefix(r.URL.Path, "/api/triggers/")
	if triggerID == "" {
		http.NotFound(w, r)
		return
	}
	snapshot := s.store.Current()
	trigger, ok := snapshot.Triggers[triggerID]
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"trigger":  trigger,
		"metadata": snapshot.Metadata,
	})
}

func (s *Server) handlePersonContext(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/people/")
	personID, _, ok := strings.Cut(path, "/")
	if !ok || !strings.HasSuffix(path, "/context") || personID == "" {
		http.NotFound(w, r)
		return
	}
	snapshot := s.store.Current()
	context, ok := snapshot.PersonContexts[personID]
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"context":  context,
		"metadata": snapshot.Metadata,
	})
}

func (s *Server) handleStopsSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"stops": []domain.StopMatch{}})
		return
	}

	limit := parsePositiveInt(r.URL.Query().Get("limit"), 8)
	if limit > 20 {
		limit = 20
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"stops": buildStopMatches(s.store.Current(), query, limit),
	})
}

func (s *Server) handleRouteGeoJSON(w http.ResponseWriter, r *http.Request) {
	routeID := strings.TrimPrefix(r.URL.Path, "/api/routes/")
	routeID = strings.TrimSuffix(routeID, ".geojson")
	if routeID == "" {
		http.NotFound(w, r)
		return
	}

	snapshot := s.store.Current()
	writeJSON(w, http.StatusOK, geojson.Vehicles(filterVehicles(snapshot.Vehicles, filtersFromRequest(r, routeID))))
}

func (s *Server) handleGroupGeoJSON(w http.ResponseWriter, r *http.Request) {
	groupID := strings.TrimPrefix(r.URL.Path, "/api/groups/")
	groupID = strings.TrimSuffix(groupID, ".geojson")
	if groupID == "" {
		http.NotFound(w, r)
		return
	}

	snapshot := s.store.Current()
	filters := filtersFromRequest(r, "")
	filters.groupID = groupID
	writeJSON(w, http.StatusOK, geojson.Vehicles(filterVehicles(snapshot.Vehicles, filters)))
}

func (s *Server) handleStopArrivals(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/stops/")
	stopID, _, ok := strings.Cut(path, "/")
	if !ok || !strings.HasSuffix(path, "/arrivals") || stopID == "" {
		http.NotFound(w, r)
		return
	}

	snapshot := s.store.Current()
	arrivals := snapshot.Arrivals[stopID]
	arrivals = filterArrivals(arrivals, filtersFromRequest(r, ""))
	stop := snapshot.Stops[stopID]

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"stop": map[string]interface{}{
			"id":        stopID,
			"name":      stop.Name,
			"latitude":  stop.Latitude,
			"longitude": stop.Longitude,
		},
		"arrivals": arrivals,
		"metadata": snapshot.Metadata,
	})
}

type filters struct {
	groupID   string
	routeIDs  map[string]struct{}
	modes     map[string]struct{}
	direction *int
}

func filtersFromRequest(r *http.Request, routeID string) filters {
	query := r.URL.Query()
	out := filters{
		groupID:  query.Get("group"),
		routeIDs: splitSet(query.Get("route")),
		modes:    splitSet(query.Get("mode")),
	}
	if routeID != "" {
		out.routeIDs[routeID] = struct{}{}
	}
	if value := query.Get("direction"); value != "" && value != "all" {
		if value == "0" || value == "1" {
			direction := int(value[0] - '0')
			out.direction = &direction
		}
	}
	return out
}

func filterVehicles(vehicles []domain.Vehicle, filters filters) []domain.Vehicle {
	out := make([]domain.Vehicle, 0, len(vehicles))
	for _, vehicle := range vehicles {
		if !matchesGroup(filters.groupID, vehicle.RouteID, vehicle.RouteMode) {
			continue
		}
		if len(filters.routeIDs) > 0 {
			if _, ok := filters.routeIDs[vehicle.RouteID]; !ok {
				continue
			}
		}
		if len(filters.modes) > 0 {
			if _, ok := filters.modes[vehicle.RouteMode]; !ok {
				continue
			}
		}
		if filters.direction != nil {
			if vehicle.DirectionID == nil || *vehicle.DirectionID != *filters.direction {
				continue
			}
		}
		out = append(out, vehicle)
	}
	return out
}

func filterArrivals(arrivals []domain.Arrival, filters filters) []domain.Arrival {
	out := make([]domain.Arrival, 0, len(arrivals))
	for _, arrival := range arrivals {
		if !matchesGroup(filters.groupID, arrival.RouteID, arrival.RouteMode) {
			continue
		}
		if len(filters.routeIDs) > 0 {
			if _, ok := filters.routeIDs[arrival.RouteID]; !ok {
				continue
			}
		}
		if len(filters.modes) > 0 {
			if _, ok := filters.modes[arrival.RouteMode]; !ok {
				continue
			}
		}
		if filters.direction != nil {
			if arrival.DirectionID == nil || *arrival.DirectionID != *filters.direction {
				continue
			}
		}
		out = append(out, arrival)
	}
	return out
}

func matchesGroup(groupID, routeID, routeMode string) bool {
	if groupID == "" || groupID == "all" {
		return true
	}
	for _, group := range domain.Groups {
		if group.ID != groupID {
			continue
		}
		for _, mode := range group.Modes {
			if mode == routeMode {
				return true
			}
		}
		for _, token := range group.RouteIDs {
			if matchesRouteToken(token, routeID) {
				return true
			}
		}
		return false
	}
	return false
}

func matchesRouteToken(token, routeID string) bool {
	if token == routeID {
		return true
	}
	if !strings.HasPrefix(routeID, token) || len(routeID) <= len(token) {
		return false
	}
	for _, char := range routeID[len(token):] {
		if !unicode.IsUpper(char) && !unicode.IsDigit(char) && char != '/' {
			return false
		}
	}
	return true
}

func splitSet(value string) map[string]struct{} {
	out := map[string]struct{}{}
	if value == "" || value == "all" {
		return out
	}
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" && part != "all" {
			out[part] = struct{}{}
		}
	}
	return out
}

func buildStopMatches(snapshot domain.Snapshot, query string, limit int) []domain.StopMatch {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" || limit <= 0 {
		return nil
	}

	type rankedStop struct {
		match domain.StopMatch
		rank  int
	}

	matches := make([]rankedStop, 0)
	for stopID, stop := range snapshot.Stops {
		routeIDs := snapshot.StopRoutes[stopID]
		if len(routeIDs) == 0 {
			continue
		}

		name := strings.ToLower(stop.Name)
		code := strings.ToLower(stop.Code)
		stopKey := strings.ToLower(stop.ID)

		rank := -1
		switch {
		case strings.Contains(name, query):
			rank = strings.Index(name, query)
		case code != "" && strings.Contains(code, query):
			rank = 1000 + strings.Index(code, query)
		case strings.Contains(stopKey, query):
			rank = 2000 + strings.Index(stopKey, query)
		default:
			continue
		}

		matches = append(matches, rankedStop{
			rank: rank,
			match: domain.StopMatch{
				ID:        stop.ID,
				Code:      stop.Code,
				Name:      stop.Name,
				Latitude:  stop.Latitude,
				Longitude: stop.Longitude,
				RouteIDs:  append([]string(nil), routeIDs...),
				Modes:     modesForRoutes(snapshot.Routes, routeIDs),
			},
		})
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].rank != matches[j].rank {
			return matches[i].rank < matches[j].rank
		}
		if matches[i].match.Name != matches[j].match.Name {
			return matches[i].match.Name < matches[j].match.Name
		}
		return matches[i].match.ID < matches[j].match.ID
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}

	out := make([]domain.StopMatch, 0, len(matches))
	for _, match := range matches {
		out = append(out, match.match)
	}
	return out
}

func modesForRoutes(routes map[string]domain.Route, routeIDs []string) []string {
	modeSet := map[string]struct{}{}
	for _, routeID := range routeIDs {
		route, ok := routes[routeID]
		if !ok || route.Mode == "" || route.Mode == "other" {
			continue
		}
		modeSet[route.Mode] = struct{}{}
	}

	modes := make([]string, 0, len(modeSet))
	for mode := range modeSet {
		modes = append(modes, mode)
	}
	sort.Strings(modes)
	return modes
}

func parsePositiveInt(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
