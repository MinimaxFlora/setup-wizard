// SPDX-License-Identifier: MIT
package system

import "syscall"

// freeBytes reports bytes available to unprivileged users (Bavail), the
// figure that decides whether an install can actually land on overlay.
func freeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
