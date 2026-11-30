// Copyright CattleCloud LLC 2025, 2026
// SPDX-License-Identifier: BSD-3-Clause

package memc

import (
	"bufio"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/shoenig/test/must"
)

func Test_SetDialTimeout(t *testing.T) {
	t.Parallel()

	t.Run("positive", func(t *testing.T) {
		c := New(nil, SetDialTimeout(4*time.Second))
		must.Eq(t, 4*time.Second, c.timeout)
	})

	t.Run("zero", func(t *testing.T) {
		c := New(nil, SetDialTimeout(0))
		must.Eq(t, defaultDialTimeout, c.timeout)
	})

	t.Run("negative", func(t *testing.T) {
		c := New(nil, SetDialTimeout(-time.Second))
		must.Eq(t, defaultDialTimeout, c.timeout)
	})
}

func Test_SetIOTimeout(t *testing.T) {
	t.Parallel()

	t.Run("default", func(t *testing.T) {
		c := New(nil)
		must.Zero(t, c.iotimeout)
	})

	t.Run("positive", func(t *testing.T) {
		c := New(nil, SetIOTimeout(10*time.Second))
		must.Eq(t, 10*time.Second, c.iotimeout)
	})

	t.Run("zero", func(t *testing.T) {
		c := New(nil, SetIOTimeout(0))
		must.Zero(t, c.iotimeout)
	})

	t.Run("negative", func(t *testing.T) {
		c := New(nil, SetIOTimeout(-time.Second))
		must.Zero(t, c.iotimeout)
	})
}

func Test_New_default_instance(t *testing.T) {
	t.Parallel()

	t.Run("nil", func(t *testing.T) {
		c := New(nil)
		must.Eq(t, []string{defaultInstance}, c.addrs)
	})

	t.Run("empty", func(t *testing.T) {
		c := New([]string{})
		must.Eq(t, []string{defaultInstance}, c.addrs)
	})

	t.Run("provided", func(t *testing.T) {
		c := New([]string{"localhost:11211"})
		must.Eq(t, []string{"localhost:11211"}, c.addrs)
	})
}

func Test_benign(t *testing.T) {
	t.Parallel()

	t.Run("nil", func(t *testing.T) {
		must.True(t, benign(nil))
	})

	t.Run("cache miss", func(t *testing.T) {
		must.True(t, benign(ErrCacheMiss))
	})

	t.Run("not stored", func(t *testing.T) {
		must.True(t, benign(ErrNotStored))
	})

	t.Run("not found", func(t *testing.T) {
		must.True(t, benign(ErrNotFound))
	})

	t.Run("conflict", func(t *testing.T) {
		must.True(t, benign(ErrConflict))
	})

	t.Run("non numeric", func(t *testing.T) {
		must.True(t, benign(ErrNonNumeric))
	})

	t.Run("transport", func(t *testing.T) {
		must.False(t, benign(io.EOF))
		must.False(t, benign(errors.New("boom")))
	})

	t.Run("unexpected", func(t *testing.T) {
		must.False(t, benign(unexpected([]byte("SERVER_ERROR\r\n"))))
	})
}

func Test_getPayload_capacity(t *testing.T) {
	t.Parallel()

	t.Run("get", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("VALUE foo 0 5\r\nhello\r\nEND\r\n"))
		b, err := getPayload(r)
		must.NoError(t, err)
		must.Eq(t, []byte("hello"), b)
		must.Eq(t, len(b), cap(b))
	})

	t.Run("gets", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("VALUE foo 0 5 99\r\nhello\r\nEND\r\n"))
		b, cas, err := getPayloadWithCAS(r)
		must.NoError(t, err)
		must.Eq(t, uint64(99), cas)
		must.Eq(t, []byte("hello"), b)
		must.Eq(t, len(b), cap(b))
	})
}

func Test_SetDefaultTTL(t *testing.T) {
	t.Parallel()

	c := New(nil, SetDefaultTTL(2*time.Hour))
	must.Eq(t, 2*time.Hour, c.expiration)
}

func Test_Client_closed(t *testing.T) {
	t.Parallel()

	c := New(nil)
	_ = c.Close()

	_, err := c.Get[string]("key")
	must.ErrorIs(t, err, ErrClientClosed)
}

func Test_seconds(t *testing.T) {
	t.Parallel()

	c := &Client{
		now: func() time.Time {
			// January 23rd, 2026, 10:24:00 AM
			return time.Date(2026, 1, 23, 10, 24, 0, 0, time.UTC)
		},
	}

	t.Run("zero", func(t *testing.T) {
		s, err := c.seconds(0)
		must.NoError(t, err)
		must.Zero(t, s)
	})

	t.Run("millis", func(t *testing.T) {
		_, err := c.seconds(250 * time.Millisecond)
		must.ErrorIs(t, err, ErrExpiration)
	})

	t.Run("seconds", func(t *testing.T) {
		s, err := c.seconds(4 * time.Second)
		must.NoError(t, err)
		must.Eq(t, 4, s)
	})

	t.Run("month", func(t *testing.T) {
		ttl := 30 * 24 * time.Hour
		fix := ttl - (1 * time.Second)
		s, err := c.seconds(fix)
		must.NoError(t, err)
		must.Eq(t, 2591999, s)
	})

	t.Run("longer", func(t *testing.T) {
		ttl := 30 * 24 * time.Hour
		fix := ttl + (1 * time.Second)
		s, err := c.seconds(fix)
		must.NoError(t, err)
		must.Eq(t, 1771755841, s) // February 22, 2026 10:24:01 AM
	})
}

func Test_flushDelay(t *testing.T) {
	t.Parallel()

	c := &Client{
		now: func() time.Time {
			// January 23rd, 2026, 10:24:00 AM
			return time.Date(2026, 1, 23, 10, 24, 0, 0, time.UTC)
		},
	}

	t.Run("zero", func(t *testing.T) {
		s, err := c.flushDelay(0)
		must.NoError(t, err)
		must.Zero(t, s)
	})

	t.Run("millis", func(t *testing.T) {
		_, err := c.flushDelay(250 * time.Millisecond)
		must.ErrorIs(t, err, ErrFlushDelay)
	})

	t.Run("negative", func(t *testing.T) {
		_, err := c.flushDelay(-time.Second)
		must.ErrorIs(t, err, ErrFlushDelay)
	})

	t.Run("seconds", func(t *testing.T) {
		s, err := c.flushDelay(4 * time.Second)
		must.NoError(t, err)
		must.Eq(t, 4, s)
	})

	t.Run("longer", func(t *testing.T) {
		ttl := 30 * 24 * time.Hour
		fix := ttl + (1 * time.Second)
		s, err := c.flushDelay(fix)
		must.NoError(t, err)
		must.Eq(t, 1771755841, s) // February 22, 2026 10:24:01 AM
	})
}

func Test_check(t *testing.T) {
	t.Parallel()

	t.Run("empty", func(t *testing.T) {
		must.ErrorIs(t, check(""), ErrKeyNotValid)
	})

	t.Run("normal", func(t *testing.T) {
		must.NoError(t, check("normal"))
	})

	t.Run("max", func(t *testing.T) {
		s := strings.Repeat("a", 250)
		must.NoError(t, check(s))
	})

	t.Run("long", func(t *testing.T) {
		s := strings.Repeat("a", 251)
		must.ErrorIs(t, check(s), ErrKeyNotValid)
	})

	t.Run("space", func(t *testing.T) {
		s := "abc 123"
		must.ErrorIs(t, check(s), ErrKeyNotValid)
	})

	t.Run("tab", func(t *testing.T) {
		s := "abc\t123"
		must.ErrorIs(t, check(s), ErrKeyNotValid)
	})
}

type person struct {
	Name string
	Age  int
}

func Test_encode(t *testing.T) {
	t.Parallel()

	t.Run("[]byte", func(t *testing.T) {
		b, err := encode([]byte{2, 4, 6, 8})
		must.NoError(t, err)
		must.SliceLen(t, 4, b)
	})

	t.Run("string", func(t *testing.T) {
		b, err := encode("foobar")
		must.NoError(t, err)
		must.SliceLen(t, 6, b)
	})

	t.Run("int8", func(t *testing.T) {
		var i int8 = 3
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 1, b)
	})

	t.Run("uint8", func(t *testing.T) {
		var i uint8 = 3
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 1, b)
	})

	t.Run("int16", func(t *testing.T) {
		var i int16 = math.MaxInt16
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 2, b)
	})

	t.Run("uint16", func(t *testing.T) {
		var i uint16 = math.MaxUint16
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 2, b)
	})

	t.Run("int32", func(t *testing.T) {
		var i int32 = math.MaxInt32
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 4, b)
	})

	t.Run("uint32", func(t *testing.T) {
		var i uint32 = math.MaxUint32
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 4, b)
	})

	t.Run("int64", func(t *testing.T) {
		var i int64 = math.MaxInt64
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 8, b)
	})

	t.Run("uint64", func(t *testing.T) {
		var i uint64 = math.MaxUint64
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 8, b)
	})

	t.Run("int", func(t *testing.T) {
		var i = math.MaxInt
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 8, b)
	})

	t.Run("uint", func(t *testing.T) {
		var i uint = math.MaxUint
		b, err := encode(i)
		must.NoError(t, err)
		must.SliceLen(t, 8, b)
	})

	t.Run("struct", func(t *testing.T) {
		p := &person{
			Name: "bob",
			Age:  32,
		}
		b, err := encode(p)
		must.NoError(t, err)
		must.SliceLen(t, 48, b) // sure
	})
}

func Test_decode(t *testing.T) {
	t.Parallel()

	t.Run("[]byte", func(t *testing.T) {
		result, err := decode[[]byte]([]byte{1, 2})
		must.NoError(t, err)
		must.Eq(t, []byte{1, 2}, result)
	})

	t.Run("string", func(t *testing.T) {
		s := []byte("hello")
		result, err := decode[string](s)
		must.NoError(t, err)
		must.Eq(t, "hello", result)
	})

	t.Run("int8", func(t *testing.T) {
		result, err := decode[int8]([]byte{0xfe}) // little endian
		must.NoError(t, err)
		must.Eq(t, -2, result) // 2's compliment
	})

	t.Run("uint8", func(t *testing.T) {
		result, err := decode[uint8]([]byte{0xff})
		must.NoError(t, err)
		must.Eq(t, math.MaxUint8, result)
	})

	t.Run("int16", func(t *testing.T) {
		result, err := decode[int16]([]byte{0xfe, 0xff}) // little endian
		must.NoError(t, err)
		must.Eq(t, -2, result) // 2's compliment
	})

	t.Run("uint16", func(t *testing.T) {
		result, err := decode[uint16]([]byte{0xff, 0xff})
		must.NoError(t, err)
		must.Eq(t, math.MaxUint16, result)
	})

	t.Run("int32", func(t *testing.T) {
		result, err := decode[int32]([]byte{0xfe, 0xff, 0xff, 0xff}) // little endian
		must.NoError(t, err)
		must.Eq(t, -2, result) // 2's compliment
	})

	t.Run("uint32", func(t *testing.T) {
		result, err := decode[uint32]([]byte{0xff, 0xff, 0xff, 0xff})
		must.NoError(t, err)
		must.Eq(t, math.MaxUint32, result)
	})

	t.Run("int64", func(t *testing.T) {
		result, err := decode[int64]([]byte{0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}) // little endian
		must.NoError(t, err)
		must.Eq(t, -2, result) // 2's compliment
	})

	t.Run("uint64", func(t *testing.T) {
		result, err := decode[uint64]([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
		must.NoError(t, err)
		must.Eq(t, math.MaxUint64, result)
	})

	t.Run("int", func(t *testing.T) {
		result, err := decode[int]([]byte{0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}) // little endian
		must.NoError(t, err)
		must.Eq(t, -2, result) // 2's compliment
	})

	t.Run("uint", func(t *testing.T) {
		result, err := decode[uint]([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
		must.NoError(t, err)
		must.Eq(t, math.MaxUint, result)
	})

	t.Run("struct pointer", func(t *testing.T) {
		input, ierr := encode(&person{
			Name: "bob",
			Age:  32,
		})
		must.NoError(t, ierr)
		must.NotNil(t, input)

		result, err := decode[*person](input)
		must.NoError(t, err)
		must.Eq(t, &person{
			Name: "bob",
			Age:  32,
		}, result)
	})

	t.Run("struct value", func(t *testing.T) {
		input, ierr := encode(person{
			Name: "alice",
			Age:  30,
		})
		must.NoError(t, ierr)
		must.NotNil(t, input)

		result, err := decode[person](input)
		must.NoError(t, err)
		must.Eq(t, person{
			Name: "alice",
			Age:  30,
		}, result)
	})
}
