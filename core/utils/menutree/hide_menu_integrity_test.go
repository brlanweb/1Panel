package menutree

import (
	"testing"

	"github.com/1Panel-dev/1Panel/core/app/dto"
)

func TestReconcileRemovesXpackMenu(t *testing.T) {
	menus := []dto.ShowMenu{
		{ID: "1", Label: "Home-Menu", Path: "/"},
		{ID: "11", Label: "Xpack-Menu", Children: []dto.ShowMenu{
			{ID: "118", Label: "XApp", Path: "/xpack/app"},
			{ID: "112", Label: "Dashboard", Path: "/xpack/waf/dashboard"},
		}},
		{ID: "124", Label: "Cluster-Menu", Path: "/cluster", Children: []dto.ShowMenu{
			{ID: "1241", Label: "ClusterOverview", Path: "/cluster/overview"},
		}},
	}
	got, changed := ReconcileHideMenuIntegrity(menus, nil)
	if !changed {
		t.Fatal("expected a change")
	}
	if len(got) != 2 || got[0].Label != "Home-Menu" || got[1].Label != "Cluster-Menu" {
		t.Fatalf("unexpected menus: %+v", got)
	}
	if len(got[1].Children) != 1 {
		t.Fatalf("cluster children must be kept: %+v", got[1].Children)
	}
	again, changed := ReconcileHideMenuIntegrity(got, nil)
	if changed || len(again) != 2 {
		t.Fatalf("reconcile must be idempotent: %+v", again)
	}
}

func TestReconcileRemovesStrayXApp(t *testing.T) {
	menus := []dto.ShowMenu{
		{ID: "9", Label: "Toolbox-Menu", Children: []dto.ShowMenu{{ID: "118", Label: "XApp", Path: "/xpack/app"}}},
	}
	got, changed := ReconcileHideMenuIntegrity(menus, nil)
	if !changed || len(got) != 1 || len(got[0].Children) != 0 {
		t.Fatalf("XApp must be removed everywhere: %+v", got)
	}
}

// Reconcile must not inject menus that are absent from the stored tree:
// adding the Network menu is the AddNetworkMenu migration's job, and a
// removed entry must stay removed.
func TestReconcileDoesNotInjectMissingMenus(t *testing.T) {
	menus := []dto.ShowMenu{
		{ID: "1", Label: "Home-Menu", Path: "/"},
		{ID: "7", Label: "System-Menu", Path: "/hosts/files", Children: []dto.ShowMenu{
			{ID: "71", Label: "File", Path: "/hosts/files"},
		}},
	}
	got, changed := ReconcileHideMenuIntegrity(menus, nil)
	if changed {
		t.Fatalf("nothing should change, got: %+v", got)
	}
	if len(got) != 2 || len(got[1].Children) != 1 {
		t.Fatalf("tree must be untouched: %+v", got)
	}
}

// A stored Network entry is normalised and de-duplicated, and the Memo entry
// that used to share ID 78 must survive untouched.
func TestReconcileNormalisesNetworkWithoutTouchingMemo(t *testing.T) {
	menus := []dto.ShowMenu{
		{ID: "7", Label: "System-Menu", Path: "/hosts/files", Children: []dto.ShowMenu{
			{ID: "79", Label: "Memo", Title: "home.memo", Path: "/hosts/memo", Sort: 350},
			{ID: "78", Label: "NetworkManage", Title: "stale.title", Path: "/hosts/old-network", Sort: 10},
			{ID: "78", Label: "NetworkManage", Title: "networkManage.title", Path: "/hosts/network", Sort: 700},
		}},
	}
	got, changed := ReconcileHideMenuIntegrity(menus, nil)
	if !changed {
		t.Fatal("expected the stale network entry to be normalised")
	}
	children := got[0].Children
	if len(children) != 2 {
		t.Fatalf("expected memo + a single network entry: %+v", children)
	}
	var memo, network *dto.ShowMenu
	for i := range children {
		switch children[i].Label {
		case "Memo":
			memo = &children[i]
		case "NetworkManage":
			network = &children[i]
		}
	}
	if memo == nil || memo.ID != "79" || memo.Path != "/hosts/memo" {
		t.Fatalf("memo must be untouched: %+v", memo)
	}
	if network == nil || network.ID != "78" || network.Path != "/hosts/network" || network.Title != "networkManage.title" {
		t.Fatalf("network must be normalised: %+v", network)
	}
}
