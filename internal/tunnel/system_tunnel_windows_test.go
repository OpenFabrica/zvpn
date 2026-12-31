package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

const connectedMarker = "system tunnel connected"

func requireSystemTunnel(t *testing.T) {
	t.Helper()
	if os.Getenv("ZVPN_TEST_SYSTEM_TUNNEL") != "1" {
		t.Skip("opt in to a temporary network adapter")
	}
}

func routeTable(t *testing.T) []string {
	t.Helper()
	table, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		t.Fatal(err)
	}
	var routes []string
	for _, row := range table {
		routes = append(routes, fmt.Sprint(row.InterfaceLUID, row.DestinationPrefix.Prefix(), row.NextHop.Addr(), row.Metric))
	}
	slices.Sort(routes)
	return routes
}

func startSystemTunnel(ctx context.Context, t *testing.T, stats *Stats) (Status, <-chan error) {
	t.Helper()
	listener, pin := gateway(t, "127.0.0.1:0")
	go serveOne(ctx, listener, false)
	ready, done := make(chan Status, 1), make(chan error, 1)
	request := Request{Gateway: listener.Addr().String(), Settings: Settings{Username: "demo", Pin: pin}, Password: []byte("sample-only")}
	go func() {
		done <- Run(ctx, request, &fakeVault{}, stats, func(status Status) {
			switch status.Stage {
			case Challenge:
				go func() { status.OTP <- []byte("123456") }()
			case Connected:
				ready <- status
			}
		})
	}()
	select {
	case status := <-ready:
		return status, done
	case err := <-done:
		t.Fatal("connect failed: ", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return Status{}, nil
}

func isHelperRunning(t *testing.T) bool {
	t.Helper()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if windows.UTF16ToString(entry.ExeFile[:]) == "zvpn-net.exe" {
			return true
		}
	}
	return false
}

func waitForCleanup(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if _, err := net.InterfaceByName("ZVPN"); err != nil && !isHelperRunning(t) {
			return
		}
	}
	t.Fatal("helper or network adapter is still present")
}

func TestSystemTunnel(t *testing.T) {
	requireSystemTunnel(t)
	before := routeTable(t)
	for round := range 2 {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
		defer cancel()
		stats := &Stats{}
		started := time.Now()
		status, done := startSystemTunnel(ctx, t, stats)
		t.Logf("round %d connected in %v", round, time.Since(started))
		if status.Endpoint != "ZVPN" || status.Address != "10.253.247.221" {
			t.Fatal(status)
		}
		connected := routeTable(t)
		for _, route := range before {
			if !slices.Contains(connected, route) {
				t.Fatal("existing route changed: ", route)
			}
		}
		conn, err := net.DialTimeout("tcp4", "10.253.247.222:2222", 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if local := conn.LocalAddr().(*net.TCPAddr).IP.String(); local != "10.253.247.221" {
			t.Fatal("wrong source address ", local)
		}
		conn.SetDeadline(time.Now().Add(20 * time.Second))
		for _, size := range []int{1, 1400, 1 << 20} {
			payload := make([]byte, size)
			rand.Read(payload)
			go conn.Write(payload)
			echoed := make([]byte, size)
			if _, err = io.ReadFull(conn, echoed); err != nil || !bytes.Equal(echoed, payload) {
				t.Fatal("echo mismatch ", size, err)
			}
		}
		conn.Close()
		if stats.Up.Load() < 1<<20 || stats.Down.Load() < 1<<20 {
			t.Fatal("missing traffic ", stats.Up.Load(), stats.Down.Load())
		}
		cancel()
		select {
		case err = <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("disconnect hung")
		}
		waitForCleanup(t)
		if after := routeTable(t); !slices.Equal(before, after) {
			t.Fatalf("routes changed\nbefore %v\nafter %v", before, after)
		}
	}
}

func TestSystemTunnelChild(t *testing.T) {
	if os.Getenv("ZVPN_TEST_TUNNEL_CHILD") != "1" {
		t.Skip("started by TestSystemTunnelAfterCrash")
	}
	startSystemTunnel(t.Context(), t, &Stats{})
	fmt.Println(connectedMarker)
	time.Sleep(time.Minute)
}

func TestSystemTunnelAfterCrash(t *testing.T) {
	requireSystemTunnel(t)
	before := routeTable(t)
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSystemTunnelChild$", "-test.v")
	child.Env = append(os.Environ(), "ZVPN_TEST_TUNNEL_CHILD=1")
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(output)
	isConnected := false
	for !isConnected && lines.Scan() {
		isConnected = strings.Contains(lines.Text(), connectedMarker)
	}
	child.Process.Kill()
	child.Wait()
	if !isConnected {
		t.Fatal("child did not connect")
	}
	waitForCleanup(t)
	if after := routeTable(t); !slices.Equal(before, after) {
		t.Fatalf("routes changed\nbefore %v\nafter %v", before, after)
	}
}

func TestSystemTunnelCanceledDuringSetup(t *testing.T) {
	requireSystemTunnel(t)
	before := routeTable(t)
	for _, delay := range []time.Duration{0, 50 * time.Millisecond, 150 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond} {
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
		listener, pin := gateway(t, "127.0.0.1:0")
		go serveOne(ctx, listener, false)
		request := Request{Gateway: listener.Addr().String(), Settings: Settings{Username: "demo", Pin: pin}, Password: []byte("sample-only")}
		isConnected := false
		started := time.Now()
		err := Run(ctx, request, &fakeVault{}, &Stats{}, func(status Status) {
			switch status.Stage {
			case Challenge:
				go func() { status.OTP <- []byte("123456") }()
			case Configuring:
				time.AfterFunc(delay, cancel)
			case Connected:
				isConnected = true
			}
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatal(delay, err)
		}
		waitForCleanup(t)
		t.Logf("canceled after %v, connected %v, clean in %v", delay, isConnected, time.Since(started))
		if after := routeTable(t); !slices.Equal(before, after) {
			t.Fatalf("routes changed\nbefore %v\nafter %v", before, after)
		}
	}
}
