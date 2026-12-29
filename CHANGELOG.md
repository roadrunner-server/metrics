# Changelog

## [6.2.1](https://github.com/roadrunner-server/metrics/compare/v6.2.0...v6.2.1) (2026-12-29)


### Miscellaneous Chores

* **release:** prepare v6.2.1 release ([25659fc](https://github.com/roadrunner-server/metrics/commit/25659fcd2cef98a4ee4e89eb95a756322f20454d))

## 6.2.0 (2026-12-06)

### 🎯 Core

- ✨ **Multi-address binding**: Accept either a single listen address string or a list of addresses in `metrics.address`, serve Prometheus metrics concurrently across all listeners, and return collector registration errors before binding. See [PR #226](https://github.com/roadrunner-server/metrics/pull/226) and [roadrunner#2448](https://github.com/roadrunner-server/roadrunner/issues/2448).
- 📦 **Dependencies**: Require `github.com/roadrunner-server/tcplisten` `v1.7.0`.

## [6.1.0](https://github.com/roadrunner-server/metrics/compare/v6.0.0...v6.1.0) (2026-10-14)


### Features

* add prefix and labels for the metrics of RoadRunner plugins ([d61a6b4](https://github.com/roadrunner-server/metrics/commit/d61a6b414637de1c890ee1e263f34ecdf6e31ada))
* add prefix and labels for the metrics of RoadRunner plugins ([c551415](https://github.com/roadrunner-server/metrics/commit/c5514156ccd8f703866c16f956b7fea787f1b42f))
