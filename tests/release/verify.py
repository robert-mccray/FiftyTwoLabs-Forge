"""Verify the exact four release candidate archives, optionally smoke-test a native one."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import stat
import subprocess
import tempfile
import zipfile

TARGETS = [(os_name, arch) for os_name in ('linux', 'windows') for arch in ('amd64', 'arm64')]
NOTICES = ['LICENSE', 'NOTICE', 'THIRD_PARTY_NOTICES.md', 'docs/licenses/go-BSD-3-Clause.txt',
           'docs/licenses/go-PATENTS.txt', 'docs/licenses/go-stdlib-notices.txt',
           'docs/licenses/go-cmp-BSD-3-Clause.txt', 'docs/licenses/jsonschema-go-MIT.txt',
           'docs/licenses/unicode-LICENSE-V3.txt']
VERSION = '1.0.0-rc.1'
SBOM = 'SBOM.spdx.json'
SCANNER = 'golang.org/x/vuln/cmd/govulncheck@v1.11.0'
NAMES = {f'forge-{os_name}-{arch}.zip' for os_name, arch in TARGETS}


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def verify_sbom(sbom, content, binary, revision, name):
    os_name, arch = name.removeprefix('forge-').removesuffix('.zip').split('-')
    digest = hashlib.sha256(content).hexdigest()
    require(sbom['spdxVersion'] == 'SPDX-2.3' and sbom['dataLicense'] == 'CC0-1.0', f'unexpected SBOM format: {name}')
    components = {(package['SPDXID'], package.get('versionInfo'), package['licenseDeclared']) for package in sbom['packages']}
    expected = {('SPDXRef-Package-forge', VERSION, 'Apache-2.0'), ('SPDXRef-Package-go-stdlib', '1.27.5', 'BSD-3-Clause'),
                ('SPDXRef-Package-unicode', '17.0.0', 'Unicode-3.0')}
    contained = {('SPDXRef-Package-go-stdlib', 'CONTAINS', 'SPDXRef-Package-unicode')}
    if os_name == 'windows':
        expected.add(('SPDXRef-Package-cldr', None, 'Unicode-3.0'))
        contained.add(('SPDXRef-Package-go-stdlib', 'CONTAINS', 'SPDXRef-Package-cldr'))
    require(len(sbom['packages']) == len(expected) and components == expected, f'unexpected SBOM components: {name}')
    relationships = {(r['spdxElementId'], r['relationshipType'], r['relatedSpdxElement']) for r in sbom['relationships']}
    require(relationships == contained | {
        ('SPDXRef-DOCUMENT', 'DESCRIBES', 'SPDXRef-Package-forge'),
        ('SPDXRef-File-binary', 'GENERATED_FROM', 'SPDXRef-Package-forge'),
        ('SPDXRef-File-binary', 'STATIC_LINK', 'SPDXRef-Package-go-stdlib')}, f'unexpected SBOM relationships: {name}')
    require(len(sbom['files']) == 1 and sbom['files'][0]['fileName'] == f'./{binary}', f'unexpected SBOM files: {name}')
    digests = {entry['algorithm']: entry['checksumValue'] for entry in sbom['files'][0]['checksums']}
    # SPDX 2.3 requires the SHA-1; it is not relied on.
    require(digests == {'SHA256': digest, 'SHA1': hashlib.sha1(content).hexdigest()}, f'SBOM describes another binary: {name}')
    require(sbom['documentNamespace'].endswith(f'/spdx/{revision}/{os_name}-{arch}-{digest}'), f'unexpected SBOM namespace: {name}')


def verify(directory):
    require({p.name for p in directory.iterdir()} == NAMES | {'SHA256SUMS'}, 'unexpected or missing output')
    lines = (directory / 'SHA256SUMS').read_text(encoding='ascii').splitlines()
    require(len(lines) == len(NAMES), 'wrong checksum count')
    hashes = {}
    for line in lines:
        match = re.fullmatch(r'([a-f0-9]{64})  (forge-(?:linux|windows)-(?:amd64|arm64)\.zip)', line)
        require(match is not None, 'invalid checksum line')
        digest, name = match.groups()
        require(name not in hashes, 'duplicate checksum entry')
        hashes[name] = digest
    require(set(hashes) == NAMES, 'checksum names differ')
    revision = subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip()
    notices = {name: subprocess.check_output(['git', 'show', f'HEAD:{name}']) for name in NOTICES}
    for os_name, arch in TARGETS:
        name = f'forge-{os_name}-{arch}.zip'
        path = directory / name
        require(hashlib.sha256(path.read_bytes()).hexdigest() == hashes[name], f'checksum mismatch: {name}')
        binary = 'forge.exe' if os_name == 'windows' else 'forge'
        with zipfile.ZipFile(path) as archive:
            names = archive.namelist()
            require(len(names) == len(set(names)) and set(names) == set(NOTICES) | {binary, 'RELEASE-INFO.txt', SBOM}, f'unexpected archive member: {name}')
            require(archive.testzip() is None, f'bad ZIP CRC: {name}')
            for entry, content in notices.items():
                require(archive.read(entry) == content, f'changed notice {entry}: {name}')
            info = archive.read('RELEASE-INFO.txt').decode('utf-8').splitlines()
            require(f'Version: {VERSION}' in info and f'Revision: {revision}' in info and 'Toolchain: go1.27.5' in info and f'Target: {os_name}/{arch}' in info, f'wrong release metadata: {name}')
            require(archive.getinfo(binary).file_size > 0 and archive.getinfo(binary).external_attr >> 16 & stat.S_IXUSR, f'missing executable mode: {name}')
            verify_sbom(json.loads(archive.read(SBOM)), archive.read(binary), binary, revision, name)
    print('Verified four archive checksums, exact members, committed notices, source revision and SBOMs.')
    return hashes


def scan(directory):
    """Check the shipped binaries, not the source, for known vulnerabilities."""
    with tempfile.TemporaryDirectory(prefix='forge-release-scan-') as temp:
        for os_name, arch in TARGETS:
            binary = Path(temp) / f'forge-{os_name}-{arch}'
            with zipfile.ZipFile(directory / f'forge-{os_name}-{arch}.zip') as archive:
                binary.write_bytes(archive.read('forge.exe' if os_name == 'windows' else 'forge'))
            result = subprocess.run(['go', 'run', SCANNER, '-mode=binary', str(binary)], timeout=300)
            require(result.returncode == 0, f'vulnerability scan failed: {binary.name}')
    print('Scanned the four release binaries: no known vulnerabilities in the code they contain.')


def smoke(directory):
    os_name = platform.system().lower()
    arch = {'x86_64': 'amd64', 'amd64': 'amd64', 'aarch64': 'arm64', 'arm64': 'arm64'}.get(platform.machine().lower())
    require((os_name, arch) in TARGETS, 'no native artifact for this host')
    binary = 'forge.exe' if os_name == 'windows' else 'forge'
    with tempfile.TemporaryDirectory(prefix='forge-release-smoke-') as temp:
        root = Path(temp)
        # Archive membership and checksums have already been validated.
        with zipfile.ZipFile(directory / f'forge-{os_name}-{arch}.zip') as archive:
            archive.extractall(root)
        exe = root / binary
        exe.chmod(0o755)
        env = dict(os.environ, FORGE_HOME=str(root / 'unused-state'))
        version = subprocess.check_output([str(exe), 'version'], env=env, text=True, timeout=30).strip()
        require(version == VERSION, f'unexpected version: {version}')
        doctor = json.loads(subprocess.check_output([str(exe), 'doctor'], env=env, text=True, timeout=45))
        require(doctor['forge'] == version and doctor['os'] == os_name and doctor['architecture'] == arch and doctor['state_inspected'] is False, 'unexpected doctor metadata')
        require(not (root / 'unused-state').exists(), 'doctor created state')
    print(f'Native {os_name}/{arch} version and read-only doctor passed.')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('directory', type=Path)
    parser.add_argument('--compare', type=Path)
    parser.add_argument('--scan', action='store_true', help='needs Go and network access')
    parser.add_argument('--smoke', action='store_true')
    args = parser.parse_args()
    hashes = verify(args.directory)
    if args.compare:
        require(hashes == verify(args.compare), 'rebuild archive hashes differ')
        require((args.directory / 'SHA256SUMS').read_bytes() == (args.compare / 'SHA256SUMS').read_bytes(), 'rebuild manifests differ')
        print('Independent builds produced identical archives and checksum manifest.')
    if args.scan:
        scan(args.directory)
    if args.smoke:
        smoke(args.directory)


if __name__ == '__main__':
    main()
