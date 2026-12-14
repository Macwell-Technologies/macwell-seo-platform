.PHONY: backend-test backend-vet frontend-lint frontend-test frontend-build compose-config

backend-test:
	cd backend && go test -race -count=1 ./...

backend-vet:
	cd backend && go vet ./...

frontend-lint:
	cd frontend && npm run lint

frontend-test:
	cd frontend && npm test

frontend-build:
	cd frontend && npm run build

compose-config:
	docker compose -f deploy/docker-compose.yml config -q
