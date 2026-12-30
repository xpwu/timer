package bboltdb

import (
	"context"
	"fmt"
	"github.com/xpwu/go-log/log"
	"github.com/xpwu/go-x/exe"
	"github.com/xpwu/timer/core/db"
	"os"
	"path/filepath"
	"time"

	"go.etcd.io/bbolt"
)

func Init() error {
	ctx := context.Background()
	localDB, err := New(ctx, "bboltdb")
	if err != nil {
		return err
	}

	task, err := NewTask(ctx, localDB)
	if err != nil {
		return err
	}

	delay, err := NewDelay(ctx, localDB)
	if err != nil {
		return err
	}

	fixed, err := NewFixed(ctx, localDB)
	if err != nil {
		return err
	}

	db.SetDelay(delay)
	db.SetFixed(fixed)
	db.SetTask(task)

	return nil
}

const dbName = "timerworkdb"

type DB struct {
	Dir        string
	Underlying *bbolt.DB
}

// New dir 相对于服务运行目录的相对目录
func New(ctx context.Context, dir string) (*DB, error) {
	localDB := &DB{}
	localDB.Dir = dir

	_, logger := log.WithCtx(ctx)

	logger.PushPrefix(fmt.Sprintf("open localDB in: %s", dir))

	dbPath := filepath.Join(exe.AbsDir, dir)
	if err := os.MkdirAll(dbPath, 0755); err != nil {
		logger.Error(err)
		return nil, err
	}

	dbPath = filepath.Join(dbPath, dbName)

	underlying, err := bbolt.Open(dbPath, 0644, &bbolt.Options{
		Timeout:         1 * time.Second,
		InitialMmapSize: 64 << 20,
	})
	if err != nil {
		logger.Error(err)
		return nil, err
	}

	localDB.Underlying = underlying

	return localDB, nil
}
