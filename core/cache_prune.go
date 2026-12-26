package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dannyexmakina/fiisa-core"
)

const configFormat = "config: %s\n"

const dirFormat = "dir: %s\n"

const removedLineFormat = "- %s: %s %s\n"

const totalFormat = "total: %s\n"

const deletedName = "deleted"

type remover struct {
	size        int64
	w           *fiisa.WorkDir
	interrupted func() bool
}

func CachePrune(config string, dir string, steps []string, all bool, terminal *fiisa.Terminal, interrupted func() bool) *fiisa.Error {
	d, e := fiisa.LoadConfig(config)
	if e != nil {
		return e
	}
	cacheRoot, e := fiisa.CacheRoot(d, dir)
	if e != nil {
		return e
	}
	return pruneCache(d, fiisa.NewWorkDir(d, cacheRoot), steps, all, terminal, interrupted)
}

func (r *remover) removeTree(p string) (int64, error) {
	size := fiisa.DirSize(p)
	r.size += size
	return size, os.RemoveAll(p)
}

func removeFailed(w *fiisa.WorkDir, p string, err error) *fiisa.Error {
	d := w.Display(p)
	return &fiisa.Error{Code: fiisa.CodeCacheRemoveFailed, Err: errors.New(fiisa.MessageCacheRemoveFailed), Detail: fiisa.DetailOSError(d, err), Hint: fiisa.HintsFor(fiisa.CodeCacheRemoveFailed, fiisa.HintKeyPath, d)}
}

func pruneCache(d *fiisa.Config, w *fiisa.WorkDir, steps []string, all bool, terminal *fiisa.Terminal, interrupted func() bool) *fiisa.Error {
	lock, e := w.Prepare()
	if e != nil {
		return e
	}
	defer lock.Release()
	children, err := os.ReadDir(w.Root)
	if err != nil {
		p := w.Display(w.Root)
		return &fiisa.Error{Code: fiisa.CodeCacheReadFailed, Err: errors.New(fiisa.MessageCacheReadFailed), Detail: fiisa.DetailOSError(p, err), Hint: fiisa.HintsFor(fiisa.CodeCacheReadFailed, fiisa.HintKeyPath, p)}
	}
	names := map[string]string{}
	var known []string
	for _, s := range d.Prerun {
		id := fiisa.PrerunID(s.Name)
		names[id] = s.Name
		known = append(known, id)
	}
	for _, s := range d.Steps {
		footprint := fiisa.StepFootprint(d.RootDir, s)
		names[footprint] = s.Name
		known = append(known, footprint)
	}
	keep := map[string]bool{}
	switch {
	case all:
		keep[filepath.Base(w.ConfigNameFile())] = true
		keep[filepath.Base(w.LockFile())] = true
	case len(steps) > 0:
		targets := map[string]bool{}
		for _, s := range d.Steps {
			if fiisa.ContainsString(steps, s.Name) {
				targets[fiisa.StepFootprint(d.RootDir, s)] = true
			}
		}
		for _, c := range children {
			if !targets[c.Name()] {
				keep[c.Name()] = true
			}
		}
	default:
		for _, id := range known {
			keep[id] = true
		}
	}
	r := &remover{w: w, interrupted: interrupted}
	removed := map[string]int64{}
	var unused []string
	for _, c := range children {
		name := c.Name()
		folder := c.IsDir() && fiisa.HashPattern.MatchString(name)
		if keep[name] || (!all && !folder) {
			continue
		}
		if interrupted() {
			return fiisa.InterruptedError()
		}
		p := filepath.Join(w.Root, name)
		size, err := r.removeTree(p)
		if err != nil {
			return removeFailed(w, p, err)
		}
		if !folder {
			continue
		}
		removed[name] = size
		if _, ok := names[name]; !ok {
			unused = append(unused, name)
		}
	}
	if !all && len(steps) == 0 {
		if ee := r.removeTemps(); ee != nil {
			return ee
		}
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf(configFormat, d.RootName))
	b.WriteString(fmt.Sprintf(dirFormat, w.Display(w.Root)))
	for _, id := range known {
		if size, ok := removed[id]; ok {
			b.WriteString(fmt.Sprintf(removedLineFormat, names[id], id, fiisa.FormatSize(size)))
		}
	}
	sort.Strings(unused)
	for _, id := range unused {
		b.WriteString(fmt.Sprintf(removedLineFormat, deletedName, id, fiisa.FormatSize(removed[id])))
	}
	b.WriteString(fmt.Sprintf(totalFormat, fiisa.FormatSize(r.size)))
	terminal.Stdout([]byte(b.String()))
	return nil
}

func (r *remover) removeTemps() *fiisa.Error {
	var temps []string
	filepath.WalkDir(r.w.Root, func(p string, dirEntry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if strings.HasPrefix(dirEntry.Name(), fiisa.TempPrefix) {
			temps = append(temps, p)
			if dirEntry.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	for _, p := range temps {
		if r.interrupted() {
			return fiisa.InterruptedError()
		}
		if _, err := r.removeTree(p); err != nil {
			return removeFailed(r.w, p, err)
		}
	}
	return nil
}
