<div align="center">
  <img src="build/icon.svg" alt="" width="112">
  <h1>Apt Pick</h1>
  <p>
    Choose which updates to install, and skip the rest. Uninstall apps too.<br>
    For Ubuntu. Free, open source, no account.
  </p>
  <p>
    <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/github/license/devmohamedashraf/apt-pick?style=flat-square&color=e95420"></a>
    <a href="../../actions/workflows/ci.yml"><img alt="Tests" src="https://img.shields.io/github/actions/workflow/status/devmohamedashraf/apt-pick/ci.yml?branch=main&style=flat-square&label=tests"></a>
    <img alt="Updates from apt" src="https://img.shields.io/badge/updates-apt-e95420?style=flat-square">
    <img alt="Uninstalls apt, Snap and Flatpak apps" src="https://img.shields.io/badge/uninstalls-apt%20%C2%B7%20Snap%20%C2%B7%20Flatpak-e95420?style=flat-square">
  </p>
  <p>
    <a href="#install"><strong>Install</strong></a> &nbsp;·&nbsp;
    <a href="#features"><strong>Features</strong></a> &nbsp;·&nbsp;
    <a href="#how-it-stays-safe"><strong>Safety</strong></a>
  </p>
  <a href="https://ko-fi.com/devmohamedashraf"><picture><source media="(prefers-color-scheme: dark)" srcset="https://storage.ko-fi.com/cdn/brandasset/v2/support_me_on_kofi_beige.png"><img alt="Support me on Ko-fi" src="https://storage.ko-fi.com/cdn/brandasset/v2/support_me_on_kofi_dark.png" height="44"></picture></a>
</div>
<br>

`sudo apt upgrade` updates everything at once. Apt Pick shows you what's waiting, and you click only the updates you want.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/update-dark.png">
  <img alt="Apt Pick with five available updates on the left and Claude picked on the right" src="docs/screenshots/update-light.png">
</picture>

## Features

- **Pick your updates.** Click an update to add it, then press one button. The rest stay as they are.
- **Related libraries stay together.** Packages built from the same source, like the eleven Kerberos ones, are one row, because their versions depend on each other.
- **Security updates are marked,** so you don't skip one by accident.
- **Uninstall apps** from apt, Snap and Flatpak in one searchable list.
- **No surprises.** You see everything else apt would install or remove before you agree to it.
- **Your layout.** Resize the panels, swap them or stack them by dragging. Apt Pick remembers.
- **Light and dark,** following your system.

### Uninstall, and see what goes with it

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/remove-dark.png">
  <img alt="LibreOffice and Spotify picked for uninstalling, with the other packages that would be removed listed below" src="docs/screenshots/remove-light.png">
</picture>

### Watch it work

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/run-dark.png">
  <img alt="Two updates downloading, each with a progress ring, and the total on the button" src="docs/screenshots/run-light.png">
</picture>

## Install

There's no ready-made package yet, so you build it on your computer.

1. Install what it needs:

   ```bash
   sudo apt install git golang-go build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev aptdaemon
   ```

2. Get it and install it, for your user only:

   ```bash
   git clone https://github.com/devmohamedashraf/apt-pick.git
   cd apt-pick
   ./install.sh
   ```

3. Open **Apt Pick** from your app grid.

Go downloads the newer version of itself that this project needs, so the one from Ubuntu is fine.

I build and use it on Ubuntu 26.04 with GNOME. The tests also run on Ubuntu 24.04. Other Debian-based systems may work, but I haven't tried them.

To remove it:

```bash
rm -r ~/.local/bin/apt-pick-app ~/.local/share/applications/apt-pick.desktop ~/.local/share/icons/hicolor/256x256/apps/apt-pick.png ~/.config/apt-pick
```

## How it stays safe

- **apt decides, twice.** Every choice is simulated with `apt-get -s` first. If apt's plan has changed by the time you press the button, nothing runs.
- **Updating never uninstalls anything.** Updates run with `--no-remove`.
- **It won't break your desktop.** Uninstalls that would take out a package Ubuntu needs, such as `gnome-shell` or `network-manager`, are refused. The list is `core` in [`apt.go`](apt.go).
- **It never sees your password.** Your system asks for it, through polkit.
- **Your files stay.** Uninstalling leaves your home folder alone. Snap apps are the exception: they lose their settings, though Snap normally keeps a backup for 31 days.

This is a young project. If something looks wrong, please [open an issue](../../issues).

## Good to know

- The Updates side covers apt only. Snap and Flatpak apps can be uninstalled here, not updated.
- Apps you installed by hand aren't in the Uninstall list, because no package manager tracks them.
- Skipping an update only skips it this time. To keep a package back for good, use `sudo apt-mark hold <package>`; Apt Pick hides held packages.

## Development

Go and [Wails](https://wails.io) for the window, with plain HTML, CSS and JavaScript in `frontend/dist`. No npm and no frontend build step.

```bash
go test -tags webkit2_41,desktop,production .   # quick tests
scripts/e2e.sh                                  # real updates and uninstalls, in a throwaway Docker container
apt-pick-app --dump                             # print what the window would show; changes nothing
```

## Support

If Apt Pick is useful to you, you can [buy me a coffee on Ko-fi](https://ko-fi.com/devmohamedashraf).

## License

[MIT](LICENSE). The interface icons are from [Hugeicons](https://hugeicons.com), also [MIT](licenses/hugeicons.txt). App names and logos in the screenshots belong to their owners.
