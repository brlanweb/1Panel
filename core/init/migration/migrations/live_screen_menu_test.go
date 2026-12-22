package migrations

import (
	"testing"

	"github.com/1Panel-dev/1Panel/core/app/dto"
)

func TestEnsureLiveScreenTopLevel(t *testing.T) {
	menus := []dto.ShowMenu{
		{ID: "1", Label: "Home-Menu", Path: "/"},
		{ID: "4", Label: "Website-Menu", Path: "/websites"},
		{ID: "5", Label: "Database-Menu", Path: "/databases"},
		{ID: "124", Label: "Cluster-Menu", Path: "/cluster", Children: []dto.ShowMenu{
			{ID: "1246", Label: "ClusterMonitor", Path: "/cluster/monitor", IsShow: true},
			// Nested by an older layout and hidden by the user.
			{ID: "1251", Label: "LiveScreen", Path: "/live-screen/index", IsShow: false},
		}},
		{ID: "125", Label: "LiveScreen-Menu", Path: "/live-screen", IsShow: false},
	}
	got := ensureLiveScreenTopLevel(menus)
	if len(got) != 5 || got[2].Label != "LiveScreen-Menu" || got[1].Label != "Website-Menu" {
		t.Fatalf("not placed after Websites: %+v", got)
	}
	if got[2].IsShow || len(got[2].Children) != 1 || got[2].Children[0].Label != "LiveScreen" {
		t.Fatalf("entry: %+v", got[2])
	}
	for _, m := range got {
		if m.Label == "Cluster-Menu" && len(m.Children) != 1 {
			t.Fatalf("nested copy not removed: %+v", m.Children)
		}
	}
	// Idempotent.
	again := ensureLiveScreenTopLevel(got)
	if len(again) != 5 || again[2].Label != "LiveScreen-Menu" {
		t.Fatalf("second run changed the layout: %+v", again)
	}
	// Missing entirely: added and shown.
	fresh := ensureLiveScreenTopLevel([]dto.ShowMenu{{Label: "Website-Menu"}})
	if len(fresh) != 2 || fresh[1].Label != "LiveScreen-Menu" || !fresh[1].IsShow {
		t.Fatalf("fresh: %+v", fresh)
	}
}
