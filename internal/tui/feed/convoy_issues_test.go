package feed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchConvoysCountsCrossRigTrackedIssues(t *testing.T) {
	townRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(townRoot, ".beads"), 0755); err != nil {
		t.Fatalf("mkdir .beads: %v", err)
	}

	binDir := t.TempDir()
	fakeBD := filepath.Join(binDir, "bd")
	script := `#!/bin/sh
case "$*" in
  "list --status=open --json --limit=0")
    cat <<'JSON'
[{"id":"hq-cv-ec2b7","title":"Design system overhaul","status":"open","created_at":"2026-06-29T22:40:47Z","issue_type":"convoy"}]
JSON
    ;;
  "list --status=closed --json --limit=0")
    echo '[]'
    ;;
  sql*)
    case "$2" in
      *COALESCE*)
        echo 'query error: column "depends_on_issue_id" could not be found' >&2
        exit 1
        ;;
      *)
        cat <<'JSON'
[{"depends_on_id":"external:sm:sm-1jf"},{"depends_on_id":"external:sm:sm-5tm"},{"depends_on_id":"external:sm:sm-9la"},{"depends_on_id":"external:sm:sm-bv4"},{"depends_on_id":"external:sm:sm-c58"},{"depends_on_id":"external:sm:sm-dfk"},{"depends_on_id":"external:sm:sm-hah"},{"depends_on_id":"external:sm:sm-viq"},{"depends_on_id":"external:sm:sm-yfl"}]
JSON
        ;;
    esac
    ;;
  "dep list hq-cv-ec2b7 --direction=down --type=tracks --json")
    echo '[]'
    ;;
  show\ --json*)
    cat <<'JSON'
[{"id":"sm-1jf","status":"open"},{"id":"sm-5tm","status":"open"},{"id":"sm-9la","status":"open"},{"id":"sm-bv4","status":"closed"},{"id":"sm-c58","status":"closed"},{"id":"sm-dfk","status":"open"},{"id":"sm-hah","status":"open"},{"id":"sm-viq","status":"open"},{"id":"sm-yfl","status":"open"}]
JSON
    ;;
  *)
    echo "unexpected bd args: $*" >&2
    exit 1
    ;;
esac
`
	if err := os.WriteFile(fakeBD, []byte(script), 0755); err != nil {
		t.Fatalf("write fake bd: %v", err)
	}

	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	state, err := FetchConvoys(townRoot)
	if err != nil {
		t.Fatalf("FetchConvoys: %v", err)
	}
	if len(state.InProgress) != 1 {
		t.Fatalf("InProgress len = %d, want 1", len(state.InProgress))
	}

	convoy := state.InProgress[0]
	if convoy.Total != 9 || convoy.Completed != 2 {
		t.Fatalf("progress = %d/%d, want 2/9", convoy.Completed, convoy.Total)
	}

	line := renderConvoyLine(convoy, false)
	if !strings.Contains(line, "2/9") {
		t.Fatalf("rendered line %q does not contain 2/9", line)
	}
	if strings.Contains(line, "0/0") {
		t.Fatalf("rendered line regressed to 0/0: %q", line)
	}
}
