//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func openTrustedSpoolFile(dir, name string) (*os.File, error) {
	// O_PATH requires directory search permission, not permission to list it.
	dirFD, err := unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open spool directory: %w", err)
	}

	fd, err := unix.Openat(dirFD, name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	closeDirErr := unix.Close(dirFD)
	if err != nil {
		return nil, errors.Join(err, closeDirErr)
	}
	f := os.NewFile(uintptr(fd), name)
	if closeDirErr != nil {
		return nil, errors.Join(fmt.Errorf("close spool directory: %w", closeDirErr), f.Close())
	}
	info, err := f.Stat()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("stat spool file: %w", err), f.Close())
	}
	if !info.Mode().IsRegular() {
		return nil, errors.Join(errors.New("spool input is not a regular file"), f.Close())
	}
	return f, nil
}
