package main

import (
	"errors"

	"golang.org/x/sys/unix"
)

func renameExclusive(src, dst string) error {
	return unix.RenameatxNp(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_EXCL)
}

// exclusiveUnsupported reports whether renameExclusive failed because the
// filesystem lacks RENAME_EXCL, as exFAT and FAT do.
func exclusiveUnsupported(err error) bool {
	return errors.Is(err, unix.ENOTSUP)
}
