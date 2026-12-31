package network

import (
	"errors"
	"net"

	"golang.org/x/sys/windows"
)

const PipePrefix = `\\.\pipe\zvpn-`

func PipePeer(conn net.Conn, queryProcessID func(windows.Handle, *uint32) error) (processID uint32, err error) {
	pipe, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return 0, errors.New("not a named pipe")
	}
	err = queryProcessID(windows.Handle(pipe.Fd()), &processID)
	return processID, err
}
