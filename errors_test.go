package fiisa

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

type errorWriter struct{ calls int }

func TestToError(t *testing.T) {
	base := &Error{Code: CodeStepNotFound, Err: errors.New(MessageStepNotFound), Detail: "x"}
	tests := []struct {
		name   string
		inputs error
		want   *Error
	}{
		{"nil", nil, nil},
		{"*Error", base, base},
		{"wrapped *Error", fmt.Errorf("outer: %w", base), base},
		{"joined *Error", errors.Join(errors.New("a"), base), base},
	}
	for _, testCase := range tests {
		if got := ToError(testCase.inputs); got != testCase.want {
			t.Errorf("%s: ToError = %v, want %v", testCase.name, got, testCase.want)
		}
	}

	got := ToError(fmt.Errorf("wrap: %w", errors.New("boom")))
	if got == nil || got.Code != CodeUnexpectedError || !HasMessage(got, MessageUnexpectedError) {
		t.Fatalf("ToError(plain) = %v", got)
	}
	if got.Detail != "wrap: boom" {
		t.Errorf("Detail = %q", got.Detail)
	}
	if want := []string{"Report this error to the fiisa developers."}; !reflect.DeepEqual(got.Hint, want) {
		t.Errorf("Hint = %q", got.Hint)
	}
}

func TestErrorErrorString(t *testing.T) {
	tests := []struct {
		e    *Error
		want string
	}{
		{&Error{Err: errors.New(MessageInterrupted)}, "interrupted"},
		{&Error{Err: errors.New(MessageStepNotFound), Detail: "x"}, "step not found: x"},
	}
	for _, testCase := range tests {
		if got := testCase.e.Error(); got != testCase.want {
			t.Errorf("Error() = %q, want %q", got, testCase.want)
		}
	}
}

func TestErrorHasMessage(t *testing.T) {
	base := &Error{Code: CodeStepNotFound, Err: errors.New(MessageStepNotFound), Detail: "x"}
	tests := []struct {
		name    string
		err     error
		message string
		want    bool
	}{
		{"nil", nil, MessageStepNotFound, false},
		{"direct", errors.New(MessageStepNotFound), MessageStepNotFound, true},
		{"*Error", base, MessageStepNotFound, true},
		{"wrapped", fmt.Errorf("ctx: %w", base), MessageStepNotFound, true},
		{"joined", errors.Join(errors.New("a"), base), MessageStepNotFound, true},
		{"different", base, MessageStepFailed, false},
		{"prefix only", errors.New(MessageStepNotFound + ": x"), MessageStepNotFound, false},
	}
	for _, testCase := range tests {
		if got := HasMessage(testCase.err, testCase.message); got != testCase.want {
			t.Errorf("%s: HasMessage = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

func TestErrorAsError(t *testing.T) {
	base := &Error{Code: CodeStepNotFound, Err: errors.New(MessageStepNotFound)}
	if e, ok := AsError(fmt.Errorf("w: %w", base)); !ok || e != base {
		t.Errorf("AsError(wrapped) = %v, %v", e, ok)
	}
	if e, ok := AsError(errors.New("plain")); ok || e != nil {
		t.Errorf("AsError(plain) = %v, %v", e, ok)
	}
}

func (w *errorWriter) Write(p []byte) (int, error) {
	w.calls++
	return 0, errors.New("write failed")
}

func TestErrorPrintError(t *testing.T) {
	tests := []struct {
		e    *Error
		want string
	}{
		{
			&Error{Code: 4, Err: errors.New(MessageVerifyFailed), Detail: "2 mismatches", Hint: []string{"a", "b"}},
			"Error: verify failed: 2 mismatches.\n  - a\n  - b\n",
		},
		{
			&Error{Code: 30, Err: errors.New(MessageInterrupted)},
			"Error: interrupted.\n",
		},
		{
			&Error{Code: CodeStepFailed, Err: errors.New(MessageStepFailed)},
			"",
		},
		{
			&Error{Code: CodePrerunFailed, Err: errors.New(MessagePrerunFailed)},
			"",
		},
	}
	for _, testCase := range tests {
		var b strings.Builder
		if err := PrintError(&b, testCase.e); err != nil {
			t.Fatal(err)
		}
		if b.String() != testCase.want {
			t.Errorf("PrintError = %q, want %q", b.String(), testCase.want)
		}
	}
	w := &errorWriter{}
	if err := PrintError(w, tests[0].e); err == nil || w.calls != 1 {
		t.Errorf("PrintError to failing writer = %v, calls %d", err, w.calls)
	}
}
