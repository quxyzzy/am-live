package ha

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Quxyzzy/am-live/internal/domain"
	"github.com/Quxyzzy/am-live/internal/runtime"
)

type Reader struct {
	dbPath string
}

type stateRow struct {
	EntityID      string
	State         string
	SharedAttrs   sql.NullString
	LastUpdatedTS sql.NullFloat64
}

func NewReader(dbPath string) *Reader {
	return &Reader{dbPath: dbPath}
}

func (r *Reader) Enabled() bool {
	return r != nil && r.dbPath != ""
}

func (r *Reader) Read(ctx context.Context, cfg runtime.RuntimeConfig, focusHelperEntity string) (map[string]domain.PersonLocation, []domain.FocusTarget, string, *time.Time, error) {
	if !r.Enabled() {
		return map[string]domain.PersonLocation{}, nil, "", nil, nil
	}

	db, err := sql.Open("sqlite", "file:"+r.dbPath+"?mode=ro")
	if err != nil {
		return nil, nil, "", nil, err
	}
	defer db.Close()

	entityIDs := make([]string, 0, len(cfg.People)+1)
	seen := map[string]struct{}{}
	for _, person := range cfg.People {
		for _, entityID := range []string{person.EntityID, person.SourceEntityID} {
			if entityID == "" {
				continue
			}
			if _, ok := seen[entityID]; ok {
				continue
			}
			entityIDs = append(entityIDs, entityID)
			seen[entityID] = struct{}{}
		}
	}
	if focusHelperEntity != "" {
		entityIDs = append(entityIDs, focusHelperEntity)
	}
	if len(entityIDs) == 0 {
		return map[string]domain.PersonLocation{}, nil, "", nil, nil
	}

	rows, err := readLatestStates(ctx, db, entityIDs)
	if err != nil {
		return nil, nil, "", nil, err
	}

	helperValue := ""
	var helperUpdated *time.Time
	if helperRow, ok := rows[focusHelperEntity]; ok {
		helperValue = helperRow.State
		helperUpdated = timestampPtr(helperRow.LastUpdatedTS)
	}

	people := map[string]domain.PersonLocation{}
	for _, personCfg := range cfg.People {
		row, ok := rows[personCfg.EntityID]
		if !ok && personCfg.SourceEntityID != "" {
			row, ok = rows[personCfg.SourceEntityID]
		}
		if !ok {
			continue
		}
		person, err := personFromRow(personCfg, row)
		if err != nil {
			continue
		}
		people[person.ID] = person
	}

	focusTargets := make([]domain.FocusTarget, 0, len(cfg.People))
	selectedID := ""
	for _, personCfg := range cfg.People {
		person := people[personCfg.ID]
		selected := false
		for _, helperOption := range personCfg.HelperValues {
			if helperOption == helperValue && helperValue != "" {
				selected = true
				selectedID = personCfg.ID
				break
			}
		}
		target := domain.FocusTarget{
			ID:         personCfg.ID,
			Name:       personCfg.Name,
			Selected:   selected,
			HelperName: helperValue,
		}
		if person.ID != "" {
			copy := person
			target.Person = &copy
		}
		focusTargets = append(focusTargets, target)
	}
	if selectedID == "" && len(focusTargets) > 0 {
		selectedID = focusTargets[0].ID
		focusTargets[0].Selected = true
	}

	return people, focusTargets, selectedID, helperUpdated, nil
}

func readLatestStates(ctx context.Context, db *sql.DB, entityIDs []string) (map[string]stateRow, error) {
	if len(entityIDs) == 0 {
		return map[string]stateRow{}, nil
	}
	args := make([]interface{}, 0, len(entityIDs))
	placeholders := ""
	for i, entityID := range entityIDs {
		if i > 0 {
			placeholders += ","
		}
		placeholders += "?"
		args = append(args, entityID)
	}

	query := fmt.Sprintf(`
WITH latest AS (
  SELECT sm.entity_id, MAX(s.last_updated_ts) AS max_ts
  FROM states s
  JOIN states_meta sm ON sm.metadata_id = s.metadata_id
  WHERE sm.entity_id IN (%s)
  GROUP BY sm.entity_id
)
SELECT sm.entity_id, s.state, sa.shared_attrs, s.last_updated_ts
FROM states s
JOIN states_meta sm ON sm.metadata_id = s.metadata_id
JOIN latest l ON l.entity_id = sm.entity_id AND l.max_ts = s.last_updated_ts
LEFT JOIN state_attributes sa ON sa.attributes_id = s.attributes_id
`, placeholders)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]stateRow{}
	for rows.Next() {
		var row stateRow
		if err := rows.Scan(&row.EntityID, &row.State, &row.SharedAttrs, &row.LastUpdatedTS); err != nil {
			return nil, err
		}
		out[row.EntityID] = row
	}
	return out, rows.Err()
}

func personFromRow(cfg runtime.PersonConfig, row stateRow) (domain.PersonLocation, error) {
	attrs := map[string]interface{}{}
	if row.SharedAttrs.Valid && row.SharedAttrs.String != "" {
		if err := json.Unmarshal([]byte(row.SharedAttrs.String), &attrs); err != nil {
			return domain.PersonLocation{}, err
		}
	}
	latitude, okLat := asFloat64(attrs["latitude"])
	longitude, okLng := asFloat64(attrs["longitude"])
	if !okLat || !okLng {
		return domain.PersonLocation{}, errors.New("missing coordinates")
	}
	person := domain.PersonLocation{
		ID:             cfg.ID,
		Name:           cfg.Name,
		EntityID:       cfg.EntityID,
		SourceEntityID: cfg.SourceEntityID,
		State:          row.State,
		Latitude:       latitude,
		Longitude:      longitude,
		SourceType:     asString(attrs["source_type"]),
		LastUpdated:    timestampPtr(row.LastUpdatedTS),
	}
	if source := asString(attrs["source"]); source != "" {
		person.SourceEntityID = source
	}
	if accuracy, ok := asFloat64(attrs["gps_accuracy"]); ok {
		person.AccuracyMeters = &accuracy
	}
	return person, nil
}

func asFloat64(value interface{}) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	default:
		return 0, false
	}
}

func asString(value interface{}) string {
	if typed, ok := value.(string); ok {
		return typed
	}
	return ""
}

func timestampPtr(value sql.NullFloat64) *time.Time {
	if !value.Valid {
		return nil
	}
	seconds := int64(value.Float64)
	nanos := int64((value.Float64 - float64(seconds)) * float64(time.Second))
	ts := time.Unix(seconds, nanos).UTC()
	return &ts
}
