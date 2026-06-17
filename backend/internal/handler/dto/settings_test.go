package dto

import "testing"

func TestParseCustomMenuItemsAllowsMarkdownNewTab(t *testing.T) {
	items := ParseCustomMenuItems(`[{
		"id":"help",
		"label":"Help",
		"icon_svg":"",
		"url":"md:help",
		"open_mode":"new_tab",
		"visibility":"user",
		"sort_order":0
	}]`)

	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].OpenMode != "new_tab" {
		t.Fatalf("expected markdown open_mode to stay new_tab, got %q", items[0].OpenMode)
	}
}

func TestParseCustomMenuItemsDefaultsInvalidOpenModeToEmbedded(t *testing.T) {
	items := ParseCustomMenuItems(`[{
		"id":"help",
		"label":"Help",
		"icon_svg":"",
		"url":"md:help",
		"open_mode":"popup",
		"visibility":"user",
		"sort_order":0
	}]`)

	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].OpenMode != "embedded" {
		t.Fatalf("expected invalid open_mode to default to embedded, got %q", items[0].OpenMode)
	}
}
