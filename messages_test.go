package fiisa

import (
	"errors"
	"reflect"
	"testing"
)

var allCodes = []struct {
	code    int
	message string
}{
	{CodeStepFailed, MessageStepFailed},
	{CodeInvalidFlag, MessageInvalidFlag},
	{CodeStepNotFound, MessageStepNotFound},
	{CodeVerifyFailed, MessageVerifyFailed},
	{CodePreviousOutputNotFound, MessagePreviousOutputNotFound},
	{CodePrerunFailed, MessagePrerunFailed},
	{CodeSourcesNotFound, MessageSourcesNotFound},
	{CodeConfigFileNotFound, MessageConfigFileNotFound},
	{CodeYAMLSyntaxError, MessageYAMLSyntaxError},
	{CodeCacheLimit, MessageCacheLimit},
	{CodeCacheReadFailed, MessageCacheReadFailed},
	{CodeUnknownCommand, MessageUnknownCommand},
	{CodePreviousOutputReadFailed, MessagePreviousOutputReadFailed},
	{CodeSourcesReadFailed, MessageSourcesReadFailed},
	{CodeProcessStartFailed, MessageProcessStartFailed},
	{CodeLockAcquisitionFailed, MessageLockAcquisitionFailed},
	{CodeProgramNotFound, MessageProgramNotFound},
	{CodeProgramNotExecutable, MessageProgramNotExecutable},
	{CodeProgramNotFoundInPath, MessageProgramNotFoundInPath},
	{CodeProgramFoundInRelativePathEntry, MessageProgramFoundInRelativePathEntry},
	{CodeWorkingDirNotFound, MessageWorkingDirNotFound},
	{CodeProcessWaitFailed, MessageProcessWaitFailed},
	{CodeInterrupted, MessageInterrupted},
	{CodeProcessGroupCreateFailed, MessageProcessGroupCreateFailed},
	{CodeProcessGroupAssignFailed, MessageProcessGroupAssignFailed},
	{CodeProcessGroupKillFailed, MessageProcessGroupKillFailed},
	{CodeProcessResumeFailed, MessageProcessResumeFailed},
	{CodeEmptyFlagValue, MessageEmptyFlagValue},
	{CodeInvalidArgumentCount, MessageInvalidArgumentCount},
	{CodeDuplicateStepArgument, MessageDuplicateStepArgument},
	{CodePreviousStepNotSpecified, MessagePreviousStepNotSpecified},
	{CodeByteOrderMarkNotAllowed, MessageByteOrderMarkNotAllowed},
	{CodeInvalidUTF8, MessageInvalidUTF8},
	{CodeAnchorNotAllowed, MessageAnchorNotAllowed},
	{CodeTagNotAllowed, MessageTagNotAllowed},
	{CodeMultiLineStringNotAllowed, MessageMultiLineStringNotAllowed},
	{CodeFlowMappingNotAllowed, MessageFlowMappingNotAllowed},
	{CodeDuplicateKey, MessageDuplicateKey},
	{CodeNonScalarKey, MessageNonScalarKey},
	{CodeMultipleDocumentsNotAllowed, MessageMultipleDocumentsNotAllowed},
	{CodeEmptyValueNotAllowed, MessageEmptyValueNotAllowed},
	{CodeUnknownField, MessageUnknownField},
	{CodeTypeMismatch, MessageTypeMismatch},
	{CodeUnsupportedVersion, MessageUnsupportedVersion},
	{CodeNewlineInString, MessageNewlineInString},
	{CodeMissingRequiredField, MessageMissingRequiredField},
	{CodeInvalidStepName, MessageInvalidStepName},
	{CodeInvalidVariableName, MessageInvalidVariableName},
	{CodeInvalidToolName, MessageInvalidToolName},
	{CodeInvalidCacheLimit, MessageInvalidCacheLimit},
	{CodeAbsolutePathNotAllowed, MessageAbsolutePathNotAllowed},
	{CodeBackslashInPath, MessageBackslashInPath},
	{CodePathOutsideRoot, MessagePathOutsideRoot},
	{CodeInvalidGlobPattern, MessageInvalidGlobPattern},
	{CodeParentReferenceAfterWildcard, MessageParentReferenceAfterWildcard},
	{CodeEmptyProgram, MessageEmptyProgram},
	{CodeInvalidArgumentReference, MessageInvalidArgumentReference},
	{CodeReservedVariableName, MessageReservedVariableName},
	{CodeDuplicateStepName, MessageDuplicateStepName},
	{CodeDuplicateEnvKey, MessageDuplicateEnvKey},
	{CodeDuplicateRequirementValue, MessageDuplicateRequirementValue},
	{CodeUndeclaredTool, MessageUndeclaredTool},
	{CodeEnvConflictsWithRequirement, MessageEnvConflictsWithRequirement},
	{CodePreviousStepNotAvailable, MessagePreviousStepNotAvailable},
	{CodeCaptureFileCreateFailed, MessageCaptureFileCreateFailed},
	{CodeCaptureFileWriteFailed, MessageCaptureFileWriteFailed},
	{CodeFiisaDirCreateFailed, MessageFiisaDirCreateFailed},
	{CodeLogWriteFailed, MessageLogWriteFailed},
	{CodeUnexpectedError, MessageUnexpectedError},
	{CodeCacheRemoveFailed, MessageCacheRemoveFailed},
	{CodeOutputNotClosed, MessageOutputNotClosed},
	{CodeSubcommandNotFound, MessageSubcommandNotFound},
	{CodeConfigFileExists, MessageConfigFileExists},
	{CodeConfigFileCreateFailed, MessageConfigFileCreateFailed},
}

var conditionalHintCodes = map[int][]string{
	CodePreviousOutputNotFound: {HintPreviousStep, HintPreviousPrerun},
}

func TestDetails(t *testing.T) {
	osError := errors.New("permission denied")
	tests := []struct {
		name, got, want string
	}{
		{"FlagParse", DetailFlagParse(errors.New("unknown flag: --foo")), "unknown flag: --foo"},
		{"Unexpected", DetailUnexpected(errors.New("boom")), "boom"},
		{"Mismatches 1", DetailMismatches(1), "1 mismatches"},
		{"Mismatches 2", DetailMismatches(2), "2 mismatches"},
		{"StepNoMatch", DetailStepNoMatch("a", "src/*.go"), "step a: pattern src/*.go matched no files"},
		{"PrerunNoMatch", DetailPrerunNoMatch("p", "x"), "prerun p: pattern x matched no files"},
		{"Searched", DetailSearched([]string{"fiisa.linux.yml", "fiisa.yml"}, "/home/u/proj"), "searched fiisa.linux.yml, fiisa.yml from /home/u/proj"},
		{"Config", DetailConfig("fiisa.yml", 12, "reason"), "fiisa.yml:12: reason"},
		{"CacheLimit", DetailCacheLimit("15.2 GB", "10.0 GB"), "cache directory is 15.2 GB, limit is 10.0 GB"},
		{"OSError", DetailOSError("a/b", osError), "a/b: permission denied"},
		{"UnknownCommand", DetailUnknownCommand("", "foo"), "foo"},
		{"UnknownCommand cache", DetailUnknownCommand("cache", "foo"), "cache foo"},
		{"RelativePath", DetailRelativePath("tool", "bin/tool"), "tool: bin/tool"},
		{"ArgumentCount", DetailArgumentCount("run", "reason"), "run: reason"},
		{"PreviousReference", DetailPreviousReference("a", "$stdout"), "step a: $stdout"},
	}
	for _, testCase := range tests {
		if testCase.got != testCase.want {
			t.Errorf("%s = %q, want %q", testCase.name, testCase.got, testCase.want)
		}
	}
}

var undisplayedCodes = map[int]bool{CodeStepFailed: true, CodePrerunFailed: true}

func TestEveryCodeHasHint(t *testing.T) {
	seen := map[int]bool{}
	for _, c := range allCodes {
		if seen[c.code] {
			t.Errorf("exit code %d declared twice", c.code)
		}
		seen[c.code] = true
		if undisplayedCodes[c.code] {
			continue
		}
		_, template := hintTemplates[c.code]
		_, condition := conditionalHintCodes[c.code]
		if template == condition {
			t.Errorf("exit code %d: hint template %v, conditional hint %v; want exactly one", c.code, template, condition)
		}
	}
	for code := range hintTemplates {
		if !seen[code] {
			t.Errorf("hint template for undeclared exit code %d", code)
		}
	}
}

var displayedCodes = []struct {
	code    int
	message string
	hints   []string
}{
	{2, "invalid flag", []string{"Run `fiisa --help` to show usage."}},
	{3, "step not found", []string{"Check the step names declared in the config file."}},
	{4, "verify failed", []string{"Resolve each mismatch listed above.", "Run `fiisa config verify` to verify the environment."}},
	{5, "previous output not found", []string{"Run `fiisa run <previous step> <step>` to regenerate the output.", "The output of prerun `<name>` was removed during the run. Run `fiisa run` again."}},
	{7, "sources not found", []string{"Run the step that generates `<pattern>` first, or fix the pattern in `<file>`."}},
	{8, "config file not found", []string{"Create `fiisa.yml` in this directory or a parent directory, or specify the file with `--config <path>`."}},
	{9, "yaml syntax error", []string{"Fix `<file>` at line `<line>`."}},
	{10, "cache size limit exceeded", []string{"Run `fiisa cache prune` to free space.", "Set cache.limit in `<file>` to raise the limit."}},
	{12, "cache read failed", []string{"Check the permissions of `<path>`."}},
	{13, "unknown command", []string{"Run `fiisa --help` to show usage."}},
	{18, "previous output read failed", []string{"Check the permissions of `<path>`."}},
	{19, "sources read failed", []string{"Check the permissions of `<path>`."}},
	{21, "process start failed", []string{"Check that `<program>` can be started."}},
	{22, "lock acquisition failed", []string{"Wait for the other fiisa process using `<file>` to finish."}},
	{23, "program not found", []string{"Check that `<program>` exists."}},
	{24, "program not executable", []string{"Add execute permission to `<program>`."}},
	{25, "program not found in PATH", []string{"Install `<program>` or add its directory to PATH."}},
	{26, "program found in relative PATH entry", []string{"Add the absolute path of the directory containing `<program>` to PATH."}},
	{28, "working directory not found", []string{"Create `<dir>`, or fix dir in `<file>`."}},
	{29, "process wait failed", []string{"Check the system resource limits, then run `fiisa run` again."}},
	{30, "interrupted", []string{"Run `fiisa run` again to resume. Completed steps are skipped."}},
	{31, "process group create failed", []string{"Check the system resource limits, then run `fiisa run` again."}},
	{32, "process group assign failed", []string{"Check the system resource limits, then run `fiisa run` again."}},
	{33, "process group kill failed", []string{"Check the system resource limits, then run `fiisa run` again."}},
	{34, "process resume failed", []string{"Check the system resource limits, then run `fiisa run` again."}},
	{40, "empty flag value", []string{"Specify a value for `<flag>`."}},
	{43, "invalid argument count", []string{"Run `fiisa --help` to show usage."}},
	{48, "duplicate step argument", []string{"Specify step `<step>` only once."}},
	{50, "previous step not specified", []string{"Specify the step preceding `<step>` together."}},
	{71, "byte order mark not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{72, "invalid UTF-8", []string{"Fix `<file>` at line `<line>`."}},
	{73, "anchor not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{74, "tag not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{75, "multi-line string not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{76, "flow mapping not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{77, "duplicate key", []string{"Fix `<file>` at line `<line>`."}},
	{78, "non-scalar key", []string{"Fix `<file>` at line `<line>`."}},
	{79, "multiple documents not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{80, "empty value not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{81, "unknown field", []string{"Fix `<file>` at line `<line>`."}},
	{82, "type mismatch", []string{"Fix `<file>` at line `<line>`."}},
	{83, "unsupported version", []string{"Fix `<file>` at line `<line>`."}},
	{84, "newline in string", []string{"Fix `<file>` at line `<line>`."}},
	{85, "missing required field", []string{"Fix `<file>` at line `<line>`."}},
	{86, "invalid step name", []string{"Fix `<file>` at line `<line>`."}},
	{88, "invalid variable name", []string{"Fix `<file>` at line `<line>`."}},
	{89, "invalid tool name", []string{"Fix `<file>` at line `<line>`."}},
	{90, "invalid cache limit", []string{"Fix `<file>` at line `<line>`."}},
	{91, "absolute path not allowed", []string{"Fix `<file>` at line `<line>`."}},
	{92, "backslash in path", []string{"Fix `<file>` at line `<line>`."}},
	{93, "path outside root", []string{"Fix `<file>` at line `<line>`."}},
	{94, "invalid glob pattern", []string{"Fix `<file>` at line `<line>`."}},
	{95, "parent reference after wildcard", []string{"Fix `<file>` at line `<line>`."}},
	{97, "empty program", []string{"Fix `<file>` at line `<line>`."}},
	{98, "invalid argument reference", []string{"Fix `<file>` at line `<line>`."}},
	{99, "reserved variable name", []string{"Fix `<file>` at line `<line>`."}},
	{103, "duplicate step name", []string{"Fix `<file>` at line `<line>`."}},
	{104, "duplicate env key", []string{"Fix `<file>` at line `<line>`."}},
	{105, "duplicate requirement value", []string{"Fix `<file>` at line `<line>`."}},
	{107, "undeclared tool", []string{"Fix `<file>` at line `<line>`."}},
	{108, "env conflicts with requirement", []string{"Fix `<file>` at line `<line>`."}},
	{109, "previous step not available", []string{"Fix `<file>` at line `<line>`."}},
	{112, "capture file create failed", []string{"Check free disk space and the permissions of `<path>`."}},
	{113, "capture file write failed", []string{"Check free disk space and the permissions of `<path>`."}},
	{116, "fiisa directory create failed", []string{"Check free disk space and the permissions of `<path>`."}},
	{117, "log write failed", []string{"Check free disk space and the permissions of `<path>`."}},
	{120, "unexpected error", []string{"Report this error to the fiisa developers."}},
	{122, "cache remove failed", []string{"Check the permissions of `<path>`."}},
	{124, "output not closed", []string{"Stop the processes started by `<name>` before it exits, or redirect their output."}},
	{130, "subcommand not found", []string{"Install the subcommand for `<subcommand>` and add its directory to PATH."}},
	{131, "config file already exists", []string{"Remove `<path>`, then run `fiisa config new` again."}},
	{132, "config file create failed", []string{"Check free disk space and the permissions of `<path>`."}},
}

func TestDisplayedCodes(t *testing.T) {
	messages := map[int]string{}
	for _, c := range allCodes {
		messages[c.code] = c.message
	}
	if len(displayedCodes) != len(allCodes)-len(undisplayedCodes) {
		t.Errorf("displayedCodes has %d codes, errors.go has %d displayed codes", len(displayedCodes), len(allCodes)-len(undisplayedCodes))
	}
	for _, want := range displayedCodes {
		if undisplayedCodes[want.code] {
			t.Errorf("exit code %d: undisplayed code in displayedCodes", want.code)
			continue
		}
		message, ok := messages[want.code]
		if !ok {
			t.Errorf("exit code %d not declared", want.code)
			continue
		}
		if message != want.message {
			t.Errorf("exit code %d: message %q, want %q", want.code, message, want.message)
		}
		hints, ok := conditionalHintCodes[want.code]
		if !ok {
			hints = hintTemplates[want.code]
		}
		if !reflect.DeepEqual(hints, want.hints) {
			t.Errorf("exit code %d: hints %q, want %q", want.code, hints, want.hints)
		}
	}
}

func TestHints(t *testing.T) {
	tests := []struct {
		name      string
		template  []string
		keyValues []string
		want      []string
	}{
		{"backquoted placeholder drops backquotes", []string{"Fix step `<step>` now."}, []string{"step", "build"}, []string{"Fix step build now."}},
		{"placeholder inside command keeps backquotes", []string{HintPreviousStep}, []string{"previous step", "a", "step", "b"}, []string{"Run `fiisa run a b` to regenerate the output."}},
		{"unspecified placeholder kept", []string{"specify the file with `--config <path>`."}, nil, []string{"specify the file with `--config <path>`."}},
		{"unknown name ignored", []string{"Fix `<file>`."}, []string{"other", "x"}, []string{"Fix `<file>`."}},
		{"multiple occurrences", []string{"Fix `<file>` at line `<line>`.", "`<file>`"}, []string{"file", "a.yml", "line", "3"}, []string{"Fix a.yml at line 3.", "a.yml"}},
		{"empty templates", []string{}, []string{"a", "b"}, []string{}},
	}
	for _, testCase := range tests {
		got := Hints(testCase.template, testCase.keyValues...)
		if !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("%s: got %q, want %q", testCase.name, got, testCase.want)
		}
	}
	template := []string{"`<a>`"}
	Hints(template, "a", "x")
	if template[0] != "`<a>`" {
		t.Error("Hints modified the template slice")
	}
}

func TestHintsFor(t *testing.T) {
	got := HintsFor(CodeConfigFileNotFound)
	want := []string{"Create `fiisa.yml` in this directory or a parent directory, or specify the file with `--config <path>`."}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("HintsFor(8) = %q", got)
	}
	got = HintsFor(CodeCacheLimit, "file", "fiisa.yml")
	want = []string{"Run `fiisa cache prune` to free space.", "Set cache.limit in fiisa.yml to raise the limit."}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("HintsFor(10) = %q", got)
	}
}

func TestHintsPanics(t *testing.T) {
	expectPanic(t, "odd kv", func() { Hints([]string{"x"}, "a") })
	expectPanic(t, "conditional code", func() { HintsFor(CodePreviousOutputNotFound) })
	expectPanic(t, "unknown code", func() { HintsFor(999) })
}

func expectPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: no panic", name)
		}
	}()
	f()
}
