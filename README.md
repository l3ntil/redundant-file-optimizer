# redundant-file-optimizer (RFO)

A CLI utility to conserve space in directories with large amounts of duplicate data by
identifying duplicate files and creating shared file objects.

## Installation

The latest build of this project can be found attached to releases on the [Releases page](https://gitlab.com/l3ntil/redundant-file-optimizer/-/releases).

## Usage

### Optimizing a Directory

**NOTE: Because hard linking shares the underlying INode, links to shared files will all be given the same permissions.**

```shell
redundant-file-optimizer optimize - Optimize the files under the given directory.

USAGE:
   redundant-file-optimizer optimize [command options]

OPTIONS:
   --directory value, -d value                                              The directory to optimize files under.
   --include-pattern value, -i value [ --include-pattern value, -i value ]  Regex patterns matching files to explicitly include in this operation. If defined, all non-matching files will be excluded.
   --exclude-pattern value, -e value [ --exclude-pattern value, -e value ]  Regex patterns matching files to explicitly exclude from this operation.
   --parallel-limit value, -p value                                         The maximum number of concurrent operations that can run at a time. (default: 8)
   --no-cache, -c                                                           Whether the file cache should be ignored when building the file hash table. (default: false)
   --help, -h                                                               show help
```

### Restoring a Directory

```shell
redundant-file-optimizer restore - Restore an optimized directory to an unoptimized state.

USAGE:
   redundant-file-optimizer restore [command options]

OPTIONS:
   --directory value, -d value  The directory to run this operation against.
   --help, -h                   show help
```

## Examples

Optimize all files under the `my-files` directory:

```shell
redundant-file-optimizer optimize -d my-files
```

Optimize all files under the current directory whose path contains the string `data`:

```shell
redundant-file-optimizer optimize -i '.*data.*' -d .
```

Restore all files under the current directory:

```shell
redundant-file-optimizer restore -d .
```
