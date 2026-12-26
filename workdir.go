package fiisa

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
)

const TempPrefix = ".fiisa-tmp-"

const configNameFileName = "config"

const lockFileName = "lock"

const logsDirName = "logs"

const randomFormat = "%0*d"

type WorkDir struct {
	Root     string
	RootDir  string
	rootName string
}

func CacheRoot(d *Config, dir string) (string, *Error) {
	if dir == "" {
		return filepath.Join(d.RootDir, fiisaDirName), nil
	}
	absolutePath, err := filepath.Abs(dir)
	if err != nil {
		return "", &Error{Code: CodeFiisaDirCreateFailed, Err: errors.New(MessageFiisaDirCreateFailed), Detail: DetailOSError(dir, err), Hint: HintsFor(CodeFiisaDirCreateFailed, HintKeyPath, dir)}
	}
	return filepath.Join(absolutePath, fiisaDirName), nil
}

func NewWorkDir(d *Config, cacheRoot string) *WorkDir {
	return &WorkDir{
		Root:     filepath.Join(cacheRoot, configKey(d.RootName)),
		RootDir:  d.RootDir,
		rootName: d.RootName,
	}
}

func (w *WorkDir) ConfigNameFile() string { return filepath.Join(w.Root, configNameFileName) }

func (w *WorkDir) LockFile() string { return filepath.Join(w.Root, lockFileName) }

func (w *WorkDir) LogsDir() string { return filepath.Join(w.Root, logsDirName) }

func (w *WorkDir) FootprintDir(footprint string) string {
	return filepath.Join(w.Root, footprint)
}

func (w *WorkDir) PrerunDir(name string) string {
	return filepath.Join(w.Root, PrerunID(name))
}

func PrerunID(name string) string {
	return hashBytes([]byte(name))
}

func (w *WorkDir) Display(absolutePath string) string {
	relative, err := filepath.Rel(w.RootDir, absolutePath)
	if err != nil || relative == ParentDirName || strings.HasPrefix(relative, ParentDirName+string(filepath.Separator)) {
		return absolutePath
	}
	return filepath.ToSlash(relative)
}

func (w *WorkDir) Prepare() (*fileLock, *Error) {
	if err := os.MkdirAll(w.Root, 0o777); err != nil {
		return nil, &Error{Code: CodeFiisaDirCreateFailed, Err: errors.New(MessageFiisaDirCreateFailed), Detail: DetailOSError(w.Display(w.Root), err), Hint: HintsFor(CodeFiisaDirCreateFailed, HintKeyPath, w.Display(w.Root))}
	}
	lock, busy, err := acquireLock(w.LockFile())
	if busy {
		return nil, &Error{Code: CodeLockAcquisitionFailed, Err: errors.New(MessageLockAcquisitionFailed), Detail: w.Display(w.LockFile()), Hint: HintsFor(CodeLockAcquisitionFailed, hintKeyFile, w.rootName)}
	}
	if err != nil {
		return nil, &Error{Code: CodeFiisaDirCreateFailed, Err: errors.New(MessageFiisaDirCreateFailed), Detail: DetailOSError(w.Display(w.LockFile()), err), Hint: HintsFor(CodeFiisaDirCreateFailed, HintKeyPath, w.Display(w.LockFile()))}
	}
	current, readError := os.ReadFile(w.ConfigNameFile())
	if readError != nil || string(current) != w.rootName {
		if err := w.WriteAtomic(w.ConfigNameFile(), func(writer io.Writer) error {
			_, err := io.WriteString(writer, w.rootName)
			return err
		}); err != nil {
			lock.Release()
			return nil, &Error{Code: CodeFiisaDirCreateFailed, Err: errors.New(MessageFiisaDirCreateFailed), Detail: DetailOSError(w.Display(w.ConfigNameFile()), err), Hint: HintsFor(CodeFiisaDirCreateFailed, HintKeyPath, w.Display(w.ConfigNameFile()))}
		}
	}
	return lock, nil
}

func RandomSuffix(digits int) string {
	maximum := big.NewInt(1)
	for i := 0; i < digits; i++ {
		maximum.Mul(maximum, big.NewInt(10))
	}
	n, err := rand.Int(rand.Reader, maximum)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf(randomFormat, digits, n)
}

func (w *WorkDir) WriteAtomic(target string, write func(io.Writer) error) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return err
	}
	f, err := createTemp(dir)
	if err != nil {
		return err
	}
	temp := f.Name()
	if err := write(f); err != nil {
		f.Close()
		os.Remove(temp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, target); err != nil {
		os.Remove(temp)
		return err
	}
	return nil
}

func FileSize(p string) int64 {
	status, err := os.Lstat(p)
	if err != nil || !status.Mode().IsRegular() {
		return 0
	}
	return status.Size()
}

func DirSize(root string) int64 {
	var total int64
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if status, err := d.Info(); err == nil {
				total += status.Size()
			}
		}
		return nil
	})
	return total
}

func configKey(name string) string {
	return hashBytes([]byte(name))
}

func createTemp(dir string) (*os.File, error) {
	for {
		p := filepath.Join(dir, TempPrefix+RandomSuffix(12))
		f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return f, err
	}
}
