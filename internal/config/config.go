package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type Range struct{ Start, End netip.Addr }
type Config struct {
	Env, Address, DBAddress, DBName, DBUser, DBPassword, Token string
	Open, Idle                                                 int
	Level                                                      slog.Level
	Reserved                                                   []Range
}

func env(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return fallback
}

func number(name, fallback string, min, max int) (int, error) {
	n, e := strconv.Atoi(env(name, fallback))
	if e != nil || n < min || n > max {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return n, nil
}

func Load() (Config, error) {
	c := Config{Env: env("APP_ENV", "development"), DBName: env("DB_NAME", "metadata"), DBUser: env("DB_USER", "metadata_app"), DBPassword: os.Getenv("DB_PASSWORD"), Token: os.Getenv("MANAGEMENT_API_TOKEN")}
	if c.DBName == "" || c.DBUser == "" || c.DBPassword == "" || strings.TrimSpace(c.Token) == "" {
		return c, fmt.Errorf("missing database credentials or management token")
	}
	p, e := number("HTTP_PORT", "8080", 1, 65535)
	if e != nil {
		return c, e
	}
	host := env("HTTP_HOST", "127.0.0.1")
	dbhost := env("DB_HOST", "127.0.0.1")
	if host == "" || dbhost == "" {
		return c, fmt.Errorf("empty host")
	}
	c.Address = net.JoinHostPort(host, strconv.Itoa(p))
	p, e = number("DB_PORT", "3306", 1, 65535)
	if e != nil {
		return c, e
	}
	c.DBAddress = net.JoinHostPort(dbhost, strconv.Itoa(p))
	c.Open, e = number("DB_MAX_OPEN_CONNS", "5", 1, 30)
	if e != nil {
		return c, e
	}
	c.Idle, e = number("DB_MAX_IDLE_CONNS", "2", 0, c.Open)
	if e != nil {
		return c, e
	}
	if e = c.Level.UnmarshalText([]byte(env("LOG_LEVEL", "info"))); e != nil {
		return c, fmt.Errorf("invalid LOG_LEVEL")
	}
	ranges := env("RESERVED_IP_RANGES", "192.168.100.200-192.168.100.219")
	if ranges != "" {
		for _, s := range strings.Split(ranges, ",") {
			a, b, ok := strings.Cut(strings.TrimSpace(s), "-")
			lo, _ := netip.ParseAddr(a)
			hi, _ := netip.ParseAddr(b)
			if !ok || !lo.Is4() || !hi.Is4() || hi.Less(lo) {
				return c, fmt.Errorf("invalid RESERVED_IP_RANGES")
			}
			c.Reserved = append(c.Reserved, Range{lo, hi})
		}
	}
	return c, nil
}
