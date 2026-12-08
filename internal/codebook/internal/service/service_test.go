package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/userreksai/ecmdb-main/internal/codebook/internal/domain"
	"github.com/userreksai/ecmdb-main/internal/codebook/internal/repository"
)

type fakeRepo struct {
	repository.CodebookRepository
	refs    int64
	deleted bool
}

func (f *fakeRepo) DetailCodebook(context.Context, int64) (domain.Codebook, error) {
	return domain.Codebook{Id: 1, Identifier: "cb"}, nil
}
func (f *fakeRepo) CountRunnerRefs(context.Context, string) (int64, error) { return f.refs, nil }
func (f *fakeRepo) DeleteCodebook(context.Context, int64) (int64, error) {
	f.deleted = true
	return 1, nil
}
func (f *fakeRepo) FindByUid(context.Context, string) (domain.Codebook, error) {
	return domain.Codebook{Id: 1, Identifier: "cb", Code: "v3", Version: 3}, nil
}
func (f *fakeRepo) FindRevision(_ context.Context, _ int64, version int64) (domain.CodebookRevision, error) {
	if version != 2 {
		return domain.CodebookRevision{}, assert.AnError
	}
	return domain.CodebookRevision{CodebookID: 1, Version: 2, Code: "v2", Language: "shell"}, nil
}

func TestDeleteCodebookInUse(t *testing.T) {
	repo := &fakeRepo{refs: 2}
	_, err := NewService(repo).DeleteCodebook(context.Background(), 1)
	require.ErrorIs(t, err, ErrCodebookInUse)
	assert.False(t, repo.deleted, "被执行单元引用时不能删除")

	repo.refs = 0
	_, err = NewService(repo).DeleteCodebook(context.Background(), 1)
	require.NoError(t, err)
	assert.True(t, repo.deleted)
}

func TestResolveVersion(t *testing.T) {
	svc := NewService(&fakeRepo{})
	ctx := context.Background()

	cb, err := svc.ResolveVersion(ctx, "cb", 0)
	require.NoError(t, err)
	assert.Equal(t, "v3", cb.Code)

	cb, err = svc.ResolveVersion(ctx, "cb", 2)
	require.NoError(t, err)
	assert.Equal(t, "v2", cb.Code)
	assert.Equal(t, int64(2), cb.Version)

	_, err = svc.ResolveVersion(ctx, "cb", 7)
	assert.ErrorIs(t, err, ErrVersionNotFound)
}
