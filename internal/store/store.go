package store

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/Quxyzzy/am-live/internal/config"
	"github.com/Quxyzzy/am-live/internal/domain"
	"github.com/Quxyzzy/am-live/internal/gtfs"
	"github.com/Quxyzzy/am-live/internal/ha"
	"github.com/Quxyzzy/am-live/internal/runtime"
)

type SnapshotStore struct {
	mu       sync.RWMutex
	snapshot domain.Snapshot
}

func NewSnapshotStore() *SnapshotStore {
	return &SnapshotStore{
		snapshot: domain.Snapshot{
			Routes:         map[string]domain.Route{},
			Stops:          map[string]domain.Stop{},
			Trips:          map[string]domain.Trip{},
			StopRoutes:     map[string][]string{},
			Arrivals:       map[string][]domain.Arrival{},
			People:         map[string]domain.PersonLocation{},
			Boards:         map[string]domain.BoardSummary{},
			Triggers:       map[string]domain.TriggerState{},
			PersonContexts: map[string]domain.PersonContext{},
		},
	}
}

func (s *SnapshotStore) Update(snapshot domain.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot = snapshot
}

func (s *SnapshotStore) Current() domain.Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot
}

type Refresher struct {
	cfg     config.Config
	client  *http.Client
	static  *gtfs.StaticLoader
	store   *SnapshotStore
	logger  *slog.Logger
	ha      *ha.Reader
	runtime runtime.RuntimeConfig
}

func NewRefresher(cfg config.Config, client *http.Client, static *gtfs.StaticLoader, store *SnapshotStore, logger *slog.Logger) *Refresher {
	runtimeConfig, err := runtime.LoadConfig(cfg.PeopleConfigPath, cfg.ZonesConfigPath, cfg.BoardsConfigPath)
	if err != nil {
		logger.Warn("runtime config load failed", "error", err)
	}
	return &Refresher{
		cfg:     cfg,
		client:  client,
		static:  static,
		store:   store,
		logger:  logger,
		ha:      ha.NewReader(cfg.HAStateDBPath),
		runtime: runtimeConfig,
	}
}

func (r *Refresher) Run(ctx context.Context) {
	_ = r.Refresh(ctx)

	pollTicker := time.NewTicker(r.cfg.PollInterval)
	staticTicker := time.NewTicker(r.cfg.StaticRefreshInterval)
	defer pollTicker.Stop()
	defer staticTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-pollTicker.C:
			_ = r.Refresh(ctx)
		case <-staticTicker.C:
			_, err := r.static.Refresh(ctx)
			if err != nil {
				r.setError(err)
				r.logger.Error("static GTFS refresh failed", "error", err)
				continue
			}
			_ = r.Refresh(ctx)
		}
	}
}

func (r *Refresher) Refresh(ctx context.Context) error {
	current := r.store.Current()
	staticData, lastStaticRefresh := r.static.Current()
	if len(staticData.Routes) == 0 && r.cfg.StaticGTFSURL != "" {
		var err error
		staticData, err = r.static.Refresh(ctx)
		if err != nil {
			r.setError(err)
			return err
		}
		_, lastStaticRefresh = r.static.Current()
	}

	vehicles, err := gtfs.FetchVehiclePositions(ctx, r.client, r.cfg.VehiclePositionsURL, r.cfg.UserAgent, staticData)
	if err != nil {
		r.setError(err)
		return err
	}

	arrivals, err := gtfs.FetchTripUpdates(ctx, r.client, r.cfg.TripUpdatesURL, r.cfg.UserAgent, staticData, vehicles)
	if err != nil {
		r.setError(err)
		return err
	}

	now := time.Now().UTC()
	people, focusTargets, selectedFocusID, haUpdatedAt, err := r.ha.Read(ctx, r.runtime, r.cfg.HAFocusHelperEntity)
	if err != nil {
		r.logger.Warn("home assistant state refresh failed", "error", err)
	}

	snapshot := domain.Snapshot{
		Vehicles:              vehicles,
		Routes:                staticData.Routes,
		Stops:                 staticData.Stops,
		Trips:                 staticData.Trips,
		StopRoutes:            staticData.StopRoutes,
		Arrivals:              arrivals,
		People:                people,
		FocusTargets:          focusTargets,
		SelectedFocusTargetID: selectedFocusID,
		Zones:                 runtime.Zones(r.runtime.Zones),
		Metadata: domain.Metadata{
			ServiceAlertsEnabled: false,
			LastRefreshAt:        &now,
			LastStaticRefreshAt:  lastStaticRefresh,
			LastHARefreshAt:      haUpdatedAt,
		},
	}
	snapshot.Boards = runtime.BuildBoardSummaries(snapshot, r.runtime.Boards, now)
	snapshot.Triggers = runtime.BuildTriggerStates(snapshot, r.runtime.Boards, snapshot.Boards, now)
	snapshot.PersonContexts = runtime.BuildPersonContexts(snapshot, current.PersonContexts, r.runtime.Boards, snapshot.Zones, now)
	for id, person := range snapshot.People {
		if context, ok := snapshot.PersonContexts[id]; ok && context.Person != nil {
			snapshot.People[id] = *context.Person
		} else {
			snapshot.People[id] = person
		}
	}
	for i := range snapshot.FocusTargets {
		person, ok := snapshot.People[snapshot.FocusTargets[i].ID]
		if !ok {
			continue
		}
		copy := person
		snapshot.FocusTargets[i].Person = &copy
	}
	r.store.Update(snapshot)
	return nil
}

func (r *Refresher) setError(err error) {
	snapshot := r.store.Current()
	snapshot.Metadata.LastError = err.Error()
	r.store.Update(snapshot)
}
