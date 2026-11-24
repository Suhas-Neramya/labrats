.PHONY: backend frontend adapter check build
backend:
	set -a; if [ -f .env ]; then . ./.env; fi; set +a; cd backend && go run ./cmd/server
frontend:
	cd frontend && npm run dev
adapter:
	cd browser-adapter && npm start
check:
	cd backend && go test ./... && go vet ./...
	cd frontend && npm run check && npm test && npm run build
	cd browser-adapter && npm test
build:
	cd frontend && npm run build
	cd backend && go build -o bin/server ./cmd/server
