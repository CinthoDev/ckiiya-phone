.PHONY: all ui ckiiya-phone test up down e2e e2e-sbc image

all: ckiiya-phone

ui:
	cd web && npm ci --no-audit --no-fund && npm run build
	mkdir -p control/internal/webui/dist && cp -r web/dist/. control/internal/webui/dist/

ckiiya-phone: ui
	cd control && CGO_ENABLED=0 go build -tags timetzdata -trimpath -o ../bin/ckiiya-phone ./cmd/ckiiya-phone

test:
	cd control && go vet ./... && go test ./...

up:
	docker compose up -d --build

down:
	docker compose down

# Needs a running stack: make up, then PHONE_IP=<host ip> ADMIN_PASSWORD=... make e2e
e2e:
	tests/e2e.sh

# Calls through a Ckiiya SBC running on the same host; see tests/e2e-sbc.sh.
e2e-sbc:
	tests/e2e-sbc.sh

image:
	sudo ./image/build.sh
