package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// dropRoot gives the database file to PUID and PGID and continues as that user, the way images from linuxserver.io do.
// Without these variables, or when the container was started with --user, nothing changes.
func dropRoot(databasePath string) error {
	if os.Getuid() != 0 || os.Getenv("PUID") == "" && os.Getenv("PGID") == "" {
		return nil
	}
	uid, errUser := strconv.Atoi(envOr("PUID", "1000"))
	gid, errGroup := strconv.Atoi(envOr("PGID", "1000"))
	if errUser != nil || errGroup != nil || uid < 0 || gid < 0 {
		return fmt.Errorf("PUID and PGID must be numbers")
	}
	if databasePath != "" {
		folder := filepath.Dir(databasePath)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
		files, err := filepath.Glob(databasePath + "*")
		if err != nil {
			return err
		}
		for _, path := range append(files, folder) {
			if err := os.Lchown(path, uid, gid); err != nil {
				return fmt.Errorf("give %s to %d:%d: %w", path, uid, gid, err)
			}
		}
	}
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return fmt.Errorf("drop groups: %w", err)
	}
	if err := syscall.Setgid(gid); err != nil {
		return fmt.Errorf("switch to group %d: %w", gid, err)
	}
	if err := syscall.Setuid(uid); err != nil {
		return fmt.Errorf("switch to user %d: %w", uid, err)
	}
	return nil
}
