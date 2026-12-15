// Package fingerprint identifies files by content hash and by device and inode.
// metad records both when a document is opened, metafilter compares them at
// print time.
package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"

	"github.com/valentin-kaiser/go-core/apperror"
)

// HashReader returns the hex encoded SHA-256 of everything r yields.
func HashReader(r io.Reader) (string, error) {
	h := sha256.New()
	_, err := io.Copy(h, r)
	if err != nil {
		return "", apperror.NewError("hashing content failed").AddError(err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// HashFile returns the hex encoded SHA-256 of the file at path.
func HashFile(path string) (hash string, err error) {
	f, err := os.Open(path) // #nosec G304 -- path is supplied by the watcher.
	if err != nil {
		return "", apperror.NewErrorf("opening file %q failed", path).AddError(err)
	}
	defer func() {
		closeErr := f.Close()
		if closeErr != nil {
			hash = ""
			err = errors.Join(err, apperror.NewErrorf("closing file %q failed", path).AddError(closeErr))
		}
	}()

	hash, err = HashReader(f)
	if err != nil {
		return "", apperror.NewErrorf("hashing file %q failed", path).AddError(err)
	}
	return hash, nil
}
