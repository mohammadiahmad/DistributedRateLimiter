# DistributedRateLimiter

## Project summary

DistributedRateLimiter is a Go HTTP proxy that shares a token-bucket rate limit across multiple instances using Redis and an atomic Lua script. Each admitted `GET /api` request is forwarded to a mock upstream; requests without an available token receive HTTP `429` and a `Retry-After` header. The mock API and Make targets provide a local setup for exercising the limiter with one or four instances.

## Project structure

The code is organized by feature so each slice owns its configuration, runtime wiring, HTTP behavior, and implementation details:

```text
cmd/
  mockapi/          process entry point
  ratelimiter/      process entry point
internal/
  mockapi/          in-memory rolling-window API slice
  ratelimiter/      Redis token-bucket proxy slice
redis/
  script.go         embeds the Lua asset in the binary
  token_bucket.lua  Redis token-bucket implementation
```

The `cmd` packages handle process signals and start their matching feature. Feature behavior and dependencies live under `internal`.

## Redis token bucket

The Redis Lua script at [`redis/token_bucket.lua`](redis/token_bucket.lua) implements an atomic token bucket. The rate-limiter binary embeds this script by default; `LUA_SCRIPT_PATH` can point to an alternate script. Each limited client or API should use its own Redis key. The script uses Redis server time, so pods do not need synchronized clocks.

The script takes these arguments:

1. Bucket capacity, in whole tokens.
2. Refill rate, in tokens per second.
3. Optional request cost, in whole tokens (defaults to `1`).

It returns `{allowed, available_tokens, retry_after_ms}`. `allowed` is `1` when the request was admitted and `0` otherwise. `available_tokens` is rounded down for reporting; the script retains fractional refill progress internally. `retry_after_ms` is zero when allowed and otherwise gives the time until the requested cost should be available.

For a 200 calls/second upstream limit, a capacity of `200` and refill rate of `200` tokens/second is a starting point. This permits bursts up to 200 calls; choose a lower capacity if calls should be spread more evenly. If the upstream enforces a strict rolling or fixed one-second window, a token bucket may not match its exact semantics.

Load the script with `SCRIPT LOAD` and use the returned SHA with `EVALSHA` (or call it with `EVAL`). For example, in `redis-cli`:

```text
SCRIPT LOAD "$(cat redis/token_bucket.lua)"
EVALSHA <sha> 1 rate-limit:external-api 200 200 1
```

The bucket state is stored in the key supplied as `KEYS[1]` and expires after enough idle time to refill a full bucket.

## Mock external API

The mock upstream API listens on port `8081` when run directly (`MOCK_API_ADDR` overrides the listen address). The Makefile's `run` and `run-four` targets use port `8085` by default (`MOCK_API_PORT` overrides it). Its `GET /api` endpoint permits up to 200 requests in any rolling one-second window and responds with HTTP `429` when the limit is exceeded. This limit is enforced in the mock server's memory and is separate from the Redis token bucket, which will be used by the Go rate-limiter nodes.

Run it locally with:

```sh
go run ./cmd/mockapi
```

Then call it with `curl http://localhost:8081/api`. The `/healthz` endpoint is available for a health check and is not rate-limited.

## Rate limiter service

The Go rate-limiter service loads its embedded Lua script into Redis when it starts. Its `GET /api` endpoint checks the shared Redis token bucket and forwards admitted requests to the mock API. Start Redis and the mock API, then run:

```sh
go run ./cmd/mockapi
```

In another terminal, with Redis running (for example via `docker compose up -d redis`), start the rate limiter:

```sh
go run ./cmd/ratelimiter
```

Call `curl http://localhost:8080/api`. The default bucket allows bursts of 200 requests and refills at 200 tokens per second. Configure `REDIS_ADDR`, `MOCK_API_URL`, `LUA_SCRIPT_PATH` (optional override), `RATE_LIMITER_ADDR`, `RATE_LIMIT_KEY`, `RATE_LIMIT_CAPACITY`, and `RATE_LIMIT_REFILL_RATE` through environment variables. Multiple service instances share a bucket when they use the same Redis address and key.

To start Redis, the mock API, and one rate-limiter instance together, run:

```sh
make run
```

Stop both Go services with `Ctrl-C`. You can also run only Redis with `make redis`, or start either Go service individually with `make mock-api` and `make ratelimiter`.

### Run the distributed rate limiter across four terminals

Open two terminals in the project directory:

1. In the first terminal, start Redis:

   ```sh
   make redis
   ```

2. In the second terminal, start the mock API and four rate-limiter instances. This builds the Go services, then runs the API on port `8085` by default and the limiters on ports `8080`, `8082`, `8083`, and `8084`:

   ```sh
   make run-four
   ```

   To choose a different mock API port, the Makefile configures the upstream URL for all four instances:

   ```sh
   make MOCK_API_PORT=8090 run-four
   ```

   Leave this terminal running while you test.

3. Open a third terminal in the project directory and send 5,000 concurrent requests, distributed across the four limiter ports:

   ```sh
   make test-four
   ```

   The command prints the start and end timestamps, elapsed time in milliseconds, and request counts for each server by HTTP status code. Stop the API and limiter processes with `Ctrl-C` in the second terminal. Redis can be stopped with `docker compose stop redis` when you are finished.

To watch the bucket change between paced requests, start the four instances with a smaller bucket and refill rate using `make RATE_LIMIT_CAPACITY=20 RATE_LIMIT_REFILL_RATE=5 run-four`. In separate terminals, run `make watch-redis` and `make demo-four`; the demo sends 100 requests with a 0.1 second pause between each request.

To build and start the mock API automatically, send a concurrent burst of 250 requests, and check the returned status codes, run:

```sh
bash scripts/test_mock_api.sh
```

The script expects exactly 200 HTTP `200` responses, at least one HTTP `429`, and no other status codes. It uses port `18081` for its temporary server; set `MOCK_API_TEST_PORT` to use a different port.
