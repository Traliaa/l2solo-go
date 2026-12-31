package bootstrap

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
)

var ErrUnavailable = errors.New("сервер обновлений недоступен")

func transferError(err error) error {
	var op *net.OpError
	if os.IsTimeout(err) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) ||
		(errors.As(err, &op) && (op.Op == "dial" || op.Op == "read" || op.Op == "write")) {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return err
}
