//go:build !darwin

package main

import (
	"fmt"
	"os"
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
