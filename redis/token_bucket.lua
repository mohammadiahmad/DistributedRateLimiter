-- Atomic token bucket limiter.
--
-- KEYS[1]: bucket key (use a distinct key for each limited client/API)
-- ARGV[1]: bucket capacity, in whole tokens
-- ARGV[2]: refill rate, in tokens per second
-- ARGV[3]: requested token cost (defaults to 1)
--
-- Returns {allowed (0/1), available_tokens (rounded down), retry_after_ms}.
-- The Redis server clock is used so callers do not need synchronized clocks.

local capacity = tonumber(ARGV[1])
local refill_rate = tonumber(ARGV[2])
local cost = tonumber(ARGV[3]) or 1

if not capacity or capacity <= 0 or capacity ~= math.floor(capacity) then
  return redis.error_reply('capacity must be a positive integer')
end
if not refill_rate or refill_rate <= 0 then
  return redis.error_reply('refill rate must be positive')
end
if not cost or cost <= 0 or cost ~= math.floor(cost) or cost > capacity then
  return redis.error_reply('cost must be a positive integer no greater than capacity')
end

local time = redis.call('TIME')
local now_ms = tonumber(time[1]) * 1000 + math.floor(tonumber(time[2]) / 1000)

local stored_tokens = tonumber(redis.call('HGET', KEYS[1], 'tokens'))
local updated_at_ms = tonumber(redis.call('HGET', KEYS[1], 'updated_at_ms'))
local tokens = stored_tokens or capacity

if updated_at_ms then
  local elapsed_ms = math.max(0, now_ms - updated_at_ms)
  tokens = math.min(capacity, tokens + elapsed_ms * refill_rate / 1000)
end

local allowed = 0
local retry_after_ms = 0
if tokens >= cost then
  allowed = 1
  tokens = tokens - cost
else
  retry_after_ms = math.ceil((cost - tokens) * 1000 / refill_rate)
end

-- Store fractional refill progress to avoid losing tokens between requests.
redis.call('HSET', KEYS[1], 'tokens', string.format('%.6f', tokens), 'updated_at_ms', now_ms)
-- Once this key expires, enough time has passed to refill an empty bucket.
local ttl_ms = math.max(1, math.ceil(capacity * 1000 / refill_rate))
redis.call('PEXPIRE', KEYS[1], ttl_ms)

return {allowed, math.floor(tokens), retry_after_ms}
