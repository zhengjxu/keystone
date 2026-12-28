//go:build !darwin && !linux

package main

import (
	"errors"
	"os"
)

const canSwap = false

func renameSwap(*os.Root, string, string) error { return errors.ErrUnsupported }
func renameNew(*os.Root, string, string) error  { return errors.ErrUnsupported }
func removeDir(*os.Root, string) error          { return errors.ErrUnsupported }
func removeFile(*os.Root, string) error         { return errors.ErrUnsupported }
