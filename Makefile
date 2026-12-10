.PHONY: build demo test

build:
	go build -o macchinazero .

test:
	go vet ./...
	go test -race -count=1 ./...

demo:
	@sh scripts/demo.sh
