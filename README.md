# fiisa

[English](#english) | [日本語](#日本語)

---

## English

A CLI that executes declared steps. The command name is `fiisa`.

### Installation

```
go install github.com/dannyexmakina/fiisa-core/cmd/fiisa@latest
```

### Usage

```
fiisa run [<step>...]
fiisa config verify
fiisa config new
fiisa cache status
fiisa cache prune [--all | <step>...]
```

- `fiisa run`
  - Executes the steps in the YAML file in the order they are written
- `fiisa config verify`
  - Checks the requirements
- `fiisa config new`
  - Generates `fiisa.yml` in the current directory
- `fiisa cache`
  - Displays and deletes the cache

#### Notes

- For a dry run, specify a definition file for the dry run with `--config`
- To prevent unintended execution by `run`, rename the default YAML file

### Definition File

- If `--config <path>` or `-c <path>` is not specified, the following files are searched for in this order, from the current directory toward its parent directories
  1. `fiisa.<GOOS>.yml`
  2. `fiisa.yml`

```yaml
version: 1

requirement:
  os: [linux, darwin]
  env: [AWS_PROFILE]
  tools: [python]

steps:
  - name: fetch
    description: Fetch raw data
    run: [./scripts/fetch.sh]

  - name: parse
    description: Parse raw data
    run: [python, ./scripts/parse.py]
    args: [$stdout]
```

- `$stdout`, `$stderr`, `$code`
  - Replaced with the paths of the stdout, stderr, and code files of the preceding step

### Cache

- Located in `.fiisa/` in the directory of the definition file
  - The directory in which `.fiisa/` is placed can be specified with `--dir <path>` or `-d <path>`
- Execution is skipped if the footprint matches and the recorded exit code is 0
- Orphaned caches are deleted with `cache prune`
- If `overwrite: true` is specified for a step, the cache of that step is deleted before execution

### Creating Subcommands

https://github.com/dannyexmakina/fiisa-subcommand

---

## 日本語

宣言したステップを実行する CLI。コマンド名は `fiisa`。

### インストール

```
go install github.com/dannyexmakina/fiisa-core/cmd/fiisa@latest
```

### Usage

```
fiisa run [<step>...]
fiisa config verify
fiisa config new
fiisa cache status
fiisa cache prune [--all | <step>...]
```

- `fiisa run`
  - YAMLのステップを記述順に実行する
- `fiisa config verify`
  - requirement を照合する
- `fiisa config new`
  - カレントディレクトリに `fiisa.yml` を生成する
- `fiisa cache`
  - キャッシュの表示・削除

#### 補足

- dryrun の場合、dryrun 用の定義ファイルを `--config` で指定して実行する
- `run` によって意図せず実行されることを防ぐためには、デフォルトのYAMLファイルをリネームする

### 定義ファイル

- `--config <path>`・`-c <path>` 指定なしの場合、カレントディレクトリから親方向に次の順に探索する
  1. `fiisa.<GOOS>.yml`
  2. `fiisa.yml`

```yaml
version: 1

requirement:
  os: [linux, darwin]
  env: [AWS_PROFILE]
  tools: [python]

steps:
  - name: fetch
    description: Fetch raw data
    run: [./scripts/fetch.sh]

  - name: parse
    description: Parse raw data
    run: [python, ./scripts/parse.py]
    args: [$stdout]
```

- `$stdout`・`$stderr`・`$code`
  - 前段のステップの stdout・stderr・code ファイルのパスに置換する

### キャッシュ

- 配置は定義ファイルのディレクトリの `.fiisa/`
  - `--dir <path>`・`-d <path>` で `.fiisa/` を置くディレクトリを指定可能
- フットプリントが一致し、記録の終了コードが 0 の場合は実行を省略する
- 孤立したキャッシュは `cache prune` で削除する
- `overwrite: true` を指定したステップは、該当ステップのキャッシュを削除してから実行する

### サブコマンドの作成方法

https://github.com/dannyexmakina/fiisa-subcommand
