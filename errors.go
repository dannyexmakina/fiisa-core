package fiisa

import (
	"errors"
	"io"
	"strings"
)

const (
	CodeStepFailed                      = 1
	CodeInvalidFlag                     = 2
	CodeStepNotFound                    = 3
	CodeVerifyFailed                    = 4
	CodePreviousOutputNotFound          = 5
	CodePrerunFailed                    = 6
	CodeSourcesNotFound                 = 7
	CodeConfigFileNotFound              = 8
	CodeYAMLSyntaxError                 = 9
	CodeCacheLimit                      = 10
	CodeCacheReadFailed                 = 12
	CodeUnknownCommand                  = 13
	CodePreviousOutputReadFailed        = 18
	CodeSourcesReadFailed               = 19
	CodeProcessStartFailed              = 21
	CodeLockAcquisitionFailed           = 22
	CodeProgramNotFound                 = 23
	CodeProgramNotExecutable            = 24
	CodeProgramNotFoundInPath           = 25
	CodeProgramFoundInRelativePathEntry = 26
	CodeWorkingDirNotFound              = 28
	CodeProcessWaitFailed               = 29
	CodeInterrupted                     = 30
	CodeProcessGroupCreateFailed        = 31
	CodeProcessGroupAssignFailed        = 32
	CodeProcessGroupKillFailed          = 33
	CodeProcessResumeFailed             = 34
	CodeEmptyFlagValue                  = 40
	CodeInvalidArgumentCount            = 43
	CodeDuplicateStepArgument           = 48
	CodePreviousStepNotSpecified        = 50
	CodeByteOrderMarkNotAllowed         = 71
	CodeInvalidUTF8                     = 72
	CodeAnchorNotAllowed                = 73
	CodeTagNotAllowed                   = 74
	CodeMultiLineStringNotAllowed       = 75
	CodeFlowMappingNotAllowed           = 76
	CodeDuplicateKey                    = 77
	CodeNonScalarKey                    = 78
	CodeMultipleDocumentsNotAllowed     = 79
	CodeEmptyValueNotAllowed            = 80
	CodeUnknownField                    = 81
	CodeTypeMismatch                    = 82
	CodeUnsupportedVersion              = 83
	CodeNewlineInString                 = 84
	CodeMissingRequiredField            = 85
	CodeInvalidStepName                 = 86
	CodeInvalidVariableName             = 88
	CodeInvalidToolName                 = 89
	CodeInvalidCacheLimit               = 90
	CodeAbsolutePathNotAllowed          = 91
	CodeBackslashInPath                 = 92
	CodePathOutsideRoot                 = 93
	CodeInvalidGlobPattern              = 94
	CodeParentReferenceAfterWildcard    = 95
	CodeEmptyProgram                    = 97
	CodeInvalidArgumentReference        = 98
	CodeReservedVariableName            = 99
	CodeDuplicateStepName               = 103
	CodeDuplicateEnvKey                 = 104
	CodeDuplicateRequirementValue       = 105
	CodeUndeclaredTool                  = 107
	CodeEnvConflictsWithRequirement     = 108
	CodePreviousStepNotAvailable        = 109
	CodeCaptureFileCreateFailed         = 112
	CodeCaptureFileWriteFailed          = 113
	CodeFiisaDirCreateFailed            = 116
	CodeLogWriteFailed                  = 117
	CodeUnexpectedError                 = 120
	CodeCacheRemoveFailed               = 122
	CodeOutputNotClosed                 = 124
	CodeSubcommandNotFound              = 130
	CodeConfigFileExists                = 131
	CodeConfigFileCreateFailed          = 132
)

const errorPrefix = "Error: "

const hintPrefix = "  - "

const detailSeparator = ": "

const sentenceEnd = ".\n"

type Error struct {
	Code   int
	Err    error
	Detail string
	Hint   []string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Err.Error()
	}
	return e.Err.Error() + detailSeparator + e.Detail
}

func (e *Error) Unwrap() error { return e.Err }

func HasMessage(err error, message string) bool {
	if err == nil {
		return false
	}
	if err.Error() == message {
		return true
	}
	switch u := err.(type) {
	case interface{ Unwrap() error }:
		return HasMessage(u.Unwrap(), message)
	case interface{ Unwrap() []error }:
		for _, e := range u.Unwrap() {
			if HasMessage(e, message) {
				return true
			}
		}
	}
	return false
}

func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

func ToError(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := AsError(err); ok {
		return e
	}
	return &Error{
		Code:   CodeUnexpectedError,
		Err:    errors.New(MessageUnexpectedError),
		Detail: DetailUnexpected(err),
		Hint:   HintsFor(CodeUnexpectedError),
	}
}

func PrintError(w io.Writer, e *Error) error {
	if e.Code == CodeStepFailed || e.Code == CodePrerunFailed {
		return nil
	}
	var b strings.Builder
	message := e.Err.Error()
	if e.Detail != "" {
		message = message + detailSeparator + e.Detail
	}
	head := errorPrefix + message + sentenceEnd
	b.WriteString(head)
	for _, h := range e.Hint {
		hint := hintPrefix + h + Newline
		b.WriteString(hint)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
