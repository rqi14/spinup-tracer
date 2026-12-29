//go:build !linux

package main

import (
	"errors"
	"os"
	"os/exec"
)

var errLinux = errors.New("needs Linux")

func startWorker() (*exec.Cmd, *os.File, error) { return nil, nil, errLinux }
func helperConn() *os.File                      { return nil }
func ownMounts() error                          { return errLinux }
func hideDisks() error                          { return errLinux }
func dropRoot() error                           { return errLinux }
