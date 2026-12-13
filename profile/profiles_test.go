package profile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dalugm/veer/settings"
)

func TestImportRetainsAbsolutePathAndRejectsDuplicates(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile(
		"config.json",
		[]byte(
			`{"inbounds":[{"protocol":"socks","port":1080}],"outbounds":[{"protocol":"freedom"}]}`,
		),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	c := settings.Defaults()
	if err := AddLocal(&c, "Home", "config.json"); err != nil {
		t.Fatal(err)
	}
	if c.Profiles[0].Path != filepath.Join(dir, "config.json") || c.Selected == "" {
		t.Fatalf("bad profile: %#v", c)
	}
	if err := AddLocal(&c, "Again", "config.json"); err == nil {
		t.Fatal("duplicate should fail")
	}
	if err := AddLocal(&c, "", "config.json"); err == nil {
		t.Fatal("empty name should fail")
	}
}

func TestLocalEditsIsolatePendingChanges(t *testing.T) {
	old := settings.Defaults()
	old.Profiles = []settings.Profile{
		{ID: "home", Engine: "xray", Name: "Home", Path: "old.json"},
		{ID: "node", SubscriptionID: "feed", Path: "generated.json"},
	}
	old.Selected = "home"
	next := old
	path := filepath.Join(t.TempDir(), "test.json")
	if err := os.WriteFile(
		path,
		[]byte(`{"inbounds":[{"protocol":"mixed"}],"outbounds":[{"protocol":"freedom"}]}`),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if err := EditLocal(&next, 0, "  New  ", path); err != nil {
		t.Fatal(err)
	}
	if next.Profiles[0].Name != "New" || next.Profiles[0].Path != path ||
		next.Profiles[0].ID != old.Selected ||
		next.Selected != old.Selected ||
		old.Profiles[0].Name != "Home" {
		t.Fatal("edit changed the stored profile or lost its identity")
	}
	if err := EditLocal(&next, 0, "Again", path); err != nil {
		t.Fatal(err)
	}
	if err := AddLocal(&next, "Duplicate", path); err == nil {
		t.Fatal("duplicate profile accepted")
	}
	if err := EditLocal(
		&next,
		1,
		"Overwrite",
		path,
	); err == nil ||
		next.Profiles[1].Path != "generated.json" {
		t.Fatal("generated profile edited as a local profile")
	}
	if err := EditLocal(
		&next,
		0,
		"Missing",
		path+".missing",
	); err == nil ||
		next.Profiles[0].Name != "Again" {
		t.Fatal("invalid path changed the profile")
	}
}

func TestRemoveSubscriptionKeepsOriginalAndSelectsRemainingProfile(t *testing.T) {
	old := settings.Config{
		Selected:      "b",
		Subscriptions: []settings.Subscription{{ID: "feed"}},
		Profiles: []settings.Profile{
			{ID: "a", SubscriptionID: "feed"},
			{ID: "b", SubscriptionID: "feed"},
			{ID: "local"},
		},
	}
	next := old
	if err := Remove(&next, 0); err != nil {
		t.Fatal(err)
	}
	if next.Selected != "local" || len(next.Subscriptions) != 0 || len(next.Profiles) != 1 ||
		old.Profiles[0].ID != "a" || old.Subscriptions[0].ID != "feed" {
		t.Fatal("removal damaged the original settings or left dangling references")
	}
	if err := Remove(&next, 0); err != nil || next.Selected != "" {
		t.Fatalf("last profile: %v", err)
	}
}
