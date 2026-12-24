"""Verify the exact four release archives, optionally smoke-test a native one."""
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
VERSION = '1.0.0'
SBOM = 'SBOM.spdx.json'
SCANNER = 'golang.org/x/vuln/cmd/govulncheck@v1.11.0'
# The checksums of the published release, so that a replaced file is refused.
PREVIOUS_VERSION = '1.0.0-rc.1'
PREVIOUS = {
    'forge-linux-amd64.zip': 'eb18595ce5945cddec8614c76b1c98dc7c0e53d085f7fe569c750991cc88a124',
    'forge-linux-arm64.zip': '39a0487db3ef52beff920e2ee59cdcfc6d450c4acb2e2869d0826b4049ca25dc',
    'forge-windows-amd64.zip': 'fa42993ef9d54aca4ecd27044bee17ac395fed3d1729b36276f25fcebb68e575',
    'forge-windows-arm64.zip': '9cd3ee5d1dbe6dbc187cc7c7c9f34cc45714e33043f21556f8eaa827bfd338d6',
}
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


def unpack(directory, root):
    """Extract the archive for this machine and return its executable."""
    os_name = platform.system().lower()
    arch = {'x86_64': 'amd64', 'amd64': 'amd64', 'aarch64': 'arm64', 'arm64': 'arm64'}.get(platform.machine().lower())
    require((os_name, arch) in TARGETS, 'no native artifact for this host')
    # The caller has already validated the members and the checksum.
    with zipfile.ZipFile(directory / f'forge-{os_name}-{arch}.zip') as archive:
        archive.extractall(root)
    exe = root / ('forge.exe' if os_name == 'windows' else 'forge')
    exe.chmod(0o755)
    return exe, os_name, arch


def run(exe, home, *args):
    """Run one Forge command as a user would, outside the repository."""
    result = subprocess.run([str(exe), *map(str, args)], env=dict(os.environ, FORGE_HOME=str(home)), cwd=exe.parent,
                            text=True, encoding='utf-8', capture_output=True, timeout=120)
    require(result.returncode == 0, f'forge {" ".join(map(str, args))} failed with {result.returncode}: {result.stderr}')
    return result.stdout


def quickstart(exe, home):
    """Follow the README's quickstart and return the run ID."""
    project = exe.parent / 'demo'
    run(exe, home, 'project', 'init', '--dir', 'demo', '--name', 'sample-api', '--owner', 'sample-team')
    run(exe, home, 'service', 'register', '--manifest', 'demo/forge.json')
    status = json.loads(run(exe, home, 'status'))
    require([(s['service'], s['outcome']) for s in status] == [('sample-api', 'unknown')], f'unexpected first status: {status}')
    record = json.loads(run(exe, home, 'verify', '--service', 'sample-api'))
    require((record['state'], record['outcome']) == ('succeeded', 'passed'), f'verification did not pass: {record}')
    require(json.loads(run(exe, home, 'evidence', 'list')) == [record], 'the evidence list differs from the verification')
    status = json.loads(run(exe, home, 'status'))
    require([(s['service'], s['outcome'], s['lastRun'], s['freshness']) for s in status]
            == [('sample-api', 'passed', record['id'], 'fresh')], f'unexpected status: {status}')
    export = run(exe, home, 'evidence', 'export', '--id', record['id'], '--sanitized')
    require(json.loads(export)['evidence']['id'] == record['id'], 'the export is for another run')
    for private in ('sample-api', 'sample-team', json.dumps(str(project))[1:-1]):
        require(private not in export, 'the sanitized export names the service, its owner or its path')
    return record['id']


def smoke(directory):
    with tempfile.TemporaryDirectory(prefix='forge-release-smoke-') as temp:
        root = Path(temp).resolve()
        exe, os_name, arch = unpack(directory, root)
        home = root / 'state'
        version = run(exe, home, 'version').strip()
        require(version == VERSION, f'unexpected version: {version}')
        doctor = json.loads(run(exe, home, 'doctor'))
        require(doctor['forge'] == version and doctor['os'] == os_name and doctor['architecture'] == arch and doctor['state_inspected'] is False, 'unexpected doctor metadata')
        require(not home.exists(), 'doctor created state')
        quickstart(exe, home)
    print(f'Native {os_name}/{arch} version, read-only doctor and full quickstart passed.')


def upgrade(directory, previous):
    """Create data with the published release, then use it with this build."""
    with tempfile.TemporaryDirectory(prefix='forge-release-upgrade-') as temp:
        root = Path(temp).resolve()
        for name in ('old', 'new'):
            (root / name).mkdir()
        for path in previous.iterdir():
            require(hashlib.sha256(path.read_bytes()).hexdigest() == PREVIOUS.get(path.name), f'not a published {PREVIOUS_VERSION} archive: {path.name}')
        old, os_name, arch = unpack(previous, root / 'old')
        new, _, _ = unpack(directory, root / 'new')
        home = root / 'state'
        require(run(old, home, 'version').strip() == PREVIOUS_VERSION, 'unexpected previous version')
        first = quickstart(old, home)
        queries = [('service', 'list'), ('service', 'show', '--name', 'sample-api'), ('evidence', 'list'),
                   ('evidence', 'show', '--id', first), ('evidence', 'export', '--id', first, '--sanitized'), ('status',)]
        before = {query: run(old, home, *query) for query in queries}
        for query in queries:
            require(run(new, home, *query) == before[query], f'different after the upgrade: forge {" ".join(query)}')
        second = json.loads(run(new, home, 'verify', '--service', 'sample-api'))
        require(second['outcome'] == 'passed', f'verification did not pass after the upgrade: {second}')
        require({r['id'] for r in json.loads(run(new, home, 'evidence', 'list'))} == {first, second['id']}, 'evidence was lost in the upgrade')
        require(run(new, home, 'evidence', 'show', '--id', first) == before[('evidence', 'show', '--id', first)], 'the older evidence changed')
    print(f'Native {os_name}/{arch} data from {PREVIOUS_VERSION} is unchanged and usable.')


def cluster(directory):
    """Plan a deployment against the running Kind cluster named forge-local, and check that it adds or removes no namespace, deployment or service."""
    def kubectl(*args, **options):
        result = subprocess.run(['kubectl', '--context', 'kind-forge-local', *args], text=True, capture_output=True, timeout=120, **options)
        require(result.returncode == 0, f'kubectl {" ".join(args)} failed: {result.stderr}')
        return result.stdout

    def objects():
        return sorted(kubectl('get', 'namespaces,deployments,services,pods', '--all-namespaces', '--output', 'name').split())

    with tempfile.TemporaryDirectory(prefix='forge-release-cluster-') as temp:
        root = Path(temp).resolve()
        exe, _, _ = unpack(directory, root)
        home = root / 'state'
        quickstart(exe, home)
        before = objects()
        require(before, 'the cluster lists no objects, so this test proves nothing')
        plan = json.loads(run(exe, home, 'deploy', 'plan', '--service', 'sample-api', '--environment', 'local'))
        require(plan['applied'] is False, 'the plan claims to be applied')
        server = kubectl('config', 'view', '--minify', '--output', 'jsonpath={.clusters[0].cluster.server}')
        require(plan['plan']['target'] == {'context': 'kind-forge-local', 'server': server}, f'unexpected target: {plan["plan"]["target"]}')
        resources = plan['plan']['resources']
        require([r['kind'] for r in resources] == ['Namespace', 'Deployment', 'Service'], 'unexpected resources')
        for resource in resources:
            # The real API server checks each resource without storing it. The planned
            # namespace does not exist, so the check uses the default one.
            if 'namespace' in resource['metadata']:
                resource['metadata']['namespace'] = 'default'
            kubectl('create', '--dry-run=server', '--validate=strict', '--filename', '-', input=json.dumps(resource))
        after = objects()
        require('namespace/forge-sample-api' not in after, 'planning created the namespace')
        # Kubernetes may still be starting its own pods.
        require([o for o in after if not o.startswith('pod/')] == [o for o in before if not o.startswith('pod/')], 'planning changed the cluster')
    print('A real Kind cluster was recognized, its API server accepted the planned resources, and its namespaces, deployments and services stayed the same.')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('directory', type=Path)
    parser.add_argument('--compare', type=Path)
    parser.add_argument('--scan', action='store_true', help='needs Go and network access')
    parser.add_argument('--smoke', action='store_true')
    parser.add_argument('--cluster', action='store_true', help='needs kubectl and a running Kind cluster named forge-local')
    parser.add_argument('--upgrade-from', type=Path, metavar='DIRECTORY', help='archives of the previous published release')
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
    if args.upgrade_from:
        upgrade(args.directory, args.upgrade_from)
    if args.cluster:
        cluster(args.directory)


if __name__ == '__main__':
    main()
