//go:build linux

package main

import (
	"errors"
	"os"

	"github.com/valentin-kaiser/go-core/apperror"
	"golang.org/x/sys/unix"
)

func openTrustedSpoolFile(dir, name string) (*os.File, error) {
	// O_PATH requires directory search permission, not permission to list it.
	dirFD, err := unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, apperror.NewErrorf("opening spool directory %q failed", dir).AddError(err)
	}

	fd, err := unix.Openat(dirFD, name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	closeDirErr := unix.Close(dirFD)
	if err != nil {
		return nil, errors.Join(err, closeDirErr)
	}
	f := os.NewFile(uintptr(fd), name)
	if closeDirErr != nil {
		return nil, errors.Join(apperror.NewErrorf("closing spool directory %q failed", dir).AddError(closeDirErr), f.Close())
	}
	info, err := f.Stat()
	if err != nil {
		return nil, errors.Join(apperror.NewErrorf("reading file state of spool file %q failed", name).AddError(err), f.Close())
	}
	if !info.Mode().IsRegular() {
		return nil, errors.Join(apperror.NewErrorf("spool input %q is not a regular file", name), f.Close())
	}
	return f, nil
}
