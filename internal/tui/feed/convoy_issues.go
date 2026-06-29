package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/steveyegge/gastown/internal/beads"
	"github.com/steveyegge/gastown/internal/constants"
)

type trackedStatus struct {
	ID     string
	Status string
}

// getTrackedIssueStatus queries tracked issues and their status.
func getTrackedIssueStatus(townRoot, beadsDir, convoyID string) []trackedStatus {
	if !convoyIDPattern.MatchString(convoyID) {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), constants.BdSubprocessTimeout)
	defer cancel()

	ids := getTrackedIssueIDs(ctx, beadsDir, convoyID)
	if len(ids) == 0 {
		return nil
	}

	freshStatus := refreshTrackedStatus(townRoot, beadsDir, ids)

	tracked := make([]trackedStatus, 0, len(ids))
	for _, id := range ids {
		status := "unknown"
		if fresh, ok := freshStatus[id]; ok && fresh != "" {
			status = fresh
		}
		tracked = append(tracked, trackedStatus{ID: id, Status: status})
	}

	return tracked
}

func getTrackedIssueIDs(ctx context.Context, beadsDir, convoyID string) []string {
	ids, err := trackedIssueIDsFromSQL(ctx, beadsDir, convoyID)
	if err == nil && len(ids) > 0 {
		return ids
	}

	ids, err = trackedIssueIDsFromDepList(ctx, beadsDir, convoyID)
	if err == nil && len(ids) > 0 {
		return ids
	}

	ids, err = trackedIssueIDsFromShow(ctx, beadsDir, convoyID)
	if err == nil {
		return ids
	}

	return nil
}

func trackedIssueIDsFromSQL(ctx context.Context, beadsDir, convoyID string) ([]string, error) {
	if !convoyIDPattern.MatchString(convoyID) {
		return nil, fmt.Errorf("invalid convoy ID: %q", convoyID)
	}

	queries := []string{
		fmt.Sprintf("SELECT COALESCE(depends_on_issue_id, depends_on_wisp_id, depends_on_external) AS depends_on_id FROM dependencies WHERE issue_id = '%s' AND type = 'tracks'", convoyID),
		fmt.Sprintf("SELECT depends_on_id FROM dependencies WHERE issue_id = '%s' AND type = 'tracks'", convoyID),
	}

	var lastErr error
	for _, query := range queries {
		ids, err := trackedIssueIDsFromSQLQuery(ctx, beadsDir, query)
		if err == nil {
			return ids, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func trackedIssueIDsFromSQLQuery(ctx context.Context, beadsDir, query string) ([]string, error) {
	out, err := runFeedBDJSON(ctx, beadsDir, "sql", query, "--json")
	if err != nil {
		return nil, err
	}

	var rows []map[string]string
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, fmt.Errorf("parsing dependency SQL: %w", err)
	}

	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row["depends_on_id"])
	}
	return uniqueExtractedIssueIDs(ids), nil
}

func trackedIssueIDsFromDepList(ctx context.Context, beadsDir, convoyID string) ([]string, error) {
	out, err := runFeedBDJSON(ctx, beadsDir, "dep", "list", convoyID, "--direction=down", "--type=tracks", "--json")
	if err != nil {
		return nil, err
	}

	var deps []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(out, &deps); err != nil {
		return nil, fmt.Errorf("parsing tracked dependency list: %w", err)
	}

	ids := make([]string, 0, len(deps))
	for _, dep := range deps {
		ids = append(ids, dep.ID)
	}
	return uniqueExtractedIssueIDs(ids), nil
}

func trackedIssueIDsFromShow(ctx context.Context, beadsDir, convoyID string) ([]string, error) {
	out, err := runFeedBDJSON(ctx, beadsDir, "show", convoyID, "--json")
	if err != nil {
		return nil, err
	}

	var results []struct {
		Dependencies []struct {
			ID             string `json:"id"`
			DependencyType string `json:"dependency_type"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(out, &results); err != nil {
		return nil, fmt.Errorf("parsing convoy dependencies: %w", err)
	}
	if len(results) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(results[0].Dependencies))
	for _, dep := range results[0].Dependencies {
		if dep.DependencyType == "tracks" {
			ids = append(ids, dep.ID)
		}
	}
	return uniqueExtractedIssueIDs(ids), nil
}

func runFeedBDJSON(ctx context.Context, beadsDir string, args ...string) ([]byte, error) {
	cmd := beads.CommandContext(ctx, beadsDir, beadsDir, beads.ReadOnlyPinned, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("bd %s: %s", strings.Join(args, " "), msg)
		}
		return nil, fmt.Errorf("bd %s: %w", strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

func uniqueExtractedIssueIDs(rawIDs []string) []string {
	seen := make(map[string]bool, len(rawIDs))
	ids := make([]string, 0, len(rawIDs))
	for _, rawID := range rawIDs {
		id := beads.ExtractIssueID(rawID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// refreshTrackedStatus does a batch bd show to get current status for tracked issues.
func refreshTrackedStatus(townRoot, beadsDir string, ids []string) map[string]string {
	if len(ids) == 0 || townRoot == "" {
		return nil
	}

	client := beads.NewWithBeadsDir(townRoot, beadsDir)
	issues, _ := client.ShowMultiple(ids)

	result := make(map[string]string, len(issues))
	for id, issue := range issues {
		if issue != nil {
			result[id] = issue.Status
		}
	}
	return result
}
