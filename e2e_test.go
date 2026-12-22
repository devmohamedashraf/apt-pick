//go:build e2e

package main

// Real updates and removals, with made-up packages. Only ever run this through
// scripts/e2e.sh, which puts it in a throwaway container with no network.

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func version(pkg string) string {
	v, _ := output("dpkg-query", "-W", "-f", "${db:Status-Status} ${Version}", pkg)
	return v
}

func find(t *testing.T, items []Item, id string) Item {
	t.Helper()
	for _, it := range items {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("%s is not listed in %+v", id, items)
	return Item{}
}

func TestEndToEnd(t *testing.T) {
	if os.Getenv("APT_PICK_CONTAINER") != "1" {
		t.Fatal("run scripts/e2e.sh")
	}
	a := &App{}
	up, err := a.Updates()
	if err != nil {
		t.Fatal(err)
	}
	pick := find(t, up, "update:pick-demo")
	if pick.Name != "Pick Demo" || !slices.Equal(pick.Packages, []string{"libpick-demo", "pick-demo"}) {
		t.Errorf("%+v", pick)
	}
	find(t, up, "update:leave-demo")

	plan, err := a.PlanUpdate([]string{pick.ID})
	if err != nil || plan.Blocked != "" || plan.Bytes == 0 || !slices.Equal(plan.Extra, []string{"new-demo"}) {
		t.Fatalf("%+v %v", plan, err)
	}
	if err := a.Update([]string{pick.ID}, nil); err == nil {
		t.Error("ran without the extra package being approved")
	}

	// A closed password prompt changes nothing.
	os.Setenv("PKEXEC_DENY", "1")
	if err := a.Update([]string{pick.ID}, plan.Extra); err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("denied: %v", err)
	}
	os.Unsetenv("PKEXEC_DENY")
	if v := version("pick-demo"); v != "installed 1" {
		t.Errorf("after denial: %s", v)
	}

	if err := a.Update([]string{pick.ID}, plan.Extra); err != nil {
		t.Fatal(err)
	}
	for pkg, want := range map[string]string{"pick-demo": "installed 2", "libpick-demo": "installed 2", "new-demo": "installed 1", "leave-demo": "installed 1"} {
		if v := version(pkg); v != want {
			t.Errorf("%s: %q, want %q", pkg, v, want)
		}
	}
	log, _ := os.ReadFile("/tmp/apt-output")
	seen := map[string]bool{}
	for _, l := range strings.Split(string(log), "\n") {
		if p, ok := parseStatus(strings.TrimSpace(l)); ok {
			seen[p.Phase] = true
		}
	}
	if !seen["download"] || !seen["install"] {
		t.Errorf("progress phases seen: %v", seen)
	}

	in, err := a.Installed()
	if err != nil {
		t.Fatal(err)
	}
	app := find(t, in, "apt:pick-demo")
	plan, err = a.PlanRemove([]string{app.ID})
	if err != nil || !slices.Equal(plan.Extra, []string{"addon-demo"}) {
		t.Fatalf("%+v %v", plan, err)
	}
	if err := a.Remove([]string{app.ID}, plan.Extra); err != nil {
		t.Fatal(err)
	}
	if v := version("pick-demo"); strings.HasPrefix(v, "installed") {
		t.Errorf("still there: %s", v)
	}

	// This one would take a package Ubuntu needs with it, so it must be refused.
	bad := find(t, in, "apt:core-demo")
	if err := a.Remove([]string{bad.ID}, nil); err == nil || !strings.Contains(err.Error(), "Ubuntu needs") {
		t.Errorf("core: %v", err)
	}
	if v := version("core-demo"); v != "installed 1" {
		t.Errorf("core-demo: %s", v)
	}
}
