package fiisa

import "path/filepath"

type Config struct {
	RootPath string
	RootDir  string
	RootName string

	Prerun []*Step
	Steps  []*Step

	OS, Arch   []string
	Env, Tools []string
	Limit      int64

	byName map[string]*Step
}

func (d *Config) StepByName(name string) (*Step, bool) {
	s, ok := d.byName[name]
	return s, ok
}

func LoadConfig(file string) (*Config, *Error) {
	f, e := parseConfig(file)
	if e != nil {
		return nil, e
	}
	s, e := loadSteps(f)
	if e != nil {
		return nil, e
	}
	return &Config{
		RootPath: f.source.absolutePath,
		RootDir:  f.dir,
		RootName: filepath.Base(f.source.absolutePath),
		Prerun:   s.prerun,
		Steps:    s.steps,
		OS:       values(f.requirement.os),
		Arch:     values(f.requirement.arch),
		Env:      values(f.requirement.env),
		Tools:    values(f.requirement.tools),
		Limit:    f.limit,
		byName:   s.byName,
	}, nil
}
