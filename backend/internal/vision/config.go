package vision

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"
)

type Config struct {
	BusinessID int64
	SocketPath string
	Subnet     netip.Prefix
	Ports      map[int]bool
}

var invalidAddress = errors.New("invalid camera address")
var privateNetworks = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

func LoadConfig() (Config, error) {
	if os.Getenv("VISION_ENABLED") == "" || os.Getenv("VISION_ENABLED") == "false" {
		return Config{}, nil
	}
	id, err := strconv.ParseInt(os.Getenv("VISION_BUSINESS_ID"), 10, 64)
	subnet, subnetErr := netip.ParsePrefix(os.Getenv("VISION_CAMERA_CIDR"))
	config := Config{BusinessID: id, SocketPath: os.Getenv("VISION_SOCKET_PATH"), Subnet: subnet, Ports: map[int]bool{}}
	if os.Getenv("VISION_ENABLED") != "true" || err != nil || id <= 0 ||
		subnetErr != nil || !privateSubnet(subnet) || config.SocketPath == "" {
		return Config{}, errors.New("invalid vision configuration")
	}
	for _, raw := range strings.Split(os.Getenv("VISION_CAMERA_PORTS"), ",") {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, errors.New("invalid vision camera ports")
		}
		config.Ports[port] = true
	}
	return config, nil
}

func privateSubnet(subnet netip.Prefix) bool {
	for _, private := range privateNetworks {
		if subnet.Bits() >= private.Bits() && private.Contains(subnet.Masked().Addr()) {
			return true
		}
	}
	return false
}

func (c Config) streamURL(raw string) (string, error) {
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
	if err != nil || !ip.Is4() || !c.Subnet.Contains(ip) || ip == c.Subnet.Masked().Addr() {
		return "", invalidAddress
	}
	host := ip.As4()
	broadcast := true
	for bit := c.Subnet.Bits(); bit < 32; bit++ {
		broadcast = broadcast && host[bit/8]&(0x80>>uint(bit%8)) != 0
	}
	if broadcast {
		return "", invalidAddress
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			local, err := netip.ParsePrefix(addr.String())
			if err == nil && local.Addr().Unmap() == ip {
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
	if err != nil || !c.Ports[port] || strings.HasPrefix(target.Path, "//") {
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
