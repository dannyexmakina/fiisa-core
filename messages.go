package fiisa

import (
	"fmt"
	"strings"
)

const (
	MessageStepFailed                      = "step failed"
	MessageInvalidFlag                     = "invalid flag"
	MessageStepNotFound                    = "step not found"
	MessageVerifyFailed                    = "verify failed"
	MessagePreviousOutputNotFound          = "previous output not found"
	MessagePrerunFailed                    = "prerun failed"
	MessageSourcesNotFound                 = "sources not found"
	MessageConfigFileNotFound              = "config file not found"
	MessageYAMLSyntaxError                 = "yaml syntax error"
	MessageCacheLimit                      = "cache size limit exceeded"
	MessageCacheReadFailed                 = "cache read failed"
	MessageUnknownCommand                  = "unknown command"
	MessagePreviousOutputReadFailed        = "previous output read failed"
	MessageSourcesReadFailed               = "sources read failed"
	MessageProcessStartFailed              = "process start failed"
	MessageLockAcquisitionFailed           = "lock acquisition failed"
	MessageProgramNotFound                 = "program not found"
	MessageProgramNotExecutable            = "program not executable"
	MessageProgramNotFoundInPath           = "program not found in PATH"
	MessageProgramFoundInRelativePathEntry = "program found in relative PATH entry"
	MessageWorkingDirNotFound              = "working directory not found"
	MessageProcessWaitFailed               = "process wait failed"
	MessageInterrupted                     = "interrupted"
	MessageProcessGroupCreateFailed        = "process group create failed"
	MessageProcessGroupAssignFailed        = "process group assign failed"
	MessageProcessGroupKillFailed          = "process group kill failed"
	MessageProcessResumeFailed             = "process resume failed"
	MessageEmptyFlagValue                  = "empty flag value"
	MessageInvalidArgumentCount            = "invalid argument count"
	MessageDuplicateStepArgument           = "duplicate step argument"
	MessagePreviousStepNotSpecified        = "previous step not specified"
	MessageByteOrderMarkNotAllowed         = "byte order mark not allowed"
	MessageInvalidUTF8                     = "invalid UTF-8"
	MessageAnchorNotAllowed                = "anchor not allowed"
	MessageTagNotAllowed                   = "tag not allowed"
	MessageMultiLineStringNotAllowed       = "multi-line string not allowed"
	MessageFlowMappingNotAllowed           = "flow mapping not allowed"
	MessageDuplicateKey                    = "duplicate key"
	MessageNonScalarKey                    = "non-scalar key"
	MessageMultipleDocumentsNotAllowed     = "multiple documents not allowed"
	MessageEmptyValueNotAllowed            = "empty value not allowed"
	MessageUnknownField                    = "unknown field"
	MessageTypeMismatch                    = "type mismatch"
	MessageUnsupportedVersion              = "unsupported version"
	MessageNewlineInString                 = "newline in string"
	MessageMissingRequiredField            = "missing required field"
	MessageInvalidStepName                 = "invalid step name"
	MessageInvalidVariableName             = "invalid variable name"
	MessageInvalidToolName                 = "invalid tool name"
	MessageInvalidCacheLimit               = "invalid cache limit"
	MessageAbsolutePathNotAllowed          = "absolute path not allowed"
	MessageBackslashInPath                 = "backslash in path"
	MessagePathOutsideRoot                 = "path outside root"
	MessageInvalidGlobPattern              = "invalid glob pattern"
	MessageParentReferenceAfterWildcard    = "parent reference after wildcard"
	MessageEmptyProgram                    = "empty program"
	MessageInvalidArgumentReference        = "invalid argument reference"
	MessageReservedVariableName            = "reserved variable name"
	MessageDuplicateStepName               = "duplicate step name"
	MessageDuplicateEnvKey                 = "duplicate env key"
	MessageDuplicateRequirementValue       = "duplicate requirement value"
	MessageUndeclaredTool                  = "undeclared tool"
	MessageEnvConflictsWithRequirement     = "env conflicts with requirement"
	MessagePreviousStepNotAvailable        = "previous step not available"
	MessageCaptureFileCreateFailed         = "capture file create failed"
	MessageCaptureFileWriteFailed          = "capture file write failed"
	MessageFiisaDirCreateFailed            = "fiisa directory create failed"
	MessageLogWriteFailed                  = "log write failed"
	MessageUnexpectedError                 = "unexpected error"
	MessageCacheRemoveFailed               = "cache remove failed"
	MessageOutputNotClosed                 = "output not closed"
	MessageSubcommandNotFound              = "subcommand not found"
	MessageConfigFileExists                = "config file already exists"
	MessageConfigFileCreateFailed          = "config file create failed"
)

const (
	HintPreviousStep   = "Run `fiisa run <previous step> <step>` to regenerate the output."
	HintPreviousPrerun = "The output of prerun `<name>` was removed during the run. Run `fiisa run` again."
)

var hintTemplates = map[int][]string{
	CodeInvalidFlag:                     {hintShowUsage},
	CodeStepNotFound:                    {hintCheckStepNames},
	CodeVerifyFailed:                    {hintResolveMismatches, hintRunVerify},
	CodeSourcesNotFound:                 {hintSourcesNotFound},
	CodeConfigFileNotFound:              {hintCreateConfig},
	CodeYAMLSyntaxError:                 {hintFixConfigLine},
	CodeCacheLimit:                      {hintFreeSpace, hintRaiseLimit},
	CodeCacheReadFailed:                 {hintCheckPermissions},
	CodeUnknownCommand:                  {hintShowUsage},
	CodePreviousOutputReadFailed:        {hintCheckPermissions},
	CodeSourcesReadFailed:               {hintCheckPermissions},
	CodeProcessStartFailed:              {hintCheckStart},
	CodeLockAcquisitionFailed:           {hintWaitLock},
	CodeProgramNotFound:                 {hintCheckProgram},
	CodeProgramNotExecutable:            {hintAddExecutePermission},
	CodeProgramNotFoundInPath:           {hintInstallProgram},
	CodeProgramFoundInRelativePathEntry: {hintAddAbsolutePath},
	CodeWorkingDirNotFound:              {hintCreateDir},
	CodeProcessWaitFailed:               {hintCheckResources},
	CodeInterrupted:                     {hintResume},
	CodeProcessGroupCreateFailed:        {hintCheckResources},
	CodeProcessGroupAssignFailed:        {hintCheckResources},
	CodeProcessGroupKillFailed:          {hintCheckResources},
	CodeProcessResumeFailed:             {hintCheckResources},
	CodeEmptyFlagValue:                  {hintSpecifyValue},
	CodeInvalidArgumentCount:            {hintShowUsage},
	CodeDuplicateStepArgument:           {hintSpecifyOnce},
	CodePreviousStepNotSpecified:        {hintSpecifyPrevious},
	CodeByteOrderMarkNotAllowed:         {hintFixConfigLine},
	CodeInvalidUTF8:                     {hintFixConfigLine},
	CodeAnchorNotAllowed:                {hintFixConfigLine},
	CodeTagNotAllowed:                   {hintFixConfigLine},
	CodeMultiLineStringNotAllowed:       {hintFixConfigLine},
	CodeFlowMappingNotAllowed:           {hintFixConfigLine},
	CodeDuplicateKey:                    {hintFixConfigLine},
	CodeNonScalarKey:                    {hintFixConfigLine},
	CodeMultipleDocumentsNotAllowed:     {hintFixConfigLine},
	CodeEmptyValueNotAllowed:            {hintFixConfigLine},
	CodeUnknownField:                    {hintFixConfigLine},
	CodeTypeMismatch:                    {hintFixConfigLine},
	CodeUnsupportedVersion:              {hintFixConfigLine},
	CodeNewlineInString:                 {hintFixConfigLine},
	CodeMissingRequiredField:            {hintFixConfigLine},
	CodeInvalidStepName:                 {hintFixConfigLine},
	CodeInvalidVariableName:             {hintFixConfigLine},
	CodeInvalidToolName:                 {hintFixConfigLine},
	CodeInvalidCacheLimit:               {hintFixConfigLine},
	CodeAbsolutePathNotAllowed:          {hintFixConfigLine},
	CodeBackslashInPath:                 {hintFixConfigLine},
	CodePathOutsideRoot:                 {hintFixConfigLine},
	CodeInvalidGlobPattern:              {hintFixConfigLine},
	CodeParentReferenceAfterWildcard:    {hintFixConfigLine},
	CodeEmptyProgram:                    {hintFixConfigLine},
	CodeInvalidArgumentReference:        {hintFixConfigLine},
	CodeReservedVariableName:            {hintFixConfigLine},
	CodeDuplicateStepName:               {hintFixConfigLine},
	CodeDuplicateEnvKey:                 {hintFixConfigLine},
	CodeDuplicateRequirementValue:       {hintFixConfigLine},
	CodeUndeclaredTool:                  {hintFixConfigLine},
	CodeEnvConflictsWithRequirement:     {hintFixConfigLine},
	CodePreviousStepNotAvailable:        {hintFixConfigLine},
	CodeCaptureFileCreateFailed:         {hintCheckSpacePath},
	CodeCaptureFileWriteFailed:          {hintCheckSpacePath},
	CodeFiisaDirCreateFailed:            {hintCheckSpacePath},
	CodeLogWriteFailed:                  {hintCheckSpacePath},
	CodeUnexpectedError:                 {hintReportError},
	CodeCacheRemoveFailed:               {hintCheckPermissions},
	CodeOutputNotClosed:                 {hintStopProcesses},
	CodeSubcommandNotFound:              {hintInstallSubcommand},
	CodeConfigFileExists:                {hintRemoveConfig},
	CodeConfigFileCreateFailed:          {hintCheckSpacePath},
}

const tokenOpen = "<"

const tokenClose = ">"

const backtick = "`"

const cacheLimitFormat = "cache directory is %s, limit is %s"

const configDetailFormat = "%s:%d: %s"

const hintAddAbsolutePath = "Add the absolute path of the directory containing `<program>` to PATH."

const hintAddExecutePermission = "Add execute permission to `<program>`."

const hintCheckPermissions = "Check the permissions of `<path>`."

const hintCheckProgram = "Check that `<program>` exists."

const hintCheckResources = "Check the system resource limits, then run `fiisa run` again."

const hintCheckSpacePath = "Check free disk space and the permissions of `<path>`."

const hintCheckStart = "Check that `<program>` can be started."

const hintCheckStepNames = "Check the step names declared in the config file."

const hintCreateConfig = "Create `fiisa.yml` in this directory or a parent directory, or specify the file with `--config <path>`."

const hintCreateDir = "Create `<dir>`, or fix dir in `<file>`."

const hintFixConfigLine = "Fix `<file>` at line `<line>`."

const hintFreeSpace = "Run `fiisa cache prune` to free space."

const hintInstallSubcommand = "Install the subcommand for `<subcommand>` and add its directory to PATH."

const hintInstallProgram = "Install `<program>` or add its directory to PATH."

const hintRaiseLimit = "Set cache.limit in `<file>` to raise the limit."

const hintRemoveConfig = "Remove `<path>`, then run `fiisa config new` again."

const hintReportError = "Report this error to the fiisa developers."

const hintResolveMismatches = "Resolve each mismatch listed above."

const hintResume = "Run `fiisa run` again to resume. Completed steps are skipped."

const hintRunVerify = "Run `fiisa config verify` to verify the environment."

const hintShowUsage = "Run `fiisa --help` to show usage."

const hintSourcesNotFound = "Run the step that generates `<pattern>` first, or fix the pattern in `<file>`."

const hintSpecifyOnce = "Specify step `<step>` only once."

const hintSpecifyPrevious = "Specify the step preceding `<step>` together."

const hintSpecifyValue = "Specify a value for `<flag>`."

const hintStopProcesses = "Stop the processes started by `<name>` before it exits, or redirect their output."

const hintWaitLock = "Wait for the other fiisa process using `<file>` to finish."

const mismatchesFormat = "%d mismatches"

const noHintTemplateFormat = "messages: HintsFor: no hint template for exit code %d"

const oddKeyValuesPanic = "messages: Hints: odd number of kv arguments"

const prerunNoMatchFormat = "prerun %s: pattern %s matched no files"

const previousReferenceFormat = "step %s: %s"

const searchedFormat = "searched %s from %s"

const stepNoMatchFormat = "step %s: pattern %s matched no files"

const subjectFormat = "%s: %s"

func DetailFlagParse(err error) string {
	return err.Error()
}

func DetailUnexpected(err error) string {
	return err.Error()
}

func DetailMismatches(n int) string {
	return fmt.Sprintf(mismatchesFormat, n)
}

func DetailStepNoMatch(step, pattern string) string {
	return fmt.Sprintf(stepNoMatchFormat, step, pattern)
}

func DetailPrerunNoMatch(name, pattern string) string {
	return fmt.Sprintf(prerunNoMatchFormat, name, pattern)
}

func DetailSearched(names []string, currentDir string) string {
	return fmt.Sprintf(searchedFormat, strings.Join(names, listSeparator), currentDir)
}

func DetailConfig(file string, line int, reason string) string {
	return fmt.Sprintf(configDetailFormat, file, line, reason)
}

func DetailCacheLimit(size, limit string) string {
	return fmt.Sprintf(cacheLimitFormat, size, limit)
}

func DetailOSError(subject string, err error) string {
	return fmt.Sprintf(subjectFormat, subject, err.Error())
}

func DetailUnknownCommand(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + CommandSeparator + name
}

func DetailRelativePath(program, found string) string {
	return fmt.Sprintf(subjectFormat, program, found)
}

func DetailArgumentCount(command, reason string) string {
	return fmt.Sprintf(subjectFormat, command, reason)
}

func DetailPreviousReference(step, reference string) string {
	return fmt.Sprintf(previousReferenceFormat, step, reference)
}

func Hints(templates []string, keyValues ...string) []string {
	if len(keyValues)%2 != 0 {
		panic(oddKeyValuesPanic)
	}
	out := make([]string, len(templates))
	for i, t := range templates {
		for j := 0; j < len(keyValues); j += 2 {
			token := tokenOpen + keyValues[j] + tokenClose
			t = strings.ReplaceAll(t, backtick+token+backtick, keyValues[j+1])
			t = strings.ReplaceAll(t, token, keyValues[j+1])
		}
		out[i] = t
	}
	return out
}

func HintsFor(code int, keyValues ...string) []string {
	t, ok := hintTemplates[code]
	if !ok {
		panic(fmt.Sprintf(noHintTemplateFormat, code))
	}
	return Hints(t, keyValues...)
}
