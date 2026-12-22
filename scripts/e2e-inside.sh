#!/usr/bin/env bash
# The container half of e2e.sh.
set -euo pipefail
[[ -f /.dockerenv ]] || { echo "Only for a container. Run scripts/e2e.sh" >&2; exit 1; }
repo=/tmp/repo
mkdir -p $repo
deb() { # name version source depends [app name]
  local d; d=$(mktemp -d); chmod 755 "$d"; mkdir "$d/DEBIAN"
  printf 'Package: %s\nVersion: %s\nSource: %s\nArchitecture: all\nMaintainer: Demo <demo@example.com>\nDescription: demo\n' "$1" "$2" "$3" > "$d/DEBIAN/control"
  [[ -z "$4" ]] || echo "Depends: $4" >> "$d/DEBIAN/control"
  if [[ -n "${5:-}" ]]; then
    mkdir -p "$d/usr/share/applications"
    printf '[Desktop Entry]\nType=Application\nName=%s\nExec=true\n' "$5" > "$d/usr/share/applications/$1.desktop"
  fi
  dpkg-deb --build --root-owner-group "$d" "$repo/$1_$2_all.deb" > /dev/null
}
deb libpick-demo 1 pick-demo ''
deb pick-demo 1 pick-demo 'libpick-demo (= 1)' 'Pick Demo'
deb addon-demo 1 addon-demo pick-demo
deb leave-demo 1 leave-demo '' 'Leave Demo'
deb core-demo 1 core-demo '' 'Core Demo'
deb software-properties-gtk 1 software-properties-gtk core-demo
dpkg -i $repo/*.deb > /dev/null
deb libpick-demo 2 pick-demo ''
deb new-demo 1 new-demo ''
deb pick-demo 2 pick-demo 'libpick-demo (= 2), new-demo' 'Pick Demo'
deb leave-demo 2 leave-demo '' 'Leave Demo'
(cd $repo && for f in *.deb; do
  dpkg-deb -f "$f"
  printf 'Filename: ./%s\nSize: %s\nSHA256: %s\n\n' "$f" "$(stat -c %s "$f")" "$(sha256sum "$f" | cut -d' ' -f1)"
done > Packages)
rm -rf /etc/apt/sources.list /etc/apt/sources.list.d/*
echo "deb [trusted=yes] copy:$repo ./" > /etc/apt/sources.list
apt-get -q update > /dev/null
# Stands in for the system's password prompt. We are already root in here.
cat > /usr/local/bin/pkexec <<'P'
#!/usr/bin/env bash
[[ -z "${PKEXEC_DENY:-}" ]] || exit 126
set -o pipefail
"$@" 2>&1 | tee -a /tmp/apt-output
P
chmod +x /usr/local/bin/pkexec
APT_PICK_CONTAINER=1 /work/e2e.test -test.v -test.run TestEndToEnd
