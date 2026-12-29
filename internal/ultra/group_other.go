//go:build !linux

package ultra

import "os"

func nativeGroup(_ *os.File, _ int) bool { return false }
