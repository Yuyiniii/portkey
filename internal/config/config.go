// Package config 处理主配置文件 portkey.toml。
// 与实体配置不同，主配置在启动时载入一次，修改后需重启生效。
package config

import (
	"bytes"
	"os"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server ServerConfig `toml:"server"`
	Log    LogConfig    `toml:"log"`
	Deploy DeployConfig `toml:"deploy"`
}

type ServerConfig struct {
	Port     int    `toml:"port"`
	Password string `toml:"password"`
	DataDir  string `toml:"data_dir"`
}

type LogConfig struct {
	KeepDays  int `toml:"keep_days"`  // 0 表示不自动清理
	KeepCount int `toml:"keep_count"` // 每项目最多保留日志条数
}

type DeployConfig struct {
	DefaultTimeout int `toml:"default_timeout"` // 秒
}

// Default 返回内置默认配置。
func Default() Config {
	return Config{
		Server: ServerConfig{Port: 8123, Password: "changeme", DataDir: "./data"},
		Log:    LogConfig{KeepDays: 30, KeepCount: 50},
		Deploy: DeployConfig{DefaultTimeout: 300},
	}
}

// Load 读取 portkey.toml；文件不存在则返回默认配置。
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Save 把配置写入 path（用于 init）。
func Save(path string, cfg Config) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
