package link

import (
	"errors"
	"io"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
	"tinygo.org/x/bluetooth"
)

// Find lists Bluetooth and USB serial ports first, then nearby BLE adapters.
// Built-in ports are left alone, since something else may be using them.
func Find(log func(string)) []Candidate {
	var out []Candidate
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		names, _ := k.ReadValueNames(-1)
		sort.Strings(names)
		for _, n := range names {
			port, _, err := k.GetStringValue(n)
			if err != nil {
				continue
			}
			u := strings.ToUpper(n)
			log("port " + port + " = " + n)
			switch {
			case strings.Contains(u, "BTHMODEM"):
				out = append(out, serialCandidate(port, "Bluetooth", 38400))
			case strings.Contains(u, "VCP"), strings.Contains(u, "USB"), strings.Contains(u, "SILAB"), strings.Contains(u, "PROLIFIC"):
				out = append(out, serialCandidate(port, "USB", 38400), serialCandidate(port, "USB", 115200))
			}
		}
	}
	return append(out, findBLE(log)...)
}

var adapterNames = []string{"OBD", "VLINK", "V-LINK", "VGATE", "ICAR", "ELM", "VEEPEAK", "KONNWEI", "CARISTA", "UNICARSCAN"}

func findBLE(log func(string)) []Candidate {
	a := bluetooth.DefaultAdapter
	if err := a.Enable(); err != nil {
		log("BLE: " + err.Error())
		return nil
	}
	found := map[string]bluetooth.ScanResult{}
	stop := time.AfterFunc(8*time.Second, func() { a.StopScan() })
	defer stop.Stop()
	err := a.Scan(func(_ *bluetooth.Adapter, r bluetooth.ScanResult) {
		u := strings.ToUpper(r.LocalName())
		for _, n := range adapterNames {
			if strings.Contains(u, n) {
				found[r.Address.String()] = r
			}
		}
	})
	if err != nil {
		log("BLE scan: " + err.Error())
	}
	var out []Candidate
	for _, r := range found {
		log("BLE adapter " + r.LocalName())
		out = append(out, Candidate{r.LocalName() + " (Bluetooth LE)", func() (io.ReadWriteCloser, error) { return openBLE(a, r) }})
	}
	return out
}

type bleConn struct {
	dev bluetooth.Device
	tx  bluetooth.DeviceCharacteristic
	ack bool
	r   *io.PipeReader
	w   *io.PipeWriter
	q   chan []byte
}

// GATT characteristic property bits, from the Bluetooth specification.
const (
	propWriteNoResponse = 0x04
	propWrite           = 0x08
	propNotify          = 0x10
	propIndicate        = 0x20
)

// openBLE picks the vendor service that has both a notifying and a writable
// characteristic, since every brand of adapter uses its own numbers.
func openBLE(a *bluetooth.Adapter, r bluetooth.ScanResult) (io.ReadWriteCloser, error) {
	dev, err := a.Connect(r.Address, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, err
	}
	services, err := dev.DiscoverServices(nil)
	if err != nil {
		dev.Disconnect()
		return nil, err
	}
	for _, s := range services {
		if id := s.UUID(); id.Is16Bit() && id.Get16Bit() >= 0x1800 && id.Get16Bit() < 0x18F0 {
			continue // standard services: device name, battery and so on
		}
		chars, err := s.DiscoverCharacteristics(nil)
		if err != nil {
			continue
		}
		var rx, tx *bluetooth.DeviceCharacteristic
		for i := range chars {
			p := chars[i].Properties()
			if rx == nil && p&(propNotify|propIndicate) != 0 {
				rx = &chars[i]
			}
			if p&(propWrite|propWriteNoResponse) != 0 && (tx == nil || tx == rx) {
				tx = &chars[i]
			}
		}
		if rx == nil || tx == nil {
			continue
		}
		pr, pw := io.Pipe()
		c := &bleConn{dev: dev, tx: *tx, ack: tx.Properties()&propWriteNoResponse == 0, r: pr, w: pw, q: make(chan []byte, 256)}
		go func() {
			for b := range c.q {
				if _, err := pw.Write(b); err != nil {
					return
				}
			}
		}()
		err = rx.EnableNotifications(func(b []byte) {
			select {
			case c.q <- append([]byte{}, b...):
			default: // reader is gone
			}
		})
		if err != nil {
			pw.Close()
			continue
		}
		return c, nil
	}
	dev.Disconnect()
	return nil, errors.New("no serial-like service on this Bluetooth device")
}

func (c *bleConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *bleConn) Write(p []byte) (int, error) {
	for i := 0; i < len(p); i += 20 { // 20 bytes fit in the smallest BLE packet
		chunk := p[i:min(i+20, len(p))]
		var err error
		if c.ack {
			_, err = c.tx.Write(chunk)
		} else {
			_, err = c.tx.WriteWithoutResponse(chunk)
		}
		if err != nil {
			return i, err
		}
	}
	return len(p), nil
}

func (c *bleConn) Close() error {
	c.r.Close()
	c.w.Close()
	return c.dev.Disconnect()
}
