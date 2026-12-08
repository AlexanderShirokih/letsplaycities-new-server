test:
	go test ./...

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/ ./cmd/...

lint:
	golangci-lint run ./...

.PHONY: test build-linux lint

# Build the pack for a dictionary version: make pack N=82 ARGS='-allow-renamed нур-султан'
pack:
	go run ./cmd/lps-pack -dict testdata/dict/data-$(N).db2 -data dictdata -cities geodata/cities-geo.tsv -out local/data-$(N).lpspack $(ARGS)

.PHONY: pack
