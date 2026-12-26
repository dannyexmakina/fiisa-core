package fiisa

import (
	"errors"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	yaml "go.yaml.in/yaml/v4"
)

var (
	prerunKeys = map[string]bool{keyName: true, keyDescription: true, keyRun: true, keyArgs: true, keyEnv: true, keySources: true, keyDir: true, keyOutput: true}
	stepKeys   = map[string]bool{keyName: true, keyDescription: true, keyRun: true, keyArgs: true, keyEnv: true, keySources: true, keyDir: true, keyOutput: true, keySubcommand: true, keyOverwrite: true, keyOnError: true}
)

const falseValue = "false"

const onErrorSkip = "skip"

const onErrorStop = "stop"

const inPrefix = " in "

const keySubcommand = "subcommand"

const keyArgs = "args"

const keyDescription = "description"

const keyDir = "dir"

const keyName = "name"

const keyOnError = "onerror"

const keyOutput = "output"

const keyOverwrite = "overwrite"

const keyRun = "run"

const keySources = "sources"

const reasonArgumentPrefix = "argument \""

const reasonArgumentRule = "\" must be $stdout, $stderr, $code or start with $$"

const reasonDuplicateEnvKeyPrefix = "duplicate env key \""

const reasonDuplicateStepNamePrefix = "duplicate step name \""

const reasonEmptyProgram = "the first element of run must not be empty"

const reasonEnvConflict = "\" is also listed in requirement.env"

const reasonFirstPrerunReference = "the first prerun must not refer to "

const reasonMustBeInsideRoot = " must be inside the directory of the root config file"

const reasonMustBeMapping = " must be a mapping"

const reasonMustBeRelative = " must be a relative path"

const reasonMustUseSlash = " must use / as the path separator"

const reasonOnError = "onerror must be stop or skip"

const reasonOverwrite = "overwrite must be true or false"

const reasonPatternMalformed = "\" is malformed"

const reasonPatternMustBeInsideRoot = "\" must be inside the directory of the root config file"

const reasonPatternMustBeRelative = "\" must be a relative path"

const reasonPatternMustUseSlash = "\" must use / as the path separator"

const reasonPatternParentAfterWildcard = "\" must not contain .. after a wildcard"

const reasonPatternPrefix = "pattern \""

const reasonProgramPrefix = "program \""

const reasonQuotedIn = "\" in "

const reasonReservedRule = "\" must not start with STEP_"

const reasonStepNamePrefix = "name \""

const reasonStepNameRule = "\" must match ^[a-z0-9][a-z0-9_-]*$ and must not contain \"__\""

const reasonUndeclaredTool = "\" is not declared in requirement.tools"

const reasonVariablePrefix = "variable \""

const referencePrefix = "$"

const reservedPrefix = "STEP_"

const trueValue = "true"

const wildcardCharacters = "*?["

type Step struct {
	Name        string
	Description string
	Run         []string
	Args        []string
	Env         []envVariable
	Sources     []string
	Dir         string
	Output      string
	Subcommand  string
	Overwrite   bool
	OnError     string
	IsPrerun    bool

	file         *configFile
	node         *yaml.Node
	nameNode     *yaml.Node
	runNodes     []*yaml.Node
	argsNodes    []*yaml.Node
	dirSet       bool
	dirRaw       string
	outputRaw    string
	dirNode      *yaml.Node
	outputNode   *yaml.Node
	sourcesNodes []*yaml.Node
}

type envVariable struct {
	Name  string
	Value string
	key   *yaml.Node
}

type fileSteps struct {
	f      *configFile
	prerun []*Step
	steps  []*Step
}

type stepSet struct {
	prerun []*Step
	steps  []*Step
	byName map[string]*Step
}

func IsPreviousReference(a string) bool {
	return a == referenceStdout || a == referenceStderr || a == referenceCode
}

func (configSteps *fileSteps) all() []*Step {
	return append(append([]*Step{}, configSteps.prerun...), configSteps.steps...)
}

func (configSteps *fileSteps) verified() []*Step {
	out := append([]*Step{}, configSteps.prerun...)
	for _, s := range configSteps.steps {
		if !hasSubcommand(s.node) {
			out = append(out, s)
		}
	}
	return out
}

func hasSubcommand(n *yaml.Node) bool {
	if n.Kind != yaml.MappingNode {
		return false
	}
	v := lookup(n, keySubcommand)
	return v != nil && v.Kind == yaml.ScalarNode && v.Value != ""
}

func loadSteps(f *configFile) (*stepSet, *Error) {
	if e := checkStepUnknown(f); e != nil {
		return nil, e
	}
	if e := checkStepTypes(f); e != nil {
		return nil, e
	}
	configSteps := buildSteps(f)
	if e := checkStepFormat(f.dir, configSteps); e != nil {
		return nil, e
	}
	if e := checkStepDuplicates(configSteps); e != nil {
		return nil, e
	}
	if e := checkUndeclaredTools(configSteps, values(f.requirement.tools)); e != nil {
		return nil, e
	}
	if e := checkEnvConflicts(configSteps, values(f.requirement.env)); e != nil {
		return nil, e
	}
	if e := checkFirstPrerun(configSteps.prerun); e != nil {
		return nil, e
	}
	set := &stepSet{prerun: configSteps.prerun, steps: configSteps.steps, byName: map[string]*Step{}}
	for _, s := range configSteps.steps {
		set.byName[s.Name] = s
	}
	return set, nil
}

func eachStepNode(f *configFile, function func(n *yaml.Node, kind string)) {
	for _, n := range f.prerunNodes {
		function(n, keyPrerun)
	}
	for _, n := range f.stepNodes {
		function(n, keySteps)
	}
}

func checkStepUnknown(f *configFile) *Error {
	var c names
	eachStepNode(f, func(n *yaml.Node, kind string) {
		if kind == keySteps && hasSubcommand(n) {
			return
		}
		allowed := stepKeys
		if kind == keyPrerun {
			allowed = prerunKeys
		}
		for _, keyValues := range mapping(n) {
			if !allowed[keyValues[0].Value] {
				f.source.addAt(&c, keyValues[0], CodeUnknownField, errors.New(MessageUnknownField), reasonUnknownFieldPrefix+keyValues[0].Value+reasonQuotedIn+kind)
			}
		}
	})
	return c.first()
}

func checkStepTypes(f *configFile) *Error {
	var c names
	t := typeCheck{f: f.source, c: &c}
	eachStepNode(f, func(s *yaml.Node, kind string) {
		if s.Kind != yaml.MappingNode {
			t.mismatch(s, reasonEachElementPrefix+kind+reasonMustBeMapping)
			return
		}
		subcommandStep := kind == keySteps && hasSubcommand(s)
		for _, stepKeyValue := range mapping(s) {
			stepKey, stepValue := stepKeyValue[0], stepKeyValue[1]
			if subcommandStep && stepKey.Value != keyName {
				continue
			}
			switch stepKey.Value {
			case keyName, keyDescription, keyDir, keyOutput, keySubcommand:
				t.scalar(stepValue, stepKey.Value)
			case keyOverwrite:
				if t.scalar(stepValue, keyOverwrite) && stepValue.Value != trueValue && stepValue.Value != falseValue {
					t.mismatch(stepValue, reasonOverwrite)
				}
			case keyOnError:
				if t.scalar(stepValue, keyOnError) && stepValue.Value != onErrorStop && stepValue.Value != onErrorSkip {
					t.mismatch(stepValue, reasonOnError)
				}
			case keyRun, keyArgs, keySources:
				t.scalarSequence(stepValue, stepKey.Value)
			case keyEnv:
				t.scalarMap(stepValue, keyEnv)
			}
		}
		if lookup(s, keyName) == nil {
			t.missing(s, keyName, inPrefix+kind)
		}
		if !subcommandStep && lookup(s, keyRun) == nil {
			t.missing(s, keyRun, inPrefix+kind)
		}
	})
	return c.first()
}

func buildSteps(f *configFile) *fileSteps {
	configSteps := &fileSteps{f: f}
	for _, n := range f.prerunNodes {
		configSteps.prerun = append(configSteps.prerun, buildStep(f, n, true))
	}
	for _, n := range f.stepNodes {
		configSteps.steps = append(configSteps.steps, buildStep(f, n, false))
	}
	return configSteps
}

func buildStep(f *configFile, n *yaml.Node, prerun bool) *Step {
	s := &Step{IsPrerun: prerun, file: f, node: n, Dir: f.dir, Env: []envVariable{}}
	stringList := func(v *yaml.Node) ([]string, []*yaml.Node) {
		var out []string
		for _, e := range v.Content {
			out = append(out, e.Value)
		}
		return out, v.Content
	}
	for _, keyValues := range mapping(n) {
		k, v := keyValues[0], keyValues[1]
		switch k.Value {
		case keyName:
			s.nameNode = v
			s.Name = v.Value
		case keyDescription:
			s.Description = v.Value
		case keyRun:
			s.Run, s.runNodes = stringList(v)
		case keyArgs:
			s.Args, s.argsNodes = stringList(v)
		case keySources:
			s.Sources, s.sourcesNodes = stringList(v)
		case keyDir:
			s.dirSet, s.dirRaw, s.dirNode = true, v.Value, v
			s.Dir = filepath.Join(f.dir, filepath.FromSlash(v.Value))
		case keyOutput:
			s.outputRaw, s.outputNode = v.Value, v
			s.Output = filepath.Join(f.dir, filepath.FromSlash(v.Value))
		case keySubcommand:
			s.Subcommand = v.Value
		case keyOverwrite:
			s.Overwrite = v.Value == trueValue
		case keyOnError:
			s.OnError = v.Value
		case keyEnv:
			for _, envKeyValue := range mapping(v) {
				s.Env = append(s.Env, envVariable{Name: envKeyValue[0].Value, Value: envKeyValue[1].Value, key: envKeyValue[0]})
			}
		}
	}
	if s.Args == nil {
		s.Args = []string{}
	}
	if s.Sources == nil {
		s.Sources = []string{}
	}
	return s
}

func hasWildcard(e string) bool {
	return strings.ContainsAny(e, wildcardCharacters)
}

func checkStepFormat(rootDir string, configSteps *fileSteps) *Error {
	var c names
	for _, s := range configSteps.all() {
		checkOneStepFormat(rootDir, s, &c)
	}
	return c.first()
}

func checkOneStepFormat(rootDir string, s *Step, c *names) {
	f := s.file
	source := f.source
	if !ValidStepName(s.nameNode.Value) {
		source.addAt(c, s.nameNode, CodeInvalidStepName, errors.New(MessageInvalidStepName), reasonStepNamePrefix+s.nameNode.Value+reasonStepNameRule)
	}
	if !s.IsPrerun && hasSubcommand(s.node) {
		return
	}
	if len(s.Run) > 0 && s.Run[0] == "" {
		source.addAt(c, s.runNodes[0], CodeEmptyProgram, errors.New(MessageEmptyProgram), reasonEmptyProgram)
	}
	for i, a := range s.Args {
		if strings.HasPrefix(a, referencePrefix) && !validArgumentReference(a) {
			source.addAt(c, s.argsNodes[i], CodeInvalidArgumentReference, errors.New(MessageInvalidArgumentReference), reasonArgumentPrefix+a+reasonArgumentRule)
		}
	}
	for _, e := range s.Env {
		if !variableNamePattern.MatchString(e.Name) {
			source.addAt(c, e.key, CodeInvalidVariableName, errors.New(MessageInvalidVariableName), reasonVariableNamePrefix+e.Name+reasonVariableNameRule)
		} else if hasStepPrefix(e.Name) {
			source.addAt(c, e.key, CodeReservedVariableName, errors.New(MessageReservedVariableName), reasonVariableNamePrefix+e.Name+reasonReservedRule)
		}
	}
	checkPath := func(n *yaml.Node, name string) {
		p := n.Value
		switch {
		case IsAbsolutePath(p):
			source.addAt(c, n, CodeAbsolutePathNotAllowed, errors.New(MessageAbsolutePathNotAllowed), name+reasonMustBeRelative)
		case strings.Contains(p, backslash):
			source.addAt(c, n, CodeBackslashInPath, errors.New(MessageBackslashInPath), name+reasonMustUseSlash)
		case outsideRoot(rootDir, filepath.Join(f.dir, filepath.FromSlash(p))):
			source.addAt(c, n, CodePathOutsideRoot, errors.New(MessagePathOutsideRoot), name+reasonMustBeInsideRoot)
		}
	}
	if s.dirNode != nil {
		checkPath(s.dirNode, keyDir)
	}
	if s.outputNode != nil {
		checkPath(s.outputNode, keyOutput)
	}
	for _, n := range s.sourcesNodes {
		checkGlob(rootDir, f, n, c)
	}
}

func validArgumentReference(a string) bool {
	return strings.HasPrefix(a, escapePrefix) || IsPreviousReference(a)
}

func hasStepPrefix(name string) bool {
	if runtime.GOOS == windowsOS {
		return strings.HasPrefix(strings.ToUpper(name), reservedPrefix)
	}
	return strings.HasPrefix(name, reservedPrefix)
}

func checkGlob(rootDir string, f *configFile, n *yaml.Node, c *names) {
	source := f.source
	p := n.Value
	if strings.Contains(p, backslash) {
		source.addAt(c, n, CodeBackslashInPath, errors.New(MessageBackslashInPath), reasonPatternPrefix+p+reasonPatternMustUseSlash)
		return
	}
	if IsAbsolutePath(p) {
		source.addAt(c, n, CodeAbsolutePathNotAllowed, errors.New(MessageAbsolutePathNotAllowed), reasonPatternPrefix+p+reasonPatternMustBeRelative)
		return
	}
	elements := strings.Split(p, Slash)
	wildcard := false
	var fixed []string
	for _, e := range elements {
		if e != recursiveWildcard {
			if _, err := path.Match(e, ""); err != nil {
				source.addAt(c, n, CodeInvalidGlobPattern, errors.New(MessageInvalidGlobPattern), reasonPatternPrefix+p+reasonPatternMalformed)
				return
			}
		}
		if hasWildcard(e) {
			wildcard = true
		}
		if e == ParentDirName && wildcard {
			source.addAt(c, n, CodeParentReferenceAfterWildcard, errors.New(MessageParentReferenceAfterWildcard), reasonPatternPrefix+p+reasonPatternParentAfterWildcard)
			return
		}
		if !wildcard {
			fixed = append(fixed, e)
		}
	}
	if outsideRoot(rootDir, filepath.Join(f.dir, filepath.FromSlash(strings.Join(fixed, Slash)))) {
		source.addAt(c, n, CodePathOutsideRoot, errors.New(MessagePathOutsideRoot), reasonPatternPrefix+p+reasonPatternMustBeInsideRoot)
	}
}

func checkStepDuplicates(configSteps *fileSteps) *Error {
	var c names
	source := configSteps.f.source
	names := map[string]*yaml.Node{}
	for _, s := range configSteps.all() {
		if p, ok := names[s.nameNode.Value]; ok {
			source.addAt(&c, s.nameNode, CodeDuplicateStepName, errors.New(MessageDuplicateStepName), reasonDuplicateStepNamePrefix+s.nameNode.Value+reasonFirstDefinedAt+source.display+positionSeparator+strconv.Itoa(p.Line)+reasonFirstDefinedEnd)
		} else {
			names[s.nameNode.Value] = s.nameNode
		}
		if !s.IsPrerun && hasSubcommand(s.node) {
			continue
		}
		for i, e := range s.Env {
			for _, p := range s.Env[:i] {
				if sameVariableName(p.Name, e.Name) {
					source.addAt(&c, e.key, CodeDuplicateEnvKey, errors.New(MessageDuplicateEnvKey), reasonDuplicateEnvKeyPrefix+e.Name+reasonFirstDefinedAt+source.display+positionSeparator+strconv.Itoa(p.key.Line)+reasonFirstDefinedEnd)
					break
				}
			}
		}
	}
	return c.first()
}

func checkUndeclaredTools(configSteps *fileSteps, requirementTools []string) *Error {
	var c names
	for _, s := range configSteps.verified() {
		if len(s.Run) > 0 && !hasPathSeparator(s.Run[0]) && !ContainsString(requirementTools, s.Run[0]) {
			configSteps.f.source.addAt(&c, s.runNodes[0], CodeUndeclaredTool, errors.New(MessageUndeclaredTool), reasonProgramPrefix+s.Run[0]+reasonUndeclaredTool)
		}
	}
	return c.first()
}

func checkEnvConflicts(configSteps *fileSteps, requirementEnv []string) *Error {
	var c names
	for _, s := range configSteps.verified() {
		for _, e := range s.Env {
			if containsVariable(requirementEnv, e.Name) {
				configSteps.f.source.addAt(&c, e.key, CodeEnvConflictsWithRequirement, errors.New(MessageEnvConflictsWithRequirement), reasonVariablePrefix+e.Name+reasonEnvConflict)
			}
		}
	}
	return c.first()
}

func checkFirstPrerun(prerun []*Step) *Error {
	if len(prerun) == 0 {
		return nil
	}
	p := prerun[0]
	for i, a := range p.Args {
		if IsPreviousReference(a) {
			return p.file.source.newConfigError(CodePreviousStepNotAvailable, errors.New(MessagePreviousStepNotAvailable), p.argsNodes[i].Line, reasonFirstPrerunReference+a)
		}
	}
	return nil
}
