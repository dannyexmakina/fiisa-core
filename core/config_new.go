package core

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"

	"github.com/dannyexmakina/fiisa-core"
)

const newFileName = "fiisa.yml"

const newFileMode = 0o666

//go:embed assets/config/new.yml
var skeleton string

func ConfigNew() *fiisa.Error {
	directory, err := os.Getwd()
	if err != nil {
		return &fiisa.Error{Code: fiisa.CodeConfigFileCreateFailed, Err: errors.New(fiisa.MessageConfigFileCreateFailed), Detail: fiisa.DetailOSError(newFileName, err), Hint: fiisa.HintsFor(fiisa.CodeConfigFileCreateFailed, fiisa.HintKeyPath, newFileName)}
	}
	path := filepath.Join(directory, newFileName)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, newFileMode)
	if errors.Is(err, os.ErrExist) {
		return &fiisa.Error{Code: fiisa.CodeConfigFileExists, Err: errors.New(fiisa.MessageConfigFileExists), Detail: path, Hint: fiisa.HintsFor(fiisa.CodeConfigFileExists, fiisa.HintKeyPath, path)}
	}
	if err != nil {
		return &fiisa.Error{Code: fiisa.CodeConfigFileCreateFailed, Err: errors.New(fiisa.MessageConfigFileCreateFailed), Detail: fiisa.DetailOSError(path, err), Hint: fiisa.HintsFor(fiisa.CodeConfigFileCreateFailed, fiisa.HintKeyPath, path)}
	}
	_, writeError := file.WriteString(skeleton)
	closeError := file.Close()
	if err = errors.Join(writeError, closeError); err != nil {
		os.Remove(path)
		return &fiisa.Error{Code: fiisa.CodeConfigFileCreateFailed, Err: errors.New(fiisa.MessageConfigFileCreateFailed), Detail: fiisa.DetailOSError(path, err), Hint: fiisa.HintsFor(fiisa.CodeConfigFileCreateFailed, fiisa.HintKeyPath, path)}
	}
	return nil
}
