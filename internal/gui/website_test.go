package gui

import (
	"strings"
	"testing"
)

func TestWebsiteLinkPointsToGitHubRepository(t *testing.T) {
	ts, _ := testServer(t)
	_, html := getRaw(t, ts, "/")
	page := string(html)
	if officialSite != "https://github.com/zhanxingtai/ssh-tunnel" {
		t.Fatalf("unexpected official site: %s", officialSite)
	}
	if strings.Contains(page, "zhihuizhanxing.com") {
		t.Error("page still references the old website address")
	}
	if strings.Count(page, "https://github.com/zhanxingtai/ssh-tunnel") < 2 {
		t.Error("page href and fallback should use the GitHub repository URL")
	}
}
