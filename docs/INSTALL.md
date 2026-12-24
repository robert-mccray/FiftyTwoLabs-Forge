# Install, upgrade and remove Forge

Forge is one program in one folder. It needs no administrator rights, runs nothing in the background, and is not added to your system in any other way.

## What you need

- Windows or Linux, on amd64 (most PCs) or arm64.
- Python 3.10 or later with SQLite, available as `python` or `python3`. The standard installers include SQLite.
- `kubectl` and a Kind cluster named `forge-local`, only if you want to use `forge deploy plan`.

## Install

Download the archive for your system and `SHA256SUMS` from the [releases page](https://github.com/robert-mccray/FiftyTwoLabs-Forge/releases).

**Windows PowerShell**, in the download folder:

```powershell
Get-FileHash forge-windows-amd64.zip
Get-Content SHA256SUMS
Expand-Archive forge-windows-amd64.zip -DestinationPath forge
cd forge
.\forge.exe version
.\forge.exe doctor
```

The hash must match the line for your archive in `SHA256SUMS`; upper and lower case do not matter. Windows may warn you, because the program has no code-signing certificate.

**Linux**, in the download folder:

```sh
sha256sum --check --ignore-missing SHA256SUMS
unzip forge-linux-amd64.zip -d forge
cd forge
./forge version
./forge doctor
```

`forge doctor` fails if Python or SQLite is missing. The optional tools it lists can be `false`. Next, follow the [quickstart](../README.md#quickstart).

### Check where the files were built

Releases after `1.0.0-rc.1` have a GitHub attestation. It shows which workflow and which commit a file was built from. With the [GitHub CLI](https://cli.github.com), signed in to any GitHub account, run:

```sh
gh attestation verify forge-linux-amd64.zip --repo robert-mccray/FiftyTwoLabs-Forge --source-ref refs/heads/main --signer-workflow robert-mccray/FiftyTwoLabs-Forge/.github/workflows/release-build.yml
```

Use the name of the file you downloaded. The command passes only if this repository's release workflow built that exact file from `main`. To check the commit too, add `--source-digest` and the full commit ID that the release page names. The attestation does not stop Windows from warning about the program.

## Where Forge keeps your data

| System | Folder |
|---|---|
| Windows | `%AppData%\FiftyTwoLabs\Forge` |
| Linux | `$XDG_CONFIG_HOME/FiftyTwoLabs/Forge`, or `~/.config/FiftyTwoLabs/Forge` |

Set `FORGE_HOME` to use another folder. Keep it private and on a local disk. Projects made with `forge project init` stay in the folder you chose for them.

## Upgrade

1. Wait for running Forge commands to finish.
2. Copy the data folder somewhere safe.
3. Extract the new archive into a new folder, and use that `forge` from now on.
4. Run `forge service list` and `forge evidence list` to check that everything is there.

Data from `1.0.0-rc.1` needs no conversion. An older development database is upgraded the first time a command such as `forge service list` opens it. Forge first saves a copy beside it, named `forge-schema-v1-….sqlite3`. Older versions of Forge cannot read the upgraded database.

To go back to an older version, use the older program with the copy you made in step 2.

## Remove

1. Export any evidence you want to keep: `forge evidence export --id RUN_ID --sanitized`.
2. Delete the folder you extracted Forge into.
3. Delete the data folder. This removes your service list and all evidence for good.
4. Delete the projects you created, if you no longer need them.

## Known limits

- One person on one computer. There is no server, web page or shared access.
- Forge checks only services made from its built-in sample. If you change the sample's files, the check is skipped, never passed.
- `forge deploy plan` shows a deployment but cannot carry it out.
- Forge is not a sandbox. Do not use it with code you do not trust.
- Measurements describe the sample on your computer, not production performance.
- The checksums show a damaged download. They come from the same page as the files, so they cannot show a forged one. The attestation can.

To report a security problem, see the [security policy](../SECURITY.md).
