package playbacklog

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRejectJournalWithACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.ndjson")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/bin/chmod", "+a", "everyone allow read", path).CombinedOutput(); err != nil {
		t.Fatalf("set fixture ACL: %v, %s", err, out)
	}
	if f, err := Open(path); err == nil {
		_ = f.Close()
		t.Fatal("accepted a journal readable by everyone")
	}
}
