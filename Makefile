.PHONY: all build clean run dev install

all: build

BINARY_NAME=git-timeline

build:
	go build -o $(BINARY_NAME) ./src

build-all:
	GOOS=linux GOARCH=amd64 go build -o $(BINARY_NAME)-linux-amd64 ./src
	GOOS=darwin GOARCH=amd64 go build -o $(BINARY_NAME)-darwin-amd64 ./src
	GOOS=darwin GOARCH=arm64 go build -o $(BINARY_NAME)-darwin-arm64 ./src
	GOOS=windows GOARCH=amd64 go build -o $(BINARY_NAME)-windows-amd64.exe ./src

fmt:
	go fmt ./...

clean:
	rm -f $(BINARY_NAME)
	rm -f $(BINARY_NAME)-*

install:
	go install ./src