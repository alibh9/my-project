package obd

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Reply is one message from one control unit.
type Reply struct {
	ECU  string
	Data []byte
}

func isHex(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789ABCDEFabcdef", c) {
			return false
		}
	}
	return s != ""
}

// parseReplies turns the adapter's text (headers on) into messages. Frames that
// are damaged or do not answer cmd are dropped.
func parseReplies(lines []string, protocol byte, cmd string) []Reply {
	want := hexBytes(cmd)
	if len(want) == 0 {
		return nil
	}
	answers := func(d []byte) bool {
		if len(d) < 1 || d[0] != want[0]+0x40 {
			return false
		}
		return len(want) < 2 || (len(d) > 1 && d[1] == want[1])
	}
	var out []Reply
	type partial struct {
		size int
		next byte
		data []byte
	}
	open := map[string]*partial{}
	for _, l := range lines {
		h := strings.ReplaceAll(l, " ", "")
		if !isHex(h) {
			continue
		}
		if protocol < 6 { // J1850, ISO 9141-2, KWP2000: 3 header bytes ... checksum
			b := hexBytes(h)
			if len(b) < 5 {
				continue
			}
			if protocol >= 3 {
				var sum byte
				for _, x := range b[:len(b)-1] {
					sum += x
				}
				if sum != b[len(b)-1] {
					continue
				}
			}
			if d := b[3 : len(b)-1]; answers(d) {
				out = append(out, Reply{fmt.Sprintf("%02X", b[2]), d})
			}
			continue
		}
		idLen := 3
		if protocol == 7 || protocol == 9 {
			idLen = 8
		}
		if len(h) <= idLen {
			continue
		}
		ecu, b := h[:idLen], hexBytes(h[idLen:])
		if len(b) < 2 {
			continue
		}
		switch b[0] >> 4 {
		case 0:
			if n := int(b[0]); n > 0 && n < len(b) && answers(b[1:1+n]) {
				out = append(out, Reply{ecu, b[1 : 1+n]})
			}
		case 1:
			open[ecu] = &partial{size: int(b[0]&15)<<8 | int(b[1]), next: 1, data: append([]byte{}, b[2:]...)}
		case 2:
			p := open[ecu]
			if p == nil {
				continue
			}
			if b[0]&15 != p.next {
				delete(open, ecu) // a frame was lost; half a message is worse than none
				continue
			}
			p.next = (p.next + 1) & 15
			p.data = append(p.data, b[1:]...)
			if len(p.data) >= p.size {
				if d := p.data[:p.size]; answers(d) {
					out = append(out, Reply{ecu, d})
				}
				delete(open, ecu)
			}
		}
	}
	return out
}

func hexBytes(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}

// decodeDTCs reads fault codes from service 03, 07 or 0A replies.
func decodeDTCs(replies []Reply, can bool) []string {
	seen := map[string]bool{}
	for _, r := range replies {
		d := r.Data[1:]
		if can && len(d) > 0 { // CAN puts the number of codes first
			n := int(d[0]) * 2
			d = d[1:]
			if n < len(d) {
				d = d[:n]
			}
		}
		for ; len(d) >= 2; d = d[2:] {
			if d[0] == 0 && d[1] == 0 {
				continue
			}
			seen[fmt.Sprintf("%c%d%X%02X", "PCBU"[d[0]>>6], d[0]>>4&3, d[0]&15, d[1])] = true
		}
	}
	out := []string{}
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// decodeVIN joins the VIN, which old protocols send in five numbered parts.
func decodeVIN(replies []Reply, can bool) string {
	var raw []byte
	if can {
		if len(replies) > 0 && len(replies[0].Data) > 3 {
			raw = replies[0].Data[3:]
		}
	} else {
		parts := append([]Reply{}, replies...)
		sort.SliceStable(parts, func(i, j int) bool {
			return len(parts[i].Data) > 2 && len(parts[j].Data) > 2 && parts[i].Data[2] < parts[j].Data[2]
		})
		for _, p := range parts {
			if len(p.Data) > 3 {
				raw = append(raw, p.Data[3:]...)
			}
		}
	}
	var sb strings.Builder
	for _, b := range raw {
		if b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' {
			sb.WriteByte(b)
		}
	}
	if sb.Len() != 17 {
		return ""
	}
	return sb.String()
}
