package core

import "github.com/dannyexmakina/fiisa-core"

func ConfigVerify(config string, terminal *fiisa.Terminal) *fiisa.Error {
	d, e := fiisa.LoadConfig(config)
	if e != nil {
		return e
	}
	return fiisa.Verify(d, terminal)
}
