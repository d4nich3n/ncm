package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// GroupRef includes the canonical path and its parent for filtering, without
// expanding one monitor into multiple rows or workers.
type GroupRef struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	ParentID   *int64 `json:"parent_id"`
	ParentName string `json:"parent_name,omitempty"`
}

const groupJSON = `(SELECT COALESCE(json_group_array(json_object('id',id,'name',name,'parent_id',parent_id,'parent_name',parent_name)),'[]') FROM (SELECT g.id,g.name,g.parent_id,COALESCE(p.name,'') AS parent_name FROM monitor_group_members mm JOIN monitor_groups g ON g.id=mm.group_id LEFT JOIN monitor_groups p ON p.id=g.parent_id WHERE mm.monitor_id=monitors.id ORDER BY g.id))`

func groupSnapshotJSON(m Monitor) string {
	b, _ := json.Marshal(m.Groups)
	if len(m.Groups) == 0 {
		b = []byte("[]")
	}
	return string(b)
}

// Resolve the caller's explicit group IDs. Legacy callers may still use
// group_name alone. Membership is always replaced in the same transaction.
func resolveGroups(ctx context.Context, tx *sql.Tx, m *Monitor) ([]int64, error) {
	if m.GroupIDs == nil {
		var id int64
		if err := tx.QueryRowContext(ctx, "SELECT id FROM monitor_groups WHERE name=?", m.GroupName).Scan(&id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("%w: group does not exist", ErrInvalid)
			}
			return nil, err
		}
		return []int64{id}, nil
	}
	if len(m.GroupIDs) == 0 || len(m.GroupIDs) > 100 {
		return nil, fmt.Errorf("%w: select 1–100 groups", ErrInvalid)
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for _, id := range m.GroupIDs {
		if seen[id] {
			continue
		}
		var name string
		if err := tx.QueryRowContext(ctx, "SELECT name FROM monitor_groups WHERE id=?", id).Scan(&name); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("%w: group does not exist", ErrInvalid)
			}
			return nil, err
		}
		if len(ids) == 0 {
			m.GroupName = name
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}

func replaceMembership(ctx context.Context, tx *sql.Tx, monitorID int64, ids []int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM monitor_group_members WHERE monitor_id=?", monitorID); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "INSERT INTO monitor_group_members(monitor_id,group_id) VALUES(?,?)", monitorID, id); err != nil {
			return sqliteError(err)
		}
	}
	return nil
}

func groupPath(ctx context.Context, tx *sql.Tx, label string, parentID *int64) (string, error) {
	if !ValidName(label, 100) || strings.Contains(label, " / ") {
		return "", fmt.Errorf("%w: group name must be 1–100 characters without ' / '", ErrInvalid)
	}
	if parentID == nil {
		return label, nil
	}
	var name string
	var parent sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT name,parent_id FROM monitor_groups WHERE id=?", *parentID).Scan(&name, &parent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: parent not found", ErrInvalid)
		}
		return "", err
	}
	if parent.Valid || name == "Default" {
		return "", fmt.Errorf("%w: select a root group other than Default", ErrInvalid)
	}
	path := name + " / " + label
	if !ValidName(path, 100) {
		return "", fmt.Errorf("%w: full group path exceeds 100 characters", ErrInvalid)
	}
	return path, nil
}
