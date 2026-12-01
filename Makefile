RELEASE_TARGETS := tag release-patch release-minor release-providers
.PHONY: tool fmt check test $(RELEASE_TARGETS) gittag delcommit

ifneq ($(word 2,$(filter $(RELEASE_TARGETS),$(MAKECMDGOALS))),)
$(error 每次只运行一个发版目标)
endif
#########################################
#### 根模块、厂商模块和 demo 各自独立 go.mod
#########################################

LINT_TARGETS ?= ./...
PROVIDER_DIRS := $(patsubst %/go.mod,%,$(wildcard providers/*/go.mod))
MODULE_DIRS := . $(PROVIDER_DIRS) cmd/demo
# 使用 golangci-lint 的 Go 1.27 类型加载器运行 gosec。
GOSEC_CHECK := golangci-lint run --enable-only=gosec
export GOWORK := off

# ---- 发版配置（各包按需覆盖）----
# BUMP                   发版语义级别：patch（默认）/ minor；MAJOR 需建立 /v2 module，脚本拒绝
# RELEASE_REMOTE         发版推送的 remote 名
# CORE_VERSION           五个厂商必须依赖的已发布核心版本
# PROVIDER_VERSION       五个厂商使用的批次版本号
# COVERAGE_MIN           根模块覆盖率下限（百分比整数），0 表示不检查
# PROVIDER_COVERAGE_MIN  provider 子模块覆盖率下限；与根模块分开设，因为它们的
#                        代码大半是厂商 SDK 的请求拼装，可测面天然低于核心
# REQUIRE_CHANGELOG      1 表示 CHANGELOG.md 必须有对应版本条目，否则拒绝发版
BUMP                  ?= patch
RELEASE_REMOTE        ?= origin
COVERAGE_MIN          ?= 80
PROVIDER_COVERAGE_MIN ?= 65
REQUIRE_CHANGELOG     ?= 0
CORE_VERSION          ?=
PROVIDER_VERSION      ?=
export BUMP RELEASE_REMOTE CORE_VERSION PROVIDER_VERSION
export COVERAGE_MIN PROVIDER_COVERAGE_MIN REQUIRE_CHANGELOG

# 根目录的 ./... 只覆盖核心包。依赖和静态检查逐模块执行。

tool: ## 只读静态检查（不修改代码，格式化用 make fmt）
	@set -e; \
	for dir in $(MODULE_DIRS); do \
		echo "▶️ go mod tidy -diff ($$dir)"; \
		(cd "$$dir" && go mod tidy -diff); \
		echo "▶️ golangci-lint run ($$dir)"; \
		(cd "$$dir" && golangci-lint run $(LINT_TARGETS)); \
	done; \
	unformatted=$$(gofumpt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "✗ 以下文件未按 gofumpt 格式化（运行 make fmt 修复）:"; echo "$$unformatted"; exit 1; \
	fi; \
	echo "✅ 静态检查通过"

fmt: ## 按 gofumpt 格式化代码（唯一允许写文件的格式化入口）
	gofumpt -l -w .

test: ## 逐模块跑 race 测试
	@set -e; \
	for dir in $(MODULE_DIRS); do \
		echo "▶️ test ($$dir)"; \
		(cd "$$dir" && go test -race -count=1 -timeout=5m ./...); \
	done

check: ## 逐模块检查依赖漏洞和安全规则
	@set -e; \
	for dir in $(MODULE_DIRS); do \
		echo "▶️ govulncheck ($$dir)"; (cd "$$dir" && govulncheck ./...); \
		echo "▶️ gosec ($$dir)"; (cd "$$dir" && $(GOSEC_CHECK) ./...); \
	done

# 核心和厂商分两次发版。make -n 可预览，无递归 make 调用。
release-patch: override BUMP := patch
release-minor: override BUMP := minor
$(RELEASE_TARGETS):
	@set -eu; \
	fail() { printf '✗ %s\n' "$$*" >&2; exit 1; }; \
	check_clean() { \
		status=$$(git status --porcelain --untracked-files=all); \
		[ -z "$$status" ] || { printf '%s\n' "$$status" >&2; fail '工作区不干净'; }; \
	}; \
	version_pattern='v1\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'; \
	valid_version() { \
		case "$$1" in *[!v0-9.]*) return 1 ;; esac; \
		printf '%s\n' "$$1" | grep -qxE "$$version_pattern"; \
	}; \
	prefix=$$(git rev-parse --show-prefix); \
	[ -z "$$prefix" ] || fail '请在仓库根目录发版'; \
	check_clean; \
	branch=$$(git symbolic-ref HEAD); \
	candidate=$$(git rev-parse HEAD); \
	git remote get-url --push -- "$$RELEASE_REMOTE" >/dev/null; \
	core=github.com/gtkit/smsx; \
	if [ "$@" = release-providers ]; then \
		valid_version "$$CORE_VERSION" && valid_version "$$PROVIDER_VERSION" \
			|| fail '请指定 CORE_VERSION 和 PROVIDER_VERSION，格式为 v1.X.Y'; \
		version=$$PROVIDER_VERSION; \
		dirs='$(PROVIDER_DIRS)'; \
		[ -n "$$dirs" ] || fail '未找到厂商模块'; \
		tags=''; \
		for dir in $$dirs; do \
			ref="refs/tags/$$dir/$$version"; \
			if git show-ref --verify --quiet "$$ref"; then \
				[ "$$(git rev-parse "$$ref^{commit}")" = "$$candidate" ] \
					&& [ "$$(git cat-file -t "$$ref")" = tag ] \
					|| fail "$$ref 已存在且不是本批候选提交上的附注标签"; \
			fi; \
			required=$$(awk -v core="$$core" '$$1 == core { print $$2 } $$1 == "require" && $$2 == core { print $$3 }' "$$dir/go.mod"); \
			[ "$$required" = "$$CORE_VERSION" ] || fail "$$dir 需要在 go.mod 声明 $$core $$CORE_VERSION"; \
			tags="$$tags $$ref"; \
		done; \
		min=$$PROVIDER_COVERAGE_MIN; \
	else \
		current=$$(sed -nE 's/^const Version = "([^"]+)"$$/\1/p' version.go); \
		valid_version "$$current" || fail 'version.go 的 Version 必须为 v1.X.Y'; \
		series=$${current%.*}; \
		case "$$BUMP" in \
			patch) version="$$series.$$(( $${current##*.} + 1 ))" ;; \
			minor) version="v1.$$(( $${series##*.} + 1 )).0" ;; \
			*) fail 'BUMP 只支持 patch 和 minor' ;; \
		esac; \
		tags="refs/tags/$$version"; \
		if git show-ref --verify --quiet "$$tags"; then fail "$$tags 已存在"; fi; \
		dirs=.; \
		min=$$COVERAGE_MIN; \
	fi; \
	notes=''; \
	if [ -f CHANGELOG.md ] && notes=$$(awk -v title="## [$$version] - " 'index($$0, title) == 1 { found=1; next } /^## / && found { exit } found { print } END { if (!found) exit 1 }' CHANGELOG.md); then \
		:; \
	elif [ "$$REQUIRE_CHANGELOG" = 1 ]; then \
		fail "CHANGELOG.md 缺少 $$version 条目"; \
	fi; \
	scratch=$$(mktemp -d); \
	trap 'rm -rf -- "$$scratch"' 0; \
	trap 'exit 1' HUP INT TERM; \
	if [ "$@" = release-providers ]; then \
		echo "▶️ 从公开模块代理下载 $$core@$$CORE_VERSION"; \
		(cd "$$scratch" && GOMODCACHE="$$scratch/mod" GOFLAGS=-modcacherw \
			GOPROXY=https://proxy.golang.org GONOPROXY=none go mod download "$$core@$$CORE_VERSION") \
			|| fail "公开模块代理无法下载 $$core@$$CORE_VERSION"; \
	fi; \
	for dir in $$dirs; do \
		echo "▶️ 发版检查 ($$dir)"; \
		if [ "$@" = release-providers ]; then \
			resolved=$$(cd "$$dir" && go list -m -mod=readonly -f '{{.Version}}{{if .Replace}} (replace){{end}}' "$$core"); \
			[ "$$resolved" = "$$CORE_VERSION" ] || fail "$$dir 实际解析的核心版本为 $$resolved，预期 $$CORE_VERSION 且不含 replace"; \
		fi; \
		git -C "$$dir" ls-files -z -- '*.go' ':(exclude)providers/**' ':(exclude)cmd/demo/**' > "$$scratch/go-files"; \
		unformatted=$$(cd "$$dir" && xargs -0 gofumpt -l < "$$scratch/go-files"); \
		[ -z "$$unformatted" ] || { printf '%s\n' "$$unformatted" >&2; fail "$$dir 存在未按 gofumpt 格式化的文件"; }; \
		(cd "$$dir" && go mod tidy -diff && go vet ./... \
			&& golangci-lint run $(LINT_TARGETS) && go test -race -count=1 -timeout=5m ./... \
			&& govulncheck ./... && $(GOSEC_CHECK) ./...); \
		if [ "$$min" -gt 0 ]; then \
			(cd "$$dir" && go test -timeout=5m -coverprofile="$$scratch/coverage.out" ./...); \
			(cd "$$dir" && go tool cover -func="$$scratch/coverage.out") > "$$scratch/coverage.txt"; \
			awk -v m="$$min" -v d="$$dir" '/^total:/ { c=$$3+0; found=1 } END { \
				if (!found) { printf "✗ %s 缺少覆盖率结果\n", d; exit 1 } \
				printf "%s 覆盖率 %.1f%%，门槛 %s%%\n", d, c, m; exit (c < m) \
			}' "$$scratch/coverage.txt"; \
		fi; \
	done; \
	check_clean; \
	[ "$$(git symbolic-ref HEAD)" = "$$branch" ] && [ "$$(git rev-parse HEAD)" = "$$candidate" ] \
		|| fail '检查期间分支或提交发生变化'; \
	if [ "$@" != release-providers ]; then \
		sed -E -i.bak 's/(const Version = ")[^"]+(")/\1'"$$version"'\2/' version.go; \
		rm -f version.go.bak; \
		git commit --only -m "chore(release): 发布 $$version" -m "- [核心] 将核心版本更新为 $$version。" -- version.go; \
		candidate=$$(git rev-parse HEAD); \
	fi; \
	check_clean; \
	message=$$(printf '版本 %s\n\n%s' "$$version" "$$notes"); \
	for ref in $$tags; do \
		if ! git show-ref --verify --quiet "$$ref"; then \
			git tag -a "$${ref#refs/tags/}" "$$candidate" -m "$$message"; \
		fi; \
		[ "$$(git rev-parse "$$ref^{commit}")" = "$$candidate" ] \
			&& [ "$$(git cat-file -t "$$ref")" = tag ] || fail "$$ref 与候选提交不一致"; \
	done; \
	git push --atomic --no-follow-tags -- "$$RELEASE_REMOTE" "$$candidate:$$branch" $$tags; \
	printf '✅ %s 已发布 %s\n' "$@" "$$version"

## 查看最新 tag（核心，不含 provider 子模块）
gittag:
	git tag --sort=-version:refname -l 'v[0-9]*' | head -1

## 删除最近一次提交，但保留修改内容
delcommit:
	git reset --soft HEAD~1
