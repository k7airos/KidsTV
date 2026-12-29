package config

import (
	"flag"
	"net"
	"os"
	"strconv"
	"strings"
)

// Config holds runtime configuration for the KidsTV Companion Engine.
type Config struct {
	Addr                string
	PublicURL           string
	JellyfinURL         string
	JellyfinUser        string
	JellyfinPassword    string
	JellyfinToken       string
	JellyfinUserID      string
	MediaRoot           string
	JellyfinMediaPrefix string
	DemoDir             string
	DataDir             string
	DefaultRoom         string
	AgentToken          string
	AgentLeaseSec       int
	ClipTTLHours        int
}

// Load parses command-line flags with environment variable defaults.
func Load(args []string) Config {
	fs := flag.NewFlagSet("kidstv", flag.ContinueOnError)
	cfg := Config{}
	fs.StringVar(&cfg.Addr, "addr", envOr("KIDSTV_ADDR", ":8097"), "HTTP listen address")
	fs.StringVar(&cfg.PublicURL, "public-url", envOr("KIDSTV_PUBLIC_URL", ""), "Public LAN base URL for QR codes (e.g. http://<lan-ip>:8097)")
	fs.StringVar(&cfg.JellyfinURL, "jellyfin-url", envOr("KIDSTV_JELLYFIN_URL", ""), "Jellyfin server base URL")
	fs.StringVar(&cfg.JellyfinUser, "jellyfin-user", envOr("KIDSTV_JELLYFIN_USER", ""), "Jellyfin username")
	fs.StringVar(&cfg.JellyfinPassword, "jellyfin-password", envOr("KIDSTV_JELLYFIN_PASSWORD", ""), "Jellyfin password")
	fs.StringVar(&cfg.JellyfinToken, "jellyfin-token", envOr("KIDSTV_JELLYFIN_TOKEN", ""), "Optional pre-authenticated Jellyfin token")
	fs.StringVar(&cfg.JellyfinUserID, "jellyfin-user-id", envOr("KIDSTV_JELLYFIN_USER_ID", ""), "Optional Jellyfin user ID")
	fs.StringVar(&cfg.MediaRoot, "media-root", envOr("KIDSTV_MEDIA_ROOT", ""), "Local root directory containing course videos and .lesson sidecars")
	fs.StringVar(&cfg.JellyfinMediaPrefix, "jellyfin-media-prefix", envOr("KIDSTV_JELLYFIN_MEDIA_PREFIX", ""), "Path prefix reported by Jellyfin that maps to media-root")
	fs.StringVar(&cfg.DemoDir, "demo-dir", envOr("KIDSTV_DEMO_DIR", "../examples/demo-lesson"), "Directory containing the built-in open-source demo lesson")
	fs.StringVar(&cfg.DataDir, "data-dir", envOr("KIDSTV_DATA_DIR", "./data"), "Directory for local progress/stars persistence")
	fs.StringVar(&cfg.DefaultRoom, "default-room", envOr("KIDSTV_DEFAULT_ROOM", "1001"), "Default fixed family room code (4 digits)")
	fs.StringVar(&cfg.AgentToken, "agent-token", envOr("KIDSTV_AGENT_TOKEN", ""), "Bearer token enabling /api/v1/agent/* (fail-closed when empty)")
	fs.IntVar(&cfg.AgentLeaseSec, "agent-lease-sec", envIntOr("KIDSTV_AGENT_LEASE_SEC", 15), "AI guided mode heartbeat lease duration in seconds")
	fs.IntVar(&cfg.ClipTTLHours, "clip-ttl-hours", envIntOr("KIDSTV_CLIP_TTL_HOURS", 168), "Local recorded speech clip retention TTL in hours (default 7 days)")
	_ = fs.Parse(args)

	cfg.JellyfinURL = strings.TrimRight(strings.TrimSpace(cfg.JellyfinURL), "/")
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	cfg.MediaRoot = strings.TrimRight(strings.TrimSpace(cfg.MediaRoot), "/")
	cfg.JellyfinMediaPrefix = strings.TrimRight(strings.TrimSpace(cfg.JellyfinMediaPrefix), "/")
	cfg.AgentToken = strings.TrimSpace(cfg.AgentToken)
	if cfg.AgentLeaseSec <= 0 {
		cfg.AgentLeaseSec = 15
	}
	if cfg.ClipTTLHours <= 0 {
		cfg.ClipTTLHours = 168
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = detectPublicURL(cfg.Addr)
	}
	return cfg
}

// HasJellyfin reports whether Jellyfin integration is configured.
func (c Config) HasJellyfin() bool {
	return c.JellyfinURL != "" && (c.JellyfinUser != "" || (c.JellyfinToken != "" && c.JellyfinUserID != ""))
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return fallback
}

func detectPublicURL(addr string) string {
	port := "8097"
	if idx := strings.LastIndex(addr, ":"); idx >= 0 && idx+1 < len(addr) {
		port = addr[idx+1:]
	}
	ip := firstPrivateIPv4()
	if ip == "" {
		ip = "127.0.0.1"
	}
	return "http://" + ip + ":" + port
}

func firstPrivateIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() {
				continue
			}
			return v4.String()
		}
	}
	return ""
}
