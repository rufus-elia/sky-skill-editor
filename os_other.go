//go:build !windows

package main

import "fmt"

func steamRoots() []string    { return nil }
func isLocked(err error) bool { return false }
func alert(msg string)        { fmt.Println(msg) }
