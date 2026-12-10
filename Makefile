SHELL := /bin/bash
GO ?= go
PYTHON ?= python3
RATE_LIMIT_CAPACITY ?= 200
RATE_LIMIT_REFILL_RATE ?= 200
MOCK_API_PORT ?= 8085
MOCK_API_ADDR ?= :$(MOCK_API_PORT)
MOCK_API_URL ?= http://127.0.0.1:$(MOCK_API_PORT)/api

.PHONY: redis mock-api ratelimiter run run-four test-four demo-four watch-redis

redis:
	docker compose up -d redis

mock-api:
	$(GO) run ./cmd/mockapi

ratelimiter:
	$(GO) run ./cmd/ratelimiter

run: redis
	@MOCK_API_ADDR=$(MOCK_API_ADDR) $(GO) run ./cmd/mockapi & mock_pid=$$!; \
	MOCK_API_URL=$(MOCK_API_URL) $(GO) run ./cmd/ratelimiter & limiter_pid=$$!; \
	wait_for_any() { \
	  while :; do \
	    for pid in "$$@"; do \
	      if ! kill -0 "$$pid" 2>/dev/null; then \
	        wait "$$pid"; status=$$?; return $$status; \
	      fi; \
	    done; \
	    sleep 0.1; \
	  done; \
	}; \
	trap 'kill $$mock_pid $$limiter_pid 2>/dev/null || true; wait 2>/dev/null || true' INT TERM EXIT; \
	wait_for_any $$mock_pid $$limiter_pid

run-four: redis
	$(GO) build -o /tmp/distributed-rate-limiter ./cmd/ratelimiter && \
	$(GO) build -o /tmp/distributed-mock-api ./cmd/mockapi
	@MOCK_API_ADDR=$(MOCK_API_ADDR) /tmp/distributed-mock-api & mock_pid=$$!; \
	MOCK_API_URL=$(MOCK_API_URL) RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8080 /tmp/distributed-rate-limiter & p1=$$!; \
	MOCK_API_URL=$(MOCK_API_URL) RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8082 /tmp/distributed-rate-limiter & p2=$$!; \
	MOCK_API_URL=$(MOCK_API_URL) RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8083 /tmp/distributed-rate-limiter & p3=$$!; \
	MOCK_API_URL=$(MOCK_API_URL) RATE_LIMIT_CAPACITY=$(RATE_LIMIT_CAPACITY) RATE_LIMIT_REFILL_RATE=$(RATE_LIMIT_REFILL_RATE) RATE_LIMITER_ADDR=:8084 /tmp/distributed-rate-limiter & p4=$$!; \
	wait_for_any() { \
	  while :; do \
	    for pid in "$$@"; do \
	      if ! kill -0 "$$pid" 2>/dev/null; then \
	        wait "$$pid"; status=$$?; return $$status; \
	      fi; \
	    done; \
	    sleep 0.1; \
	  done; \
	}; \
	trap 'kill $$mock_pid $$p1 $$p2 $$p3 $$p4 2>/dev/null || true; wait 2>/dev/null || true' INT TERM EXIT; \
	wait_for_any $$mock_pid $$p1 $$p2 $$p3 $$p4

test-four:
	@start_ms=$$($(PYTHON) -c 'import time; print(int(time.monotonic() * 1000))'); \
	echo "Start: $$(date '+%Y-%m-%d %H:%M:%S %Z')"; \
	seq 1 5000 | xargs -P 5000 -I{} sh -c ' \
	  case $$((($$1 - 1) % 4)) in \
	    0) port=8080 ;; 1) port=8082 ;; 2) port=8083 ;; 3) port=8084 ;; \
	  esac; \
	  curl --silent --output /dev/null --write-out "$$port %{http_code}\n" "http://localhost:$$port/api" \
	' _ {} | sort | uniq -c | awk '{printf "server %s, HTTP %s: %s requests\n", $$2, $$3, $$1}'; \
	end_ms=$$($(PYTHON) -c 'import time; print(int(time.monotonic() * 1000))'); \
	echo "End:   $$(date '+%Y-%m-%d %H:%M:%S %Z')"; \
	echo "Time consumed: $$((end_ms - start_ms)) ms"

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
