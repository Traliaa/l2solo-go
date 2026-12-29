package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func loginCommands() *cobra.Command {
	root := &cobra.Command{Use: "login", Short: "Local player account and server directory tools"}
	root.AddCommand(
		&cobra.Command{Use: "create USER", Short: "Create a player account; read the password from stdin", Args: cobra.ExactArgs(1), RunE: execute},
		&cobra.Command{Use: "check USER", Short: "Sign in and print the server list; replaces any existing session", Args: cobra.ExactArgs(1), RunE: execute},
		&cobra.Command{Use: "add-server ID NAME IPV4:PORT", Short: "Add an offline server", Args: cobra.ExactArgs(3), RunE: execute})
	return root
}

func readPassword(in io.Reader) ([]byte, error) {
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(os.Stderr, "Player password: ")
		password, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(os.Stderr)
		return password, err
	}
	buf, err := bufio.NewReader(io.LimitReader(in, 75)).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return bytes.TrimSuffix(bytes.TrimSuffix(buf, []byte("\n")), []byte("\r")), nil
}

func runLogin(cmd *cobra.Command, args []string, db *sql.DB) error {
	if cmd.Name() == "add-server" {
		id, err := strconv.ParseInt(args[0], 10, 32)
		if err != nil {
			return errServer
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
		defer cancel()
		return addServer(ctx, storage.New(db), int32(id), args[1], args[2], "cli", "interlude")
	}
	password, err := readPassword(cmd.InOrStdin())
	if err != nil {
		return err
	}
	defer clear(password)
	ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Second)
	defer cancel()
	service, err := login.New(db)
	if err != nil {
		return err
	}
	if cmd.Name() == "create" {
		return service.Register(ctx, args[0], password)
	}
	session, err := service.Authenticate(ctx, args[0], password)
	if err != nil {
		return err
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(session.Servers)
}

var errServer = errors.New("invalid server ID, name or address")

func addServer(ctx context.Context, q *storage.Queries, id int32, name, endpoint, actor, chronicle string) error {
	if chronicle == "" {
		chronicle = "interlude"
	}
	if chronicle != "interlude" && chronicle != "hf5" || id > 255 {
		return errServer
	}
	name = strings.TrimSpace(name)
	addr, err := netip.ParseAddrPort(endpoint)
	if id < 1 || name == "" || strings.ContainsAny(name, "\x00\r\n") || len([]rune(name)) > 64 || err != nil || !addr.Addr().Is4() || (!addr.Addr().IsGlobalUnicast() && !addr.Addr().IsLoopback()) || !worldPort(chronicle, addr.Port()) {
		return errServer
	}
	return q.AddServer(ctx, storage.AddServerParams{ID: id, Name: name, Ip: addr.Addr().String(), Port: int32(addr.Port()), Actor: actor, Chronicle: chronicle})
}

func worldPort(chronicle string, port uint16) bool {
	return chronicle == "interlude" && port >= 7777 && port <= 7781 ||
		chronicle == "hf5" && port >= 7782 && port <= 7786
}
