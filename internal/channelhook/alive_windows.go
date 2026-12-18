package channelhook

// The pid a POSIX shell gives the hook on Windows is not a Windows pid, so it cannot be checked.
func processAlive(int) bool { return true }
