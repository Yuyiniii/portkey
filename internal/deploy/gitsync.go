package deploy

import (
	"fmt"
	"strings"

	"portkey/internal/store"
)

// resolveBranch 决定部署分支：项目分支 → 仓库默认分支 → main。
func resolveBranch(projBranch, repoBranch string) string {
	if projBranch != "" {
		return projBranch
	}
	if repoBranch != "" {
		return repoBranch
	}
	return "main"
}

// authURL 返回带凭据的 git 地址。仅在 token 认证且 http(s) 地址时注入；
// 凭据只随单次 git 命令使用，配合 remote set-url 保证不写入服务器磁盘。
func authURL(repo store.Repo) string {
	if repo.Auth != "token" || repo.Token == "" {
		return repo.URL
	}
	scheme, rest, ok := strings.Cut(repo.URL, "://")
	if !ok || (scheme != "http" && scheme != "https") {
		return repo.URL
	}
	var cred string
	switch repo.Platform {
	case "github":
		cred = "x-access-token:" + repo.Token
	case "gitlab", "gitee":
		cred = "oauth2:" + repo.Token
	default: // gitea 等：token 直接作用户名
		cred = repo.Token
	}
	return scheme + "://" + cred + "@" + rest
}

// maskSecret 把日志行中的 token 替换为 ***，避免凭据进入日志文件与前端。
func maskSecret(line, token string) string {
	if token == "" {
		return line
	}
	return strings.ReplaceAll(line, token, "***")
}

// gitEnv 统一前缀：ssh 认证仓库（git@ 地址）在服务器上 fetch/clone 时
// 由 git 调用 ssh，首次连接自动接受 host key，避免交互确认卡死部署。
// 对 http(s) 地址无副作用。
const gitEnv = `export GIT_SSH_COMMAND='ssh -o StrictHostKeyChecking=accept-new'; `

// syncCommand 生成内建「代码同步」命令：
// 已是 git 仓库 → fetch 指定分支 + checkout -B 重置到 FETCH_HEAD（可从 detached HEAD 恢复）；
// 否则 → clone 指定分支；带凭据 clone 后把 origin 重置为干净地址。
func syncCommand(path, branch string, repo store.Repo) string {
	auth := authURL(repo)
	sync := fmt.Sprintf("git -C %s fetch %s %s && git -C %s checkout -B %s FETCH_HEAD",
		path, auth, branch, path, branch)
	clone := fmt.Sprintf("git clone --branch %s %s %s", branch, auth, path)
	if auth != repo.URL {
		clone += fmt.Sprintf(" && git -C %s remote set-url origin %s", path, repo.URL)
	}
	return fmt.Sprintf("%sif [ -d %s/.git ]; then %s; else %s; fi", gitEnv, path, sync, clone)
}

// rollbackCommand 生成回滚命令：分支指针重置到目标 commit 并切换，
// 始终停留在分支上，不产生 detached HEAD。
func rollbackCommand(path, branch, hash string) string {
	return fmt.Sprintf("%sgit -C %s checkout -B %s %s", gitEnv, path, branch, hash)
}
