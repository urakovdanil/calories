.PHONY: build run test e2e mocks user dev-user image docker-run import clean

IMAGE ?= calorie-tracker:latest

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/server ./cmd/server

run: build
	set -a; . ./.env.local; set +a; ./bin/server

test:
	go vet ./... && go test ./...

# E2E tests against a real Postgres. Needs TEST_DATABASE_URL (a throwaway local
# database; each test creates and drops its own schema).
e2e:
	go vet -tags e2e ./...
	go test -tags e2e -count=1 ./internal/app/adapter/store/e2e/ ./internal/app/infrastructure/postgres/

# Regenerates mocks from .mockery.yaml (needs mockery v2.53.8 on PATH).
mocks:
	mockery

# Generates a password and the USERS entry for a new user: make user NAME=dan
user:
	@test -n "$(NAME)" || (echo "usage: make user NAME=<name>" && exit 2)
	@go run ./cmd/adduser "$(NAME)"

# Writes a git-ignored .env.local with a generated user and session key for
# local runs. Add DATABASE_URL to it yourself.
dev-user:
	@test ! -f .env.local || (echo ".env.local exists; delete it to regenerate" && exit 1)
	@out=$$(go run ./cmd/adduser dev) && \
	 echo "$$out" | head -2 && \
	 printf "USERS='%s'\nSESSION_KEY='%s'\nHOST=127.0.0.1\nCOOKIE_INSECURE_LOCALHOST=1\nTRUSTED_PROXY_HOPS=0\n# DATABASE_URL='postgresql://calorie_app.<ref>:<password>@aws-….pooler.supabase.com:5432/postgres'\n" \
	   "$$(echo "$$out" | tail -1)" "$$(openssl rand -base64 32)" > .env.local && \
	 echo "Wrote .env.local; add DATABASE_URL to it"

# One-time import of the old tracker's history: make import FILE=path/to/statistics.md
import:
	@test -n "$(FILE)" || (echo "usage: make import FILE=<statistics.md>" && exit 2)
	set -a; . ./.env.local; set +a; go run ./cmd/import -file "$(FILE)"

image:
	docker build -t $(IMAGE) .

# Needs USERS, SESSION_KEY and DATABASE_URL in the environment.
docker-run:
	docker run --rm -p 127.0.0.1:8080:8080 --read-only --cap-drop=ALL --security-opt=no-new-privileges \
	  -e USERS -e SESSION_KEY -e DATABASE_URL -e TRUSTED_PROXY_HOPS=0 $(IMAGE)

clean:
	rm -rf bin
