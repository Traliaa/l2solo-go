package main

import (
	"io"
	"net"
	"testing"
	"time"
)

// Verify both directions using local sockets only.
func TestRelay(t *testing.T) {
	for _, tc := range []struct {
		name, ip string
		ok       bool
	}{{"verified", "127.0.0.1", true}, {"wrong IP", "192.0.2.1", false}} {
		t.Run(tc.name, func(t *testing.T) {
			server, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = server.Close() }()
			front, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = front.Close() }()
			client, err := net.Dial("tcp4", front.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			limit := time.Now().Add(4 * time.Second)
			_ = client.SetDeadline(limit)
			accepted, err := front.Accept()
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() { forward(accepted, server.Addr().String(), tc.ip); close(done) }()
			_ = server.(*net.TCPListener).SetDeadline(limit)
			peer, err := server.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = peer.Close() }()
			_ = peer.SetDeadline(limit)
			if tc.ok {
				for _, pair := range [][2]net.Conn{{peer, client}, {client, peer}} {
					if _, err := pair[0].Write([]byte("abcd")); err != nil {
						t.Fatal(err)
					}
					b := make([]byte, 4)
					if _, err := io.ReadFull(pair[1], b); err != nil || string(b) != "abcd" {
						t.Fatalf("transfer: %v", err)
					}
				}
				_ = peer.(*net.TCPConn).CloseWrite()
				_ = client.(*net.TCPConn).CloseWrite()
			}
			if n, err := client.Read(make([]byte, 1)); n != 0 || err != io.EOF {
				t.Fatalf("close: %d %v", n, err)
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("relay still running")
			}
		})
	}
}
