.PHONY: test install run

test:
	go test ./...

install:
	go install ./...

run:
	go run ./cmd/api
