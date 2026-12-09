package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/userreksai/ecmdb-main/internal/codebook/internal/domain"
	"github.com/userreksai/ecmdb-main/internal/codebook/internal/repository"
	"golang.org/x/sync/errgroup"
)

type Service interface {
	CreateCodebook(ctx context.Context, req domain.Codebook) (int64, error)
	DetailCodebook(ctx context.Context, id int64) (domain.Codebook, error)
	ListCodebook(ctx context.Context, filter domain.ListFilter, offset, limit int64) ([]domain.Codebook, int64, error)
	UpdateCodebook(ctx context.Context, req domain.Codebook) (int64, error)
	DeleteCodebook(ctx context.Context, id int64) (int64, error)
	ValidationSecret(ctx context.Context, identifier string, secret string) (bool, error)
	FindByUid(ctx context.Context, identifier string) (domain.Codebook, error)
	FindByUids(ctx context.Context, uids []string) ([]domain.Codebook, error)
	// ResolveVersion 返回指定版本的代码模板（version <= 0 表示当前版本），用于执行时固定版本
	ResolveVersion(ctx context.Context, identifier string, version int64) (domain.Codebook, error)
}

type service struct {
	repo repository.CodebookRepository
}

func (s *service) FindByUids(ctx context.Context, uids []string) ([]domain.Codebook, error) {
	return s.repo.FindByUids(ctx, uids)
}

func (s *service) FindByUid(ctx context.Context, identifier string) (domain.Codebook, error) {
	return s.repo.FindByUid(ctx, identifier)
}

func (s *service) ValidationSecret(ctx context.Context, identifier string, secret string) (bool, error) {
	_, err := s.repo.FindBySecret(ctx, identifier, secret)
	if !errors.Is(err, repository.ErrUserNotFound) {
		return true, err
	}

	return false, err
}

func NewService(repo repository.CodebookRepository) Service {
	return &service{
		repo: repo,
	}
}

func (s *service) CreateCodebook(ctx context.Context, req domain.Codebook) (int64, error) {
	req, err := req.Normalize()
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidCodebook, err)
	}
	return s.repo.CreateCodebook(ctx, req)
}

func (s *service) DetailCodebook(ctx context.Context, id int64) (domain.Codebook, error) {
	return s.repo.DetailCodebook(ctx, id)
}

func (s *service) ListCodebook(ctx context.Context, filter domain.ListFilter, offset, limit int64) ([]domain.Codebook, int64, error) {
	var (
		eg    errgroup.Group
		ts    []domain.Codebook
		total int64
	)
	eg.Go(func() error {
		var err error
		ts, err = s.repo.ListCodebook(ctx, filter, offset, limit)
		return err
	})

	eg.Go(func() error {
		var err error
		total, err = s.repo.Total(ctx, filter)
		return err
	})
	if err := eg.Wait(); err != nil {
		return ts, total, err
	}
	return ts, total, nil
}

func (s *service) UpdateCodebook(ctx context.Context, req domain.Codebook) (int64, error) {
	req, err := req.Normalize()
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidCodebook, err)
	}
	return s.repo.UpdateCodebook(ctx, req)
}

func (s *service) DeleteCodebook(ctx context.Context, id int64) (int64, error) {
	cb, err := s.repo.DetailCodebook(ctx, id)
	if err != nil {
		return 0, err
	}
	refs, err := s.repo.CountRunnerRefs(ctx, cb.Identifier)
	if err != nil {
		return 0, err
	}
	if refs > 0 {
		return 0, fmt.Errorf("%w：仍有 %d 个执行单元引用，请先解除引用", ErrCodebookInUse, refs)
	}
	return s.repo.DeleteCodebook(ctx, id)
}

func (s *service) ResolveVersion(ctx context.Context, identifier string, version int64) (domain.Codebook, error) {
	cb, err := s.repo.FindByUid(ctx, identifier)
	if err != nil {
		return domain.Codebook{}, err
	}
	if version <= 0 || version == cb.Version {
		return cb, nil
	}
	rev, err := s.repo.FindRevision(ctx, cb.Id, version)
	if err != nil {
		return domain.Codebook{}, fmt.Errorf("%w: %v", ErrVersionNotFound, err)
	}
	cb.Code, cb.Language, cb.Version = rev.Code, rev.Language, rev.Version
	return cb, nil
}

var (
	// ErrCodebookInUse 代码模板仍被执行单元引用
	ErrCodebookInUse = errors.New("代码模板正在被使用，不能删除")
	// ErrVersionNotFound 指定的代码模板版本不存在
	ErrVersionNotFound = errors.New("代码模板版本不存在")
	// ErrInvalidCodebook 描述、标签或参数声明不合法
	ErrInvalidCodebook = errors.New("代码模板配置不合法")
)
