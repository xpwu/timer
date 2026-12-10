package core

import (
	"github.com/xpwu/go-config/configs"
)

type config struct {
	SendToUrls    []string `conf:",send until successful"`
	MaxConcurrent int      `conf:", max callback concurrent"`
}

var Config = &config{MaxConcurrent: 10}

func init() {
	configs.Unmarshal(Config)
}
