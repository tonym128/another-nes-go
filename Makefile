GO ?= go

.PHONY: build test release fetch-demo fetch-full demo full serve clean

build:
	@mkdir -p gen
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o gen/awnes ./cmd/awnes

test:
	$(GO) test -v ./...

release:
	@mkdir -p release
	@for t in "windows amd64 .exe" "linux amd64" "linux arm64" "darwin amd64" "darwin arm64"; do \
		set -- $$t; \
		CGO_ENABLED=0 GOOS=$$1 GOARCH=$$2 $(GO) build -trimpath -ldflags="-s -w" \
			-o release/awnes-$$1-$$2$$3 ./cmd/awnes || exit 1; \
		echo "release/awnes-$$1-$$2$$3"; \
	done
	@(cd release && sha256sum awnes-* > SHA256SUMS.txt)
	@cat release/SHA256SUMS.txt

fetch-demo: build
	./gen/awnes fetch-demo data

fetch-full: build
	./gen/awnes fetch-full data-full

demo: build
	./gen/awnes convert data -o another.nes --config demo --report gen/demo-report.json

full: build
	./gen/awnes convert data-full -o another-full.nes --config full --report gen/full-report.json

serve:
	python3 -m http.server 8080

clean:
	rm -rf gen another.nes another-full.nes
