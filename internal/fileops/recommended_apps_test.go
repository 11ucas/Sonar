package fileops

import "testing"

func TestAppStoreURLForFile(t *testing.T) {
	if got := AppStoreURLForFile("/tmp/photo.PNG"); got != "macappstore://ax.search.itunes.apple.com/WebObjects/MZSearch.woa/wa/search?q=png" {
		t.Fatalf("AppStoreURLForFile(photo.PNG) = %q", got)
	}
	if got := AppStoreURLForFile("/tmp/README"); got != "macappstore://" {
		t.Fatalf("AppStoreURLForFile(README) = %q", got)
	}
}
