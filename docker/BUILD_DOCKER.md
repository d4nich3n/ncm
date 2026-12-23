# NCM Docker source v0.10.3-docker.1

This source fork is separate from the original Linux and Windows binaries.
Only the Docker build enables the dedicated profile DB and RAM runtime
through the -docker flag. See packaging/README_DOCKER.md for deployment.

Build on Linux amd64 with Go 1.26.12 and a C compiler (CGO SQLite):

```bash
go mod download
CGO_ENABLED=1 go test ./...
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -tags 'netgo osusergo sqlite_omit_load_extension' -ldflags '-s -w -linkmode external -extldflags -static' -o packaging/ncm ./cmd/ncm
cd packaging
sha256sum ncm > SHA256SUMS.txt
docker compose build
```

Role-based session expiration is covered by session_policy_test.go and
web/auth_test.go. Operators have no idle/absolute timeout; Admin maintains
30-minute idle and 8-hour absolute limits, including cookie expiry.

New persistence code is in internal/database/docker.go,
docker_profiles.sql and docker_runtime.sql. docker_test.go covers
restart, profile and sound persistence, no on-disk runtime schema,
single-instance lock, import and monitor/session invariants.

The packaging template does not contain a compiled binary or real
database/key; dependency modules are pinned, not vendored. The
distribution installer is a separate ZIP. Future builds require normal
Docker acceptance testing. No persistent collection of incident history,
audit log or sessions is implemented in Docker mode.
