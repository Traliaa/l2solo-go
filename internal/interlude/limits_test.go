package interlude

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

func TestConnectionLimit(t *testing.T) {
	if n, err := connectionLimit("L2SOLO_TEST_UNSET_LIMIT"); n != 100 || err != nil {
		t.Fatal(n, err)
	}
	for _, v := range []string{"", "0", "-1", "bad", "10001", "9999999999999999999999999999"} {
		t.Setenv("GAME_MAX_CONNECTIONS", v)
		if _, err := connectionLimit("GAME_MAX_CONNECTIONS"); err == nil {
			t.Fatalf("accepted %q", v)
		}
	}
	for _, n := range []int{1, 100, 2000, 10000} {
		t.Setenv("GAME_MAX_CONNECTIONS", strconv.Itoa(n))
		if got, err := connectionLimit("GAME_MAX_CONNECTIONS"); got != n || err != nil {
			t.Fatal(got, err)
		}
	}
}

func TestConnectionSlots(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- accept(ctx, ln, "game", 1, func(_ context.Context, c net.Conn, _ *connectionTrace) error {
			if _, e := c.Write([]byte{1}); e != nil {
				return e
			}
			_, e := io.Copy(io.Discard, c)
			return e
		})
	}()
	dial := func() (net.Conn, error) {
		c, e := net.DialTimeout("tcp4", ln.Addr().String(), time.Second)
		if e != nil {
			t.Fatal(e)
		}
		if e = c.SetReadDeadline(time.Now().Add(time.Second)); e != nil {
			t.Fatal(e)
		}
		_, e = io.ReadFull(c, make([]byte, 1))
		return c, e
	}
	first, err := dial()
	if err != nil {
		t.Fatal(err)
	}
	second, err := dial()
	_ = second.Close()
	if err != io.EOF {
		t.Fatalf("expected refusal, got %v", err)
	}
	_ = first.Close()
	for i := 0; ; i++ {
		c, e := dial()
		if e == nil {
			defer func() { _ = c.Close() }()
			break
		}
		_ = c.Close()
		if i >= 10 || e != io.EOF {
			t.Fatalf("slot not released: %v", e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown stalled")
	}
}

func TestInvalidConnectionLimitClosesBothListeners(t *testing.T) {
	for _, key := range []string{"LOGIN_MAX_CONNECTIONS", "GAME_MAX_CONNECTIONS"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("LOGIN_MAX_CONNECTIONS", "1")
			t.Setenv("GAME_MAX_CONNECTIONS", "2000")
			t.Setenv(key, "0")
			listen := func() net.Listener {
				ln, err := net.Listen("tcp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = ln.Close() })
				return ln
			}
			login, game := listen(), listen()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if err := Run(ctx, login, nil, &Game{ln: game}); err == nil || err.Error() != key+" must be an integer from 1 to 10000" {
				t.Fatal(err)
			}
			for _, ln := range []net.Listener{login, game} {
				if err := ln.Close(); err == nil {
					t.Fatal("listener still open after invalid configuration")
				}
			}
		})
	}
}
