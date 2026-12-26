package fiisa

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	yaml "go.yaml.in/yaml/v4"
)

var (
	stepNamePattern     = regexp.MustCompile(stepNameExpression)
	variableNamePattern = regexp.MustCompile(variableNameExpression)
	sizePattern         = regexp.MustCompile(sizeExpression)
)

var (
	topKeys         = map[string]bool{keyVersion: true, keyCache: true, keyRequirement: true, keyPrerun: true, keySteps: true}
	cacheKey        = map[string]bool{keyLimit: true}
	requirementKeys = map[string]bool{keyOS: true, keyArch: true, keyEnv: true, keyTools: true}
)

const cacheLimitName = "cache.limit"

const carriageReturn = "\r"

const configNamePrefix = "fiisa."

const configNameSuffix = ".yml"

const configVersion = "1"

const defaultConfigName = "fiisa.yml"

const documentEnd = "..."

const documentEndSpace = "... "

const documentEndTab = "...\t"

const doubleUnderscore = "__"

const hintKeyLine = "line"

const inCacheSuffix = " in cache"

const inRequirementSuffix = " in requirement"

const keyArch = "arch"

const keyCache = "cache"

const keyLimit = "limit"

const keyOS = "os"

const keyRequirement = "requirement"

const keyTools = "tools"

const keyVersion = "version"

const mergeTag = "!!merge"

const nullLower = "null"

const nullTilde = "~"

const nullTitle = "Null"

const nullUpper = "NULL"

const pathSeparators = `/\`

const quote = "\""

const reasonAlias = "aliases are not allowed"

const reasonAnchor = "anchors are not allowed"

const reasonBlockScalar = "block scalars (| and >) are not allowed"

const reasonByteOrderMark = "the file starts with a byte order mark"

const reasonCacheLimit = "cache.limit must match ^[1-9][0-9]*(B|KB|MB|GB|TB)$"

const reasonCacheMapping = "cache must be a mapping"

const reasonDocumentEnd = "the document end marker is not allowed"

const reasonDuplicateKeyPrefix = "duplicate key \""

const reasonDuplicateValuePrefix = "duplicate value \""

const reasonEachKeyPrefix = "each key of "

const reasonEachValuePrefix = "each value of "

const reasonEmptyArray = "empty arrays are not allowed"

const reasonEmptyValue = "empty values and null are not allowed"

const reasonInRequirementPrefix = "\" in requirement."

const reasonInlineMapping = "inline mappings ({ }) are not allowed"

const reasonInvalidUTF8 = "the file contains a byte sequence that is not valid UTF-8"

const reasonMergeKey = "merge keys (<<) are not allowed"

const reasonMultipleDocuments = "the file contains more than one document"

const reasonMustBeStepArray = " must be an array of steps"

const reasonMustBeString = " must be a string"

const reasonMustBeStringArray = " must be an array of strings"

const reasonMustBeStringMapping = " must be a mapping of strings"

const reasonMustNotContainNewline = " must not contain a newline"

const reasonNonScalarKey = "mapping keys must be scalars"

const reasonRequiredFieldPrefix = "required field \""

const reasonRequiredFieldSuffix = "\" is missing"

const reasonRequirementMapping = "requirement must be a mapping"

const reasonTag = "explicit tags are not allowed"

const reasonToolNamePrefix = "tool name \""

const reasonToolNameRule = "\" must not contain a path separator"

const reasonTopLevelMapping = "the top level must be a mapping"

const reasonValueFirstDefinedAt = " (first defined at "

const reasonVersion = "version must be 1"

const reasonVersionMissing = "required field \"version\" is missing"

const requirementPrefix = "requirement."

const sizeExpression = `^([1-9][0-9]*)(B|KB|MB|GB|TB)$`

const stepNameExpression = `^[a-z0-9][a-z0-9_-]*$`

const variableNameExpression = `^[A-Za-z_][A-Za-z0-9_]*$`

const yamlErrorPrefix = "yaml: "

type sourceFile struct {
	absolutePath string
	display      string
	data         []byte
	root         *yaml.Node
}

type name struct {
	line, column int
	sequence     int
	err          *Error
}

type names struct {
	list []name
}

type typeCheck struct {
	f *sourceFile
	c *names
}

type stringNode struct {
	v string
	n *yaml.Node
}

type requirement struct {
	os, arch, env, tools []stringNode
}

type configFile struct {
	source      *sourceFile
	dir         string
	limit       int64
	requirement requirement
	prerunNodes []*yaml.Node
	stepNodes   []*yaml.Node
}

func IsAbsolutePath(p string) bool {
	return strings.HasPrefix(p, Slash) || filepath.IsAbs(p) || filepath.VolumeName(p) != ""
}

func ContainsString(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

func ParseSize(s string) (int64, bool) {
	m := sizePattern.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, false
	}
	factor := map[string]int64{unitBytes: 1, unitKilobytes: 1 << 10, unitMegabytes: 1 << 20, unitGigabytes: 1 << 30, unitTerabytes: 1 << 40}[m[2]]
	if n > (1<<63-1)/factor {
		return 0, false
	}
	return n * factor, true
}

func ValidStepName(s string) bool {
	return stepNamePattern.MatchString(s) && !strings.Contains(s, doubleUnderscore)
}

func (c *names) add(line, column int, e *Error) {
	c.list = append(c.list, name{line: line, column: column, sequence: len(c.list), err: e})
}

func (c *names) first() *Error {
	if len(c.list) == 0 {
		return nil
	}
	sort.SliceStable(c.list, func(i, j int) bool {
		a, b := c.list[i], c.list[j]
		if a.line != b.line {
			return a.line < b.line
		}
		if a.column != b.column {
			return a.column < b.column
		}
		return a.sequence < b.sequence
	})
	return c.list[0].err
}

func (f *sourceFile) configDetail(code, line int, reason string) (string, []string) {
	return DetailConfig(f.display, line, reason), HintsFor(code, hintKeyFile, f.display, hintKeyLine, strconv.Itoa(line))
}

func (f *sourceFile) newConfigError(code int, err error, line int, reason string) *Error {
	d, h := f.configDetail(code, line, reason)
	return &Error{Code: code, Err: err, Detail: d, Hint: h}
}

func (f *sourceFile) addAt(c *names, n *yaml.Node, code int, err error, reason string) {
	c.add(n.Line, n.Column, f.newConfigError(code, err, n.Line, reason))
}

func (t typeCheck) mismatch(n *yaml.Node, what string) {
	t.f.addAt(t.c, n, CodeTypeMismatch, errors.New(MessageTypeMismatch), what)
}

func (t typeCheck) scalar(n *yaml.Node, name string) bool {
	if n.Kind != yaml.ScalarNode {
		t.mismatch(n, name+reasonMustBeString)
		return false
	}
	if strings.Contains(n.Value, Newline) {
		t.f.addAt(t.c, n, CodeNewlineInString, errors.New(MessageNewlineInString), name+reasonMustNotContainNewline)
	}
	return true
}

func (t typeCheck) scalarSequence(n *yaml.Node, name string) {
	if n.Kind != yaml.SequenceNode {
		t.mismatch(n, name+reasonMustBeStringArray)
		return
	}
	for _, e := range n.Content {
		t.scalar(e, reasonEachElementPrefix+name)
	}
}

func (t typeCheck) scalarMap(n *yaml.Node, name string) {
	if n.Kind != yaml.MappingNode {
		t.mismatch(n, name+reasonMustBeStringMapping)
		return
	}
	for _, keyValues := range mapping(n) {
		t.scalar(keyValues[0], reasonEachKeyPrefix+name)
		t.scalar(keyValues[1], reasonEachValuePrefix+name)
	}
}

func (t typeCheck) missing(n *yaml.Node, key, where string) {
	t.f.addAt(t.c, n, CodeMissingRequiredField, errors.New(MessageMissingRequiredField), reasonRequiredFieldPrefix+key+reasonRequiredFieldSuffix+where)
}

func mapping(n *yaml.Node) [][2]*yaml.Node {
	var out [][2]*yaml.Node
	if n == nil || n.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
	}
	return out
}

func lookup(n *yaml.Node, key string) *yaml.Node {
	for _, keyValues := range mapping(n) {
		if keyValues[0].Value == key {
			return keyValues[1]
		}
	}
	return nil
}

func configNames() []string {
	return []string{configNamePrefix + runtime.GOOS + configNameSuffix, defaultConfigName}
}

func findConfig(file string) (string, []byte, *Error) {
	if file != "" {
		absolutePath, err := filepath.Abs(file)
		if err != nil {
			return "", nil, &Error{Code: CodeConfigFileNotFound, Err: errors.New(MessageConfigFileNotFound), Detail: DetailOSError(file, err), Hint: HintsFor(CodeConfigFileNotFound)}
		}
		data, err := os.ReadFile(absolutePath)
		if err != nil {
			return "", nil, &Error{Code: CodeConfigFileNotFound, Err: errors.New(MessageConfigFileNotFound), Detail: DetailOSError(file, err), Hint: HintsFor(CodeConfigFileNotFound)}
		}
		return absolutePath, data, nil
	}
	currentDir, err := os.Getwd()
	if err != nil {
		return "", nil, &Error{Code: CodeConfigFileNotFound, Err: errors.New(MessageConfigFileNotFound), Detail: DetailOSError(currentDirName, err), Hint: HintsFor(CodeConfigFileNotFound)}
	}
	names := configNames()
	for dir := currentDir; ; {
		for _, n := range names {
			p := filepath.Join(dir, n)
			status, err := os.Stat(p)
			if err != nil || status.IsDir() {
				continue
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return "", nil, &Error{Code: CodeConfigFileNotFound, Err: errors.New(MessageConfigFileNotFound), Detail: DetailOSError(p, err), Hint: HintsFor(CodeConfigFileNotFound)}
			}
			return p, data, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", nil, &Error{Code: CodeConfigFileNotFound, Err: errors.New(MessageConfigFileNotFound), Detail: DetailSearched(names, currentDir), Hint: HintsFor(CodeConfigFileNotFound)}
}

func parseConfig(file string) (*configFile, *Error) {
	absolutePath, data, findError := findConfig(file)
	if findError != nil {
		return nil, findError
	}
	source := &sourceFile{absolutePath: absolutePath, display: filepath.Base(absolutePath), data: data}
	if e := source.parseYAML(); e != nil {
		return nil, e
	}
	if e := source.checkUnknown(); e != nil {
		return nil, e
	}
	if e := source.checkTypes(); e != nil {
		return nil, e
	}
	f := &configFile{source: source, dir: filepath.Dir(absolutePath)}
	f.build()
	if e := checkFormat(f); e != nil {
		return nil, e
	}
	if e := checkRequirementDuplicates(f); e != nil {
		return nil, e
	}
	return f, nil
}

func values(list []stringNode) []string {
	var out []string
	for _, e := range list {
		out = append(out, e.v)
	}
	return out
}

func (f *sourceFile) parseYAML() *Error {
	if bytes.HasPrefix(f.data, []byte{0xEF, 0xBB, 0xBF}) {
		return f.newConfigError(CodeByteOrderMarkNotAllowed, errors.New(MessageByteOrderMarkNotAllowed), 1, reasonByteOrderMark)
	}
	if !utf8.Valid(f.data) {
		return f.newConfigError(CodeInvalidUTF8, errors.New(MessageInvalidUTF8), invalidUTF8Line(f.data), reasonInvalidUTF8)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(f.data))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil && !errors.Is(err, io.EOF) {
		return f.newConfigError(CodeYAMLSyntaxError, errors.New(MessageYAMLSyntaxError), yamlErrorLine(err), yamlErrorReason(err))
	}
	var c names
	var second yaml.Node
	if err := decoder.Decode(&second); err == nil {
		c.add(second.Line, second.Column, f.newConfigError(CodeMultipleDocumentsNotAllowed, errors.New(MessageMultipleDocumentsNotAllowed), second.Line, reasonMultipleDocuments))
	} else if !errors.Is(err, io.EOF) {
		return f.newConfigError(CodeYAMLSyntaxError, errors.New(MessageYAMLSyntaxError), yamlErrorLine(err), yamlErrorReason(err))
	}
	if line := documentEndLine(f.data); line > 0 {
		c.add(line, 1, f.newConfigError(CodeMultipleDocumentsNotAllowed, errors.New(MessageMultipleDocumentsNotAllowed), line, reasonDocumentEnd))
	}
	if len(document.Content) > 0 {
		f.root = document.Content[0]
		f.checkSyntax(&c, f.root)
	}
	return c.first()
}

func (f *sourceFile) checkSyntax(c *names, n *yaml.Node) {
	if n.Kind == yaml.AliasNode {
		f.addAt(c, n, CodeAnchorNotAllowed, errors.New(MessageAnchorNotAllowed), reasonAlias)
		return
	}
	if n.Anchor != "" {
		f.addAt(c, n, CodeAnchorNotAllowed, errors.New(MessageAnchorNotAllowed), reasonAnchor)
	}
	if n.Style&yaml.TaggedStyle != 0 {
		f.addAt(c, n, CodeTagNotAllowed, errors.New(MessageTagNotAllowed), reasonTag)
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			f.addAt(c, n, CodeMultiLineStringNotAllowed, errors.New(MessageMultiLineStringNotAllowed), reasonBlockScalar)
		}
		if n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) == 0 && isNullScalar(n.Value) {
			f.addAt(c, n, CodeEmptyValueNotAllowed, errors.New(MessageEmptyValueNotAllowed), reasonEmptyValue)
		}
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			f.addAt(c, n, CodeEmptyValueNotAllowed, errors.New(MessageEmptyValueNotAllowed), reasonEmptyArray)
		}
		for _, channel := range n.Content {
			f.checkSyntax(c, channel)
		}
	case yaml.MappingNode:
		if n.Style&yaml.FlowStyle != 0 {
			f.addAt(c, n, CodeFlowMappingNotAllowed, errors.New(MessageFlowMappingNotAllowed), reasonInlineMapping)
		}
		seen := map[string]*yaml.Node{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind == yaml.ScalarNode && k.Tag == mergeTag {
				f.addAt(c, k, CodeAnchorNotAllowed, errors.New(MessageAnchorNotAllowed), reasonMergeKey)
			}
			if k.Kind != yaml.ScalarNode {
				f.addAt(c, k, CodeNonScalarKey, errors.New(MessageNonScalarKey), reasonNonScalarKey)
			} else if p, ok := seen[k.Value]; ok {
				f.addAt(c, k, CodeDuplicateKey, errors.New(MessageDuplicateKey), reasonDuplicateKeyPrefix+k.Value+reasonFirstDefinedAt+f.display+positionSeparator+strconv.Itoa(p.Line)+reasonFirstDefinedEnd)
			} else {
				seen[k.Value] = k
			}
			f.checkSyntax(c, k)
			f.checkSyntax(c, v)
		}
	}
}

func isNullScalar(v string) bool {
	switch v {
	case "", nullTilde, nullLower, nullTitle, nullUpper:
		return true
	}
	return false
}

func invalidUTF8Line(b []byte) int {
	line := 1
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size <= 1 {
			return line
		}
		if r == '\n' {
			line++
		}
		b = b[size:]
	}
	return line
}

func documentEndLine(b []byte) int {
	for i, l := range strings.Split(string(b), Newline) {
		l = strings.TrimSuffix(l, carriageReturn)
		if l == documentEnd || strings.HasPrefix(l, documentEndSpace) || strings.HasPrefix(l, documentEndTab) {
			return i + 1
		}
	}
	return 0
}

func yamlErrorLine(err error) int {
	var loadError *yaml.LoadError
	if errors.As(err, &loadError) && loadError.Mark.Line > 0 {
		return loadError.Mark.Line
	}
	return 1
}

func yamlErrorReason(err error) string {
	var loadError *yaml.LoadError
	if errors.As(err, &loadError) && loadError.Message != "" {
		return loadError.Message
	}
	return strings.TrimPrefix(err.Error(), yamlErrorPrefix)
}

func (f *sourceFile) checkUnknown() *Error {
	var c names
	if f.root == nil || f.root.Kind != yaml.MappingNode {
		return nil
	}
	unknown := func(m *yaml.Node, allowed map[string]bool, where string) {
		for _, keyValues := range mapping(m) {
			if !allowed[keyValues[0].Value] {
				f.addAt(&c, keyValues[0], CodeUnknownField, errors.New(MessageUnknownField), reasonUnknownFieldPrefix+keyValues[0].Value+quote+where)
			}
		}
	}
	unknown(f.root, topKeys, "")
	for _, keyValues := range mapping(f.root) {
		switch keyValues[0].Value {
		case keyCache:
			unknown(keyValues[1], cacheKey, inCacheSuffix)
		case keyRequirement:
			unknown(keyValues[1], requirementKeys, inRequirementSuffix)
		}
	}
	return c.first()
}

func (f *sourceFile) checkTypes() *Error {
	var c names
	t := typeCheck{f: f, c: &c}
	if f.root == nil {
		c.add(1, 1, f.newConfigError(CodeMissingRequiredField, errors.New(MessageMissingRequiredField), 1, reasonVersionMissing))
		return c.first()
	}
	if f.root.Kind != yaml.MappingNode {
		t.mismatch(f.root, reasonTopLevelMapping)
		return c.first()
	}
	for _, keyValues := range mapping(f.root) {
		k, v := keyValues[0], keyValues[1]
		switch k.Value {
		case keyVersion:
			if t.scalar(v, keyVersion) && v.Value != configVersion {
				f.addAt(&c, v, CodeUnsupportedVersion, errors.New(MessageUnsupportedVersion), reasonVersion)
			}
		case keyCache:
			if v.Kind != yaml.MappingNode {
				t.mismatch(v, reasonCacheMapping)
				continue
			}
			for _, cacheKeyValue := range mapping(v) {
				t.scalar(cacheKeyValue[1], cacheLimitName)
			}
		case keyRequirement:
			if v.Kind != yaml.MappingNode {
				t.mismatch(v, reasonRequirementMapping)
				continue
			}
			for _, requirementKeyValue := range mapping(v) {
				t.scalarSequence(requirementKeyValue[1], requirementPrefix+requirementKeyValue[0].Value)
			}
		case keyPrerun, keySteps:
			if v.Kind != yaml.SequenceNode {
				t.mismatch(v, k.Value+reasonMustBeStepArray)
			}
		}
	}
	if lookup(f.root, keyVersion) == nil {
		t.missing(f.root, keyVersion, "")
	}
	if lookup(f.root, keySteps) == nil {
		t.missing(f.root, keySteps, "")
	}
	return c.first()
}

func (f *configFile) build() {
	for _, keyValues := range mapping(f.source.root) {
		k, v := keyValues[0], keyValues[1]
		switch k.Value {
		case keyRequirement:
			for _, requirementKeyValue := range mapping(v) {
				var list []stringNode
				for _, e := range requirementKeyValue[1].Content {
					list = append(list, stringNode{e.Value, e})
				}
				switch requirementKeyValue[0].Value {
				case keyOS:
					f.requirement.os = list
				case keyArch:
					f.requirement.arch = list
				case keyEnv:
					f.requirement.env = list
				case keyTools:
					f.requirement.tools = list
				}
			}
		case keyPrerun:
			f.prerunNodes = append(f.prerunNodes, v.Content...)
		case keySteps:
			f.stepNodes = append(f.stepNodes, v.Content...)
		}
	}
}

func outsideRoot(rootDir, absolutePath string) bool {
	relative, err := filepath.Rel(filepath.Clean(rootDir), filepath.Clean(absolutePath))
	if err != nil {
		return true
	}
	return relative == ParentDirName || strings.HasPrefix(relative, ParentDirName+string(filepath.Separator))
}

func hasPathSeparator(s string) bool {
	if runtime.GOOS == windowsOS {
		return strings.ContainsAny(s, pathSeparators)
	}
	return strings.Contains(s, Slash)
}

func sameVariableName(a, b string) bool {
	if runtime.GOOS == windowsOS {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func checkFormat(f *configFile) *Error {
	var c names
	source := f.source
	for _, keyValues := range mapping(source.root) {
		if keyValues[0].Value != keyCache {
			continue
		}
		if limit := lookup(keyValues[1], keyLimit); limit != nil {
			v, ok := ParseSize(limit.Value)
			if !ok {
				source.addAt(&c, limit, CodeInvalidCacheLimit, errors.New(MessageInvalidCacheLimit), reasonCacheLimit)
			} else {
				f.limit = v
			}
		}
	}
	for _, e := range f.requirement.env {
		if !variableNamePattern.MatchString(e.v) {
			source.addAt(&c, e.n, CodeInvalidVariableName, errors.New(MessageInvalidVariableName), reasonVariableNamePrefix+e.v+reasonVariableNameRule)
		}
	}
	for _, t := range f.requirement.tools {
		if hasPathSeparator(t.v) {
			source.addAt(&c, t.n, CodeInvalidToolName, errors.New(MessageInvalidToolName), reasonToolNamePrefix+t.v+reasonToolNameRule)
		}
	}
	return c.first()
}

func checkRequirementDuplicates(f *configFile) *Error {
	var c names
	source := f.source
	duplicateList := func(list []stringNode, name string, same func(a, b string) bool) {
		for i, e := range list {
			for _, p := range list[:i] {
				if same(p.v, e.v) {
					source.addAt(&c, e.n, CodeDuplicateRequirementValue, errors.New(MessageDuplicateRequirementValue), reasonDuplicateValuePrefix+e.v+reasonInRequirementPrefix+name+reasonValueFirstDefinedAt+source.display+positionSeparator+strconv.Itoa(p.n.Line)+reasonFirstDefinedEnd)
					break
				}
			}
		}
	}
	bytesEqual := func(a, b string) bool { return a == b }
	duplicateList(f.requirement.os, keyOS, bytesEqual)
	duplicateList(f.requirement.arch, keyArch, bytesEqual)
	duplicateList(f.requirement.env, keyEnv, sameVariableName)
	duplicateList(f.requirement.tools, keyTools, bytesEqual)
	return c.first()
}

func containsVariable(list []string, s string) bool {
	for _, e := range list {
		if sameVariableName(e, s) {
			return true
		}
	}
	return false
}
