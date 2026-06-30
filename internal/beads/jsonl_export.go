package beads

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExportIssuesJSONL refreshes an existing passive issues.jsonl export from the
// selected Beads database. Gas Town disables bd auto-export for routine
// subprocesses, but one-shot lifecycle claims sometimes must update JSONL too
// because fresh bd invocations can rebuild Dolt from that fallback file.
func ExportIssuesJSONL(dir string) error {
	beadsDir := ResolveBeadsDir(dir)
	if beadsDir == "" {
		return fmt.Errorf("resolving beads dir for %s", dir)
	}
	outPath := filepath.Join(beadsDir, "issues.jsonl")
	if _, err := os.Stat(outPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", outPath, err)
	}

	cmd := Command(beadsDir, beadsDir, MutationPinned, "export", "--all", "-o", outPath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("bd export issues.jsonl: %s", msg)
		}
		return fmt.Errorf("bd export issues.jsonl: %w", err)
	}
	return nil
}
