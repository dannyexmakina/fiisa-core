package core

import "github.com/dannyexmakina/fiisa-core"

func Run(config string, dir string, args []string, terminal *fiisa.Terminal, interrupt *fiisa.Interrupt) *fiisa.Error {
	d, e := fiisa.LoadConfig(config)
	if e != nil {
		return e
	}
	return fiisa.Run(d, dir, args, terminal, interrupt)
}
