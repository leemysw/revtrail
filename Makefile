APP_PLATFORM := darwin/$(shell go env GOHOSTARCH)
APP_RUN_OUT := $(abspath build/app-run)
APP_BUNDLE := $(APP_RUN_OUT)/$(subst /,-,$(APP_PLATFORM))/Revtrail.app
APP_SIGN ?= $(shell security find-identity -v -p codesigning 2>/dev/null | awk -F'"' '/Developer ID Application:/ { print $$2; found=1; exit } /Apple Development:/ && !dev { dev=$$2 } END { if (!found && dev) print dev }')

.PHONY: app-run

app-run:
	@osascript -l JavaScript scripts/quit-running-app.js "$$(plutil -extract identifier raw mygo.json)"
	go tool mygo build -platform $(APP_PLATFORM) -skip-dmg $(if $(APP_SIGN),-sign "$(APP_SIGN)") -o "$(APP_RUN_OUT)"
	"$(APP_BUNDLE)/Contents/MacOS/Revtrail"
