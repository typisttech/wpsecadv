package closure_test

import (
	"bytes"
	"os"
	"testing"
)

const closedPluginsPath = "../../data/roots/closed/plugins.txt"

func TestClosedPluginsNotEmpty(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(closedPluginsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		t.Fatal("generated plugin list is empty")
	}
}
