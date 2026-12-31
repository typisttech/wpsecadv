package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
)

// replace runs under the refresh lock. Move the old lookup aside before
// replacing the JSON so an interrupted refresh cannot build a stale list.
func replace(root *os.Root, data, lookup []byte) error {
	dir := ".refresh-" + rand.Text()
	if err := root.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			_ = root.RemoveAll(dir)
		}
	}()
	nextGo, nextJSON := dir+"/"+dst, dir+"/"+history
	if err := root.WriteFile(nextGo, lookup, 0o600); err != nil {
		return fmt.Errorf("stage slugs: %w", err)
	}
	if data == nil {
		if err := root.Rename(nextGo, dst); err != nil {
			return fmt.Errorf("rebuild slugs: %w", err)
		}
		return nil
	}
	if err := root.WriteFile(nextJSON, data, 0o600); err != nil {
		return fmt.Errorf("stage observations: %w", err)
	}
	return install(root, dir, &keep)
}

func install(root *os.Root, dir string, keep *bool) error {
	oldGo, oldJSON := dir+"/old.go", dir+"/old.json"
	info, err := root.Lstat(dst)
	if err != nil {
		return fmt.Errorf("check slug list (use -offline to rebuild): %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", dst)
	}
	if err := root.Link(history, oldJSON); err != nil {
		return fmt.Errorf("back up observations: %w", err)
	}
	if err := root.Rename(dst, oldGo); err != nil {
		return fmt.Errorf("back up slugs: %w", err)
	}
	restore := func(src, name string) error {
		if rollback := root.Rename(src, name); rollback != nil {
			*keep = true
			return fmt.Errorf("restore %s from %s: %w", name, src, rollback)
		}
		return nil
	}
	if err := root.Rename(dir+"/"+history, history); err != nil {
		return errors.Join(err, restore(oldGo, dst))
	}
	if err := root.Rename(dir+"/"+dst, dst); err != nil {
		if rollback := restore(oldJSON, history); rollback != nil {
			return errors.Join(err, rollback)
		}
		return errors.Join(err, restore(oldGo, dst))
	}
	return nil
}
