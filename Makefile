SHELL := /bin/bash
export PATH := /usr/local/go/bin:$(PATH)
GO ?= go
RATE_LIMIT_CAPACITY ?= 200
RATE_LIMIT_REFILL_RATE ?= 200

.PHONY: redis mock-api ratelimiter run run-four test-four demo-four watch-redis

redis:
	docker compose up -d redis

mock-api:
	$(GO) run ./cmd/mockapi

ratelimiter:
	$(GO) run ./cmd/ratelimiter

run: redis
	@$(GO) run ./cmd/mockapi & mock_pid=$$!; \
	$(GO) run ./cmd/ratelimiter & limiter_pid=$$!; \
	trap 'kill $$mock_pid $$limiter_pid 2>/dev/null || true; wait 2>/dev/null || true' INT TERM EXIT; \
	wait -n $$mock_pid $$limiter_pid

run-four: redis
	$(GO) build -o /tmp/distributed-rate-limiter ./cmd/ratelimiter && \
	$(GO) build -o /tmp/distributed-mock-api ./cmd/mockapi
	@/tmp/distributed-mock-api & mock_pid=$$!; \
	RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8080 /tmp/distributed-rate-limiter & p1=$$!; \
	RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8082 /tmp/distributed-rate-limiter & p2=$$!; \
	RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8083 /tmp/distributed-rate-limiter & p3=$$!; \
	RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8084 /tmp/distributed-rate-limiter & p4=$$!; \
	trap 'kill $$mock_pid $$p1 $$p2 $$p3 $$p4 2>/dev/null || true; wait 2>/dev/null || true' INT TERM EXIT; \
	wait -n $$mock_pid $$p1 $$p2 $$p3 $$p4

test-four:
	@start=$$(date +%s%3N); \
	echo "Start: $$(date '+%Y-%m-%d %H:%M:%S %Z')"; \
	seq 1 5000 | xargs -P 5000 -I{} sh -c ' \
	  case $$((($$1 - 1) % 4)) in \
	    0) port=8080 ;; 1) port=8082 ;; 2) port=8083 ;; 3) port=8084 ;; \
	  esac; \
	  curl --silent --output /dev/null --write-out "%{http_code}\n" "http://localhost:$$port/api" \
	' _ {} | sort | uniq -c; \
	end=$$(date +%s%3N); \
	echo "End:   $$(date '+%Y-%m-%d %H:%M:%S %Z')"; \
	echo "Time consumed: $$((end - start)) ms"

demo-four:
	@for i in {1..100}; do \
	  case $$((($$i - 1) % 4)) in \
	    0) port=8080 ;; 1) port=8082 ;; 2) port=8083 ;; 3) port=8084 ;; \
	  esac; \
	  printf 'request %s: ' "$$i"; \
	  curl --silent --output /dev/null --write-out '%{http_code}\n' "http://localhost:$$port/api"; \
	  sleep 0.01; \
	done

watch-redis:
	watch -n 0.2 'docker compose exec -T redis redis-cli HGETALL rate-limit:mock-api'
