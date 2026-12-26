package fiisa

import (
	"errors"
	"os/exec"
	"path/filepath"
)

const hintKeySubcommand = "subcommand"

const subcommandPrefix = "fiisa-"

const subcommandCurrentFlag = "--current"

const subcommandPreviousFlag = "--prev"

const subcommandCacheDirFlag = "--cachedir"

func resolveSubcommand(name string) (*program, *Error) {
	p, err := exec.LookPath(subcommandPrefix + name)
	if err != nil {
		return nil, &Error{Code: CodeSubcommandNotFound, Err: errors.New(MessageSubcommandNotFound), Detail: name, Hint: HintsFor(CodeSubcommandNotFound, hintKeySubcommand, name)}
	}
	return &program{path: p, display: p}, nil
}

func subcommandArgs(subcommand *program, stepDir string, previous *previousReference) (*program, []string) {
	args := []string{subcommandCurrentFlag, filepath.Base(stepDir)}
	if previous != nil {
		args = append(args, subcommandPreviousFlag, filepath.Base(previous.dir))
	}
	args = append(args, subcommandCacheDirFlag, filepath.Dir(stepDir))
	return subcommand, args
}
