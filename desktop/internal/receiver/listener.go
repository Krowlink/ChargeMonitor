package receiver

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"

	"github.com/krowlink/chargemonitor/desktop/internal/protocol"
)

// Listener receives UDP datagrams on 0.0.0.0 and hands every datagram to a
// handler. It is the socket layer of the receiver: the checks themselves live
// in Pipeline (docs/protocol.md §5).
//
// A Listener is safe for concurrent use.
type Listener struct {
	handler func(data []byte, src netip.Addr)

	mu      sync.Mutex
	session *udpSession
	port    int
	lastErr error
}

// udpSession is one bound socket together with the goroutine reading it.
type udpSession struct {
	conn   *net.UDPConn
	closed chan struct{}
	done   chan struct{}
}

// NewListener creates a listener that calls handler for every received
// datagram. handler receives the datagram bytes and the source address; the
// bytes are only valid during the call, so a handler must not keep them.
//
// The typical handler is Pipeline.Process.
func NewListener(handler func(data []byte, src netip.Addr)) *Listener {
	return &Listener{handler: handler}
}

// Start binds the UDP socket to 0.0.0.0:<port> and starts reading in the
// background. Port 0 lets the operating system pick a free port, which is
// used by the tests; Port then reports the effective port.
//
// A bind error is returned and remembered in LastError. The listener stays
// inactive in that case.
func (l *Listener) Start(port int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.session != nil {
		return errors.New("receiver: the listener is already running")
	}
	session, boundPort, err := bindUDP(port)
	if err != nil {
		l.lastErr = err
		return err
	}
	l.session = session
	l.port = boundPort
	l.lastErr = nil
	go l.readLoop(session)
	return nil
}

// Port returns the UDP port the listener is bound to, or 0 when it is not
// running.
func (l *Listener) Port() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.port
}

// Rebind binds a new socket to 0.0.0.0:<port> and switches to it.
//
// On success the old socket is closed and the new port is reported by Port.
// On failure the old socket keeps working, the error is returned and it is
// remembered in LastError.
func (l *Listener) Rebind(port int) error {
	session, boundPort, err := bindUDP(port)
	if err != nil {
		l.setLastError(err)
		return err
	}

	l.mu.Lock()
	old := l.session
	l.session = session
	l.port = boundPort
	l.lastErr = nil
	l.mu.Unlock()

	if old != nil {
		close(old.closed)
		_ = old.conn.Close()
		<-old.done
	}
	go l.readLoop(session)
	return nil
}

// Stop closes the socket and stops the reading goroutine. It is safe to call
// Stop more than once and on a listener that was never started.
func (l *Listener) Stop() {
	l.mu.Lock()
	session := l.session
	l.session = nil
	l.port = 0
	l.mu.Unlock()

	if session == nil {
		return
	}
	close(session.closed)
	_ = session.conn.Close()
	<-session.done
}

// LastError returns the last error of the listener: a failed bind, a failed
// rebind or a read error. It returns nil when nothing went wrong.
func (l *Listener) LastError() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lastErr
}

// setLastError remembers err, unless the listener was closed on purpose.
func (l *Listener) setLastError(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.session == nil {
		return
	}
	l.lastErr = err
}

// readLoop reads datagrams until the session is closed.
func (l *Listener) readLoop(session *udpSession) {
	defer close(session.done)

	// The buffer is one byte longer than the largest accepted datagram, so an
	// oversized datagram is detected instead of being truncated to exactly
	// protocol.MaxDatagramBytes and passing the size check (docs/protocol.md
	// §2).
	buf := make([]byte, protocol.MaxDatagramBytes+1)
	for {
		n, src, err := session.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			select {
			case <-session.closed:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			l.setLastError(err)
			continue
		}
		if l.handler == nil {
			continue
		}
		l.handler(buf[:n], src.Addr().Unmap())
	}
}

// bindUDP binds a UDP socket to 0.0.0.0:<port> and returns it together with
// the effective port.
func bindUDP(port int) (*udpSession, int, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: port})
	if err != nil {
		return nil, 0, fmt.Errorf("bind UDP :%d: %w", port, err)
	}
	bound := conn.LocalAddr().(*net.UDPAddr).Port
	return &udpSession{
		conn:   conn,
		closed: make(chan struct{}),
		done:   make(chan struct{}),
	}, bound, nil
}
