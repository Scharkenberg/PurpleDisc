//go:build !linux

package deezer

import (
	"net"
	"syscall"
)

// lowWaterSocket is nil: the low-water mark is used on Linux and Android only.
func lowWaterSocket(net.Conn) syscall.RawConn { return nil }

func setLowWater(syscall.RawConn, int) int { return 0 }
