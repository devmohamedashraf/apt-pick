package main

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var (
	// --no-remove: updating never uninstalls anything.
	updateArgs = []string{"install", "--only-upgrade", "--no-remove"}
	removeArgs = []string{"remove"}

	upgradable = regexp.MustCompile(`^([a-z0-9][a-z0-9+.-]*)/(\S+) (\S+) (\S+) \[upgradable from: (\S+)\]`)
	simLine    = regexp.MustCompile(`^(Inst|Remv) (\S+)`)
)

// Removing any of these would leave Ubuntu without its desktop, network, login or package tools.
var core = map[string]bool{}

func init() {
	for _, p := range strings.Fields(`apt dpkg sudo systemd systemd-sysv init libc6 bash coreutils polkitd pkexec
		network-manager gdm3 gnome-shell gnome-session gnome-session-bin ubuntu-session mutter gnome-control-center
		gnome-settings-daemon nautilus xwayland xdg-desktop-portal xdg-desktop-portal-gnome xdg-desktop-portal-gtk
		snapd flatpak aptdaemon python3 python3-minimal python3-apt dbus pipewire wireplumber gnome-keyring ibus
		ubuntu-desktop-minimal ubuntu-minimal ubuntu-standard grub-common shim-signed initramfs-tools
		gnome-initial-setup update-manager software-properties-gtk`) {
		core[p] = true
	}
}

func isCore(pkg string) bool {
	pkg, _, _ = strings.Cut(pkg, ":")
	return core[pkg] || strings.HasPrefix(pkg, "linux-image") || strings.HasPrefix(pkg, "linux-generic")
}

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "LANGUAGE=C")
	return cmd
}

func output(name string, args ...string) (string, error) {
	out, err := command(context.Background(), name, args...).Output()
	return string(out), err
}

func lastLine(out string, err error) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		return l
	}
	return err.Error()
}

// parseStatus reads APT::Status-Fd lines: "dlstatus:1:42.1:text" and "pmstatus:pkg:80.0:text".
func parseStatus(line string) (Progress, bool) {
	f := strings.SplitN(line, ":", 4)
	if len(f) < 4 || (f[0] != "dlstatus" && f[0] != "pmstatus") {
		return Progress{}, false
	}
	// A package can be written name:arch, which moves the number one field along.
	if f[0] == "pmstatus" {
		if g := strings.SplitN(line, ":", 5); len(g) == 5 {
			if _, err := strconv.ParseFloat(f[2], 64); err != nil {
				f[2] = g[3]
			}
		}
	}
	pct, err := strconv.ParseFloat(f[2], 64)
	if err != nil {
		return Progress{}, false
	}
	phase := "install"
	if f[0] == "dlstatus" {
		phase = "download"
	}
	return Progress{Phase: phase, Percent: pct}, true
}

// simulate asks apt what it would do, without root and without doing it.
func simulate(args, pkgs []string) (Plan, error) {
	if len(pkgs) == 0 {
		return Plan{Extra: []string{}}, nil
	}
	full := append([]string{"-s", "-q"}, args...)
	out, err := command(context.Background(), "apt-get", append(append(full, "--"), pkgs...)...).CombinedOutput()
	if err != nil {
		for _, l := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(l, "E: ") {
				return Plan{}, errors.New("apt can't do this: " + l[3:])
			}
		}
		return Plan{}, errors.New("apt can't do this: " + lastLine(string(out), err))
	}
	return readPlan(string(out), pkgs, args[0] == "remove"), nil
}

// downloadSize adds up what apt would fetch. A kernel update is a few KB by itself and
// hundreds of MB with the packages it brings along.
func downloadSize(pkgs []string) int64 {
	args := append([]string{"-q", "-y", "--print-uris", "-o", "Debug::NoLocking=1"}, updateArgs...)
	out, err := output("apt-get", append(append(args, "--"), pkgs...)...)
	if err != nil {
		return 0
	}
	return sumURIs(out)
}

// sumURIs reads apt's --print-uris lines: 'uri' file size hash
func sumURIs(out string) (total int64) {
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || !strings.HasPrefix(l, "'") {
			continue
		}
		n, _ := strconv.ParseInt(f[2], 10, 64)
		total += n
	}
	return
}

func readPlan(out string, pkgs []string, removing bool) Plan {
	plan := Plan{Extra: []string{}}
	for _, l := range strings.Split(out, "\n") {
		m := simLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		name := m[2]
		if m[1] == "Remv" && (!removing || isCore(name)) {
			plan.Blocked = "Ubuntu needs " + name + ", and this would remove it"
		}
		if removing && m[1] == "Inst" {
			name = "installs " + name
		}
		if !slices.Contains(pkgs, name) && !slices.Contains(plan.Extra, name) {
			plan.Extra = append(plan.Extra, name)
		}
	}
	slices.Sort(plan.Extra)
	return plan
}

type stanza map[string]string

// stanzas reads the "Key: value" blocks apt-cache show prints. Continuation lines are skipped.
func stanzas(out string) (all []stanza) {
	cur := stanza{}
	sc := bufio.NewScanner(strings.NewReader(out + "\n\n"))
	sc.Buffer(nil, 1<<22)
	for sc.Scan() {
		l := sc.Text()
		if l == "" {
			if len(cur) > 0 {
				all = append(all, cur)
				cur = stanza{}
			}
			continue
		}
		if k, v, ok := strings.Cut(l, ": "); ok && l[0] != ' ' {
			cur[k] = v
		}
	}
	return
}

var niceNames = map[string]string{"krb5": "Kerberos", "samba": "Samba", "glibc": "GNU C Library", "openssl": "OpenSSL",
	"systemd": "systemd", "linux-meta": "Linux kernel", "linux": "Linux tools", "mesa": "Mesa graphics", "gtk4": "GTK 4", "gtk+3.0": "GTK 3"}

func (a *App) Updates() ([]Item, error) {
	out, err := output("apt", "list", "--upgradable")
	if err != nil {
		return nil, errors.New("couldn't read apt's list of updates")
	}
	native, _ := output("dpkg", "--print-architecture")
	held, _ := output("apt-mark", "showhold")
	items := groupUpdates(out, strings.TrimSpace(native), strings.Fields(held), func(specs []string) []stanza {
		s, _ := output("apt-cache", append([]string{"show", "--"}, specs...)...)
		return stanzas(s)
	}, desktopApps())
	a.remember(items)
	return items, nil
}

func groupUpdates(list, native string, held []string, show func([]string) []stanza, apps map[string]desktop) []Item {
	type up struct{ name, from, to, suite string }
	var ups []up
	var specs []string
	for _, l := range strings.Split(list, "\n") {
		m := upgradable.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		name := m[1]
		if m[4] != native && m[4] != "all" {
			name += ":" + m[4]
		}
		if slices.Contains(held, name) {
			continue
		}
		ups = append(ups, up{name, m[5], m[3], m[2]})
		specs = append(specs, name+"="+m[3])
	}
	if len(ups) == 0 {
		return []Item{}
	}
	info := map[string]stanza{}
	for _, s := range show(specs) {
		key := s["Package"]
		if s["Architecture"] != native && s["Architecture"] != "all" {
			key += ":" + s["Architecture"]
		}
		info[key+"="+s["Version"]] = s
	}
	items := []Item{}
	at := map[string]int{}
	for _, u := range ups {
		s := info[u.name+"="+u.to]
		base, _, _ := strings.Cut(u.name, ":")
		source, _, _ := strings.Cut(s["Source"], " ")
		if source == "" {
			source = base
		}
		i, ok := at[source]
		if !ok {
			i = len(items)
			at[source] = i
			name := niceNames[source]
			if name == "" {
				name = source
			}
			items = append(items, Item{ID: "update:" + source, Kind: "apt", Name: name, From: u.from, To: u.to})
		}
		it := &items[i]
		it.Packages = append(it.Packages, u.name)
		size, _ := strconv.ParseInt(s["Size"], 10, 64)
		it.Bytes += size
		it.Security = it.Security || strings.Contains(u.suite, "-security")
		if d, ok := apps[base]; ok && it.Icon == "" && !d.hidden {
			it.Name, it.Icon = d.name, iconURI(d.icon)
		}
	}
	// Apps first, then everything else; apt's own order (by name) inside each.
	sort.SliceStable(items, func(i, j int) bool { return items[i].Icon != "" && items[j].Icon == "" })
	return items
}

type desktop struct {
	name, icon string
	hidden     bool
}

func readDesktop(path string) (desktop, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return desktop{}, false
	}
	d, in, kind := desktop{}, false, ""
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			in = l == "[Desktop Entry]"
			continue
		}
		k, v, _ := strings.Cut(l, "=")
		if !in {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "Name":
			d.name = v
		case "Icon":
			d.icon = v
		case "Type":
			kind = v
		case "NoDisplay", "Hidden":
			d.hidden = d.hidden || v == "true"
		}
	}
	return d, d.name != "" && kind == "Application"
}

// desktopApps maps a package to the app it puts in the launcher.
func desktopApps() map[string]desktop {
	files, _ := filepath.Glob("/usr/share/applications/*.desktop")
	apps := map[string]desktop{}
	if len(files) == 0 {
		return apps
	}
	out, _ := output("dpkg", append([]string{"-S", "--"}, files...)...) // exits 1 when some file has no owner
	best := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		owner, file, ok := strings.Cut(l, ": /")
		if !ok || strings.HasPrefix(l, "diversion") {
			continue
		}
		pkg, _, _ := strings.Cut(strings.Split(owner, ", ")[0], ":")
		d, ok := readDesktop("/" + file)
		if !ok {
			continue
		}
		// Several launchers in one package: a visible one wins, then the shortest file name.
		old, had := apps[pkg]
		if !had || (old.hidden && !d.hidden) || (old.hidden == d.hidden && len(file) < len(best[pkg])) {
			apps[pkg], best[pkg] = d, file
		}
	}
	return apps
}

// Installed lists apps with a launcher, from apt, Snap and Flatpak.
func (a *App) Installed() ([]Item, error) {
	var parts [3][]Item
	var wg sync.WaitGroup
	for i, f := range []func() []Item{aptApps, snapApps, flatpakApps} {
		wg.Go(func() { parts[i] = f() })
	}
	wg.Wait()
	items := slices.Concat([]Item{}, parts[0], parts[1], parts[2])
	sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name) })
	a.remember(items)
	return items, nil
}

func aptApps() (items []Item) {
	out, _ := output("dpkg-query", "-W", "-f", "${Package}\t${Version}\t${Installed-Size}\t${Essential}\t${Priority}\t${db:Status-Status}\n")
	apps := desktopApps()
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 6 || f[5] != "installed" || f[3] == "yes" || f[4] == "required" || isCore(f[0]) {
			continue
		}
		d, ok := apps[f[0]]
		if !ok || d.hidden {
			continue
		}
		kb, _ := strconv.ParseInt(f[2], 10, 64)
		items = append(items, Item{ID: "apt:" + f[0], Kind: "apt", Name: d.name, Icon: iconURI(d.icon),
			Packages: []string{f[0]}, From: f[1], Bytes: kb * 1024})
	}
	return
}

func snapApps() (items []Item) {
	out, _ := output("snap", "list")
	for i, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if i == 0 || len(f) < 6 || strings.Contains(f[5], "base") || strings.Contains(f[5], "snapd") {
			continue
		}
		var d desktop
		files, _ := filepath.Glob("/var/lib/snapd/desktop/applications/" + f[0] + "_*.desktop")
		found := false
		for _, file := range files {
			if e, ok := readDesktop(file); ok && !e.hidden && (!found || len(e.name) < len(d.name)) {
				d, found = e, true
			}
		}
		if !found {
			continue
		}
		var size int64
		if st, err := os.Stat("/var/lib/snapd/snaps/" + f[0] + "_" + f[2] + ".snap"); err == nil {
			size = st.Size()
		}
		items = append(items, Item{ID: "snap:" + f[0], Kind: "snap", Name: d.name, Icon: iconURI(d.icon),
			Packages: []string{f[0]}, From: f[1], Bytes: size})
	}
	return
}

func flatpakApps() (items []Item) {
	out, _ := output("flatpak", "list", "--app", "--columns=name,application,version,size,installation")
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 5 || (f[4] != "system" && f[4] != "user") {
			continue
		}
		items = append(items, Item{ID: "flatpak:" + f[4] + ":" + f[1], Kind: "flatpak", Name: f[0], Icon: iconURI(f[1]),
			Packages: []string{f[1]}, From: f[2], Bytes: parseSize(f[3])})
	}
	return
}

// parseSize reads flatpak's "56.5 MB", which can have a no-break space in it.
func parseSize(s string) int64 {
	f := strings.Fields(s)
	if len(f) != 2 {
		return 0
	}
	n, _ := strconv.ParseFloat(f[0], 64)
	return int64(n * map[string]float64{"bytes": 1, "kB": 1e3, "MB": 1e6, "GB": 1e9}[f[1]])
}
