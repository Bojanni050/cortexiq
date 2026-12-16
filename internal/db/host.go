package db

import (
	"errors"
	"fmt"
	"net"
	"net/url"
)

// ForHost returns dsn pointed at another Postgres server: same credentials,
// database and options. host is "host" or "host:port"; without a port the one
// from dsn is kept. An empty host returns dsn as it is.
//
// The errors do not quote dsn, which holds the password.
func ForHost(dsn, host string) (string, error) {
	if host == "" {
		return dsn, nil
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", errors.New("a memoryspace on another host needs a postgres:// DSN")
	}
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		// No port given.
		name, port = host, u.Port()
	}
	target, err := url.Parse("//" + host)
	if err != nil || name == "" || target.Host != host || target.User != nil {
		return "", fmt.Errorf("invalid host %q: use host or host:port", host)
	}
	if port == "" {
		u.Host = host
	} else {
		u.Host = net.JoinHostPort(name, port)
	}
	// host and port in the query string would win over the ones in the URL.
	q := u.Query()
	if q.Has("host") || q.Has("port") {
		q.Del("host")
		q.Del("port")
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}
