package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/ecodeclub/ekit/slice"
	"github.com/gin-gonic/gin"
	"github.com/userreksai/ecmdb-main/internal/codebook"
	"github.com/userreksai/ecmdb-main/internal/runner/internal/errs"
	"github.com/userreksai/ecmdb-main/internal/runner/internal/domain"
	"github.com/userreksai/ecmdb-main/internal/runner/internal/service"
	"github.com/userreksai/ecmdb-main/internal/workflow"
	"github.com/userreksai/ecmdb-main/internal/workflow/pkg/easyflow"
	"github.com/userreksai/ecmdb-main/pkg/cryptox"
	"github.com/userreksai/ecmdb-main/pkg/ginx"
)

type Handler struct {
	svc         service.Service
	workflowSvc workflow.Service
	codebookSvc codebook.Service
	crypto      cryptox.Crypto
}

func NewHandler(svc service.Service, workflowSvc workflow.Service,
	codebookSvc codebook.Service, crypto cryptox.Crypto) *Handler {
	return &Handler{
		svc:         svc,
		workflowSvc: workflowSvc,
		codebookSvc: codebookSvc,
		crypto:      crypto,
	}
}

func (h *Handler) PrivateRoutes(server *gin.Engine) {
	g := server.Group("/api/runner")
	g.POST("/register", ginx.WrapBody[RegisterRunnerReq](h.Register))
	g.POST("/list", ginx.WrapBody[ListRunnerReq](h.ListRunner))
	g.POST("/list/tags", ginx.Wrap(h.ListTags))
	g.POST("/update", ginx.WrapBody[UpdateRunnerReq](h.UpdateRunner))
	g.POST("/delete", ginx.WrapBody[DeleteRunnerReq](h.DeleteRunner))
	g.POST("/list/by_workflow_id", ginx.WrapBody[ListByWorkflowIdReq](h.ListByWorkflowId))
	g.POST("/list/by_ids", ginx.WrapBody[ListRunnerByIds](h.ListByIds))
	g.POST("/list/by_codebook_uid", ginx.WrapBody[ListByCodebookIdReq](h.ListByCodebookId))
	g.POST("/list/exclude_codebook_uid", ginx.WrapBody[ListByCodebookIdReq](h.ListExcludeCodebookUid))
}

func (h *Handler) Register(ctx *gin.Context, req RegisterRunnerReq) (ginx.Result, error) {
	// 数据校验
	err := h.validation(ctx, req)
	if err != nil {
		return systemErrorResult, err
	}

	// 注册
	runner, err := h.toDomain(req)
	if err != nil {
		return ginx.Result{Code: errs.ValidationError.Code, Msg: err.Error()}, nil
	}
	_, err = h.svc.Create(ctx, runner)
	if err != nil {
		return validationErrorResult, err
	}
	return ginx.Result{
		Msg: "注册成功",
	}, nil
}

func (h *Handler) ListByCodebookId(ctx *gin.Context, req ListByCodebookIdReq) (ginx.Result, error) {
	rs, total, err := h.svc.ListByCodebookUid(ctx, req.Offset, req.Limit, req.CodebookUid, req.Keyword, req.Kind)
	if err != nil {
		return systemErrorResult, err
	}

	return ginx.Result{
		Msg: "查询 runner 列表成功",
		Data: RetrieveWorkers{
			Total: total,
			Runners: slice.Map(rs, func(idx int, src domain.Runner) Runner {
				return h.toRunnerVo(src)
			}),
		},
	}, nil
}

func (h *Handler) ListExcludeCodebookUid(ctx *gin.Context, req ListByCodebookIdReq) (ginx.Result, error) {
	rs, total, err := h.svc.ListExcludeCodebookUid(ctx, req.Offset, req.Limit, req.CodebookUid, req.Keyword, req.Kind)
	if err != nil {
		return systemErrorResult, err
	}

	return ginx.Result{
		Msg: "查询 runner 列表成功",
		Data: RetrieveWorkers{
			Total: total,
			Runners: slice.Map(rs, func(idx int, src domain.Runner) Runner {
				return h.toRunnerVo(src)
			}),
		},
	}, nil
}

func (h *Handler) ListByIds(ctx *gin.Context, req ListRunnerByIds) (ginx.Result, error) {
	rs, err := h.svc.ListByIds(ctx, req.Ids)
	if err != nil {
		return systemErrorResult, err
	}

	return ginx.Result{
		Msg: "查询 runner 列表成功",
		Data: RetrieveWorkers{
			Total: int64(len(rs)),
			Runners: slice.Map(rs, func(idx int, src domain.Runner) Runner {
				return h.toRunnerVo(src)
			}),
		},
	}, nil
}

func (h *Handler) ListByWorkflowId(ctx *gin.Context, req ListByWorkflowIdReq) (ginx.Result, error) {
	// 获取最新版的工作流定义，用于配置/管理场景
	wf, err := h.workflowSvc.Find(ctx, req.WorkflowId)
	if err != nil {
		return systemErrorResult, err
	}

	nodesJSON, err := json.Marshal(wf.FlowData.Nodes)
	if err != nil {
		return systemErrorResult, err
	}
	var nodes []easyflow.Node
	err = json.Unmarshal(nodesJSON, &nodes)
	if err != nil {
		return systemErrorResult, err
	}

	codebookUids := make([]string, 0)
	for _, node := range nodes {
		if node.Type == "automation" {
			property, _ := easyflow.ToNodeProperty[easyflow.AutomationProperty](node)
			codebookUids = append(codebookUids, property.CodebookUid)
		}
	}

	if len(codebookUids) == 0 {
		return ginx.Result{Msg: "此模版暂未绑定 【任务模版】", Code: 500102}, nil
	}

	rs, err := h.svc.ListByCodebookUids(ctx, codebookUids)
	if len(rs) == 0 {
		return ginx.Result{Msg: "此模版暂未绑定 【执行器】", Code: 500103}, nil
	}

	return ginx.Result{
		Msg: "查询 runner 列表成功",
		Data: RetrieveWorkers{
			Total: int64(len(rs)),
			Runners: slice.Map(rs, func(idx int, src domain.Runner) Runner {
				return h.toRunnerVo(src)
			}),
		},
	}, nil
}

func (h *Handler) DeleteRunner(ctx *gin.Context, req DeleteRunnerReq) (ginx.Result, error) {
	count, err := h.svc.Delete(ctx, req.Id)
	if err != nil {
		return systemErrorResult, err
	}
	return ginx.Result{
		Data: count,
	}, nil
}

func (h *Handler) ListRunner(ctx *gin.Context, req ListRunnerReq) (ginx.Result, error) {
	ws, total, err := h.svc.List(ctx, req.Offset, req.Limit, req.Keyword, req.Kind)
	if err != nil {
		return systemErrorResult, err
	}
	return ginx.Result{
		Msg: "查询 runner 列表成功",
		Data: RetrieveWorkers{
			Total: total,
			Runners: slice.Map(ws, func(idx int, src domain.Runner) Runner {
				return h.toRunnerVo(src)
			}),
		},
	}, nil
}

func (h *Handler) UpdateRunner(ctx *gin.Context, req UpdateRunnerReq) (ginx.Result, error) {
	// 数据校验
	err := h.validation(ctx, RegisterRunnerReq{
		Kind:           req.Kind,
		Target:         req.Target,
		Handler:        req.Handler,
		CodebookUid:    req.CodebookUid,
		CodebookSecret: req.CodebookSecret,
	})
	if err != nil {
		return validationErrorResult, err
	}

	// 注册
	runner, err := h.toUpdateDomain(ctx, req)
	if err != nil {
		if errors.Is(err, errInvalidVariables) {
			return ginx.Result{Code: errs.ValidationError.Code, Msg: err.Error()}, nil
		}
		return systemErrorResult, err
	}

	_, err = h.svc.Update(ctx, runner)
	if err != nil {
		return systemErrorResult, err
	}
	return ginx.Result{
		Msg: "修改成功",
	}, nil
}

func (h *Handler) validation(ctx context.Context, req RegisterRunnerReq) error {
	//  验证代码模版密钥是否正确
	exist, err := h.codebookSvc.ValidationSecret(ctx, req.CodebookUid, req.CodebookSecret)
	if exist != true {
		return err
	}

	return nil
}

func (h *Handler) ListTags(ctx *gin.Context) (ginx.Result, error) {
	tags, err := h.svc.AggregateTags(ctx)
	if err != nil {
		return ginx.Result{}, err
	}

	codeUids := slice.Map(tags, func(idx int, src domain.RunnerTags) string {
		return src.CodebookUid
	})
	codes, err := h.codebookSvc.FindByUids(ctx, codeUids)
	if err != nil {
		return ginx.Result{}, err
	}
	codeMaps := slice.ToMapV(codes, func(element codebook.Codebook) (string, string) {
		return element.Identifier, element.Name
	})

	return ginx.Result{
		Msg: "查询 runner tags 列表成功",
		Data: RetrieveRunnerTags{
			RunnerTags: slice.Map(tags, func(idx int, src domain.RunnerTags) RunnerTags {
				codeName, _ := codeMaps[src.CodebookUid]
				tagDetails := make([]TagDetail, 0, len(src.TagsMapping))
				for tag, detail := range src.TagsMapping {
					tagDetails = append(tagDetails, TagDetail{
						Tag:     tag,
						Kind:    detail.Kind.ToString(),
						Target:  detail.Target,
						Handler: detail.Handler,
					})
				}
				return RunnerTags{
					CodebookName: codeName,
					CodebookUid:  src.CodebookUid,
					Tags:         tagDetails,
				}
			}),
		},
	}, nil
}

func (h *Handler) toDomain(req RegisterRunnerReq) (domain.Runner, error) {
	vars, err := h.toVariablesDomain(req.Variables)
	if err != nil {
		return domain.Runner{}, err
	}
	r := domain.Runner{
		Name:           req.Name,
		CodebookSecret: req.CodebookSecret,
		CodebookUid:    req.CodebookUid,
		Tags:           req.Tags,
		Kind:           domain.Kind(req.Kind),
		Variables:      vars,
		Action:         domain.Action(REGISTER),
		Target:         req.Target,
		Handler:        req.Handler,
	}

	return r, nil
}

func (h *Handler) toUpdateDomain(ctx context.Context, req UpdateRunnerReq) (domain.Runner, error) {
	runner, err := h.svc.FindById(ctx, req.Id)
	if err != nil {
		return domain.Runner{}, err
	}

	oldVars := slice.ToMap(runner.Variables, func(element domain.Variables) string {
		return element.Key
	})
	vars, err := h.toUpdateVariablesDomain(oldVars, req.Variables)
	if err != nil {
		return domain.Runner{}, err
	}

	r := domain.Runner{
		Id:             req.Id,
		Name:           req.Name,
		CodebookSecret: req.CodebookSecret,
		CodebookUid:    req.CodebookUid,
		Tags:           req.Tags,
		Kind:           domain.Kind(req.Kind),
		Variables:      vars,
		Action:         domain.Action(REGISTER),
		Target:         req.Target,
		Handler:        req.Handler,
	}

	return r, nil
}

// errInvalidVariables 变量校验失败
var errInvalidVariables = errors.New("变量不合法")

// variableKeyPattern 变量名需能作为环境变量 / Shell 变量使用
var variableKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// toUpdateVariablesDomain 修改执行单元变量：敏感变量留空表示保持原值；加密失败直接报错，绝不以明文或空值落库。
func (h *Handler) toUpdateVariablesDomain(oldVars map[string]domain.Variables, req []Variables) ([]domain.Variables, error) {
	return h.buildVariables(req, func(src Variables) (string, bool) {
		if old, ok := oldVars[src.Key]; ok && src.Secret && old.Secret && src.Value == "" {
			return old.Value, true
		}
		return "", false
	})
}

func (h *Handler) toVariablesDomain(req []Variables) ([]domain.Variables, error) {
	return h.buildVariables(req, func(Variables) (string, bool) { return "", false })
}

func (h *Handler) buildVariables(req []Variables, keep func(Variables) (string, bool)) ([]domain.Variables, error) {
	seen := make(map[string]struct{}, len(req))
	out := make([]domain.Variables, 0, len(req))
	for _, src := range req {
		src.Key = strings.TrimSpace(src.Key)
		if !variableKeyPattern.MatchString(src.Key) {
			return nil, fmt.Errorf("%w：变量名 %q 只能包含字母、数字、下划线且不能以数字开头", errInvalidVariables, src.Key)
		}
		if _, dup := seen[src.Key]; dup {
			return nil, fmt.Errorf("%w：变量名 %s 重复", errInvalidVariables, src.Key)
		}
		seen[src.Key] = struct{}{}

		value := src.Value
		if src.Secret {
			if kept, ok := keep(src); ok {
				value = kept
			} else {
				enc, err := h.crypto.Encrypt(src.Value)
				if err != nil {
					return nil, fmt.Errorf("加密敏感变量 %s 失败: %w", src.Key, err)
				}
				value = enc
			}
		}
		out = append(out, domain.Variables{Key: src.Key, Secret: src.Secret, Value: value})
	}
	return out, nil
}

func (h *Handler) toRunnerVo(req domain.Runner) Runner {
	r := Runner{
		Id:          req.Id,
		Name:        req.Name,
		Kind:        req.Kind.ToString(),
		CodebookUid: req.CodebookUid,
		Tags:        req.Tags,
		Desc:        req.Desc,
		Target:      req.Target,
		Handler:     req.Handler,
		Variables: slice.Map(req.Variables, func(idx int, src domain.Variables) Variables {
			if src.Secret {
				return Variables{
					Key:    src.Key,
					Secret: src.Secret,
				}
			}
			return Variables{
				Key:    src.Key,
				Secret: src.Secret,
				Value:  src.Value,
			}
		}),
	}
	return r
}
