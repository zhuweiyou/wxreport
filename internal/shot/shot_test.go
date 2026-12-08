package shot

import (
	"runtime"
	"testing"
)

func TestFileURL(t *testing.T) {
	path := "/tmp/report.html"
	want := "file:///tmp/report.html"
	if runtime.GOOS == "windows" {
		path = `C:\work\a b\report.html`
		want = "file:///C:/work/a%20b/report.html"
	}
	if got := fileURL(path); got != want {
		t.Fatalf("fileURL(%q) = %q, want %q", path, got, want)
	}
}
