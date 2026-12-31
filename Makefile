# =============================================================================
# mcp-paperless-ngx — Makefile (build-system interface, R07 / N31)
#
# Единый build-интерфейс, к которому привязывается CI вместо прямых команд
# (go test / golangci-lint / gosec / govulncheck / go-arch-lint / gremlins).
# Таргеты идентичны для любых CI-провайдеров (GitHub / GitLab / Forgejo).
#
# Interface targets:
#   make build                          собрать релизные бинарники через goreleaser
#                                       (build --snapshot --clean) в dist/ (B01/B02/B04)
#   make container-image                собрать Docker-образ ТОЛЬКО из артефакта `build`
#                                       (B04), без перекомпиляции внутри образа (N18)
#   make container-image push=true      собрать + запушить образ (нужны IMAGE + creds)
#   make test                           юнит-тесты с -race + гейт покрытия >= 95% (C01/C04GO)
#   make lint                           все линтеры (golangci-lint + govulncheck +
#                                       go-arch-lint + gosec); замечания исправляются
#                                       (C03GO/C05GO/C06GO/C07GO)
#   make e2e                            e2e-тесты с build-тегом через go-docker-testsuite (C09GO)
#   make mutation                       mutation-тестирование gremlins (C08GO) — жёсткий гейт
#
# gitleaks остаётся ВНЕ этого интерфейса — это отдельный жёсткий CI-джоб (R07/N31).
# =============================================================================

# Имя бинарника (см. cmd/server и .goreleaser.yaml).
SERVER ?= mcp-paperless-ngx

# Ссылка на образ (Remote/HTTP MCP-сервер — таргет применим).
IMAGE  ?= ghcr.io/teran/mcp-paperless-ngx

# `make container-image push=true` (или PUSH=true) -> добавить --push (нужны IMAGE + creds).
# Make чувствителен к регистру имён переменных: CI (master.yml / release.yml) вызывает
# со строчным `push=true`, поэтому PUSH наследует значение из `push`; пусто/отсутствует
# -> false (обычный `--load` без публикации).
PUSH   ?= $(or $(push),false)

# Матрица платформ для образа (совпадает с master.yml / release.yml).
PLATFORMS ?= linux/amd64,linux/arm64

# GOVULNDB: опциональный локальный mirror vuln.go.dev (file://... или http://...).
# govulncheck НЕ имеет env-переменной для БД — только флаг -db, поэтому Makefile
# транслирует env в этот флаг. Пусто -> флаг не передаётся, дефолт https://vuln.go.dev.
GOVULNDB ?=
VULNDB_FLAG := $(if $(GOVULNDB),-db=$(GOVULNDB))

# Версия gosec (закреплена, чтобы локальный `make lint` == CI). go run @version
# гарантирует одну и ту же версию независимо от установленной в PATH.
GOSEC_VERSION ?= v2.31.0

# Порог покрытия (как в .github/workflows/ci.yml).
COVERAGE_THRESHOLD ?= 95

.PHONY: help build container-image stage-platform-binaries test e2e mutation lint release fmt clean

help: ## Показать все доступные таргеты
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-24s\033[0m %s\n", $$1, $$2}'

## Собрать бинарники для ВСЕХ целевых архитектур в dist/ (единый артефакт).
## Использует goreleaser build --snapshot --clean (как в master.yml). Один и тот же
## артефакт питает и container-image, и бинарный релиз (B01/B02/B04) — без
## отдельной компиляции внутри образа (N18).
build:
	goreleaser build --snapshot --clean

## Опубликовать GitHub Release через goreleaser (только на v* теге).
## Отличие от `build` (snapshot): этот таргет ПУБЛИКУЕТ релиз и требует
## GITHUB_TOKEN + тег в репо. Соответствует старому release.yml.
release:
	goreleaser release --clean

## Собрать Docker-образ ТОЛЬКО из артефакта `build` в dist/ (B04), без перекомпиляции
## внутри образа (N18). `make container-image push=true` дополнительно пушит образ
## и требует `IMAGE` + credentials registry. Требуется Docker buildx.
container-image:
	@set -e; \
	$(MAKE) stage-platform-binaries; \
	FLAGS="--load"; \
	if [ "$(PUSH)" = "true" ]; then FLAGS="--push"; fi; \
	TAGS=""; \
	for t in $$(echo "$(IMAGE)" | tr ',' ' '); do TAGS="$$TAGS -t $$t"; done; \
	echo ">> docker buildx build $$FLAGS --platform $(PLATFORMS)$$TAGS ."; \
	docker buildx build $$FLAGS --platform $(PLATFORMS)$$TAGS .

# Скопировать бинарники нужных платформ из артефакта `build` (dist/) в плоские имена,
# которые ожидает Dockerfile (B04 — те же бинарники, без перекомпиляции).
# Фактические пути из .goreleaser.yaml: amd64 -> _linux_amd64_v1, arm64 -> _linux_arm64_v8.0.
stage-platform-binaries:
	@set -e; \
	for pair in "amd64:dist/$(SERVER)_linux_amd64_v1" "arm64:dist/$(SERVER)_linux_arm64_v8.0"; do \
		arch=$${pair%%:*}; dir=$${pair#*:}; \
		if [ -f "$$dir/$(SERVER)" ]; then cp "$$dir/$(SERVER)" "./$(SERVER)-linux-$${arch}"; fi; \
	done

## Юнит-тесты с -race и гейтом покрытия >= 95% (C01/C04GO). Логика гейта зеркалит
## .github/workflows/ci.yml (go tool cover -func=coverage.out).
test:
	go test -race -coverprofile=coverage.out -count=1 ./...
	@COVERAGE=$$(go tool cover -func=coverage.out | grep '^total:' | awk '{print $$3}' | sed 's/%//'); \
	echo "Coverage: $${COVERAGE}% (threshold: $(COVERAGE_THRESHOLD)%)"; \
	if awk "BEGIN {exit !($${COVERAGE} < $(COVERAGE_THRESHOLD))}"; then \
		echo "ERROR: coverage $${COVERAGE}% is BELOW the $(COVERAGE_THRESHOLD)% threshold" >&2; \
		exit 1; \
	fi; \
	echo "coverage $${COVERAGE}% meets the >= $(COVERAGE_THRESHOLD)% threshold."

## e2e-тесты через go-docker-testsuite harness (C09GO). Требуется Docker daemon.
## Файлы несут `//go:build e2e`, поэтому исключены из обычного юнит-прогона (`make test`).
## Таргет объявлен, т.к. репозиторий имеет e2e/e2e_test.go (N31).
e2e:
	go test -tags e2e ./e2e/...

## Mutation-тестирование gremlins (C08GO) — жёсткий гейт. Пороги 80/80 (efficacy /
## mutation coverage), как в .github/workflows/gremlins.yml.
mutation:
	gremlins unleash . --threshold-efficacy=80 --threshold-mcover=80

## Все линтеры (golangci-lint + govulncheck + go-arch-lint + gosec).
## Замечания ДОЛЖНЫ быть исправлены, а не подавлены (C03GO/C05GO/C06GO/C07GO).
lint:
	golangci-lint run --config .golangci.yml ./...
	govulncheck $(VULNDB_FLAG) ./...
	go-arch-lint check
	go run github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION) -quiet ./...

## Опционально — проверка форматирования gofumpt.
fmt:
	gofumpt -l .

## Опционально — очистка артефактов сборки.
clean:
	rm -rf dist/
