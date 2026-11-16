BIN := bin/govr

.PHONY: build run desktop vr shot frame font test vet tidy clean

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

# Steam Frame (ARM64 SteamOS) build. Cross cgo needs an aarch64 toolchain plus an
# ARM64 sysroot carrying libGL/libGLEW/libopenvr_api/libopenal/freetype and the
# X11 libs glfw links against. SYS_ARM64 points at a user-space sysroot holding
# those under usr/ (see README); an empty or missing path falls back to whatever
# the cross toolchain ships.
CC_ARM64 ?= aarch64-linux-gnu-gcc
CXX_ARM64 ?= aarch64-linux-gnu-g++
SYS_ARM64 ?= $(HOME)/.local/aarch64-sysroot

frame:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=$(CC_ARM64) CXX=$(CXX_ARM64) \
		./scripts/frame-env.sh "$(SYS_ARM64)" \
		go build -trimpath -ldflags "-s -w" -o bin/govr-frame ./cmd/govr

# The signs bundle a 14 KB glyph subset of Source Han Sans CN (OFL-1.1).
# Regenerate it whenever the sign text changes; needs python3-fonttools.
SIGN_CHARS := 跳跃按起二段空中再前冲滑翔住加速环穿过全部通关恭喜或上下左右键手柄台落地光视传始束成功败作者长ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789 :+-!?@.

font:
	pyftsubset /usr/share/fonts/adobe-source-han-sans/SourceHanSansCN-Regular.otf \
		--text="$(SIGN_CHARS)" --output-file=internal/font/SourceHanSansCN-Signs.otf \
		--layout-features='' --no-hinting --desubroutinize --drop-tables+=GSUB,GPOS,GDEF

test:
	go test ./...

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf bin
