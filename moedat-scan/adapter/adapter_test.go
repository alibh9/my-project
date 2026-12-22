package adapter

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListFrom(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("RP121032.INI", "[RP1210Support]\r\nAPIImplementations=ABC32, ../evil,MISSING\r\n")
	write("ABC32.INI", "[VendorInformation]\nName=X\n[DeviceInformation1]\nDeviceID=2\nDeviceDescription=Adapter 3, USB\n"+
		"[ProtocolInformation1]\nProtocolString=J1939\nDevices=1,2\n[ProtocolInformation2]\nProtocolString=CDL\nDevices=2\n")
	d := listFrom(dir)
	if len(d) != 1 || d[0].Driver != "ABC32" || d[0].ID != 2 || d[0].Name != "Adapter 3, USB" ||
		len(d[0].Protocols) != 2 || d[0].Protocols[0] != "CDL" {
		t.Fatalf("%+v", d)
	}
	if d := listFrom(t.TempDir()); d == nil || len(d) != 0 {
		t.Fatalf("no drivers: %+v", d)
	}
}
