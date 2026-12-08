package config

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"time"
)

const DefaultListen = "127.0.0.1:8090"
const DefaultController = "http://" + DefaultListen

type Controller struct {
	Listen          string
	ShutdownTimeout time.Duration
}

func Default() Controller {
	return Controller{Listen: DefaultListen, ShutdownTimeout: 5 * time.Second}
}

func LoopbackAddress(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return errors.New("address must be a literal loopback IP and port")
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" {
		return errors.New("non-loopback and hostname binds are disabled until transport authentication exists")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return errors.New("port must be within 1-65535")
	}
	return nil
}

func (c Controller) Validate() error {
	if err := LoopbackAddress(c.Listen); err != nil {
		return err
	}
	if c.ShutdownTimeout <= 0 || c.ShutdownTimeout > 30*time.Second {
		return errors.New("shutdown timeout must be within (0, 30s]")
	}
	return nil
}

func ControllerURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("invalid controller URL")
	}
	if u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") ||
		LoopbackAddress(u.Host) != nil {
		return nil, errors.New("controller URL must be http://literal-loopback:port without credentials, path, query or fragment")
	}
	return u, nil
}
