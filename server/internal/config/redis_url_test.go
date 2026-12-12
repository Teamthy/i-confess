package config

import "testing"

func TestApplyRedisURL(t *testing.T) {
	cases := []struct {
		raw, addr, pw string
		tls           bool
	}{
		{"redis://red-abc:6379", "red-abc:6379", "", false},
		{"redis://red-abc", "red-abc:6379", "", false},
		{"rediss://default:s3cret@host.example:6380", "host.example:6380", "s3cret", true},
		{"http://nope:1", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		var cfg Config
		applyRedisURL(&cfg, c.raw)
		if cfg.RedisAddr != c.addr || cfg.RedisPassword != c.pw || cfg.RedisTLS != c.tls {
			t.Errorf("%q: got addr=%q pw=%q tls=%v", c.raw, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisTLS)
		}
	}
}

func TestRedisAddrWinsOverURL(t *testing.T) {
	t.Setenv("REDIS_ADDR", "explicit:6379")
	t.Setenv("REDIS_URL", "redis://other:6379")
	if got := Load().RedisAddr; got != "explicit:6379" {
		t.Fatalf("RedisAddr = %q", got)
	}
}

func TestRedisURLUsedWhenAddrUnset(t *testing.T) {
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("REDIS_URL", "redis://red-xyz:6379")
	if got := Load().RedisAddr; got != "red-xyz:6379" {
		t.Fatalf("RedisAddr = %q", got)
	}
}
