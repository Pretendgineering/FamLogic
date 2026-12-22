//go:build !linux

package backupdest

func isMountPoint(string) (bool, bool) { return false, false }

func isUnderMountRoot(string) bool { return false }
