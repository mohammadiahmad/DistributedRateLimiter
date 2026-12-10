package mockapi

import "os"

type Config struct {
	Addr string
}

func LoadConfig() Config {
	addr := os.Getenv("MOCK_API_ADDR")
	if addr == "" {
		addr = ":8081"
	}
	return Config{Addr: addr}
}
