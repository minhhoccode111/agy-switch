# agy-switch

A small CLI to switch between multiple `agy` CLI accounts and check their quota without logging out and back in.

`agy` stores its active login in the system keyring (`service=gemini`, `username=antigravity-unified`). `agy-switch` saves copies of that credential under your own profile names in the same keyring (under `service=agy-switch`) and swaps them in on demand. Tokens stay in the keyring; nothing sensitive is written to disk.

## Requirements

- **Linux only** with a Secret Service keyring (GNOME Keyring) unlocked in the user session; macOS and Windows are not supported
- **`agy` CLI only** (`agy` installed and on `PATH`); does not support Antigravity Desktop or the IDE, which store credentials separately
- Go 1.23+ to install or build from source

## Install

```sh
go install github.com/minhhoccode111/agy-switch@latest
```

From a local clone:

```sh
make build                  # ./bin/agy-switch
# or
make install                # go install into GOPATH/bin
```

## Usage

```sh
# Save an already signed-in account
agy login
agy-switch save personal

# Sign in to another account through agy and save it in one step
agy-switch login work
agy-switch login work --no-browser   # use the code-paste flow instead of a browser

# Switch accounts
agy-switch                           # interactive picker
agy-switch use work                  # direct

# Inspect accounts
agy-switch list                      # saved accounts, active one marked with * (alias: ls)
agy-switch current                   # email, tier and saved name of the active login
agy-switch version                   # print the version (also: -v / --version)

# Quota for the active account (or every saved account)
agy-switch usage                     # active account only
agy-switch usage -a                  # all saved accounts (alias: --all)
agy-switch usage work                # just one account
agy-switch usage --json              # machine-readable output

# Remove a saved copy (does not sign out the active agy session; alias: rm)
agy-switch remove work
```

Use `--force` with `save` or `login` to overwrite an existing saved name.
Set `AGY_SWITCH_ACCESSIBLE=1` to use the accessible interactive picker mode.

`usage` checks the active account by default (or all saved accounts with `-a`/`--all`) and temporarily swaps each saved credential into the active keyring slot, runs `agy --no-server usage --json`, and always restores the account that was active before (including removing the marker and keyring slot if you were signed out). If `agy` refreshed a token during the check, the updated credential is saved back to that profile.

## How it works

- Active login slot: `service=gemini`, `username=antigravity-unified`
- Session marker required by agy: `~/.gemini/antigravity-unified-session` (recreated when switching, because `agy logout` removes it)
- Advisory lock file: `~/.gemini/agy-switch.lock` (serializes concurrent `agy-switch` runs that mutate the active slot)
- Saved profiles: `service=agy-switch`, `username=<name>`
- Active profile is matched by the credential's `id_token_email`
- Tokens refreshed by `agy` are synced back to matching saved profiles when switching, logging in to a new profile, or checking usage
- `usage` briefly swaps each target credential into the active keyring slot while running `agy --no-server usage --json`, so avoid running other `agy` commands during a check
- `login <name>` backs up the current login and marker, and restores both if logout or login fails

## Development

```sh
make test
make vet
make linter-golangci
make format
make build
```
