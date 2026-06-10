package store

// Step 是部署流程中的单个步骤。模板与项目共用该结构。
type Step struct {
	Name    string `toml:"name" json:"name"`
	Command string `toml:"command" json:"command"`
}

// Server 目标服务器配置（servers.toml 中的 [[server]]）。
type Server struct {
	ID        string   `toml:"id" json:"id"`
	Name      string   `toml:"name" json:"name"`
	Host      string   `toml:"host" json:"host"`
	Port      int      `toml:"port" json:"port"`
	User      string   `toml:"user" json:"user"`
	Auth      string   `toml:"auth" json:"auth"`         // key | password（默认 key）
	Password  string   `toml:"password" json:"password"` // 账号密码认证用；自动保存密钥后清空
	Key       string   `toml:"key" json:"key"`           // SSH 私钥文件路径
	Tags      []string `toml:"tags" json:"tags"`
	Group     string   `toml:"group" json:"group"`           // 分组（如 prod / test）
	EnvSource string   `toml:"env_source" json:"env_source"` // 每次执行前 source，解决 PATH 问题
}

// Repo 代码仓库配置（repos.toml 中的 [[repo]]）。
type Repo struct {
	ID       string `toml:"id" json:"id"`
	Name     string `toml:"name" json:"name"`
	Platform string `toml:"platform" json:"platform"` // github | gitlab | gitea | gitee
	URL      string `toml:"url" json:"url"`
	Auth     string `toml:"auth" json:"auth"` // ssh | token
	Key      string `toml:"key" json:"key"`
	Token    string `toml:"token" json:"token"`
	Branch   string `toml:"branch" json:"branch"`
	Group    string `toml:"group" json:"group"` // 分组
}

// EnvVar 项目环境变量。
type EnvVar struct {
	Key   string `toml:"key" json:"key"`
	Value string `toml:"value" json:"value"`
}

// HealthCheck 应用存活检查配置（可选）。Type 留空表示不检查。
type HealthCheck struct {
	Type   string `toml:"type" json:"type"`     // http | tcp | process（空=不检查）
	Target string `toml:"target" json:"target"` // http=URL；tcp=端口号；process=pgrep 匹配串
}

// Project 是核心配置单元（projects.toml 中的 [[project]]）。
type Project struct {
	ID            string      `toml:"id" json:"id"`
	Name          string      `toml:"name" json:"name"`
	RepoID        string      `toml:"repo_id" json:"repo_id"`
	ServerID      string      `toml:"server_id" json:"server_id"`
	Branch        string      `toml:"branch" json:"branch"`
	Path          string      `toml:"path" json:"path"`
	WebhookSecret string      `toml:"webhook_secret" json:"webhook_secret"`
	Timeout       int         `toml:"timeout" json:"timeout"` // 秒
	AutoDeploy    bool        `toml:"auto_deploy" json:"auto_deploy"`
	Group         string      `toml:"group" json:"group"`                 // 分组
	SkipGitSync   bool        `toml:"skip_git_sync" json:"skip_git_sync"` // true=不做内建 git 同步（非 git 项目）
	LogCommand    string      `toml:"log_command" json:"log_command"`     // 应用运行日志命令（如 tail -f / journalctl -f / docker logs -f）；空=无
	Health        HealthCheck `toml:"health" json:"health"`               // 存活检查（可选）
	Env           []EnvVar    `toml:"env" json:"env"`
	Steps         []Step      `toml:"step" json:"steps"`
}

// Template 复用的步骤集合（templates.toml 中的 [[template]]）。
type Template struct {
	ID        string   `toml:"id" json:"id"`
	Name      string   `toml:"name" json:"name"`
	Category  string   `toml:"category" json:"category"`
	Builtin   bool     `toml:"builtin" json:"builtin"` // 内置模板不可改/删
	Variables []string `toml:"variables" json:"variables"`
	Steps     []Step   `toml:"step" json:"steps"`
}

// 各 TOML 文件的顶层包装结构。

type serverFile struct {
	Servers []Server `toml:"server"`
}

type repoFile struct {
	Repos []Repo `toml:"repo"`
}

type projectFile struct {
	Projects []Project `toml:"project"`
}

type templateFile struct {
	Templates []Template `toml:"template"`
}
