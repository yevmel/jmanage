# jmanage

`jmanage` is a command-line tool for managing JDKs on macOS, Linux, and Windows. Browse the JDKs offered by many vendors in one searchable list, install one with a single key press, and switch the version behind `java` and `javac` whenever you need to.

```sh
jmanage available   # find and install a JDK
jmanage installed   # manage installed JDKs
jmanage env         # print the PATH setup for your shell
jmanage doctor      # check that everything is set up correctly
```

See [Installation](#installation) to get `jmanage` itself.

## Commands

### `jmanage available`

Lists the JDKs available for your operating system and architecture, newest first and grouped by major version.

| Key | Action |
| --- | --- |
| Type | Filter by vendor, product, version, name, or alias |
| Up / Down | Move through the list |
| Enter | Install the highlighted JDK |
| Esc / Ctrl-C | Quit without installing |

The first JDK you install becomes the current one. Later installations leave your selection unchanged; use `jmanage installed` to switch.

### `jmanage installed`

Lists the JDKs installed with `jmanage`. The current JDK is highlighted and marked with `*`.

| Key | Action |
| --- | --- |
| Type | Filter the list |
| Up / Down | Move through the list |
| Enter | Make the highlighted JDK the current one |
| Del | Uninstall the highlighted JDK, after confirming with `y` |
| Esc / Ctrl-C | Quit without changing anything |

Switching takes effect immediately in every shell that has the `jmanage` shims in its `PATH`. If you uninstall the current JDK, `java` and `javac` report an error until you select another one.

JDKs that were installed by other means are not listed.

### `jmanage env`

Prints the snippet that puts the `jmanage` versions of `java` and `javac` in your `PATH`. On macOS and Linux, add it to your `~/.bashrc` or `~/.zshrc`:

```sh
export PATH="$HOME/.jmanage/shims:$PATH"
```

On Windows, `jmanage env` prints PowerShell and Command Prompt (batch) snippets for the shims directory.

You only need to do this once. `jmanage` never edits your shell profile and does not set `JAVA_HOME` in your shell. If other tools rely on `JAVA_HOME`, set it yourself.

### `jmanage doctor`

Checks your setup without changing anything:

- The shims directory is in your `PATH`.
- `java` and `javac` run through `jmanage` instead of another JDK earlier in your `PATH`.
- Every installed JDK still exists on disk.
- `JAVA_HOME` is set. Its value is not validated.

```text
✓ Shims directory in PATH: yes (/home/user/.jmanage/shims)
✗ Shim for java: shadowed by /usr/bin/java; put /home/user/.jmanage/shims earlier in PATH
✓ Shim for javac: used
✓ Installed JDK temurin-21.0.5: found
✓ JAVA_HOME: set (/opt/jdk-21)
```

The exit status is 0 when all checks pass and 1 otherwise. Shell aliases and functions named `java` are not detected.

### Help and version

`jmanage --help` lists the commands and `jmanage --version` prints the version.

### Use in scripts

When input or output is not a terminal, `available` and `installed` print a plain table to stdout and progress messages to stderr. Installing, switching, and uninstalling are only possible in the interactive lists.

```sh
jmanage available | grep Corretto
```

## Installation

`jmanage` runs on macOS, Linux, and Windows, on amd64 and arm64.

### With Homebrew

```sh
brew install yevmel/tap/jmanage
```

Upgrade later with `brew upgrade jmanage`.

### With WinGet (release manifest)

Releases created with this configuration include the generated `yevmel.jmanage*.yaml` manifest files alongside the Windows ZIP archives. To install from a release, download all three manifest files into the same directory, then run:

```powershell
winget install --manifest <manifest-directory>
```

This uses a local manifest and does not submit the package to `microsoft/winget-pkgs`. Local manifest installation must be enabled by an administrator with `winget settings --enable LocalManifestFiles`. Registering a WinGet source is a separate step and is not configured by this release process.

### From a release

Download the archive for your platform from the [releases page](https://github.com/yevmel/jmanage/releases), unpack it, and move the binary to a directory in your `PATH`. macOS and Linux use `.tar.gz`; Windows uses `.zip` and contains `jmanage.exe`.

For example, on a Mac with Apple silicon:

```sh
tar -xzf jmanage_*_darwin_arm64.tar.gz
mv jmanage /usr/local/bin/
```

On Windows, extract the ZIP in PowerShell and then move `jmanage.exe` to a directory already in your `PATH`:

```powershell
Expand-Archive jmanage_*_windows_amd64.zip -DestinationPath .
```

The binaries are not notarized, so macOS may block one downloaded with a browser. To allow it, remove the quarantine attribute:

```sh
xattr -d com.apple.quarantine /usr/local/bin/jmanage
```

The Homebrew cask does this for you.

### From source

[Build the binary](#building), then copy it to a directory in your `PATH`. On Unix:

```sh
install -m 0755 bin/jmanage /usr/local/bin/jmanage
```

On Windows, copy `bin/jmanage.exe` to a directory already in your `PATH`.

## How it works

### Files

| Path | Content |
| --- | --- |
| `~/Library/Java/JavaVirtualMachines/` | Installed JDKs on macOS |
| `~/.jmanage/jdks/` | Installed JDKs on Linux and Windows |
| `~/.jmanage/installs/` | Metadata of installed JDKs |
| `~/.jmanage/current` | Name of the current JDK |
| `~/.jmanage/shims/` | Shims for `java` and `javac` (`.cmd` wrappers on Windows) |
| `~/.jmanage/jdks.json` | Cached list of available JDKs |

### Shims

On macOS and Linux, `~/.jmanage/shims/java` and `~/.jmanage/shims/javac` are symbolic links to `jmanage`. On Windows, `java.cmd` and `javac.cmd` are wrappers that invoke the stable `jmanage.exe` with an explicit tool name, so no symlink privileges are required. When run through either kind of shim, `jmanage` starts the same tool from the current JDK with `JAVA_HOME` set to that JDK. Arguments, standard streams, other environment variables, and the exit status are preserved.

The shims are created when you first install a JDK and refreshed each time you install or select one. If you move the `jmanage` binary, select a JDK in `jmanage installed` to repair them. Unrelated files in the shims directory are never overwritten. Windows wrappers are intended for command shells; programs that bypass a shell and require an `.exe` shim need a native launcher instead.

### List of available JDKs

The list comes from the [JetBrains JDK feed](https://download.jetbrains.com/jdk/feed/v1/jdks.json) and is cached for 24 hours. If it cannot be refreshed, `jmanage` prints a warning and uses the older copy, or fails if there is none.

### Installing a JDK

Each download must match the SHA-256 checksum from the feed. Archives are checked for unsafe paths and links while being extracted, and a JDK is moved to its final location only once it is complete and contains an executable `bin/java` (`bin/java.exe` on Windows). Failed installations are cleaned up.

Both `tar.gz` and ZIP packages are supported. ZIP extraction accepts regular files and directories and rejects special entries such as symlinks. ZIP packages are recommended on Windows.

### Configuration

These environment variables override the defaults:

| Variable | Purpose | Default |
| --- | --- | --- |
| `JMANAGE_STATE_DIR` | Metadata, selection, and cache | `~/.jmanage` |
| `JMANAGE_INSTALL_DIR` | Installed JDKs | `~/Library/Java/JavaVirtualMachines` on macOS, `<state>/jdks` on Linux and Windows |
| `JMANAGE_SHIMS_DIR` | Shims | `<state>/shims` |
| `JMANAGE_FEED_URL` | List of available JDKs | `https://download.jetbrains.com/jdk/feed/v1/jdks.json` |

Set them in your shell profile rather than for a single command, because the shims read them too.

## Development

### Building

You need Go 1.27.4 or newer. Make is optional and provides the convenience targets below.

```sh
make build
```

The binary is written to `bin/jmanage`, or `bin/jmanage.exe` on Windows. On Windows, you can also build directly with Go:

```sh
go build -trimpath -o bin/jmanage.exe ./cmd/jmanage
```

### Other tasks

```sh
make test       # Run all tests
make lint       # Run go vet, and golangci-lint if installed
make fmt        # Format the code
make snapshot   # Build release archives and the Homebrew cask locally
make clean      # Remove bin/ and dist/
```

The tests use local HTTP servers and fake JDKs. They do not download real JDKs or touch your installed ones.

## Disclaimer

`jmanage` loads its list of JDKs from a feed published by JetBrains. This project and its author are not affiliated with, endorsed by, or sponsored by JetBrains in any way.

## License

`jmanage` is released under the [MIT License](LICENSE).
