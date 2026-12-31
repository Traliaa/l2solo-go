//go:build !unix

package main

func fenceWipeWorker(int32, int, string, string, bool) (func(), func() bool, error) {
	return nil, nil, errUnsafeWipe
}
