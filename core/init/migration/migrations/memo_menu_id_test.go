package migrations

import (
	"testing"

	"github.com/1Panel-dev/1Panel/core/app/dto"
)

// findMenuByPath returns the first menu in the tree whose path matches.
func findMenuByPath(menus []dto.ShowMenu, path string) *dto.ShowMenu {
	for i := range menus {
		if menus[i].Path == path {
			return &menus[i]
		}
		if found := findMenuByPath(menus[i].Children, path); found != nil {
			return found
		}
	}
	return nil
}

func systemMenuWith(children ...dto.ShowMenu) []dto.ShowMenu {
	return []dto.ShowMenu{{
		ID: "7", Title: "menu.system", IsShow: true, Label: "System-Menu", Path: "/hosts/files", Sort: 700,
		Children: children,
	}}
}

func TestReassignMemoMenuIDMovesOnlyMemo(t *testing.T) {
	menus := systemMenuWith(
		dto.ShowMenu{ID: "78", Label: "Memo", Path: "/hosts/memo", Title: "home.memo", Sort: 350},
		dto.ShowMenu{ID: "78", Label: "NetworkManage", Path: "/hosts/network", Title: "networkManage.title", Sort: 700},
		dto.ShowMenu{ID: "5", Label: "Firewall", Path: "/hosts/firewall", Sort: 300},
	)

	reassignMemoMenuID(menus)

	memo := findMenuByPath(menus, "/hosts/memo")
	if memo == nil || memo.ID != memoMenuID {
		t.Fatalf("memo menu should move to ID %q, got %+v", memoMenuID, memo)
	}
	network := findMenuByPath(menus, "/hosts/network")
	if network == nil || network.ID != upstreamNetworkID {
		t.Fatalf("network menu should keep ID %q, got %+v", upstreamNetworkID, network)
	}
	firewall := findMenuByPath(menus, "/hosts/firewall")
	if firewall == nil || firewall.ID != "5" {
		t.Fatalf("unrelated menu must not change, got %+v", firewall)
	}
}

func TestReassignMemoMenuIDIsIdempotent(t *testing.T) {
	menus := systemMenuWith(
		dto.ShowMenu{ID: memoMenuID, Label: "Memo", Path: "/hosts/memo", Title: "home.memo", Sort: 350},
		dto.ShowMenu{ID: upstreamNetworkID, Label: "NetworkManage", Path: "/hosts/network", Title: "networkManage.title", Sort: 700},
	)

	reassignMemoMenuID(menus)
	reassignMemoMenuID(menus)

	memo := findMenuByPath(menus, "/hosts/memo")
	if memo == nil || memo.ID != memoMenuID {
		t.Fatalf("memo menu should stay at ID %q, got %+v", memoMenuID, memo)
	}
	network := findMenuByPath(menus, "/hosts/network")
	if network == nil || network.ID != upstreamNetworkID {
		t.Fatalf("network menu should stay at ID %q, got %+v", upstreamNetworkID, network)
	}
}

func TestReassignMemoMenuIDLeavesMemoWithoutPathAlone(t *testing.T) {
	// A bare label match must still be recognised as Memo.
	menus := systemMenuWith(dto.ShowMenu{ID: "78", Label: "Memo", Path: "", Sort: 350})

	reassignMemoMenuID(menus)

	if got := menus[0].Children[0].ID; got != memoMenuID {
		t.Fatalf("label-only memo menu should move to ID %q, got %q", memoMenuID, got)
	}
}

func TestReassignMemoMenuIDNeverTouchesNetworkLabel(t *testing.T) {
	// An upstream Network entry saved without a path must keep ID 78 even if
	// the label were ambiguous; only the fork's Memo identity is reassigned.
	menus := systemMenuWith(dto.ShowMenu{ID: upstreamNetworkID, Label: "NetworkManage", Path: "", Sort: 700})

	reassignMemoMenuID(menus)

	if got := menus[0].Children[0].ID; got != upstreamNetworkID {
		t.Fatalf("network menu must keep ID %q, got %q", upstreamNetworkID, got)
	}
}
