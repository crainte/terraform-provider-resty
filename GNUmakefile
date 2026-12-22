VERSION ?= v0.1.0
BINARY  := terraform-provider-resty
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

default: build

build: fmtcheck
	go build -o build/bin/$(BINARY)

release: fmtcheck
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ $$os = windows ] && ext=.exe; \
		echo " >> $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags="-s -w" \
			-o build/bin/$(BINARY)_$(VERSION)_$${os}_$${arch}$$ext || exit 1; \
	done

# Tests use the Terraform CLI found on PATH (or TF_ACC_TERRAFORM_PATH).
test: fmtcheck vet
	go test -v -count=1 ./...

vet:
	go vet ./...

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

fmt:
	gofmt -w .

fmtcheck:
	@echo " >> Checking that code follows gofmt"
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then \
		echo "gofmt needs to be run on the following files:"; echo "$$files"; \
		echo "You can use the command 'make fmt' to reformat code."; exit 1; \
	fi

clean:
	rm -rf build/

.PHONY: default build release test vet vulncheck fmt fmtcheck clean
