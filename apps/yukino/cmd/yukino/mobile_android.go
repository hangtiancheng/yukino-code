package main

import (
	"context"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
)

func init() {
	if os.Getenv("YUKINO_MOBILE") != "1" {
		return
	}
	// Android provides DNS via LinkProperties, not /etc/resolv.conf.
	servers := strings.Fields(os.Getenv("YUKINO_DNS"))
	if len(servers) > 0 {
		var next atomic.Uint32
		net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			server := servers[int(next.Add(1)-1)%len(servers)]
			return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(server, "53"))
		}}
	}
	// The app owns the writing end, including when Android kills its process.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()
}
