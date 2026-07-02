package config

import (
	"os"
	"time"
)

const (
	defaultListenAddr     = ":8080"
	defaultPollInterval   = 15 * time.Second
	defaultStaticRefresh  = 12 * time.Hour
	defaultRequestTimeout = 10 * time.Second
)

type Config struct {
	ListenAddr            string
	VehiclePositionsURL   string
	TripUpdatesURL        string
	ServiceAlertsURL      string
	StaticGTFSURL         string
	HAStateDBPath         string
	HAFocusHelperEntity   string
	PeopleConfigPath      string
	ZonesConfigPath       string
	BoardsConfigPath      string
	PollInterval          time.Duration
	StaticRefreshInterval time.Duration
	RequestTimeout        time.Duration
	UserAgent             string
}

func Load() Config {
	return Config{
		ListenAddr:            envOrDefault("AM_LIVE_LISTEN_ADDR", defaultListenAddr),
		VehiclePositionsURL:   envOrDefault("AM_LIVE_VEHICLE_POSITIONS_URL", "https://gtfs.adelaidemetro.com.au/v1/realtime/vehicle_positions"),
		TripUpdatesURL:        envOrDefault("AM_LIVE_TRIP_UPDATES_URL", "https://gtfs.adelaidemetro.com.au/v1/realtime/trip_updates"),
		ServiceAlertsURL:      os.Getenv("AM_LIVE_SERVICE_ALERTS_URL"),
		StaticGTFSURL:         envOrDefault("AM_LIVE_STATIC_GTFS_URL", "https://gtfs.adelaidemetro.com.au/v1/static/latest/google_transit.zip"),
		HAStateDBPath:         os.Getenv("AM_LIVE_HA_STATE_DB_PATH"),
		HAFocusHelperEntity:   envOrDefault("AM_LIVE_HA_FOCUS_HELPER_ENTITY", "input_select.transit_map_focus_target"),
		PeopleConfigPath:      os.Getenv("AM_LIVE_PEOPLE_CONFIG_PATH"),
		ZonesConfigPath:       os.Getenv("AM_LIVE_ZONES_CONFIG_PATH"),
		BoardsConfigPath:      os.Getenv("AM_LIVE_BOARDS_CONFIG_PATH"),
		PollInterval:          durationOrDefault("AM_LIVE_POLL_INTERVAL", defaultPollInterval),
		StaticRefreshInterval: durationOrDefault("AM_LIVE_STATIC_REFRESH_INTERVAL", defaultStaticRefresh),
		RequestTimeout:        durationOrDefault("AM_LIVE_REQUEST_TIMEOUT", defaultRequestTimeout),
		UserAgent:             envOrDefault("AM_LIVE_USER_AGENT", "am-live/0.1"),
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func durationOrDefault(key string, fallback time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			return parsed
		}
	}
	return fallback
}
