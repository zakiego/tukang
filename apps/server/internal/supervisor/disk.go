package supervisor

import "syscall"

// freeBytes returns the space available to unprivileged users on the file
// system that holds path.
func freeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	// Field types differ between Linux and macOS, so convert both.
	return uint64(st.Bavail) * uint64(st.Bsize), nil //nolint:unconvert // int64 on Linux, uint32 on macOS
}
