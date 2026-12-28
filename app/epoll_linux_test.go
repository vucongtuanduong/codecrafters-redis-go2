//go:build linux

package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codecrafters-io/redis-starter-go/internal/config"
)

const testTimeout = 3 * time.Second

func startTestEventLoop(t *testing.T, maxConns int) (*eventLoop, int) {
	t.Helper()
	el, port, err := newEventLoopOnAddr("127.0.0.1", 0, 128, maxConns)
	if err != nil {
		t.Fatalf("newEventLoopOnAddr: %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- el.loop() }()
	t.Cleanup(func() {
		el.shutdown()
		select {
		case err := <-errCh:
			if err != nil {
				t.Errorf("event loop stopped with error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Errorf("event loop did not stop")
		}
	})
	return el, port
}

func dialTestClient(t *testing.T, port int) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return c
}

func encodeCommand(args ...string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	return b.Bytes()
}

func writeCommand(c net.Conn, args ...string) error {
	_, err := c.Write(encodeCommand(args...))
	return err
}

func readLineConn(c net.Conn) ([]byte, error) {
	var line []byte
	buf := make([]byte, 1)
	for {
		n, err := c.Read(buf)
		if n > 0 {
			line = append(line, buf[0])
			if len(line) >= 2 && line[len(line)-2] == '\r' && line[len(line)-1] == '\n' {
				return line, nil
			}
			continue
		}
		if err != nil {
			return line, err
		}
		if n == 0 {
			return line, io.ErrUnexpectedEOF
		}
	}
}

func readFullConn(c net.Conn, buf []byte) error {
	for len(buf) > 0 {
		n, err := c.Read(buf)
		if n > 0 {
			buf = buf[n:]
			continue
		}
		if err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	return nil
}

func readReply(c net.Conn) ([]byte, error) {
	_ = c.SetReadDeadline(time.Now().Add(testTimeout))
	line, err := readLineConn(c)
	if err != nil {
		return nil, err
	}
	switch line[0] {
	case '+', '-', ':':
		return line, nil
	case '$':
		n, err := strconv.Atoi(string(line[1 : len(line)-2]))
		if err != nil {
			return nil, fmt.Errorf("bad bulk length %q: %w", line, err)
		}
		if n == -1 {
			return line, nil
		}
		buf := make([]byte, n+2)
		if err := readFullConn(c, buf); err != nil {
			return nil, err
		}
		return append(line, buf...), nil
	case '*':
		n, err := strconv.Atoi(string(line[1 : len(line)-2]))
		if err != nil {
			return nil, fmt.Errorf("bad array length %q: %w", line, err)
		}
		if n == -1 {
			return line, nil
		}
		var out bytes.Buffer
		out.Write(line)
		for i := 0; i < n; i++ {
			reply, err := readReply(c)
			if err != nil {
				return nil, err
			}
			out.Write(reply)
		}
		return out.Bytes(), nil
	default:
		return nil, fmt.Errorf("unexpected reply prefix %q", line)
	}
}

func expectNoData(t *testing.T, c net.Conn, d time.Duration) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 1)
	n, err := c.Read(buf)
	if n > 0 {
		t.Fatalf("expected no data, got %q", buf[:n])
	}
	if err == nil {
		t.Fatalf("expected timeout, got nil error")
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return
	}
	t.Fatalf("expected timeout, got %v", err)
}

func expectEOF(t *testing.T, c net.Conn) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(testTimeout))
	buf := make([]byte, 1)
	n, err := c.Read(buf)
	if n > 0 {
		t.Fatalf("expected EOF, got %q", buf[:n])
	}
	if err == nil {
		t.Fatalf("expected EOF, got nil error")
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatalf("timeout waiting for EOF")
	}
}

func clientWork(port, id int) error {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()

	payload := fmt.Sprintf("value-%d", id)
	if err := writeCommand(c, "PING"); err != nil {
		return err
	}
	got, err := readReply(c)
	if err != nil {
		return fmt.Errorf("ping: %w", err)
	}
	if string(got) != "+PONG\r\n" {
		return fmt.Errorf("ping = %q, want +PONG", got)
	}

	if err := writeCommand(c, "ECHO", payload); err != nil {
		return err
	}
	want := "$" + strconv.Itoa(len(payload)) + "\r\n" + payload + "\r\n"
	got, err = readReply(c)
	if err != nil {
		return fmt.Errorf("echo: %w", err)
	}
	if string(got) != want {
		return fmt.Errorf("echo = %q, want %q", got, want)
	}

	pipeline := append(encodeCommand("PING"), encodeCommand("ECHO", payload)...)
	if _, err := c.Write(pipeline); err != nil {
		return err
	}
	for _, want := range []string{
		"+PONG\r\n",
		"$" + strconv.Itoa(len(payload)) + "\r\n" + payload + "\r\n",
	} {
		got, err := readReply(c)
		if err != nil {
			return fmt.Errorf("pipeline: %w", err)
		}
		if string(got) != want {
			return fmt.Errorf("pipeline reply = %q, want %q", got, want)
		}
	}
	return nil
}

func TestEventLoopManyClients(t *testing.T) {
	_, port := startTestEventLoop(t, 128)

	const n = 40
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := clientWork(port, i); err != nil {
				errCh <- fmt.Errorf("client %d: %w", i, err)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("%v", err)
	}
}

func TestEventLoopIdleDoesNotBlock(t *testing.T) {
	_, port := startTestEventLoop(t, 128)

	idle := make([]net.Conn, 0, 10)
	for i := 0; i < 10; i++ {
		c := dialTestClient(t, port)
		if err := writeCommand(c, "PING"); err != nil {
			t.Fatalf("idle ping: %v", err)
		}
		if _, err := readReply(c); err != nil {
			t.Fatalf("idle ping reply: %v", err)
		}
		idle = append(idle, c)
	}
	defer func() {
		for _, c := range idle {
			_ = c.Close()
		}
	}()

	// Leave one connection with an incomplete command; it must not block others.
	if _, err := idle[0].Write([]byte("*1\r\n$4\r\nPI")); err != nil {
		t.Fatalf("partial idle write: %v", err)
	}

	for i := 0; i < 20; i++ {
		c := dialTestClient(t, port)
		if err := writeCommand(c, "PING"); err != nil {
			t.Fatalf("busy write %d: %v", i, err)
		}
		got, err := readReply(c)
		_ = c.Close()
		if err != nil {
			t.Fatalf("busy ping %d: %v", i, err)
		}
		if string(got) != "+PONG\r\n" {
			t.Fatalf("busy ping %d = %q, want +PONG", i, got)
		}
	}
}

func TestEventLoopPartialAndPipeline(t *testing.T) {
	_, port := startTestEventLoop(t, 128)
	c := dialTestClient(t, port)
	defer c.Close()

	if _, err := c.Write([]byte("*1\r\n$4\r\nPI")); err != nil {
		t.Fatalf("partial write: %v", err)
	}
	expectNoData(t, c, 200*time.Millisecond)
	if _, err := c.Write([]byte("NG\r\n")); err != nil {
		t.Fatalf("complete write: %v", err)
	}
	got, err := readReply(c)
	if err != nil {
		t.Fatalf("partial reply: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("partial reply = %q, want +PONG", got)
	}

	pipeline := append(encodeCommand("PING"), encodeCommand("ECHO", "pipeline")...)
	if _, err := c.Write(pipeline); err != nil {
		t.Fatalf("pipeline write: %v", err)
	}
	for _, want := range []string{"+PONG\r\n", "$8\r\npipeline\r\n"} {
		got, err := readReply(c)
		if err != nil {
			t.Fatalf("pipeline reply: %v", err)
		}
		if string(got) != want {
			t.Fatalf("pipeline reply = %q, want %q", got, want)
		}
	}

	// A complete command followed by a partial command in one write: reply to
	// the complete one, keep the partial, and reply once it completes.
	partial := append(encodeCommand("PING"), []byte("*2\r\n$4\r\nECHO\r\n$3\r\nhe")...)
	if _, err := c.Write(partial); err != nil {
		t.Fatalf("mixed pipeline write: %v", err)
	}
	got, err = readReply(c)
	if err != nil {
		t.Fatalf("mixed first reply: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("mixed first reply = %q, want +PONG", got)
	}
	expectNoData(t, c, 200*time.Millisecond)
	if _, err := c.Write([]byte("s\r\n")); err != nil {
		t.Fatalf("mixed completion write: %v", err)
	}
	got, err = readReply(c)
	if err != nil {
		t.Fatalf("mixed second reply: %v", err)
	}
	if string(got) != "$3\r\nhes\r\n" {
		t.Fatalf("mixed second reply = %q, want $3\\r\\nhes\\r\\n", got)
	}
}

func TestEventLoopLargeReplySlowReader(t *testing.T) {
	_, port := startTestEventLoop(t, 128)
	c := dialTestClient(t, port)
	defer c.Close()

	payload := strings.Repeat("z", 256*1024)
	if _, err := c.Write(encodeCommand("ECHO", payload)); err != nil {
		t.Fatalf("large write: %v", err)
	}

	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	line, err := readLineConn(c)
	if err != nil {
		t.Fatalf("large header: %v", err)
	}
	wantHeader := "$" + strconv.Itoa(len(payload)) + "\r\n"
	if string(line) != wantHeader {
		t.Fatalf("large header = %q, want %q", line, wantHeader)
	}

	remaining := len(payload) + 2 // payload plus CRLF
	got := make([]byte, 0, len(payload)+2)
	buf := make([]byte, 4096)
	for remaining > 0 {
		n := len(buf)
		if n > remaining {
			n = remaining
		}
		chunk := buf[:n]
		if _, err := io.ReadFull(c, chunk); err != nil {
			t.Fatalf("large payload: %v", err)
		}
		got = append(got, chunk...)
		remaining -= n
		time.Sleep(time.Millisecond)
	}
	if string(got) != payload+"\r\n" {
		t.Fatalf("large payload mismatch: got %d bytes, want %d", len(got), len(payload)+2)
	}
}

func TestEventLoopMalformedClosesClientOnly(t *testing.T) {
	_, port := startTestEventLoop(t, 128)

	c := dialTestClient(t, port)
	defer c.Close()
	if _, err := c.Write([]byte("garbage\r\n")); err != nil {
		t.Fatalf("malformed write: %v", err)
	}
	expectEOF(t, c)

	// Valid command before malformed in the same packet: reply to it, then close.
	c2 := dialTestClient(t, port)
	defer c2.Close()
	payload := append(encodeCommand("PING"), []byte("garbage\r\n")...)
	if _, err := c2.Write(payload); err != nil {
		t.Fatalf("mixed malformed write: %v", err)
	}
	got, err := readReply(c2)
	if err != nil {
		t.Fatalf("valid reply before malformed: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("valid reply = %q, want +PONG", got)
	}
	expectEOF(t, c2)

	// The server must still serve new connections.
	c3 := dialTestClient(t, port)
	defer c3.Close()
	if err := writeCommand(c3, "PING"); err != nil {
		t.Fatalf("post-malformed write: %v", err)
	}
	got, err = readReply(c3)
	if err != nil {
		t.Fatalf("post-malformed reply: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("post-malformed reply = %q, want +PONG", got)
	}
}

func TestEventLoopHalfCloseFlushes(t *testing.T) {
	_, port := startTestEventLoop(t, 128)
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	tcp, ok := c.(*net.TCPConn)
	if !ok {
		t.Fatalf("expected *net.TCPConn, got %T", c)
	}

	pipeline := append(encodeCommand("PING"), encodeCommand("ECHO", "half")...)
	if _, err := c.Write(pipeline); err != nil {
		t.Fatalf("half-close pipeline write: %v", err)
	}
	if err := tcp.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}

	got, err := readReply(c)
	if err != nil {
		t.Fatalf("first reply after half-close: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("first reply = %q, want +PONG", got)
	}
	got, err = readReply(c)
	if err != nil {
		t.Fatalf("second reply after half-close: %v", err)
	}
	if string(got) != "$4\r\nhalf\r\n" {
		t.Fatalf("second reply = %q, want $4\\r\\nhalf\\r\\n", got)
	}
	expectEOF(t, c)
}

func TestEventLoopRSTSurvives(t *testing.T) {
	_, port := startTestEventLoop(t, 128)
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	tcp, ok := c.(*net.TCPConn)
	if !ok {
		t.Fatalf("expected *net.TCPConn, got %T", c)
	}
	_ = tcp.SetLinger(0)
	if err := c.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	c2 := dialTestClient(t, port)
	defer c2.Close()
	if err := writeCommand(c2, "PING"); err != nil {
		t.Fatalf("post-RST write: %v", err)
	}
	got, err := readReply(c2)
	if err != nil {
		t.Fatalf("post-RST reply: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("post-RST reply = %q, want +PONG", got)
	}
}

func countOpenFDs() int {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

func waitForFDs(t *testing.T, want int, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if got := countOpenFDs(); got >= 0 && got <= want+2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("file descriptors did not return to baseline: want ~%d, got %d", want, countOpenFDs())
}

func TestEventLoopFdGoroutineLeak(t *testing.T) {
	_, port := startTestEventLoop(t, 128)

	// Warm up the netpoller and let the loop settle.
	warm := dialTestClient(t, port)
	if err := writeCommand(warm, "PING"); err != nil {
		t.Fatalf("warm ping: %v", err)
	}
	if _, err := readReply(warm); err != nil {
		t.Fatalf("warm reply: %v", err)
	}
	if err := warm.Close(); err != nil {
		t.Fatalf("warm close: %v", err)
	}
	time.Sleep(100 * time.Millisecond)

	baseFDs := countOpenFDs()
	baseGoroutines := runtime.NumGoroutine()

	const n = 200
	for i := 0; i < n; i++ {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		if err := writeCommand(c, "PING"); err != nil {
			_ = c.Close()
			t.Fatalf("write %d: %v", i, err)
		}
		got, err := readReply(c)
		if err != nil {
			_ = c.Close()
			t.Fatalf("read %d: %v", i, err)
		}
		if string(got) != "+PONG\r\n" {
			_ = c.Close()
			t.Fatalf("ping %d = %q, want +PONG", i, got)
		}
		if err := c.Close(); err != nil {
			t.Fatalf("close %d: %v", i, err)
		}
	}

	waitForFDs(t, baseFDs, 3*time.Second)
	if g := runtime.NumGoroutine(); g > baseGoroutines+2 {
		t.Fatalf("goroutine leak: baseline %d, after %d", baseGoroutines, g)
	}
}

func pingWithRetry(port int, attempts int, delay time.Duration) error {
	var last error
	for i := 0; i < attempts; i++ {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
		if err != nil {
			last = err
			time.Sleep(delay)
			continue
		}
		err = writeCommand(c, "PING")
		if err == nil {
			var got []byte
			got, err = readReply(c)
			if err == nil && string(got) == "+PONG\r\n" {
				_ = c.Close()
				return nil
			}
		}
		_ = c.Close()
		last = err
		time.Sleep(delay)
	}
	return fmt.Errorf("ping with retry: %w", last)
}

func TestEventLoopMaxConnections(t *testing.T) {
	_, port := startTestEventLoop(t, 2)

	c1 := dialTestClient(t, port)
	c2 := dialTestClient(t, port)
	defer c1.Close()
	defer c2.Close()
	for _, c := range []net.Conn{c1, c2} {
		if err := writeCommand(c, "PING"); err != nil {
			t.Fatalf("fill ping: %v", err)
		}
		if _, err := readReply(c); err != nil {
			t.Fatalf("fill ping reply: %v", err)
		}
	}

	// Third connection while the cap is reached must be closed.
	c3 := dialTestClient(t, port)
	defer c3.Close()
	expectEOF(t, c3)

	// Free a slot; a new connection must be accepted.
	_ = c2.Close()
	if err := pingWithRetry(port, 100, 20*time.Millisecond); err != nil {
		t.Fatalf("after slot freed: %v", err)
	}
}

func TestEventLoopGETMissingFresh(t *testing.T) {
	_, port := startTestEventLoop(t, 128)
	c := dialTestClient(t, port)
	defer c.Close()

	if err := writeCommand(c, "GET", "missing"); err != nil {
		t.Fatalf("GET missing write: %v", err)
	}
	got, err := readReply(c)
	if err != nil {
		t.Fatalf("GET missing reply: %v", err)
	}
	if string(got) != "$-1\r\n" {
		t.Fatalf("GET missing = %q, want $-1\\r\\n", got)
	}
	if err := writeCommand(c, "PING"); err != nil {
		t.Fatalf("PING after GET missing write: %v", err)
	}
	got, err = readReply(c)
	if err != nil {
		t.Fatalf("PING after GET missing: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("PING after GET missing = %q, want +PONG", got)
	}
}

func TestEventLoopProductionConstructorGETMissing(t *testing.T) {
	oldHost, oldPort, oldMax := config.Host, config.Port, config.MaxConnection
	config.Host, config.Port, config.MaxConnection = "0.0.0.0", 0, 1024
	defer func() { config.Host, config.Port, config.MaxConnection = oldHost, oldPort, oldMax }()

	el, err := newEventLoop()
	if err != nil {
		t.Fatalf("newEventLoop: %v", err)
	}
	port, err := boundPort(el.listen)
	if err != nil {
		t.Fatalf("boundPort: %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- el.loop() }()
	defer func() {
		el.shutdown()
		select {
		case <-el.done:
		case <-time.After(3 * time.Second):
			t.Errorf("event loop did not stop")
		}
		select {
		case err := <-errCh:
			if err != nil {
				t.Errorf("loop error: %v", err)
			}
		default:
		}
	}()

	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	if err := writeCommand(c, "GET", "missing"); err != nil {
		t.Fatalf("GET missing write: %v", err)
	}
	got, err := readReply(c)
	if err != nil {
		t.Fatalf("GET missing reply: %v", err)
	}
	if string(got) != "$-1\r\n" {
		t.Fatalf("GET missing = %q, want $-1\\r\\n", got)
	}
	if err := writeCommand(c, "PING"); err != nil {
		t.Fatalf("PING after GET missing write: %v", err)
	}
	got, err = readReply(c)
	if err != nil {
		t.Fatalf("PING after GET missing: %v", err)
	}
	if string(got) != "+PONG\r\n" {
		t.Fatalf("PING after GET missing = %q, want +PONG", got)
	}
}

func TestEventLoopSETGET(t *testing.T) {
	_, port := startTestEventLoop(t, 128)
	c := dialTestClient(t, port)
	defer c.Close()

	check := func(args []string, want string) {
		t.Helper()
		if err := writeCommand(c, args...); err != nil {
			t.Fatalf("write %v: %v", args, err)
		}
		got, err := readReply(c)
		if err != nil {
			t.Fatalf("read after %v: %v", args, err)
		}
		if string(got) != want {
			t.Fatalf("reply to %v = %q, want %q", args, got, want)
		}
	}

	check([]string{"SET", "foo", "bar"}, "+OK\r\n")
	check([]string{"GET", "foo"}, "$3\r\nbar\r\n")
	check([]string{"GET", "missing"}, "$-1\r\n")
	check([]string{"SET", "foo", "baz"}, "+OK\r\n")
	check([]string{"GET", "foo"}, "$3\r\nbaz\r\n")
	check([]string{"SET", "empty", ""}, "+OK\r\n")
	check([]string{"GET", "empty"}, "$0\r\n\r\n")

	// Pipelined SET + GET in one write.
	if _, err := c.Write(append(encodeCommand("SET", "pipe", "value"), encodeCommand("GET", "pipe")...)); err != nil {
		t.Fatalf("pipeline SET/GET write: %v", err)
	}
	got, err := readReply(c)
	if err != nil {
		t.Fatalf("pipeline SET reply: %v", err)
	}
	if string(got) != "+OK\r\n" {
		t.Fatalf("pipeline SET reply = %q, want +OK", got)
	}
	got, err = readReply(c)
	if err != nil {
		t.Fatalf("pipeline GET reply: %v", err)
	}
	if string(got) != "$5\r\nvalue\r\n" {
		t.Fatalf("pipeline GET reply = %q, want $5\\r\\nvalue\\r\\n", got)
	}

	// State is shared across connections.
	c2 := dialTestClient(t, port)
	defer c2.Close()
	if err := writeCommand(c2, "GET", "foo"); err != nil {
		t.Fatalf("shared GET write: %v", err)
	}
	got, err = readReply(c2)
	if err != nil {
		t.Fatalf("shared GET reply: %v", err)
	}
	if string(got) != "$3\r\nbaz\r\n" {
		t.Fatalf("shared GET reply = %q, want $3\\r\\nbaz\\r\\n", got)
	}
}
