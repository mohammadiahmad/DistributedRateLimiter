// Package redis contains the Lua assets used by the Redis-backed features.
package redis

import _ "embed"

//go:embed token_bucket.lua
var tokenBucketScript string

// TokenBucketScript returns the atomic token-bucket script bundled with the binary.
func TokenBucketScript() string { return tokenBucketScript }
