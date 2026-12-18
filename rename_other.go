//go:build !darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// A hard link atomically claims the destination without overwriting it.
func renameExclusive(src, dst string) error {
	if err := os.Link(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		return fmt.Errorf("destination created but could not remove source: %w", err)
	}
	return nil
}

// exclusiveUnsupported reports whether renameExclusive failed because the
// filesystem cannot create hard links. link(2) reports this as EPERM.
func exclusiveUnsupported(err error) bool {
	return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ENOTSUP)
}
