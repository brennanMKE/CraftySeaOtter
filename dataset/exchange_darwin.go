package dataset

import "golang.org/x/sys/unix"

// exchange swaps two directories in one atomic step.
func exchange(a, b string) error { return unix.RenamexNp(a, b, unix.RENAME_SWAP) }
