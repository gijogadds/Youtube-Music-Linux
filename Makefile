APP_NAME := youtube-music-linux
BUILD_DIR := build
BIN := $(BUILD_DIR)/$(APP_NAME)
LDFLAGS := -s -w

.PHONY: all build run install uninstall test clean

all: build

build:
	@mkdir -p $(BUILD_DIR)
	go build -ldflags="$(LDFLAGS)" -o $(BIN) ./cmd/youtube-music
	@ls -lh $(BIN)

run: build
	./$(BIN)

install: build
	./install.sh

uninstall:
	./uninstall.sh

test:
	go test -v ./...

clean:
	rm -rf $(BUILD_DIR)
