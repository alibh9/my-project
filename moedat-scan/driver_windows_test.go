package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alibh9/my-project/moedat-scan/adapter"
)

// TestRealDriverCalls runs the program against testdll/fake_rp1210.c. Set
// MOEDAT_TEST_DLL to the folder that holds the built TESTRP32.dll.
func TestRealDriverCalls(t *testing.T) {
	dir := os.Getenv("MOEDAT_TEST_DLL")
	if dir == "" {
		t.Skip("MOEDAT_TEST_DLL is not set")
	}
	t.Setenv("PATH", dir+";"+os.Getenv("PATH"))
	ini := t.TempDir()
	for name, s := range map[string]string{
		"RP121032.INI": "[RP1210Support]\r\nAPIImplementations=TESTRP32\r\n",
		"TESTRP32.INI": "[DeviceInformation1]\r\nDeviceID=1\r\nDeviceDescription=Test\r\n",
	} {
		if err := os.WriteFile(filepath.Join(ini, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := os.Getenv("WINDIR")
	os.Setenv("WINDIR", ini)
	devs := adapter.List()
	os.Setenv("WINDIR", old)
	if len(devs) != 1 {
		t.Fatalf("adapters %+v", devs)
	}
	if _, err := adapter.Open(adapter.Device{Driver: "TESTRP32", ID: 9}); err == nil {
		t.Fatal("connected to a missing device")
	}
	c, err := adapter.Open(devs[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Links()) != 1 || c.Links()[0] != "J1939" || len(c.Problems()) != 1 {
		t.Fatalf("links %v problems %v", c.Links(), c.Problems())
	}
	s := newSession(c, "test", false)
	defer s.close()
	node := func() nodeView {
		if v := s.view(time.Now()); len(v.Nodes) == 1 {
			return v.Nodes[0]
		}
		return nodeView{}
	}
	waitFor(t, "data", func() bool {
		n := node()
		return len(n.Active) == 1 && len(n.Logged) == 1 && len(n.Values) >= 2 && n.Ident["الموديل"] == "TESTMODEL"
	})
	if n := node(); n.Active[0].Code != "110-3" || n.Logged[0].Code != "100-1" || !n.Lamps.Amber {
		t.Fatalf("%+v", n)
	}
	s.allowClear(true)
	if err := s.clear(0); err != nil {
		t.Fatal(err)
	}
	// the fake accepts clearing active codes and refuses the logged ones
	waitFor(t, "clear answer", func() bool { n := node(); return n.Clear == "refused" && len(n.Active) == 0 && len(n.Logged) == 1 })
}
