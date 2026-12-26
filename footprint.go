package fiisa

import (
	"crypto/sha256"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fxamacker/cbor/v2"
	"github.com/google/uuid"
	yaml "go.yaml.in/yaml/v4"
)

const (
	kindOther entryKindType = iota
	kindFile
	kindDir
)

const readErrorSeparator = ": "

var footprintEncoding = newFootprintEncoding()

type ReadError struct {
	Path string
	Err  error
}

type entryKindType int

type stepConfig struct {
	_          struct{} `cbor:",toarray"`
	Name       string
	Run        []string
	Args       []string
	Sources    []string
	Dir        string
	Output     string
	Subcommand string
	Fields     map[string]any
}

func (e *ReadError) Error() string { return e.Path + readErrorSeparator + e.Err.Error() }

func (e *ReadError) Unwrap() error { return e.Err }

func newFootprintEncoding() cbor.EncMode {
	options := cbor.CoreDetEncOptions()
	options.NilContainers = cbor.NilContainerAsEmpty
	encoding, err := options.EncMode()
	if err != nil {
		panic(err)
	}
	return encoding
}

func footprintBytes(v any) []byte {
	b, err := footprintEncoding.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func stepConfigValue(rootDir string, s *Step) stepConfig {
	run := make([]string, len(s.Run))
	copy(run, s.Run)
	if len(run) > 0 && hasPathSeparator(run[0]) {
		run[0] = cleanProgram(rootDir, s)
	}
	clean := func(list []string) []string {
		out := make([]string, len(list))
		for i, p := range list {
			out[i] = resolvePattern(rootDir, s.file.dir, p)
		}
		return out
	}
	output := ""
	if s.Output != "" {
		output = rootRelative(rootDir, s.Output)
	}
	return stepConfig{
		Name:       s.Name,
		Run:        run,
		Args:       s.Args,
		Sources:    clean(s.Sources),
		Dir:        rootRelative(rootDir, s.Dir),
		Output:     output,
		Subcommand: s.Subcommand,
		Fields:     subcommandFields(s),
	}
}

func subcommandFields(s *Step) map[string]any {
	out := map[string]any{}
	for _, keyValue := range mapping(s.node) {
		if !stepKeys[keyValue[0].Value] {
			out[keyValue[0].Value] = nodeValue(keyValue[1])
		}
	}
	return out
}

func nodeValue(n *yaml.Node) any {
	switch n.Kind {
	case yaml.SequenceNode:
		out := make([]any, len(n.Content))
		for i, c := range n.Content {
			out[i] = nodeValue(c)
		}
		return out
	case yaml.MappingNode:
		out := map[string]any{}
		for _, keyValue := range mapping(n) {
			out[keyValue[0].Value] = nodeValue(keyValue[1])
		}
		return out
	}
	return n.Value
}

func programPath(s *Step) string {
	p := filepath.FromSlash(s.Run[0])
	if IsAbsolutePath(s.Run[0]) {
		return filepath.Clean(p)
	}
	return filepath.Join(s.file.dir, p)
}

func cleanProgram(rootDir string, s *Step) string {
	if IsAbsolutePath(s.Run[0]) {
		return filepath.ToSlash(programPath(s))
	}
	return rootRelative(rootDir, programPath(s))
}

func StepFootprint(rootDir string, s *Step) string {
	elements := [2]string{
		hashBytes(footprintBytes(stepConfigValue(rootDir, s))),
		hashBytes(footprintBytes(mergedEnv(s))),
	}
	return hashBytes(footprintBytes(elements))
}

func mergedEnv(s *Step) map[string]string {
	out := map[string]string{}
	for _, e := range s.Env {
		out[e.Name] = e.Value
	}
	return out
}

func usedOutputs(s *Step) []string {
	var out []string
	for _, a := range s.Args {
		var channel string
		switch a {
		case referenceStdout:
			channel = channelStdout
		case referenceStderr:
			channel = channelStderr
		case referenceCode:
			channel = channelCode
		default:
			continue
		}
		if !ContainsString(out, channel) {
			out = append(out, channel)
		}
	}
	return out
}

func rootRelative(rootDir, absolutePath string) string {
	relative, err := filepath.Rel(rootDir, absolutePath)
	if err != nil {
		return filepath.ToSlash(absolutePath)
	}
	return filepath.ToSlash(relative)
}

func resolvePattern(rootDir, fileDir, pattern string) string {
	return rootRelative(rootDir, filepath.Join(fileDir, filepath.FromSlash(pattern)))
}

func globMatch(rootDir, pattern string) ([]string, error) {
	if pattern == currentDirName || pattern == "" {
		return nil, nil
	}
	found := map[string]bool{}
	if err := globWalk(rootDir, "", strings.Split(pattern, Slash), found); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(found))
	for p := range found {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

func globWalk(dir, relative string, elements []string, found map[string]bool) error {
	e, rest := elements[0], elements[1:]
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &ReadError{Path: dir, Err: err}
	}
	join := func(name string) string {
		if relative == "" {
			return name
		}
		return relative + Slash + name
	}
	for _, entry := range entries {
		name := entry.Name()
		absolutePath := filepath.Join(dir, name)
		kind, err := entryKind(absolutePath, entry)
		if err != nil {
			return err
		}
		if kind == kindDir && name == fiisaDirName {
			continue
		}
		if e == recursiveWildcard {
			if kind == kindDir {
				if err := globWalk(absolutePath, join(name), elements, found); err != nil {
					return err
				}
			} else if kind == kindFile && len(rest) == 0 {
				found[join(name)] = true
			}
			continue
		}
		ok, _ := path.Match(e, name)
		if !ok {
			continue
		}
		if len(rest) == 0 {
			if kind == kindFile {
				found[join(name)] = true
			}
		} else if kind == kindDir {
			if err := globWalk(absolutePath, join(name), rest, found); err != nil {
				return err
			}
		}
	}
	if e == recursiveWildcard && len(rest) > 0 {
		return globWalk(dir, relative, rest, found)
	}
	return nil
}

func entryKind(absolutePath string, entry fs.DirEntry) (entryKindType, error) {
	t := entry.Type()
	switch {
	case t.IsRegular():
		return kindFile, nil
	case t.IsDir():
		return kindDir, nil
	case t&fs.ModeSymlink != 0:
		status, err := os.Stat(absolutePath)
		if err != nil {
			if os.IsNotExist(err) {
				return kindOther, nil
			}
			return kindOther, &ReadError{Path: absolutePath, Err: err}
		}
		if status.Mode().IsRegular() {
			return kindFile, nil
		}
		return kindOther, nil
	}
	return kindOther, nil
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	var u uuid.UUID
	copy(u[:], sum[:])
	u[6] = (u[6] & 0x0f) | 0x80
	u[8] = (u[8] & 0x3f) | 0x80
	return u.String()
}

func matchPatterns(rootDir string, s *Step, patterns []string) ([]string, []string, error) {
	seen := map[string]bool{}
	var paths, empty []string
	for _, p := range patterns {
		m, err := globMatch(rootDir, resolvePattern(rootDir, s.file.dir, p))
		if err != nil {
			return nil, nil, err
		}
		if len(m) == 0 {
			empty = append(empty, p)
		}
		for _, x := range m {
			if !seen[x] {
				seen[x] = true
				paths = append(paths, x)
			}
		}
	}
	sort.Strings(paths)
	return paths, empty, nil
}
