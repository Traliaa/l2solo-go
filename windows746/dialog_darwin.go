package main

import "fmt"

func ask(s string) bool               { return false }
func showError(s string)              { fmt.Println(s) }
func needsElevation(error) bool       { return false }
func shellStart(string, string) error { return fmt.Errorf("Windows only") }
