PROG 		:= git-timeline
LDFLAGS		:= -w -s
GOOS		?= $(shell go env GOOS)
GOARCH		?= $(shell go env GOARCH)
# Where "go install" puts binaries
BINDIR		?= $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)

ifeq ($(GOOS),windows)
    OUTPUT = $(PROG)-$(GOOS)-$(GOARCH).exe
else
    OUTPUT = $(PROG)-$(GOOS)-$(GOARCH)
endif

ifeq ($(GOOS),$(shell go env GOOS))
ifeq ($(GOARCH),$(shell go env GOARCH))
    OUTPUT = $(PROG)
endif
endif

.PHONY: all build clean run dev install

all: build

build:
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=$(CGO_ENABLED) go build -ldflags="$(LDFLAGS)" -o $(OUTPUT) ./src

fmt:
	go fmt ./...

clean:
	rm -f $(PROG)
	rm -f $(PROG)-*

# "go install ./src" would name the binary "src", after its directory
install:
	mkdir -p "$(BINDIR)"
	go build -ldflags="$(LDFLAGS)" -o "$(BINDIR)/$(PROG)$(shell go env GOEXE)" ./src