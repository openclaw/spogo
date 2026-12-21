package testutil

import (
	"bytes"
	"testing"

	"github.com/steipete/spogo/internal/app"
	"github.com/steipete/spogo/internal/output"
)

func NewTestContext(t *testing.T, format output.Format) (*app.Context, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}
	writer, err := output.New(output.Options{Format: format, Out: out, Err: errOut})
	if err != nil {
		t.Fatal(err)
	}
	return &app.Context{Settings: app.Settings{Format: format}, Output: writer}, out, errOut
}
