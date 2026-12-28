//go:build linux

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/codecrafters-io/redis-starter-go/internal/config"
	"github.com/codecrafters-io/redis-starter-go/internal/core"
)

const (
	readBufferSize = 4096
	maxConnBuffer  = 16 << 20 // 16 MiB inbound buffer per connection.
)

type connState struct {
	fd              int
	in              []byte
	out             []byte
	epollEvents     uint32
	closeAfterWrite bool
}

type eventLoop struct {
	epoll    int
	listen   int
	wakeR    int
	wakeW    int
	conns    map[int]*connState
	eval     *core.Evaluator
	maxConns int

	done        chan struct{}
	closing     atomic.Bool
	lifecycleMu sync.Mutex
	cleaned     bool
}

var (
	errConnClosed     = errors.New("connection closed")
	errProtocol       = errors.New("protocol error")
	errBufferTooLarge = errors.New("connection input buffer too large")
)

const (
	epollReadable = syscall.EPOLLIN | syscall.EPOLLRDHUP | syscall.EPOLLERR | syscall.EPOLLHUP
	epollWritable = syscall.EPOLLIN | syscall.EPOLLOUT | syscall.EPOLLRDHUP | syscall.EPOLLERR | syscall.EPOLLHUP
)

func runEventLoop() error {
	signal.Ignore(syscall.SIGPIPE)

	el, err := newEventLoop()
	if err != nil {
		return err
	}
	defer el.cleanup()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		select {
		case <-sig:
			el.shutdown()
		case <-el.done:
		}
	}()

	return el.loop()
}

func newEventLoop() (*eventLoop, error) {
	el, _, err := newEventLoopOnAddr(config.Host, config.Port, config.MaxConnection, config.MaxConnection)
	return el, err
}

// newEventLoopOnAddr binds host:port (port 0 selects an ephemeral port) and
// returns the loop with the bound port. The caller must run loop and call
// shutdown; loop closes done and cleans up when it exits.
func newEventLoopOnAddr(host string, port, backlog, maxConns int) (*eventLoop, int, error) {
	signal.Ignore(syscall.SIGPIPE)

	listenFD, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, 0, fmt.Errorf("socket: %w", err)
	}
	epFD := -1
	wakeR, wakeW := -1, -1
	cleanup := func() {
		if wakeW >= 0 {
			_ = syscall.Close(wakeW)
		}
		if wakeR >= 0 {
			_ = syscall.Close(wakeR)
		}
		if epFD >= 0 {
			_ = syscall.Close(epFD)
		}
		_ = syscall.Close(listenFD)
	}

	if err := syscall.SetNonblock(listenFD, true); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("set nonblock listener: %w", err)
	}
	if err := syscall.SetsockoptInt(listenFD, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("set reuseaddr: %w", err)
	}
	ip := net.ParseIP(host).To4()
	if ip == nil {
		cleanup()
		return nil, 0, fmt.Errorf("invalid host %q", host)
	}
	addr := &syscall.SockaddrInet4{
		Port: port,
		Addr: [4]byte{ip[0], ip[1], ip[2], ip[3]},
	}
	if err := syscall.Bind(listenFD, addr); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("bind: %w", err)
	}
	if err := syscall.Listen(listenFD, backlog); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("listen: %w", err)
	}
	boundPort, err := boundPort(listenFD)
	if err != nil {
		cleanup()
		return nil, 0, err
	}
	epFD, err = syscall.EpollCreate1(0)
	if err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("epoll create: %w", err)
	}
	wakeFds := make([]int, 2)
	if err := syscall.Pipe(wakeFds); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("pipe: %w", err)
	}
	wakeR, wakeW = wakeFds[0], wakeFds[1]
	if err := syscall.SetNonblock(wakeR, true); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("set nonblock wake read: %w", err)
	}
	if err := syscall.SetNonblock(wakeW, true); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("set nonblock wake write: %w", err)
	}

	el := &eventLoop{
		epoll:    epFD,
		listen:   listenFD,
		wakeR:    wakeR,
		wakeW:    wakeW,
		conns:    make(map[int]*connState),
		eval:     core.NewEvaluator(),
		maxConns: maxConns,
		done:     make(chan struct{}),
	}
	if err := el.addListen(listenFD); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("epoll add listener: %w", err)
	}
	if err := el.addWake(wakeR); err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("epoll add wake: %w", err)
	}
	return el, boundPort, nil
}

func boundPort(fd int) (int, error) {
	addr, err := syscall.Getsockname(fd)
	if err != nil {
		return 0, fmt.Errorf("getsockname: %w", err)
	}
	in, ok := addr.(*syscall.SockaddrInet4)
	if !ok {
		return 0, fmt.Errorf("unexpected socket address type %T", addr)
	}
	return in.Port, nil
}

func (el *eventLoop) addListen(fd int) error {
	ev := syscall.EpollEvent{Events: syscall.EPOLLIN, Fd: int32(fd)}
	return syscall.EpollCtl(el.epoll, syscall.EPOLL_CTL_ADD, fd, &ev)
}

func (el *eventLoop) addWake(fd int) error {
	ev := syscall.EpollEvent{Events: syscall.EPOLLIN | syscall.EPOLLERR | syscall.EPOLLHUP, Fd: int32(fd)}
	return syscall.EpollCtl(el.epoll, syscall.EPOLL_CTL_ADD, fd, &ev)
}

func (el *eventLoop) addConn(fd int) error {
	cs := &connState{fd: fd, epollEvents: epollReadable}
	ev := syscall.EpollEvent{Events: cs.epollEvents, Fd: int32(fd)}
	if err := syscall.EpollCtl(el.epoll, syscall.EPOLL_CTL_ADD, fd, &ev); err != nil {
		return err
	}
	el.conns[fd] = cs
	return nil
}

func (el *eventLoop) updateEvents(cs *connState, events uint32) error {
	if events == cs.epollEvents {
		return nil
	}
	ev := syscall.EpollEvent{Events: events, Fd: int32(cs.fd)}
	if err := syscall.EpollCtl(el.epoll, syscall.EPOLL_CTL_MOD, cs.fd, &ev); err != nil {
		return err
	}
	cs.epollEvents = events
	return nil
}

func (el *eventLoop) loop() error {
	defer close(el.done)
	defer el.cleanup()

	events := make([]syscall.EpollEvent, 64)
	for {
		if el.closing.Load() {
			el.closeAllConns()
			return nil
		}
		n, err := syscall.EpollWait(el.epoll, events, -1)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return fmt.Errorf("epoll wait: %w", err)
		}
		for i := 0; i < n; i++ {
			if el.closing.Load() {
				el.closeAllConns()
				return nil
			}
			ev := events[i]
			fd := int(ev.Fd)
			if fd == el.wakeR {
				el.drainWake()
				continue
			}
			if fd == el.listen {
				if err := el.acceptLoop(); err != nil {
					return err
				}
				continue
			}
			cs, ok := el.conns[fd]
			if !ok {
				continue
			}
			if ev.Events&(syscall.EPOLLERR|syscall.EPOLLHUP) != 0 {
				el.closeConn(cs)
				continue
			}
			if ev.Events&(syscall.EPOLLIN|syscall.EPOLLRDHUP) != 0 {
				if err := el.readConn(cs); err != nil {
					el.closeConn(cs)
					continue
				}
			}
			if len(cs.out) > 0 {
				if err := el.updateEvents(cs, epollWritable); err != nil {
					el.closeConn(cs)
					continue
				}
			}
			if ev.Events&syscall.EPOLLOUT != 0 {
				if err := el.writeConn(cs); err != nil {
					el.closeConn(cs)
					continue
				}
			}
		}
	}
}

func (el *eventLoop) acceptLoop() error {
	for {
		fd, _, err := syscall.Accept(el.listen)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			if err == syscall.EAGAIN {
				return nil
			}
			return fmt.Errorf("accept: %w", err)
		}
		if len(el.conns) >= el.maxConns {
			_ = syscall.Close(fd)
			continue
		}
		if err := syscall.SetNonblock(fd, true); err != nil {
			_ = syscall.Close(fd)
			continue
		}
		if err := el.addConn(fd); err != nil {
			_ = syscall.Close(fd)
			continue
		}
	}
}

func (el *eventLoop) readConn(cs *connState) error {
	buf := make([]byte, readBufferSize)
	eof := false
	for {
		n, err := syscall.Read(cs.fd, buf)
		if n > 0 {
			if len(cs.in)+n > maxConnBuffer {
				return errBufferTooLarge
			}
			cs.in = append(cs.in, buf[:n]...)
			if err == nil {
				continue
			}
			if err == syscall.EINTR {
				continue
			}
			if err == syscall.EAGAIN {
				break
			}
			return err
		}
		if err == nil {
			eof = true
			break
		}
		if err == syscall.EINTR {
			continue
		}
		if err == syscall.EAGAIN {
			break
		}
		return err
	}

	cmds, consumed, perr := core.ParseCommands(cs.in)
	for _, cmd := range cmds {
		var out bytes.Buffer
		responseRw(el.eval, cmd, &out)
		cs.out = append(cs.out, out.Bytes()...)
	}
	cs.in = cs.in[consumed:]

	if eof {
		if len(cs.out) > 0 {
			cs.closeAfterWrite = true
			return el.updateEvents(cs, epollWritable)
		}
		return errConnClosed
	}
	if perr != nil {
		if errors.Is(perr, core.ErrIncomplete) {
			if len(cs.out) > 0 {
				return el.updateEvents(cs, epollWritable)
			}
			return nil
		}
		// Malformed protocol: reply to complete commands, then close after flushing.
		if len(cs.out) > 0 {
			cs.closeAfterWrite = true
			return el.updateEvents(cs, epollWritable)
		}
		return errProtocol
	}
	if len(cs.out) > 0 {
		return el.updateEvents(cs, epollWritable)
	}
	return nil
}

func (el *eventLoop) writeConn(cs *connState) error {
	for len(cs.out) > 0 {
		n, err := syscall.Write(cs.fd, cs.out)
		if n > 0 {
			cs.out = cs.out[n:]
		}
		if err == nil {
			if n == 0 {
				return io.ErrShortWrite
			}
			continue
		}
		if err == syscall.EINTR {
			continue
		}
		if err == syscall.EAGAIN {
			break
		}
		return err
	}
	if len(cs.out) == 0 {
		if cs.closeAfterWrite {
			el.closeConn(cs)
			return nil
		}
		return el.updateEvents(cs, epollReadable)
	}
	return nil
}

func (el *eventLoop) closeConn(cs *connState) {
	if cs == nil || cs.fd < 0 {
		return
	}
	_ = syscall.EpollCtl(el.epoll, syscall.EPOLL_CTL_DEL, cs.fd, nil)
	_ = syscall.Close(cs.fd)
	delete(el.conns, cs.fd)
	cs.fd = -1
	cs.in = nil
	cs.out = nil
	cs.closeAfterWrite = false
}

func (el *eventLoop) closeAllConns() {
	for fd := range el.conns {
		el.closeConn(el.conns[fd])
	}
	_ = syscall.EpollCtl(el.epoll, syscall.EPOLL_CTL_DEL, el.listen, nil)
	_ = syscall.Close(el.listen)
}

func (el *eventLoop) shutdown() {
	el.lifecycleMu.Lock()
	defer el.lifecycleMu.Unlock()
	if el.cleaned {
		return
	}
	el.closing.Store(true)
	_, _ = syscall.Write(el.wakeW, []byte{1})
}

func (el *eventLoop) cleanup() {
	el.lifecycleMu.Lock()
	defer el.lifecycleMu.Unlock()
	if el.cleaned {
		return
	}
	el.cleaned = true
	el.closeAllConns()
	_ = syscall.Close(el.epoll)
	_ = syscall.Close(el.wakeR)
	_ = syscall.Close(el.wakeW)
}

func (el *eventLoop) drainWake() {
	buf := make([]byte, 32)
	for {
		n, err := syscall.Read(el.wakeR, buf)
		if n > 0 {
			continue
		}
		if err == syscall.EINTR {
			continue
		}
		return
	}
}
