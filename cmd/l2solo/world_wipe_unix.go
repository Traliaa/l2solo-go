//go:build unix

package main

import "syscall"

// Never listen or accept connections. Keep the port unavailable to any
// worker during the whole transaction, including recovery and commit.
func fenceWipeWorker(id int32, port int, database, role string, recovery bool) (func(), func() bool, error) {
	if id < 1 || id > 255 || port < 7777 || port > 7781 {
		return nil, nil, errUnsafeWipe
	}
	check := wipeProbe(id, database, role, recovery)
	if !check() {
		return nil, nil, errUnsafeWipe
	}
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, err
	}
	syscall.CloseOnExec(fd)
	release := func() { _ = syscall.Close(fd) }
	if err = syscall.Bind(fd, &syscall.SockaddrInet4{Port: port}); err != nil {
		release()
		return nil, nil, errUnsafeWipe
	}
	return release, check, nil
}
