// Copyright CattleCloud LLC 2025, 2026
// SPDX-License-Identifier: BSD-3-Clause

package iopool

import (
	"bufio"
	"errors"
	"hash/fnv"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/stacks"
)

var (
	ErrClientClosed = errors.New("memc: client has been closed")
)

// A Connection represents an underlying TCP/Unix socket connection to a single
// memcached instance.
//
// It may be reused in future requests.
type Connection interface {
	// Read reads data from the connection.
	Read(b []byte) (n int, err error)

	// Write writes data to the connection.
	Write(b []byte) (n int, err error)

	// Close closes the connection.
	Close() error

	// SetDeadline sets the read and write deadlines associated with the
	// connection.
	SetDeadline(t time.Time) error
}

type Buffer struct {
	*bufio.Reader
	*bufio.Writer
	conn    Connection
	failure *atomic.Bool
}

func newBuffer(conn Connection) *Buffer {
	return &Buffer{
		Reader:  bufio.NewReader(conn),
		Writer:  bufio.NewWriter(conn),
		conn:    conn,
		failure: new(atomic.Bool),
	}
}

// Close closes the underlying connection.
func (b *Buffer) Close() error {
	return b.conn.Close()
}

// SetDeadline sets the read and write deadlines on the underlying connection.
func (b *Buffer) SetDeadline(t time.Time) error {
	return b.conn.SetDeadline(t)
}

func (b *Buffer) SetHealth(err error) {
	if err != nil {
		b.failure.Store(true)
	}
}

func New(instances []string, idle int, timeout time.Duration) *Collection {
	pools := make([]*pool, 0, len(instances))
	for _, instance := range instances {
		pools = append(pools, newPool(instance, idle, timeout))
	}
	return &Collection{pools: pools}
}

type Collection struct {
	pools []*pool
}

func (c *Collection) pick(key string) int {
	if len(c.pools) == 1 {
		return 0
	}

	// compute the server to choose for key
	// deterministic given set of servers and key
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum64() % uint64(len(c.pools)))
}

func (c *Collection) Get(key string) (*Buffer, error) {
	idx := c.pick(key)
	choice := c.pools[idx]
	return choice.get()
}

func (c *Collection) Return(key string, conn *Buffer) {
	idx := c.pick(key)
	choice := c.pools[idx]
	choice.free(conn)
}

func (c *Collection) Close() error {
	for _, p := range c.pools {
		p.close()
	}
	return nil
}

const closed = -1

type pool struct {
	address   string
	available stacks.Stack[*Buffer]
	idle      int
	timeout   time.Duration
	openf     func(string, time.Duration) (Connection, error)
}

func newPool(address string, idle int, timeout time.Duration) *pool {
	return &pool{
		address:   address,
		idle:      idle,
		timeout:   timeout,
		openf:     open,
		available: stacks.Simple[*Buffer](),
	}
}

func (p *pool) close() {
	p.idle = closed // close down the pool

	// pop off each idle connection and close it
	for !p.available.Empty() {
		conn := p.available.Pop()
		_ = conn.Close()
	}
}

func (p *pool) get() (*Buffer, error) {
	if p.idle == closed {
		return nil, ErrClientClosed
	}

	if p.available.Empty() {
		conn, err := p.openf(p.address, p.timeout)
		if err != nil {
			return nil, err
		}
		return newBuffer(conn), nil
	}

	b := p.available.Pop()
	return b, nil
}

func open(address string, timeout time.Duration) (Connection, error) {
	dialer := &net.Dialer{Timeout: timeout}

	ctx, cancel := scope.TTL(timeout)
	defer cancel()

	switch strings.HasPrefix(address, "/") {
	case true:
		return dialer.DialContext(ctx, "unix", address)
	default:
		return dialer.DialContext(ctx, "tcp", address)
	}
}

func (p *pool) free(conn *Buffer) {
	switch {
	case p.idle == closed:
		_ = conn.Close()
	case p.available.Size() >= p.idle:
		_ = conn.Close()
	case conn.failure.Load():
		_ = conn.Close()
	default:
		p.available.Push(conn)
	}
}
