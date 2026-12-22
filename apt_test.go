package main

import (
	"slices"
	"strings"
	"testing"
)

func TestParseStatus(t *testing.T) {
	for line, want := range map[string]Progress{
		"dlstatus:1:42.5:Retrieving file 1 of 2":        {Phase: "download", Percent: 42.5},
		"pmstatus:curl:80.0:Installing curl (amd64)":    {Phase: "install", Percent: 80},
		"pmstatus:libc6:i386:33.3:Unpacking libc6:i386": {Phase: "install", Percent: 33.3},
		"pmstatus:dpkg-exec:16.6:Running dpkg":          {Phase: "install", Percent: 16.6},
	} {
		if got, ok := parseStatus(line); !ok || got != want {
			t.Errorf("%s: got %+v %v", line, got, ok)
		}
	}
	if _, ok := parseStatus("Setting up curl (8.18) ..."); ok {
		t.Error("ordinary output read as progress")
	}
}

func TestReadPlan(t *testing.T) {
	p := readPlan("Remv foo [1]\nRemv foo-gtk [1]\nPurg x\n", []string{"foo"}, true)
	if p.Blocked != "" || !slices.Equal(p.Extra, []string{"foo-gtk"}) {
		t.Errorf("%+v", p)
	}
	if readPlan("Remv foo [1]\nRemv gnome-shell [50]\n", []string{"foo"}, true).Blocked == "" {
		t.Error("removing gnome-shell must be blocked")
	}
	if readPlan("Inst a [1] (2)\nRemv b [1]\n", []string{"a"}, false).Blocked == "" {
		t.Error("an update that removes something must be blocked")
	}
}

func TestSumURIs(t *testing.T) {
	out := "Reading package lists...\n'http://a/x_1.deb' x_1.deb 100 SHA256:ab\n'http://a/y_1.deb' y_1.deb 23 SHA256:cd\n"
	if got := sumURIs(out); got != 123 {
		t.Errorf("got %d", got)
	}
}

func TestGroupUpdates(t *testing.T) {
	list := `Listing...
claude-desktop/stable 19.4 amd64 [upgradable from: 19.1]
curl/resolute-updates,resolute-security 8-2 amd64 [upgradable from: 8-1]
libcurl4t64/resolute-updates,resolute-security 8-2 amd64 [upgradable from: 8-1]
libcurl4t64/resolute-updates,resolute-security 8-2 i386 [upgradable from: 8-1]
heldpkg/stable 2 amd64 [upgradable from: 1]
`
	show := func(specs []string) []stanza {
		if slices.Contains(specs, "heldpkg=2") {
			t.Error("held package offered")
		}
		return stanzas("Package: claude-desktop\nArchitecture: amd64\nVersion: 19.4\nSize: 100\n\n" +
			"Package: curl\nArchitecture: amd64\nVersion: 8-2\nSize: 1\n\n" +
			"Package: libcurl4t64\nArchitecture: amd64\nVersion: 8-2\nSource: curl (8)\nSize: 2\n\n" +
			"Package: libcurl4t64\nArchitecture: i386\nVersion: 8-2\nSource: curl\nSize: 4\n")
	}
	got := groupUpdates(list, "amd64", []string{"heldpkg"}, show, map[string]desktop{"claude-desktop": {name: "Claude"}})
	if len(got) != 2 || got[0].Name != "Claude" || got[0].Security || got[0].Bytes != 100 {
		t.Fatalf("%+v", got)
	}
	if c := got[1]; strings.Join(c.Packages, " ") != "curl libcurl4t64 libcurl4t64:i386" || c.Bytes != 7 || !c.Security {
		t.Errorf("%+v", c)
	}
}

func TestLookupRefusesUnknown(t *testing.T) {
	a := &App{}
	a.remember([]Item{{ID: "apt:foo", Kind: "apt", Packages: []string{"foo"}}})
	if _, err := a.lookup([]string{"apt:bar"}); err == nil {
		t.Error("unlisted id accepted")
	}
	if err := a.Update([]string{"apt:foo"}, nil); err == nil {
		t.Error("an installed row must not run as an update")
	}
}
