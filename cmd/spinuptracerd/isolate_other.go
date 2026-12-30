//go:build !linux

package main

import (
	"errors"
	"net"
	"os"
	"os/exec"
)

var errLinux = errors.New("needs Linux")

func startWorker(*os.File) (*exec.Cmd, *os.File, error) { return nil, nil, errLinux }
func helperConn() *os.File                              { return nil }
func apiListener() (net.Listener, error)                { return nil, errLinux }
func ownMounts() error                                  { return errLinux }
func hideDisks() error                                  { return errLinux }
func dropRoot() error                                   { return errLinux }
