# Source this for the Go toolchain (Ritual's project-local Go 1.27; caches kept here).
export REFUEL_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export PATH="$HOME/apps/ritual/.tools/go/bin:$PATH"
export GOPATH="$REFUEL_ROOT/.tools/gopath"
export GOCACHE="$REFUEL_ROOT/.tools/gocache"
export GOMODCACHE="$REFUEL_ROOT/.tools/gopath/pkg/mod"
export GOTOOLCHAIN=local
