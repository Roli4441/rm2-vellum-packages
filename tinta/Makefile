OUT ?= dist/tinta

.PHONY: test rm pc preview clean

test:
	cd backend && go test ./...

rm: | check-icon
	rm -rf $(OUT) && mkdir -p $(OUT)/backend
	cp icon.png manifest.json $(OUT)/
	rcc --binary --format-version 2 --compress-algo zlib -o $(OUT)/resources.rcc application.qrc
	cd backend && GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o ../$(OUT)/backend/entry .

pc: | check-icon
	rm -rf $(OUT) && mkdir -p $(OUT)/backend
	cp icon.png manifest.json $(OUT)/
	rcc --binary --format-version 2 --compress-algo zlib -o $(OUT)/resources.rcc application.qrc
	cd backend && go build -o ../$(OUT)/backend/entry .

check-icon:
	@test -f icon.png

# Needs the fake server: python3 -u dev/mini-kamu/server.py
preview:
	./dev/preview.sh

clean:
	rm -rf dist dev/preview/state.json dev/preview/shots
