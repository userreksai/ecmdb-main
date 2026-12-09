package repository

import (
	"context"

	"github.com/ecodeclub/ekit/slice"
	"github.com/google/uuid"
	"github.com/userreksai/ecmdb-main/internal/codebook/internal/domain"
	"github.com/userreksai/ecmdb-main/internal/codebook/internal/repository/dao"
)

type CodebookRepository interface {
	CreateCodebook(ctx context.Context, req domain.Codebook) (int64, error)
	DetailCodebook(ctx context.Context, id int64) (domain.Codebook, error)
	ListCodebook(ctx context.Context, filter domain.ListFilter, offset, limit int64) ([]domain.Codebook, error)
	Total(ctx context.Context, filter domain.ListFilter) (int64, error)
	UpdateCodebook(ctx context.Context, req domain.Codebook) (int64, error)
	DeleteCodebook(ctx context.Context, id int64) (int64, error)
	FindBySecret(ctx context.Context, identifier string, secret string) (domain.Codebook, error)
	FindByUid(ctx context.Context, identifier string) (domain.Codebook, error)
	FindByUids(ctx context.Context, uids []string) ([]domain.Codebook, error)
	FindRevision(ctx context.Context, codebookID, version int64) (domain.CodebookRevision, error)
	CountRunnerRefs(ctx context.Context, identifier string) (int64, error)
}

func NewCodebookRepository(dao dao.CodebookDAO) CodebookRepository {
	return &codebookRepository{
		dao: dao,
	}
}

type codebookRepository struct {
	dao dao.CodebookDAO
}

func (repo *codebookRepository) FindByUids(ctx context.Context, uids []string) ([]domain.Codebook, error) {
	codes, err := repo.dao.FindByUids(ctx, uids)
	return slice.Map(codes, func(idx int, src dao.Codebook) domain.Codebook {
		return repo.toDomain(src)
	}), err
}

func (repo *codebookRepository) FindByUid(ctx context.Context, identifier string) (domain.Codebook, error) {
	c, err := repo.dao.FindByUid(ctx, identifier)
	return repo.toDomain(c), err
}

func (repo *codebookRepository) CreateCodebook(ctx context.Context, req domain.Codebook) (int64, error) {
	return repo.dao.CreateCodebook(ctx, repo.toEntity(req))
}

func (repo *codebookRepository) DetailCodebook(ctx context.Context, id int64) (domain.Codebook, error) {
	t, err := repo.dao.DetailCodebook(ctx, id)
	return repo.toDomain(t), err
}

func (repo *codebookRepository) ListCodebook(ctx context.Context, filter domain.ListFilter, offset, limit int64) ([]domain.Codebook, error) {
	ts, err := repo.dao.ListCodebook(ctx, dao.ListFilter(filter), offset, limit)
	return slice.Map(ts, func(idx int, src dao.Codebook) domain.Codebook {
		return repo.toDomain(src)
	}), err
}

func (repo *codebookRepository) UpdateCodebook(ctx context.Context, req domain.Codebook) (int64, error) {
	return repo.dao.UpdateCodebook(ctx, repo.toEntity(req))
}

func (repo *codebookRepository) DeleteCodebook(ctx context.Context, id int64) (int64, error) {
	return repo.dao.DeleteCodebook(ctx, id)
}

func (repo *codebookRepository) FindBySecret(ctx context.Context, identifier string, secret string) (domain.Codebook, error) {
	c, err := repo.dao.FindBySecret(ctx, identifier, secret)
	return repo.toDomain(c), err
}

func (repo *codebookRepository) Total(ctx context.Context, filter domain.ListFilter) (int64, error) {
	return repo.dao.Count(ctx, dao.ListFilter(filter))
}

func (repo *codebookRepository) toEntity(req domain.Codebook) dao.Codebook {
	return dao.Codebook{
		Id:          req.Id,
		Name:        req.Name,
		Owner:       req.Owner,
		Code:        req.Code,
		Language:    req.Language,
		Secret:      uuid.NewString(),
		Identifier:  req.Identifier,
		Description: req.Description,
		Tags:        req.Tags,
		Inputs:      toParamEntities(req.Inputs),
		Outputs:     toParamEntities(req.Outputs),
	}
}

func (repo *codebookRepository) toDomain(req dao.Codebook) domain.Codebook {
	return domain.Codebook{
		Id:          req.Id,
		Name:        req.Name,
		Owner:       req.Owner,
		Code:        req.Code,
		Language:    req.Language,
		Secret:      req.Secret,
		Identifier:  req.Identifier,
		Version:     req.Version,
		Description: req.Description,
		Tags:        req.Tags,
		Inputs:      toParamDomains(req.Inputs),
		Outputs:     toParamDomains(req.Outputs),
	}
}

func toParamEntities(params []domain.Param) []dao.Param {
	return slice.Map(params, func(_ int, p domain.Param) dao.Param {
		return dao.Param{Name: p.Name, Label: p.Label, Type: string(p.Type), Required: p.Required,
			Default: p.Default, Description: p.Description}
	})
}

func toParamDomains(params []dao.Param) []domain.Param {
	return slice.Map(params, func(_ int, p dao.Param) domain.Param {
		return domain.Param{Name: p.Name, Label: p.Label, Type: domain.ParamType(p.Type), Required: p.Required,
			Default: p.Default, Description: p.Description}
	})
}

func (repo *codebookRepository) FindRevision(ctx context.Context, codebookID, version int64) (domain.CodebookRevision, error) {
	r, err := repo.dao.FindRevision(ctx, codebookID, version)
	return domain.CodebookRevision{
		CodebookID: r.CodebookID, Version: r.Version, Code: r.Code, Language: r.Language, Ctime: r.Ctime,
	}, err
}

func (repo *codebookRepository) CountRunnerRefs(ctx context.Context, identifier string) (int64, error) {
	return repo.dao.CountRunnerRefs(ctx, identifier)
}
