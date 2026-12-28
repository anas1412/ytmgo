//go:build !linux

package player

import "syscall"

func procAttr() *syscall.SysProcAttr { return nil }
