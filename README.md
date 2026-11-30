# memc

[![Go Reference](https://pkg.go.dev/badge/cattlecloud.net/go/memc.svg)](https://pkg.go.dev/cattlecloud.net/go/memc)
[![License](https://img.shields.io/github/license/cattlecloud/memc?color=7C00D8&style=flat-square&label=License)](https://github.com/cattlecloud/memc/blob/main/LICENSE)
[![Build](https://img.shields.io/github/actions/workflow/status/cattlecloud/memc/ci.yaml?style=flat-square&color=0FAA07&label=Tests)](https://github.com/cattlecloud/memc/actions/workflows/ci.yaml)

`memc` is a modern and generics enabled memcached client library for Go.

_requires go1.27+_

### Getting Started

The `memc` package can be added to a Go project with `go get`.

```shell
go get cattlecloud.net/go/memc@latest
```

```go
import "cattlecloud.net/go/memc"
```

### Examples

##### Connecting to memcached.

Supports connecting via TCP or Unix Domain Socket.

```go
client := memc.New(
  []string{"localhost:11211"},
)
```

For sockets, simply specify the socket filepath.

```go
client := memc.New(
  []string{"/var/lib/app/cache.socket"},
)
```

If no instances are provided, the client defaults to the local memcached
instance at `127.0.0.1:11211`.

##### Setting a value in memcached.

```go
err := client.Set("my/key/name", "some_value")
```

Note that the `memc` library can handle arbitrary value types, as long as they
can be encoded using Go's built-in `gob` package. The library automatically
handles serialization on writes and de-serialization on reads.

```go
err := client.Set("my/key/name", &Person{Name: "Bob"})
```

##### Reading a value from memcached.

The `memc` package will automatically convert the value `[]byte` into the type
of your Go variable.

```go
value, err := client.Get[T]("my/key/name")
```

##### Incrementing/Decrementing a counter in memcached.

The `memc` package provides `Increment` and `Decrement` for increasing or
decreasing a value by a given delta. Note that the value must already be stored,
and must be in the form of an ASCII string representation of a number. The delta
value must be positive.

```go
err := client.Set("/my/counter", "100")
```

Using `Increment` to increase the counter value by 1.

```go
v, err := client.Increment("/my/counter", 1)
// v is now 101
```

Using `Decrement` to decrease the value by 5.

```go
v, err := client.Decrement("/my/counter", 5)
// v is now 96
```

##### Sharding memcached instances.

The memcached can handle sharding writes and reads across multiple memcached
instances. It does this by hashing the key space and deterministically choosing
an assigned instance. To enable this behavior simply give the `Client` each
memcached instance address.

```go
client := memc.New(
  []string{
    "10.0.0.1:11211",
    "10.0.0.2:11211",
    "10.0.0.3:11211",
  },
)
```

##### Configuring default expiration.

The `Client` sets a default expiration time on each value. This expiration time
can be configured when creating the client.

```go
client := memc.New(
  // ...
  SetDefaultTTL(2 * time.Minute),
)
```

##### Configuration idle connection pool.

The `Client` maintains an idle connection pool for each memcached instance it
has connected to. The number of idle connections to maintain per instance can be
adjusted.

```go
client := memc.New(
  // ...
  SetIdleConnections(4),
)
```

##### Configuring timeouts.

The dial timeout controls how long to wait while establishing a connection to a
memcached instance. A non-positive value falls back to the default of 5 seconds.

```go
client := memc.New(
  // ...
  SetDialTimeout(2 * time.Second),
)
```

The I/O timeout bounds each request's read/write operations on an established
connection. It is disabled by default (0), meaning a stalled connection may
block indefinitely unless configured.

```go
client := memc.New(
  // ...
  SetIOTimeout(10 * time.Second),
)
```

##### Closing the client.

The `Client` can be closed so that idle connections are closed and no longer
consuming resources. In-flight requests will be closed once complete. Once
closed the client cannot be reused.

```go
_ = client.Close()
```

### License

The `cattlecloud.net/go/memc` module is open source under the [BSD-3-Clause](LICENSE) license.
