package store

// BuiltinTemplates 返回内置模板库，覆盖技术手册 §3.7 列出的全部分类与条目。
// 内置模板 Builtin=true，不可修改/删除。步骤中的 {{var}} 为变量占位符，
// 导入时由用户填写后替换。
//
// 注意：部署类模板不含「拉取代码」步骤——代码同步由部署引擎内建执行
// （自动 clone / fetch / checkout 项目分支）。「Git 拉取代码」通用模板
// 仅供关闭 git 同步的项目手动使用。
//
// 说明：nvm / sdkman / pyenv / gvm 等是 shell 函数，依赖服务器的 env_source
// （如 ~/.bashrc）已 source 对应初始化脚本——Portkey 执行命令时会自动前置 source。
func BuiltinTemplates() []Template {
	return []Template{
		// ============ 环境 / Node.js ============
		{
			ID: "tpl-node-nvm", Name: "安装 nvm", Category: "环境/Node.js", Builtin: true,
			Steps: []Step{
				{Name: "下载安装 nvm", Command: "curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/v0.39.7/install.sh | bash"},
				{Name: "验证", Command: "export NVM_DIR=\"$HOME/.nvm\" && . \"$NVM_DIR/nvm.sh\" && nvm --version"},
			},
		},
		{
			ID: "tpl-node-lts", Name: "安装 Node LTS", Category: "环境/Node.js", Builtin: true,
			Steps: []Step{
				{Name: "安装 LTS", Command: "nvm install --lts && nvm alias default 'lts/*'"},
				{Name: "验证", Command: "node -v && npm -v"},
			},
		},
		{
			ID: "tpl-node-version", Name: "安装指定 Node 版本", Category: "环境/Node.js", Builtin: true,
			Variables: []string{"node_version"},
			Steps: []Step{
				{Name: "安装", Command: "nvm install {{node_version}}"},
				{Name: "验证", Command: "nvm exec {{node_version}} node -v"},
			},
		},
		{
			ID: "tpl-node-switch", Name: "切换 Node 版本", Category: "环境/Node.js", Builtin: true,
			Variables: []string{"node_version"},
			Steps: []Step{
				{Name: "切换并设为默认", Command: "nvm use {{node_version}} && nvm alias default {{node_version}}"},
			},
		},

		// ============ 环境 / Java ============
		{
			ID: "tpl-java-sdkman", Name: "安装 sdkman", Category: "环境/Java", Builtin: true,
			Steps: []Step{
				{Name: "安装 sdkman", Command: "curl -s \"https://get.sdkman.io\" | bash"},
				{Name: "验证", Command: "source \"$HOME/.sdkman/bin/sdkman-init.sh\" && sdk version"},
			},
		},
		{
			ID: "tpl-java-jdk", Name: "安装 JDK", Category: "环境/Java", Builtin: true,
			Variables: []string{"jdk_version"},
			Steps: []Step{
				{Name: "安装 JDK（如 17.0.10-tem / 21.0.2-tem）", Command: "sdk install java {{jdk_version}}"},
				{Name: "验证", Command: "java -version"},
			},
		},
		{
			ID: "tpl-java-maven", Name: "安装 Maven", Category: "环境/Java", Builtin: true,
			Steps: []Step{
				{Name: "安装 Maven", Command: "sdk install maven"},
				{Name: "验证", Command: "mvn -v"},
			},
		},
		{
			ID: "tpl-java-gradle", Name: "安装 Gradle", Category: "环境/Java", Builtin: true,
			Steps: []Step{
				{Name: "安装 Gradle", Command: "sdk install gradle"},
				{Name: "验证", Command: "gradle -v"},
			},
		},
		{
			ID: "tpl-java-switch", Name: "切换 JDK 版本", Category: "环境/Java", Builtin: true,
			Variables: []string{"jdk_version"},
			Steps: []Step{
				{Name: "切换并设为默认", Command: "sdk use java {{jdk_version}} && sdk default java {{jdk_version}}"},
			},
		},

		// ============ 环境 / Go ============
		{
			ID: "tpl-go-install", Name: "安装 Go 最新版", Category: "环境/Go", Builtin: true,
			Variables: []string{"go_version"},
			Steps: []Step{
				{Name: "下载（如 1.22.5）", Command: "wget https://go.dev/dl/go{{go_version}}.linux-amd64.tar.gz -O /tmp/go.tar.gz"},
				{Name: "解压安装", Command: "sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go.tar.gz"},
				{Name: "验证", Command: "/usr/local/go/bin/go version"},
			},
		},
		{
			ID: "tpl-go-gvm", Name: "安装 gvm", Category: "环境/Go", Builtin: true,
			Steps: []Step{
				{Name: "安装 gvm", Command: "bash < <(curl -s -S -L https://raw.githubusercontent.com/moovweb/gvm/master/binscripts/gvm-installer)"},
				{Name: "验证", Command: "source \"$HOME/.gvm/scripts/gvm\" && gvm version"},
			},
		},
		{
			ID: "tpl-go-switch", Name: "切换 Go 版本", Category: "环境/Go", Builtin: true,
			Variables: []string{"go_version"},
			Steps: []Step{
				{Name: "安装并切换（如 go1.22.5）", Command: "gvm install {{go_version}} && gvm use {{go_version}} --default"},
			},
		},

		// ============ 环境 / Python ============
		{
			ID: "tpl-py-pyenv", Name: "安装 pyenv", Category: "环境/Python", Builtin: true,
			Steps: []Step{
				{Name: "安装 pyenv", Command: "curl https://pyenv.run | bash"},
				{Name: "验证", Command: "~/.pyenv/bin/pyenv --version"},
			},
		},
		{
			ID: "tpl-py-version", Name: "安装 Python 版本", Category: "环境/Python", Builtin: true,
			Variables: []string{"py_version"},
			Steps: []Step{
				{Name: "安装（如 3.11.9 / 3.12.4）", Command: "pyenv install -s {{py_version}}"},
				{Name: "验证", Command: "pyenv versions"},
			},
		},
		{
			ID: "tpl-py-switch", Name: "切换 Python 版本", Category: "环境/Python", Builtin: true,
			Variables: []string{"py_version"},
			Steps: []Step{
				{Name: "设为全局默认", Command: "pyenv global {{py_version}} && python --version"},
			},
		},

		// ============ 环境 / 服务 ============
		{
			ID: "tpl-svc-nginx", Name: "安装 Nginx", Category: "环境/服务", Builtin: true,
			Steps: []Step{
				{Name: "安装", Command: "sudo apt-get update && sudo apt-get install -y nginx"},
				{Name: "启动并开机自启", Command: "sudo systemctl enable --now nginx"},
			},
		},
		{
			ID: "tpl-svc-pm2", Name: "安装 PM2", Category: "环境/服务", Builtin: true,
			Steps: []Step{
				{Name: "安装", Command: "npm install -g pm2"},
				{Name: "验证", Command: "pm2 -v"},
			},
		},
		{
			ID: "tpl-svc-docker", Name: "安装 Docker", Category: "环境/服务", Builtin: true,
			Steps: []Step{
				{Name: "安装 Docker", Command: "curl -fsSL https://get.docker.com | sudo sh"},
				{Name: "启动并开机自启", Command: "sudo systemctl enable --now docker"},
				{Name: "验证", Command: "sudo docker version"},
			},
		},
		{
			ID: "tpl-svc-mysql", Name: "安装 MySQL", Category: "环境/服务", Builtin: true,
			Steps: []Step{
				{Name: "安装", Command: "sudo apt-get update && sudo apt-get install -y mysql-server"},
				{Name: "启动并开机自启", Command: "sudo systemctl enable --now mysql"},
			},
		},
		{
			ID: "tpl-svc-redis", Name: "安装 Redis", Category: "环境/服务", Builtin: true,
			Steps: []Step{
				{Name: "安装", Command: "sudo apt-get update && sudo apt-get install -y redis-server"},
				{Name: "启动并开机自启", Command: "sudo systemctl enable --now redis-server"},
			},
		},

		// ============ 部署 / 前端 ============
		{
			ID: "tpl-fe-npm", Name: "部署 Vue/React（npm）", Category: "部署/前端", Builtin: true,
			Variables: []string{"deploy_path"},
			Steps: []Step{
				{Name: "安装依赖", Command: "npm install"},
				{Name: "编译构建", Command: "npm run build"},
				{Name: "替换文件", Command: "rsync -av --delete dist/ {{deploy_path}}/"},
			},
		},
		{
			ID: "tpl-fe-pnpm", Name: "部署 Vue/React（pnpm）", Category: "部署/前端", Builtin: true,
			Variables: []string{"deploy_path"},
			Steps: []Step{
				{Name: "安装依赖", Command: "pnpm install"},
				{Name: "编译构建", Command: "pnpm build"},
				{Name: "替换文件", Command: "rsync -av --delete dist/ {{deploy_path}}/"},
			},
		},
		{
			ID: "tpl-fe-static", Name: "部署静态网站", Category: "部署/前端", Builtin: true,
			Variables: []string{"src_dir", "deploy_path"},
			Steps: []Step{
				{Name: "替换文件", Command: "rsync -av --delete {{src_dir}}/ {{deploy_path}}/"},
			},
		},

		// ============ 部署 / Java ============
		{
			ID: "tpl-java-springboot", Name: "部署 Spring Boot（systemd）", Category: "部署/Java", Builtin: true,
			Variables: []string{"service_name", "jar_path"},
			Steps: []Step{
				{Name: "Maven 构建", Command: "mvn clean package -DskipTests"},
				{Name: "停止服务", Command: "sudo systemctl stop {{service_name}} || true"},
				{Name: "替换 Jar", Command: "cp {{jar_path}} /opt/app/app.jar"},
				{Name: "启动服务", Command: "sudo systemctl start {{service_name}}"},
			},
		},
		{
			ID: "tpl-java-springboot-nohup", Name: "部署 Spring Boot（nohup）", Category: "部署/Java", Builtin: true,
			Variables: []string{"jar_path", "app_name"},
			Steps: []Step{
				{Name: "Maven 构建", Command: "mvn clean package -DskipTests"},
				{Name: "停止旧进程", Command: "pkill -f {{app_name}}.jar || true"},
				{Name: "替换 Jar", Command: "cp {{jar_path}} /opt/app/{{app_name}}.jar"},
				{Name: "后台启动", Command: "nohup java -jar /opt/app/{{app_name}}.jar > /opt/app/{{app_name}}.log 2>&1 &"},
			},
		},
		{
			ID: "tpl-java-springcloud", Name: "Spring Cloud 单服务", Category: "部署/Java", Builtin: true,
			Variables: []string{"service_name", "module_path", "jar_path"},
			Steps: []Step{
				{Name: "构建指定模块", Command: "mvn -pl {{module_path}} -am clean package -DskipTests"},
				{Name: "停止服务", Command: "sudo systemctl stop {{service_name}} || true"},
				{Name: "替换 Jar", Command: "cp {{jar_path}} /opt/app/{{service_name}}.jar"},
				{Name: "启动服务", Command: "sudo systemctl start {{service_name}}"},
			},
		},

		// ============ 部署 / Go ============
		{
			ID: "tpl-go-systemd", Name: "部署 Go 服务（systemd）", Category: "部署/Go", Builtin: true,
			Variables: []string{"service_name", "binary_name"},
			Steps: []Step{
				{Name: "编译", Command: "go build -o {{binary_name}} ./cmd/main.go"},
				{Name: "停止服务", Command: "sudo systemctl stop {{service_name}} || true"},
				{Name: "替换二进制", Command: "cp {{binary_name}} /opt/app/{{binary_name}}"},
				{Name: "启动服务", Command: "sudo systemctl start {{service_name}}"},
			},
		},
		{
			ID: "tpl-go-cross", Name: "交叉编译后部署", Category: "部署/Go", Builtin: true,
			Variables: []string{"binary_name", "deploy_path", "service_name"},
			Steps: []Step{
				{Name: "交叉编译 linux/amd64", Command: "GOOS=linux GOARCH=amd64 go build -o {{binary_name}} ./cmd/main.go"},
				{Name: "停止服务", Command: "sudo systemctl stop {{service_name}} || true"},
				{Name: "部署二进制", Command: "install -m 0755 {{binary_name}} {{deploy_path}}/{{binary_name}}"},
				{Name: "启动服务", Command: "sudo systemctl start {{service_name}}"},
			},
		},

		// ============ 部署 / Node.js ============
		{
			ID: "tpl-node-pm2", Name: "部署 Node 服务（PM2）", Category: "部署/Node.js", Builtin: true,
			Variables: []string{"app_name"},
			Steps: []Step{
				{Name: "安装依赖", Command: "npm install --production"},
				{Name: "重启服务", Command: "pm2 reload {{app_name}} || pm2 start npm --name {{app_name}} -- start"},
			},
		},
		{
			ID: "tpl-node-nestjs", Name: "部署 NestJS", Category: "部署/Node.js", Builtin: true,
			Variables: []string{"app_name"},
			Steps: []Step{
				{Name: "安装依赖", Command: "npm install"},
				{Name: "编译构建", Command: "npm run build"},
				{Name: "重启服务", Command: "pm2 reload {{app_name}} || pm2 start dist/main.js --name {{app_name}}"},
			},
		},

		// ============ 部署 / Docker ============
		{
			ID: "tpl-docker-springcloud", Name: "Spring Cloud 微服务（Docker）", Category: "部署/Docker", Builtin: true,
			Variables: []string{"module_path", "service_name", "port"},
			Steps: []Step{
				{Name: "构建指定模块", Command: "mvn -pl {{module_path}} -am clean package -DskipTests"},
				{Name: "构建镜像（模块目录需含 Dockerfile）", Command: "docker build -t {{service_name}}:latest {{module_path}}"},
				{Name: "停止旧容器", Command: "docker stop {{service_name}} 2>/dev/null; docker rm {{service_name}} 2>/dev/null; true"},
				{Name: "启动新容器", Command: "docker run -d --name {{service_name}} --restart unless-stopped -p {{port}}:{{port}} {{service_name}}:latest"},
			},
		},
		{
			ID: "tpl-docker-compose", Name: "Docker Compose 部署", Category: "部署/Docker", Builtin: true,
			Steps: []Step{
				{Name: "构建并拉起服务", Command: "docker compose up -d --build"},
				{Name: "清理悬空镜像", Command: "docker image prune -f"},
				{Name: "查看服务状态", Command: "docker compose ps"},
			},
		},

		// ============ 部署 / 通用 ============
		{
			ID: "tpl-common-gitpull", Name: "Git 拉取代码", Category: "部署/通用", Builtin: true,
			Variables: []string{"branch"},
			Steps: []Step{
				{Name: "拉取代码", Command: "git pull origin {{branch}}"},
			},
		},
		{
			ID: "tpl-common-checkport", Name: "检查端口占用", Category: "部署/通用", Builtin: true,
			Variables: []string{"port"},
			Steps: []Step{
				{Name: "检查端口", Command: "lsof -i:{{port}} || echo 'port {{port}} is free'"},
			},
		},
		{
			ID: "tpl-common-checkdisk", Name: "检查磁盘空间", Category: "部署/通用", Builtin: true,
			Steps: []Step{
				{Name: "查看磁盘使用", Command: "df -h"},
			},
		},
	}
}
