package config

import (
	"flag"
	"net"
	"os"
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
	_ = fs.Parse(args)

	cfg.JellyfinURL = strings.TrimRight(strings.TrimSpace(cfg.JellyfinURL), "/")
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	cfg.MediaRoot = strings.TrimRight(strings.TrimSpace(cfg.MediaRoot), "/")
	cfg.JellyfinMediaPrefix = strings.TrimRight(strings.TrimSpace(cfg.JellyfinMediaPrefix), "/")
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
