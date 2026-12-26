package main

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/dannyexmakina/fiisa-core"
	"github.com/dannyexmakina/fiisa-core/core"
)

type flags struct {
	config string
	dir    string
	all    bool
}

type writerFunction func([]byte)

func (f writerFunction) Write(b []byte) (int, error) {
	f(b)
	return len(b), nil
}

func Run(args []string) int {
	fiisa.IgnoreSIGPIPE()
	interrupt := fiisa.NewInterrupt()
	fiisa.WatchSignals(interrupt)
	return execute(args[1:], fiisa.NewTerminal(os.Stdout, os.Stderr), interrupt)
}

func execute(args []string, terminal *fiisa.Terminal, interrupt *fiisa.Interrupt) int {
	root := newRootCommand(terminal, interrupt)
	root.SetArgs(args)
	e := fiisa.ToError(root.Execute())
	if interrupt.Interrupted() {
		e = &fiisa.Error{Code: fiisa.CodeInterrupted, Err: errors.New(fiisa.MessageInterrupted), Hint: fiisa.HintsFor(fiisa.CodeInterrupted)}
	}
	if e == nil {
		return 0
	}
	fiisa.PrintError(writerFunction(terminal.Stderr), e)
	return e.Code
}

func asError(e *fiisa.Error) error {
	if e == nil {
		return nil
	}
	return e
}

func flagError(_ *cobra.Command, err error) error {
	return &fiisa.Error{Code: fiisa.CodeInvalidFlag, Err: errors.New(fiisa.MessageInvalidFlag), Detail: fiisa.DetailFlagParse(err), Hint: fiisa.HintsFor(fiisa.CodeInvalidFlag)}
}

func unknownCommand(command *cobra.Command, parent, name string) *fiisa.Error {
	command.InitDefaultHelpFlag()
	command.Help()
	return &fiisa.Error{Code: fiisa.CodeUnknownCommand, Err: errors.New(fiisa.MessageUnknownCommand), Detail: fiisa.DetailUnknownCommand(parent, name), Hint: fiisa.HintsFor(fiisa.CodeUnknownCommand)}
}

func newRootCommand(terminal *fiisa.Terminal, interrupt *fiisa.Interrupt) *cobra.Command {
	f := &flags{}
	root := &cobra.Command{
		Use:           rootUse,
		Short:         rootShort,
		Version:       fiisa.Version,
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          f.checkArgs(argsAny),
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) == 0 {
				return command.Help()
			}
			return unknownCommand(command, "", args[0])
		},
	}
	root.SetVersionTemplate(versionTemplate)
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetFlagErrorFunc(flagError)
	root.SetOut(writerFunction(terminal.Stdout))
	root.SetErr(writerFunction(terminal.Stderr))
	root.Flags().Bool(versionFlag, false, versionUsage)
	root.PersistentFlags().StringVarP(&f.config, configFlag, configShorthand, "", configUsage)
	root.PersistentFlags().StringVarP(&f.dir, dirFlag, dirShorthand, "", dirUsage)

	disabled := func(name string) *cobra.Command {
		return &cobra.Command{
			Use:                name,
			Hidden:             true,
			DisableFlagParsing: true,
			RunE: func(command *cobra.Command, args []string) error {
				return unknownCommand(root, "", name)
			},
		}
	}
	root.SetHelpCommand(disabled(cobra.ShellCompRequestCmd))
	root.AddCommand(disabled(cobra.ShellCompNoDescRequestCmd))

	run := &cobra.Command{
		Use:   runUse,
		Short: runShort,
		Args:  f.checkArgs(argsAny),
		RunE: func(command *cobra.Command, args []string) error {
			return asError(core.Run(f.config, f.dir, args, terminal, interrupt))
		},
	}

	verify := &cobra.Command{
		Use:   verifyUse,
		Short: verifyShort,
		Args:  f.checkArgs(argsNone),
		RunE: func(command *cobra.Command, args []string) error {
			return asError(core.ConfigVerify(f.config, terminal))
		},
	}

	newCommand := &cobra.Command{
		Use:   newUse,
		Short: newShort,
		Args:  f.checkArgs(argsNone),
		RunE: func(command *cobra.Command, args []string) error {
			return asError(core.ConfigNew())
		},
	}

	config := &cobra.Command{
		Use:   configUse,
		Short: configShort,
		Args:  cobra.ArbitraryArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) == 0 {
				return command.Help()
			}
			return unknownCommand(command, configUse, args[0])
		},
	}
	config.AddCommand(verify, newCommand)

	cache := &cobra.Command{
		Use:   cacheUse,
		Short: cacheShort,
		Args:  cobra.ArbitraryArgs,
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) == 0 {
				return command.Help()
			}
			return unknownCommand(command, cacheUse, args[0])
		},
	}
	cacheStatus := &cobra.Command{
		Use:   statusUse,
		Short: statusShort,
		Args:  f.checkArgs(argsNone),
		RunE: func(command *cobra.Command, args []string) error {
			return asError(core.CacheStatus(f.config, f.dir, terminal))
		},
	}
	prune := &cobra.Command{
		Use:   pruneUse,
		Short: pruneShort,
		Args:  f.checkArgs(argsNoneWithAll),
		RunE: func(command *cobra.Command, args []string) error {
			return asError(core.CachePrune(f.config, f.dir, args, f.all, terminal, interrupt.Interrupted))
		},
	}
	prune.Flags().BoolVar(&f.all, allFlag, false, allUsage)
	cache.AddCommand(cacheStatus, prune)
	root.AddCommand(run, config, cache)
	return root
}

func (f *flags) checkArgs(rule int) cobra.PositionalArgs {
	return func(command *cobra.Command, args []string) error {
		if e := f.checkFlags(command); e != nil {
			return e
		}
		reason := ""
		switch {
		case rule == argsNone && len(args) > 0:
			reason = reasonNoArguments + strconv.Itoa(len(args))
		case rule == argsNoneWithAll && f.all && len(args) > 0:
			reason = reasonNoArgumentsWithAll + strconv.Itoa(len(args))
		}
		if reason != "" {
			name := strings.TrimPrefix(command.CommandPath(), command.Root().Name()+fiisa.CommandSeparator)
			return &fiisa.Error{Code: fiisa.CodeInvalidArgumentCount, Err: errors.New(fiisa.MessageInvalidArgumentCount), Detail: fiisa.DetailArgumentCount(name, reason), Hint: fiisa.HintsFor(fiisa.CodeInvalidArgumentCount)}
		}
		return nil
	}
}

func (f *flags) checkFlags(command *cobra.Command) error {
	var empty *fiisa.Error
	command.Flags().Visit(func(changedFlag *pflag.Flag) {
		if empty != nil || changedFlag.Value.Type() == boolType {
			return
		}
		if changedFlag.Value.String() == "" {
			name := flagPrefix + changedFlag.Name
			empty = &fiisa.Error{Code: fiisa.CodeEmptyFlagValue, Err: errors.New(fiisa.MessageEmptyFlagValue), Detail: name, Hint: fiisa.HintsFor(fiisa.CodeEmptyFlagValue, hintKeyFlag, name)}
		}
	})
	if empty != nil {
		return empty
	}
	return nil
}
