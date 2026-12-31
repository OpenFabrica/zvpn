package network

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

const (
	approvalTimeout   = 2 * time.Minute
	setupTimeout      = 35 * time.Second
	helperExitTimeout = 5 * time.Second
)

type Device struct {
	packetFilter
	Name   string
	conn   net.Conn
	reader *bufio.Reader
	helper windows.Handle
}

func helperPath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(executable), "zvpn-net.exe")
	_, err = os.Stat(path)
	return path, err
}

func HasHelper() bool {
	_, err := helperPath()
	return err == nil
}

func listenForHelper() (net.Listener, string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, "", err
	}
	name := `\\.\pipe\zvpn-` + rand.Text()
	listener, err := winio.ListenPipe(name, &winio.PipeConfig{
		SecurityDescriptor: fmt.Sprintf("D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;%s)", user.User.Sid),
		InputBufferSize:    1 << 18,
		OutputBufferSize:   1 << 18,
	})
	return listener, name, err
}

func launchHelper(ctx context.Context, path, pipeName string) (windows.Handle, error) {
	type launch struct {
		helper windows.Handle
		err    error
	}
	launched := make(chan launch, 1)
	go func() {
		helper, err := startElevated(path, fmt.Sprintf("%s %d", pipeName, os.Getpid()))
		launched <- launch{helper, err}
	}()
	select {
	case result := <-launched:
		return result.helper, result.err
	case <-ctx.Done():
		go func() {
			if result := <-launched; result.err == nil {
				windows.CloseHandle(result.helper)
			}
		}()
		return 0, ctx.Err()
	}
}

func Open(ctx context.Context, plan Plan) (*Device, error) {
	path, err := helperPath()
	if err != nil {
		return nil, errors.New("缺少网络组件，请重新安装 ZVPN")
	}
	listener, pipeName, err := listenForHelper()
	if err != nil {
		return nil, err
	}
	defer listener.Close()
	approval, cancelApproval := context.WithTimeout(ctx, approvalTimeout)
	defer cancelApproval()
	helper, err := launchHelper(approval, path, pipeName)
	if err != nil {
		return nil, err
	}
	setup, cancelSetup := context.WithTimeout(ctx, setupTimeout)
	defer cancelSetup()
	stopListening := context.AfterFunc(setup, func() { listener.Close() })
	defer stopListening()
	conn, err := listener.Accept()
	if err != nil {
		windows.CloseHandle(helper)
		return nil, errors.New("网络组件没有响应，请重试或改用本地代理")
	}
	device := &Device{packetFilter: packetFilter{plan.VIP, plan.Routes}, conn: conn, reader: bufio.NewReaderSize(conn, 1<<16), helper: helper}
	stopSetup := context.AfterFunc(setup, func() { conn.Close() })
	device.Name, err = device.configure(plan)
	if !stopSetup() && err == nil {
		err = setup.Err()
	}
	if err != nil {
		device.Close()
		return nil, err
	}
	return device, nil
}

func (d *Device) configure(plan Plan) (interfaceName string, err error) {
	expected, err := windows.GetProcessId(d.helper)
	if err != nil {
		return "", err
	}
	if client, err := PipePeer(d.conn, windows.GetNamedPipeClientProcessId); err != nil || client != expected {
		return "", errors.New("网络组件身份验证失败")
	}
	request, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	if err = WriteFrame(d.conn, request); err != nil {
		return "", err
	}
	reply, err := ReadFrame(d.reader)
	if err != nil {
		return "", errors.New("无法创建隧道，请重试或改用本地代理")
	}
	var result SetupResult
	if err = json.Unmarshal(reply, &result); err != nil {
		return "", err
	}
	if result.Problem != "" {
		return "", errors.New(result.Problem)
	}
	return result.InterfaceName, nil
}

func (d *Device) Close() {
	d.conn.Close()
	windows.WaitForSingleObject(d.helper, uint32(helperExitTimeout.Milliseconds()))
	windows.CloseHandle(d.helper)
}

func (d *Device) Receive(ctx context.Context) ([]byte, error) {
	stop := context.AfterFunc(ctx, func() { d.conn.Close() })
	defer stop()
	for {
		packet, err := ReadFrame(d.reader)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		if d.acceptsOutbound(packet) {
			return packet, nil
		}
	}
}

func (d *Device) Inject(packet []byte) error {
	isAccepted, err := d.acceptsInbound(packet)
	if err != nil || !isAccepted {
		return err
	}
	return WriteFrame(d.conn, packet)
}
