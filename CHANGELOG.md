# Changelog

## 6.2.1 (2026-12-29)

### 🎯 Core

- 📦 **Dependencies**: Update `github.com/roadrunner-server/endure/v2` to `v2.7.3`, `github.com/prometheus/common` to `v0.75.0`, `github.com/pandatix/go-abnf` to `v0.6.0`, `golang.org/x/sys` to `v0.51.0`, and align Go toolchain settings.

## 6.2.0 (2026-12-06)

### 🎯 Core

- ✨ **Multi-address binding**: Accept either a single listen address string or a list of addresses in `metrics.address`, serve Prometheus metrics concurrently across all listeners, and return collector registration errors before binding. See [PR #226](https://github.com/roadrunner-server/metrics/pull/226) and [roadrunner#2448](https://github.com/roadrunner-server/roadrunner/issues/2448).
- 📦 **Dependencies**: Require `github.com/roadrunner-server/tcplisten` `v1.7.0`.

## [6.1.0](https://github.com/roadrunner-server/metrics/compare/v6.0.0...v6.1.0) (2026-10-14)


### Features

* add prefix and labels for the metrics of RoadRunner plugins ([d61a6b4](https://github.com/roadrunner-server/metrics/commit/d61a6b414637de1c890ee1e263f34ecdf6e31ada))
* add prefix and labels for the metrics of RoadRunner plugins ([c551415](https://github.com/roadrunner-server/metrics/commit/c5514156ccd8f703866c16f956b7fea787f1b42f))
