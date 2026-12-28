package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

const gameIP = "194.33.48.233"

func forward(client net.Conn, address, expectedIP string) {
	defer func() { _ = client.Close() }()
	upstream, err := net.DialTimeout("tcp4", address, 6*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Login server unavailable")
		return
	}
	defer func() { _ = upstream.Close() }()
	if upstream.RemoteAddr().(*net.TCPAddr).IP.String() != expectedIP {
		fmt.Fprintln(os.Stderr, "Unexpected server IP")
		return
	}
	fmt.Fprintln(os.Stderr, time.Now().Format(time.RFC3339), "login connection established")
	deadline := time.Now().Add(5 * time.Minute)
	_ = client.SetDeadline(deadline)
	_ = upstream.SetDeadline(deadline)
	done := make(chan struct{}, 2)
	pipe := func(to, from net.Conn) {
		_, _ = io.Copy(to, from)
		_ = to.(*net.TCPConn).CloseWrite()
		done <- struct{}{}
	}
	go pipe(client, upstream)
	go pipe(upstream, client)
	<-done
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	fmt.Fprintln(os.Stderr, time.Now().Format(time.RFC3339), "login connection closed")
}
func serve(l net.Listener) {
	slots := make(chan struct{}, 8)
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); forward(c, gameIP+":2106", gameIP) }()
		default:
			_ = c.Close()
		}
	}
}
