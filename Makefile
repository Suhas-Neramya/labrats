.PHONY: dev backend frontend adapter watch deploy check build
dev:
	docker compose -f docker-compose.dev.yml up --build --watch
backend:
	set -a; if [ -f .env ]; then . ./.env; fi; set +a; cd backend && go run ./cmd/server
frontend:
	cd frontend && npm run dev
watch:
	$(MAKE) -j2 frontend backend
deploy:
	docker compose build --no-cache
	docker compose up -d
adapter:
	cd browser-adapter && npm start
check:
	cd backend && go test ./... && go vet ./...
	cd frontend && npm run check && npm test && npm run build
	cd browser-adapter && npm test
build:
	cd frontend && npm run build
	cd backend && go build -o bin/server ./cmd/server
