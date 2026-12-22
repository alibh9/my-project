// Package adapter talks to vehicle communication adapters through the
// public RP1210 Windows interface, and offers a simulator for practice.
package adapter

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/alibh9/my-project/moedat-scan/proto"
)

// Device is one adapter offered by an installed driver.
type Device struct {
	Driver    string   `json:"driver"` // DLL base name
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Protocols []string `json:"protocols"`
}

// Event is something received from the machine.
type Event struct {
	Link  string // "J1939" or "J1708"
	J1939 proto.Message
	MID   byte   // J1708 sender
	Body  []byte // J1708 data after the MID
	Err   error  // the connection is lost
}

// Conn is an open adapter.
type Conn interface {
	// Events is closed after Close or after an Event with Err.
	Events() <-chan Event
	// Links lists the protocols that opened; Problems explains the others.
	Links() []string
	Problems() []string
	// SendJ1939 queues a message.
	SendJ1939(pgn uint32, dst byte, data []byte) error
	// SendJ1708 queues a message body (after the tool's MID).
	SendJ1708(body []byte) error
	Close()
}

// List reads the RP1210 driver registry of Windows.
func List() []Device { return listFrom(windowsDir()) }

func windowsDir() string {
	if d := os.Getenv("WINDIR"); d != "" {
		return d
	}
	return `C:\Windows`
}

func listFrom(dir string) []Device {
	out := []Device{}
	main, err := readINI(filepath.Join(dir, "RP121032.INI"))
	if err != nil {
		return out
	}
	for _, drv := range splitList(main["rp1210support"]["apiimplementations"]) {
		if drv != filepath.Base(drv) || strings.ContainsAny(drv, `/\:`) {
			continue // a driver name, never a path
		}
		ini, err := readINI(filepath.Join(dir, drv+".INI"))
		if err != nil {
			continue
		}
		var devs []Device
		protos := map[int][]string{}
		for sec, kv := range ini {
			switch {
			case strings.HasPrefix(sec, "deviceinformation"):
				id, err := strconv.Atoi(kv["deviceid"])
				if err != nil {
					continue
				}
				name := kv["devicedescription"]
				if name == "" {
					name = kv["devicename"]
				}
				if name == "" {
					name = drv
				}
				devs = append(devs, Device{Driver: drv, ID: id, Name: name})
			case strings.HasPrefix(sec, "protocolinformation"):
				for _, d := range splitList(kv["devices"]) {
					if id, err := strconv.Atoi(d); err == nil {
						protos[id] = append(protos[id], kv["protocolstring"])
					}
				}
			}
		}
		for i := range devs {
			devs[i].Protocols = protos[devs[i].ID]
			sort.Strings(devs[i].Protocols)
		}
		sort.Slice(devs, func(a, b int) bool { return devs[a].ID < devs[b].ID })
		out = append(out, devs...)
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func readINI(path string) (map[string]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseINI(f)
}

// parseINI returns sections and keys in lower case.
func parseINI(r io.Reader) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	var cur map[string]string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == ';' {
			continue
		}
		if line[0] == '[' {
			name := strings.ToLower(strings.TrimSpace(strings.Trim(line, "[]")))
			if out[name] == nil {
				out[name] = map[string]string{}
			}
			cur = out[name]
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && cur != nil {
			cur[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out, sc.Err()
}
