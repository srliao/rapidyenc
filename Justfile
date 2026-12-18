# Upstream's per-kernel flags that cgo's default allowlist rejects.
export CGO_CXXFLAGS_ALLOW := '-m(popcnt|bmi2?|lzcnt|pclmul|vpclmulqdq)|-fwrapv'

check: fmt vet test test-amd64

fmt:
    test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)

vet:
    go vet ./...

test:
    go test -race ./...

# amd64 under Rosetta, when the host can run it.
test-amd64:
    if arch -x86_64 /usr/bin/true 2>/dev/null; then CGO_ENABLED=1 GOARCH=amd64 go test -v -run TestKernelNames . && CGO_ENABLED=1 GOARCH=amd64 go test ./...; fi

bench:
    go test -run x -bench 'Decode|CRC' -benchtime 3s .

# The gate benchmarks, once. Throughput is MB/s of decoded output.
bench-gate:
    go test -run '^$' -bench '^BenchmarkGate' -benchtime 1s .

# One minute of the differential decoder fuzz target.
fuzz time="1m":
    go test -run '^$' -fuzz '^FuzzDecode$' -fuzztime {{time}} .

# A static linux/amd64 test binary, built with zig, for running the gate
# benchmarks on an x86 server:
#   ./rapidyenc-linux-amd64.test -test.run TestKernelNames -test.v
#   ./rapidyenc-linux-amd64.test -test.run '^$' -test.bench '^BenchmarkGate' -test.count 6
xeon-kit out="rapidyenc-linux-amd64.test":
    CC="zig cc -target x86_64-linux-musl" CXX="zig c++ -target x86_64-linux-musl" \
    CGO_ENABLED=1 GOOS=linux GOARCH=amd64 \
    go test -c -o {{out}} -ldflags '-linkmode external -extldflags -static' .
