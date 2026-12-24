# Third-party notices

Forge's original source is licensed under Apache-2.0. Third-party material remains governed by its own terms. The following inventory covers the current Go module graph and Go toolchain used for the development baseline; it is not an exhaustive SBOM or a license audit of an operating system, container image, or separately installed interpreter.

| Component | Purpose | License and notices |
|---|---|---|
| Go 1.27.5 standard library/runtime | Compiled into Forge | [BSD-3-Clause](docs/licenses/go-BSD-3-Clause.txt), [Go patent grant](docs/licenses/go-PATENTS.txt), [additional notices in its source files](docs/licenses/go-stdlib-notices.txt); [upstream](https://github.com/golang/go/tree/go1.27.5) |
| Unicode data 17.0.0, and CLDR time zone names on Windows | Tables inside the Go standard library | [Unicode License V3](docs/licenses/unicode-LICENSE-V3.txt); [upstream](https://github.com/unicode-org/icu/blob/main/LICENSE) |
| github.com/google/jsonschema-go v0.4.4 | Contract test validator only | [MIT](docs/licenses/jsonschema-go-MIT.txt); [upstream](https://github.com/google/jsonschema-go/tree/v0.4.4) |
| github.com/google/go-cmp v0.7.0 | Transitive module, not linked into the production CLI | [BSD-3-Clause](docs/licenses/go-cmp-BSD-3-Clause.txt); [upstream](https://github.com/google/go-cmp/tree/v0.7.0) |
| SPDX 2.3 JSON schema | Release tests only; not in release archives | [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/), by the SPDX Workgroup; [upstream](https://github.com/spdx/spdx-spec/blob/v2.3/schemas/spdx-schema.json) |

The Go notices are copied from the pinned toolchain; module notices are copied from the pinned, checksum-verified module cache. Forge does not bundle the Python interpreter or its SQLite library; users install Python separately. The sample Dockerfile references a Python base image, not a redistributable Forge-built image. If distributing a container, bundled interpreter, additional dependency, or other third-party material, inventory its resolved components and preserve the applicable notices before release.

Release archives must carry `LICENSE`, `NOTICE`, this inventory, and the applicable original third-party license/patent texts, with working relative paths. Each archive also carries `SBOM.spdx.json`. A test compares the additional Go notices with the source files that the pinned toolchain compiles into Forge; it finds them by copyright, public-domain and Unicode wording, so it would miss material that names no source. Review the resolved dependency inventory, applicable notices, SBOM, and actual artifact contents before publishing. The current inventory does not establish legal compliance for an eventual artifact on its own.
