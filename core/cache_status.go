package core

import (
	"fmt"
	"os"
	"strings"

	"github.com/dannyexmakina/fiisa-core"
)

const noLimit = "none"

const configPrefix = "config: "

const dirPrefix = "dir: "

const statusLineFormat = "- %s: %s %s\n"

const totalPrefix = "total: "

const limitPrefix = " / limit: "

func CacheStatus(config string, dir string, terminal *fiisa.Terminal) *fiisa.Error {
	d, e := fiisa.LoadConfig(config)
	if e != nil {
		return e
	}
	cacheRoot, e := fiisa.CacheRoot(d, dir)
	if e != nil {
		return e
	}
	return printStatus(d, fiisa.NewWorkDir(d, cacheRoot), terminal)
}

func printStatus(d *fiisa.Config, w *fiisa.WorkDir, terminal *fiisa.Terminal) *fiisa.Error {
	configName := d.RootName
	if b, err := os.ReadFile(w.ConfigNameFile()); err == nil {
		configName = string(b)
	}
	var b strings.Builder
	b.WriteString(configPrefix + configName + fiisa.Newline)
	b.WriteString(dirPrefix + w.Display(w.Root) + fiisa.Newline)
	for _, s := range d.Steps {
		footprint := fiisa.StepFootprint(d.RootDir, s)
		dir := w.FootprintDir(footprint)
		if status, err := os.Stat(dir); err != nil || !status.IsDir() {
			continue
		}
		b.WriteString(fmt.Sprintf(statusLineFormat, s.Name, footprint, fiisa.FormatSize(fiisa.DirSize(dir))))
	}
	limit := noLimit
	if d.Limit > 0 {
		limit = fiisa.FormatSize(d.Limit)
	}
	b.WriteString(totalPrefix + fiisa.FormatSize(fiisa.DirSize(w.Root)) + limitPrefix + limit + fiisa.Newline)
	terminal.Stdout([]byte(b.String()))
	return nil
}
