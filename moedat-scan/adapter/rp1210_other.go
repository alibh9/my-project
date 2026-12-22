//go:build !windows

package adapter

import "errors"

// Open works on Windows only, where the adapter drivers exist.
func Open(Device) (Conn, error) {
	return nil, errors.New("الوصلات تشتغل على ويندوز بس")
}
