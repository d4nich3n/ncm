# NCM Linux source v0.10.3 / package 0.10.3-1

This is the complete application source plus the Debian packaging template
and package helper tests. The production installer is separate:
`ncm_0.10.3-1_amd64.deb`. Do not distribute this archive to operators who
only require the installer.

## Prerequisites (development host)

Linux amd64, Go 1.26.12 (release build toolchain; go.mod declares 1.22),
C compiler/build-essential (CGO SQLite), dpkg-deb, zip/unzip, Python 3.
Module versions and checksums are pinned in go.mod and go.sum.
Dependencies are fetched by Go on the build host; they are not vendored.
Node is needed for the JavaScript tests; pexpect for the optional
Debconf prompt test. Do not compile on the production monitoring host.

From the extracted source directory:

```bash
go mod download
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -tags 'netgo osusergo sqlite_omit_load_extension' -ldflags '-s -w -linkmode external -extldflags -static' -o bin/ncm ./cmd/ncm
file bin/ncm
```

Build a Debian package in a temporary staging directory from the included
template (the binary and executable symlink are intentionally absent):

```bash
stage=$(mktemp -d)
cp -a packaging/deb/. "$stage/"
install -D -m 0755 bin/ncm "$stage/opt/ncm/ncm"
ln -s /opt/ncm/ncm "$stage/usr/bin/ncm"
chmod 0755 "$stage"/DEBIAN/postinst "$stage"/DEBIAN/prerm "$stage"/DEBIAN/postrm
chmod 0755 "$stage/usr/bin/ncm-setup" "$stage/usr/bin/ncm-import-existing"
dpkg-deb --root-owner-group --build "$stage" ncm_0.10.3-1_amd64.deb
dpkg-deb -I ncm_0.10.3-1_amd64.deb
```

Application tests: `go test ./...`; see README.md and tests/ for UI and
migration tests. Packaging tests are in packaging/test_*.py.
This release contains the role-based session change and regression tests. Validate any new package before deployment.
