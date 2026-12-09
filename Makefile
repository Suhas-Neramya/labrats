.PHONY: test-backend dev backend frontend adapter watch deploy deploy-setup test-deploy up check ci build
dev:
	docker compose -f docker-compose.dev.yml up --build --watch
backend:
	set -a; if [ -f .env ]; then . ./.env; fi; set +a; cd backend && go run ./cmd/server
frontend:
	cd frontend && npm run dev
watch:
	$(MAKE) -j2 frontend backend
# Local production-style stack (needs .env).
up:
	docker compose build --no-cache
	docker compose up -d
# Cloud Run. Read docs/deploy.md first. DRY_RUN=1 prints the commands and runs none.
deploy-setup:
	sh deploy/setup.sh
deploy:
	sh deploy/deploy.sh
test-deploy:
	docker run --rm -v "$(CURDIR)/deploy:/src/deploy:ro" -w /src alpine:3.22 sh -c 'apk add -q --no-cache openssl git && sh deploy/test.sh'
adapter:
	cd browser-adapter && npm start
GO_IMAGE ?= golang:1.26.10-alpine
NODE_IMAGE ?= node:22.18.0-alpine
PLAYWRIGHT_IMAGE ?= mcr.microsoft.com/playwright:v1.65.1-noble
# Containers copy the source (minus node_modules, dist and .govai-data) so nothing is written to the host tree.
COPY_SRC = mkdir /w && tar -C /src --exclude=node_modules --exclude=dist --exclude=.govai-data -cf - . | tar -C /w -xf - && cd /w

test-backend:
	docker compose -f docker-compose.test.yml run --rm --remove-orphans backend-test; rc=$$?; \
	docker compose -f docker-compose.test.yml down -v; exit $$rc
check: test-backend
	docker run --rm -v "$(CURDIR)/frontend:/src:ro" -w /src $(NODE_IMAGE) sh -c '$(COPY_SRC) && npm ci && npm run check && npm test && npm run build'
	docker run --rm --ipc=host -v "$(CURDIR)/frontend:/src:ro" -w /src $(PLAYWRIGHT_IMAGE) sh -c '$(COPY_SRC) && npm ci && npm run build && npm run test:e2e'
	docker run --rm --ipc=host -v "$(CURDIR)/browser-adapter:/src:ro" -w /src $(PLAYWRIGHT_IMAGE) sh -c '$(COPY_SRC) && npm ci && npm test'
ci: check test-deploy
	docker build backend
	docker build frontend
	docker build browser-adapter
build:
	cd frontend && npm run build
	cd backend && go build -o bin/server ./cmd/server
