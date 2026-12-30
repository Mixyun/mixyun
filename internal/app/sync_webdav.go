package app

import (
	"context"
	"errors"
	"strings"

	"github.com/mixyun/mixyun/internal/gitsync"
)

type davCredential struct {
	Folder, Username, Password string
}

func (s *Sync) davConfig(folder, username, password string) (syncConfig, error) {
	folder, username = strings.TrimSpace(folder), strings.TrimSpace(username)
	if _, err := gitsync.NewWebDAV(folder, username, password, nil); err != nil {
		return syncConfig{}, err
	}
	return syncConfig{Repo: folder, DAVUser: username, Queue: s.a.sync.cfg.Get().Queue}, nil
}

func (s *Sync) CheckWebDAV(ctx context.Context, folder, username, password string) (SyncPreview, error) {
	cfg, err := s.davConfig(folder, username, password)
	if err != nil {
		return SyncPreview{}, err
	}
	return s.preview(ctx, cfg, password)
}

func (s *Sync) BeginWebDAV(ctx context.Context, folder, username, password string) error {
	cfg, err := s.davConfig(folder, username, password)
	if err != nil {
		return err
	}
	if err := s.keepWebDAV(cfg, password); err != nil {
		return err
	}
	return s.Now(ctx)
}

func (s *Sync) keepWebDAV(cfg syncConfig, password string) error {
	sy := s.a.sync
	sy.run.Lock()
	defer sy.run.Unlock()
	if sy.cfg.Get().Repo != "" {
		return errors.New("stop the current sync before connecting WebDAV")
	}
	if err := sy.dav.Save(davCredential{cfg.Repo, cfg.DAVUser, password}); err != nil {
		return err
	}
	if err := sy.cfg.Set(cfg); err != nil {
		return errors.Join(err, sy.dav.Clear())
	}
	return nil
}
