//go:build !linux && !darwin

package syshealth

// Statfs is not available here: the disk check is unknown.
func Statfs(string) (Usage, error) { return Usage{}, ErrUnsupported }
