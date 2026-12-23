# NCM Windows x64 source v0.10.3

This archive contains the Windows-target application source and
PowerShell/CMD installer scripts, example JSON, documentation and
dependency license notices in packaging/. The distribution installer
without application source is `NCM_Windows_Installer_x64_v0.10.3.zip`.
No compiled executable, real database, TLS private key or user
configuration from a running deployment is included.

## Build

On a development host with Go 1.26.12 (release build toolchain;
go.mod declares 1.22), download pinned modules. Dependencies are not
vendored. Go SQLite is pure Go for this Windows build (CGO disabled).
From the source directory on Linux:

```bash
go mod download
CGO_ENABLED=0 go test ./...
mkdir -p bin
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags '-s -w' -o bin/ncm.exe ./cmd/ncm
file bin/ncm.exe
```

On Windows PowerShell, equivalent build:

```powershell
go mod download
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
New-Item -ItemType Directory -Force bin | Out-Null
go build -buildvcs=false -trimpath -ldflags "-s -w" -o bin/ncm.exe ./cmd/ncm
```

To assemble a new installer, create a clean directory named
NCM_Windows_x64, copy packaging/ contents into it, and copy
bin/ncm.exe into that directory. Generate SHA256SUMS.txt for the
executable and archive the entire NCM_Windows_x64 directory.
Never include the source tree or the source archive in the installer.

This release contains the role-based session change and regression tests. Test the binary,
installer, service, HTTPS and native ICMP on non-production Windows.
Original Windows runtime and PowerShell installer tests remain pending.
