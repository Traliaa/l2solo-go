//go:build !unix

package main

import "os"

// On Windows use the service account's private profile, never a shared temp directory.
func privateDir(info os.FileInfo) bool { return info.IsDir() }
