package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNotifyConvoyCompletion_StampsAndSkipsDuplicate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skipping on windows - shell stubs")
	}

	binDir := t.TempDir()
	townRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(townRoot, ".beads"), 0755); err != nil {
		t.Fatalf("mkdir .beads: %v", err)
	}

	statePath := filepath.Join(binDir, "notified.state")
	mailLogPath := filepath.Join(binDir, "mail.log")
	bdPath := filepath.Join(binDir, "bd")
	gtPath := filepath.Join(binDir, "gt")

	bdScript := `#!/bin/sh
STATE="` + statePath + `"
if [ "$1" = "--allow-stale" ]; then
  shift
fi
case "$1" in
  version)
    exit 0
    ;;
  show)
    if [ -f "$STATE" ]; then
      printf '%s\n' '[{"id":"hq-cv-dup","description":"Owner: mayor/\ncompletion_notified_at: 2026-05-25T02:30:00Z","created_at":"2026-05-25T02:00:00Z"}]'
    else
      printf '%s\n' '[{"id":"hq-cv-dup","description":"Owner: mayor/","created_at":"2026-05-25T02:00:00Z"}]'
    fi
    exit 0
    ;;
  update)
    touch "$STATE"
    exit 0
    ;;
  sql)
    printf '%s\n' '[]'
    exit 0
    ;;
esac
exit 0
`
	if err := os.WriteFile(bdPath, []byte(bdScript), 0755); err != nil {
		t.Fatalf("write bd stub: %v", err)
	}

	gtScript := `#!/bin/sh
if [ "$1" = "mail" ] && [ "$2" = "send" ]; then
  echo "$@" >> "` + mailLogPath + `"
fi
exit 0
`
	if err := os.WriteFile(gtPath, []byte(gtScript), 0755); err != nil {
		t.Fatalf("write gt stub: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	notifyConvoyCompletion(townRoot, "hq-cv-dup", "Duplicate Guard")
	notifyConvoyCompletion(townRoot, "hq-cv-dup", "Duplicate Guard")

	data, err := os.ReadFile(mailLogPath)
	if err != nil {
		t.Fatalf("read mail log: %v", err)
	}
	if got := strings.Count(string(data), "mail send"); got != 1 {
		t.Fatalf("mail sends = %d, want 1; log:\n%s", got, string(data))
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("completion notification state was not recorded: %v", err)
	}
}

func TestNotifyConvoyCompletion_JSONLExportPreventsFallbackDuplicate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skipping on windows - shell stubs")
	}

	binDir := t.TempDir()
	townRoot := t.TempDir()
	townBeads := filepath.Join(townRoot, ".beads")
	if err := os.MkdirAll(townBeads, 0755); err != nil {
		t.Fatalf("mkdir .beads: %v", err)
	}

	issuesPath := filepath.Join(townBeads, "issues.jsonl")
	initial := `[{"id":"hq-cv-ec2b7","description":"Staged convoy: 9 tasks, 3 waves. Staged at 2026-06-29T22:40:47Z\nWatchers: overseer","created_at":"2026-06-29T22:40:47Z"}]` + "\n"
	if err := os.WriteFile(issuesPath, []byte(initial), 0644); err != nil {
		t.Fatalf("write issues jsonl: %v", err)
	}

	updatePath := filepath.Join(binDir, "update.state")
	exportPath := filepath.Join(binDir, "export.state")
	mailLogPath := filepath.Join(binDir, "mail.log")
	bdPath := filepath.Join(binDir, "bd")
	gtPath := filepath.Join(binDir, "gt")

	bdScript := `#!/bin/sh
ISSUES="` + issuesPath + `"
UPDATE_STATE="` + updatePath + `"
EXPORT_STATE="` + exportPath + `"
if [ "$1" = "--allow-stale" ]; then
  shift
fi
case "$1" in
  version)
    exit 0
    ;;
  show)
    cat "$ISSUES"
    exit 0
    ;;
  update)
    touch "$UPDATE_STATE"
    exit 0
    ;;
  export)
    out=""
    prev=""
    for arg in "$@"; do
      if [ "$prev" = "-o" ]; then
        out="$arg"
        prev=""
        continue
      fi
      case "$arg" in
        -o|--output)
          prev="-o"
          ;;
        --output=*)
          out="${arg#--output=}"
          ;;
      esac
    done
    cat > "$out" <<'JSON'
[{"id":"hq-cv-ec2b7","description":"Staged convoy: 9 tasks, 3 waves. Staged at 2026-06-29T22:40:47Z\nWatchers: overseer\ncompletion_notified_at: 2026-06-30T00:24:53Z","created_at":"2026-06-29T22:40:47Z"}]
JSON
    touch "$EXPORT_STATE"
    exit 0
    ;;
  sql)
    printf '%s\n' '[{"depends_on_id":"external:sm:sm-1jf"},{"depends_on_id":"external:sm:sm-5tm"},{"depends_on_id":"external:sm:sm-9la"},{"depends_on_id":"external:sm:sm-ahf"},{"depends_on_id":"external:sm:sm-bv4"},{"depends_on_id":"external:sm:sm-c58"},{"depends_on_id":"external:sm:sm-dfk"},{"depends_on_id":"external:sm:sm-hah"},{"depends_on_id":"external:sm:sm-viq"},{"depends_on_id":"external:sm:sm-yfl"}]'
    exit 0
    ;;
esac
exit 0
`
	if err := os.WriteFile(bdPath, []byte(bdScript), 0755); err != nil {
		t.Fatalf("write bd stub: %v", err)
	}

	gtScript := `#!/bin/sh
if [ "$1" = "mail" ] && [ "$2" = "send" ]; then
  echo "$@" >> "` + mailLogPath + `"
fi
exit 0
`
	if err := os.WriteFile(gtPath, []byte(gtScript), 0755); err != nil {
		t.Fatalf("write gt stub: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	notifyConvoyCompletion(townRoot, "hq-cv-ec2b7", "Design system overhaul")
	notifyConvoyCompletion(townRoot, "hq-cv-ec2b7", "Design system overhaul")

	data, err := os.ReadFile(mailLogPath)
	if err != nil {
		t.Fatalf("read mail log: %v", err)
	}
	log := string(data)
	if got := strings.Count(log, "mail send"); got != 2 {
		t.Fatalf("mail sends = %d, want 2 (watcher + mayor once); log:\n%s", got, log)
	}
	if got := strings.Count(log, "Convoy complete: Design system overhaul"); got != 1 {
		t.Fatalf("mayor completion mails = %d, want 1; log:\n%s", got, log)
	}
	if _, err := os.Stat(updatePath); err != nil {
		t.Fatalf("completion notification state was not recorded in Dolt stub: %v", err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		t.Fatalf("completion notification state was not exported to JSONL: %v", err)
	}
	exported, err := os.ReadFile(issuesPath)
	if err != nil {
		t.Fatalf("read exported issues jsonl: %v", err)
	}
	if !strings.Contains(string(exported), "completion_notified_at") {
		t.Fatalf("exported JSONL missing completion_notified_at:\n%s", string(exported))
	}
}
