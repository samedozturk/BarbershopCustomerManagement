package vision

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

type Config struct {
	SocketPath string
}

var invalidAddress = errors.New("invalid camera address")

func LoadConfig() (Config, error) {
	path := os.Getenv("VISION_SOCKET_PATH")
	if path == "" {
		root, err := os.Getwd()
		if err != nil {
			return Config{}, err
		}
		if filepath.Base(root) == "backend" {
			root = filepath.Dir(root)
		}
		path = filepath.Join(root, "vision", ".local", "api.sock")
	}
	return Config{SocketPath: path}, nil
}

func streamURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.ContainsAny(raw, "?#%\\") || strings.ContainsFunc(raw, func(r rune) bool { return r > unicode.MaxASCII || unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return "", invalidAddress
	}
	explicit := strings.Contains(raw, "://")
	if !explicit {
		raw = "http://" + raw
	}
	target, err := url.Parse(raw)
	if err != nil || target.User != nil || (target.Scheme != "http" && target.Scheme != "rtsp") || strings.HasSuffix(target.Host, ":") {
		return "", invalidAddress
	}
	ip, err := netip.ParseAddr(target.Hostname())
	if err != nil || !ip.Is4() || !ip.IsPrivate() {
		return "", invalidAddress
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			local, err := netip.ParsePrefix(addr.String())
			if err != nil {
				continue
			}
			if local.Addr().Unmap() == ip {
				return "", invalidAddress
			}
			if local.Contains(ip) && local.Bits() < 31 && (ip == local.Masked().Addr() || !local.Contains(ip.Next())) {
				return "", invalidAddress
			}
		}
	} else {
		return "", err
	}
	port := 8080
	if target.Scheme == "rtsp" {
		if target.Path == "" || target.Path == "/" {
			return "", invalidAddress
		}
		port = 554
	} else if explicit {
		port = 80
	}
	if target.Port() != "" {
		port, err = strconv.Atoi(target.Port())
	}
	if err != nil || port < 1 || port > 65535 || strings.HasPrefix(target.Path, "//") {
		return "", invalidAddress
	}
	for _, component := range strings.Split(target.Path, "/") {
		if component == "." || component == ".." {
			return "", invalidAddress
		}
	}
	if target.Path == "" {
		target.Path = "/video"
	}
	target.Host = net.JoinHostPort(ip.String(), strconv.Itoa(port))
	return target.String(), nil
}
