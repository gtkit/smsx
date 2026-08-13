.PHONY: tool check tag gittag

LINT_TARGETS ?= ./...

tool: ## Lint Go code with the installed golangci-lint
	@ echo "▶️  golangci-lint run"
	golangci-lint run $(LINT_TARGETS)
	gofmt -l -w .
	@ echo "✅ golangci-lint done"

## govulncheck 检查漏洞 go install golang.org/x/vuln/cmd/govulncheck@latest
check:
	govulncheck ./...

## ────────────────────────────────────────────────────────
## v1 发版: make tag
## 读取 version.go 中的版本号，自动 bump patch，打 tag 并推送。
## Tag 格式: v1.x.y
##
## v2 发版请到 v2/ 目录下执行: cd v2 && make tag
## ────────────────────────────────────────────────────────
tag:
	@current=$$(grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' version.go | head -n1 | tr -d 'v'); \
	if [ -z "$$current" ]; then echo "❌ version not found in version.go"; exit 1; fi; \
	maj=$$(echo $$current | cut -d. -f1); \
	min=$$(echo $$current | cut -d. -f2); \
	patch=$$(echo $$current | cut -d. -f3); \
	newpatch=$$(expr $$patch + 1); \
	new="v$$maj.$$min.$$newpatch"; \
	printf "Bump: v%s → %s\n" "$$current" "$$new"; \
	sed -E -i.bak 's/(const Version = ")([^"]+)(")/\1'"$$new"'\3/' version.go && rm -f version.go.bak; \
	git add version.go; \
	git commit -m "chore(release): $$new"; \
	git push origin HEAD; \
	git tag -a "$$new" -m "release $$new"; \
	git push origin "$$new"; \
	printf "✅ v1 released: %s\n" "$$new"

## 查看最新 v1 tag
gittag:
	git tag --sort=-version:refname -l 'v[0-9]*' | grep -v '^v2/' | head -1
