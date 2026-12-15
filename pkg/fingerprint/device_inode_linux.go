//go:build linux

package fingerprint

import "golang.org/x/sys/unix"

// DeviceInode returns the device and inode number of the file at path. Symlinks
// are followed.
func DeviceInode(path string) (deviceID, inodeNum uint64, err error) {
	var stat unix.Stat_t
	err = unix.Stat(path, &stat)
	if err != nil {
		return 0, 0, err
	}

	return stat.Dev, stat.Ino, nil
}
