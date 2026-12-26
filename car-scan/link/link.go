// Package link finds and opens the diagnostic adapter: a Bluetooth or USB
// serial port, or a Bluetooth Low Energy adapter.
package link

import (
	"fmt"
	"io"
	"time"

	"go.bug.st/serial"
)

// Candidate is a place where an adapter might be.
type Candidate struct {
	Name string
	Open func() (io.ReadWriteCloser, error)
}

func serialCandidate(port, kind string, baud int) Candidate {
	return Candidate{fmt.Sprintf("%s (%s, %d)", port, kind, baud), func() (io.ReadWriteCloser, error) {
		return openTimeout(12*time.Second, func() (io.ReadWriteCloser, error) {
			return serial.Open(port, &serial.Mode{BaudRate: baud})
		})
	}}
}

// Serial is a candidate for a port named by the user.
func Serial(port string) []Candidate {
	return []Candidate{serialCandidate(port, "serial", 38400), serialCandidate(port, "serial", 115200)}
}

// openTimeout stops waiting for a Bluetooth port whose device is off or away,
// because Windows can hold the open call for a long time.
func openTimeout(d time.Duration, open func() (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
	type result struct {
		c   io.ReadWriteCloser
		err error
	}
	ch := make(chan result, 1)
	go func() {
		c, err := open()
		ch <- result{c, err}
	}()
	select {
	case r := <-ch:
		return r.c, r.err
	case <-time.After(d):
		go func() {
			if r := <-ch; r.err == nil {
				r.c.Close()
			}
		}()
		return nil, fmt.Errorf("port did not open within %s", d)
	}
}
