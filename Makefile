BIN := bin/govr

.PHONY: build run desktop vr shot test vet tidy clean

build:
	go build -o $(BIN) ./cmd/govr

run: build
	./$(BIN)

desktop: build
	./$(BIN) -desktop

vr: build
	./$(BIN)

shot: build
	./$(BIN) -desktop -orbit -width 1600 -height 900 -screenshot docs/overview.png -frames 40

test:
	go test ./...

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf bin
