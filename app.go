package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Item is one row in the window: an app, or a set of libraries built from the
// same source package, which have to move together.
type Item struct {
	ID       string   `json:"id"` // apt:<source or package>, snap:<name>, flatpak:<system|user>:<app id>
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Icon     string   `json:"icon"` // data URI, or empty
	Packages []string `json:"packages"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Bytes    int64    `json:"bytes"`
	Security bool     `json:"security"`
}

// Plan is what apt would do beyond the ticked items.
type Plan struct {
	Extra   []string `json:"extra"`
	Blocked string   `json:"blocked"`
	Bytes   int64    `json:"bytes"` // what an update downloads, extras included; 0 if unknown
}

type Progress struct {
	Phase   string  `json:"phase"` // download, install, remove
	Percent float64 `json:"percent"`
	ID      string  `json:"id"` // set when one item is being worked on by itself
	Done    bool    `json:"done"`
}

type App struct {
	ctx  context.Context
	busy atomic.Bool
	mu   sync.Mutex
	seen map[string]Item // what the last Updates and Installed calls returned
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) show() {
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}

// Closing halfway would cut apt's output off mid-install.
func (a *App) beforeClose(context.Context) bool { return a.busy.Load() }

func (a *App) emit(p Progress) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "progress", p)
	}
}

func (a *App) Dark() bool {
	out, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output()
	return err != nil || strings.Contains(string(out), "dark")
}

// Refresh is `apt update`, through aptdaemon, which allows it without a password.
func (a *App) Refresh() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if out, err := command(ctx, "aptdcon", "--refresh", "--hide-terminal").CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't check for new updates: %s", lastLine(string(out), err))
	}
	return nil
}

func (a *App) remember(items []Item) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.seen == nil {
		a.seen = map[string]Item{}
	}
	for _, it := range items {
		a.seen[it.ID] = it
	}
}

// Only rows this program listed can be acted on: the window sends ids, never package names.
// An id can be in both lists, so the update list's ids carry their own prefix.
func (a *App) lookup(ids []string) ([]Item, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var items []Item
	for _, id := range ids {
		it, ok := a.seen[id]
		if !ok {
			return nil, fmt.Errorf("%q is no longer in the list. Check again", id)
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		return nil, errors.New("nothing is chosen")
	}
	return items, nil
}

func aptPackages(items []Item) (pkgs []string) {
	for _, it := range items {
		if it.Kind == "apt" {
			pkgs = append(pkgs, it.Packages...)
		}
	}
	return
}

func (a *App) PlanUpdate(ids []string) (Plan, error) {
	items, err := a.lookup(ids)
	if err != nil {
		return Plan{}, err
	}
	pkgs := aptPackages(items)
	plan, err := simulate(updateArgs, pkgs)
	if err == nil {
		plan.Bytes = downloadSize(pkgs)
	}
	return plan, err
}

func (a *App) PlanRemove(ids []string) (Plan, error) {
	items, err := a.lookup(ids)
	if err != nil {
		return Plan{}, err
	}
	return simulate(removeArgs, aptPackages(items))
}

// Update and Remove take the extras the user was shown. If apt would now do
// something else, nothing runs.
func (a *App) Update(ids, approved []string) error { return a.run(ids, approved, updateArgs) }
func (a *App) Remove(ids, approved []string) error { return a.run(ids, approved, removeArgs) }

func (a *App) run(ids, approved []string, args []string) error {
	if !a.busy.CompareAndSwap(false, true) {
		return errors.New("something is already running")
	}
	defer a.busy.Store(false)
	items, err := a.lookup(ids)
	if err != nil {
		return err
	}
	for _, it := range items {
		if (args[0] == "install") != strings.HasPrefix(it.ID, "update:") {
			return errors.New("the list has changed. Check again")
		}
	}
	pkgs := aptPackages(items)
	plan, err := simulate(args, pkgs)
	if err != nil {
		return err
	}
	if plan.Blocked != "" {
		return errors.New(plan.Blocked)
	}
	slices.Sort(approved)
	if !slices.Equal(plan.Extra, approved) {
		return errors.New("apt's plan changed since you looked. Check the list and try again")
	}
	var failed []string
	if len(pkgs) > 0 {
		if err := a.apt(args, pkgs); err != nil {
			failed = append(failed, err.Error())
		} else {
			for _, it := range items {
				if it.Kind == "apt" {
					a.emit(Progress{ID: it.ID, Percent: 100, Done: true})
				}
			}
		}
	}
	for _, it := range items {
		var cmd *exec.Cmd
		switch it.Kind {
		case "snap":
			cmd = command(context.Background(), "snap", "remove", it.Packages[0])
		case "flatpak":
			scope := strings.Split(it.ID, ":")[1]
			cmd = command(context.Background(), "flatpak", "uninstall", "--"+scope, "-y", "--noninteractive", it.Packages[0])
		default:
			continue
		}
		a.emit(Progress{Phase: "remove", ID: it.ID, Percent: 40})
		if out, err := cmd.CombinedOutput(); err != nil {
			failed = append(failed, it.Name+" wasn't removed: "+lastLine(string(out), err))
			continue
		}
		a.emit(Progress{ID: it.ID, Percent: 100, Done: true})
	}
	if len(failed) > 0 {
		return errors.New(strings.Join(failed, ". "))
	}
	return nil
}

func (a *App) apt(args, pkgs []string) error {
	full := append([]string{"apt-get", "-y", "-q", "-o", "APT::Status-Fd=1", "-o", "DPkg::Lock::Timeout=60",
		"-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}, args...)
	cmd := command(context.Background(), "pkexec", append(append(full, "--"), pkgs...)...)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var problem, last string
	read := make(chan struct{})
	go func() {
		defer close(read)
		in := bufio.NewReader(pr)
		for {
			line, err := in.ReadString('\n')
			line = strings.TrimSpace(line)
			if p, ok := parseStatus(line); ok {
				if args[0] == "remove" {
					p.Phase = "remove"
				}
				a.emit(p)
			} else if strings.HasPrefix(line, "E: ") {
				if problem == "" {
					problem = line[3:]
				}
			} else if line != "" {
				last = line
			}
			if err != nil {
				return
			}
		}
	}()
	err := cmd.Run()
	pw.Close()
	<-read
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == 126 || exit.ExitCode() == 127) && problem == "" {
		return errors.New("the password prompt was closed, so apt changed nothing")
	}
	if problem == "" {
		problem = last
	}
	return fmt.Errorf("apt stopped: %s", problem)
}
