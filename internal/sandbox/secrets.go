package sandbox

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

type fileID struct {
	device, inode uint64
	changed       syscall.Timespec
}

type secrets map[string]fileID

func findSecrets(dir string, hidden func(string) bool) (secrets, error) {
	found := secrets{}
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, walkErr error) error {
		if name == dir {
			return walkErr
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		if walkErr == nil && (entry.Type()&fs.ModeSymlink != 0 || !hidden(filepath.ToSlash(rel))) {
			return nil
		}
		info, err := os.Lstat(name)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		stat := info.Sys().(*syscall.Stat_t)
		found[filepath.ToSlash(rel)] = fileID{uint64(stat.Dev), stat.Ino, stat.Ctim}
		if info.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	return found, err
}
