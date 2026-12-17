//go:build !darwin

package snapshot

import "errors"

func clone(from, to string) error { return errors.ErrUnsupported }
