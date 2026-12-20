package webui

import (
	"testing"
	"testing/fstest"
)

func TestSub(t *testing.T) {
	if _, ok := sub(fstest.MapFS{"dist/.gitkeep": {}}); ok {
		t.Error("sub reported a build for a dist with only .gitkeep")
	}
	d, ok := sub(fstest.MapFS{"dist/index.html": {Data: []byte("<html>")}})
	if !ok {
		t.Fatal("sub did not find index.html")
	}
	if _, err := d.Open("index.html"); err != nil {
		t.Errorf("open index.html: %v", err)
	}
}
