test:
	go test ./...

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/ ./cmd/...

lint:
	golangci-lint run ./...

.PHONY: test build-linux lint

# Names that stay in the v82 dictionary on purpose, see pack.Allow. Keep in sync with
# cmd/lps-pack/main_test.go (TestMakefileAllowLists).
ALLOW_82 = -allow-renamed нур-султан -allow-listed аризона,делавэр,калифорния,монтана,пенсильвания,флорида,белиз

# Build the pack for a dictionary version: make pack N=82 [ARGS='-allow-renamed a,b']
# ARGS flags come after ALLOW_N and replace its lists of the same flag, so repeat those names.
pack:
	mkdir -p local
	go run ./cmd/lps-pack -dict testdata/dict/data-$(N).db2 -data dictdata -cities geodata/cities-geo.tsv -out local/data-$(N).lpspack $(ALLOW_$(N)) $(ARGS)

.PHONY: pack
