//go:build !linux

package fingerprint

import "errors"

// ErrNotSupported is returned on platforms without device and inode numbers.
var ErrNotSupported = errors.New("fingerprint: device and inode are only available on Linux")

// DeviceInode returns ErrNotSupported on non-Linux platforms.
func DeviceInode(_ string) (deviceID, inodeNum uint64, err error) {
	return 0, 0, ErrNotSupported
}
