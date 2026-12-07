package web

import (
	"errors"
	"fmt"

	"github.com/ecodeclub/ekit/slice"
	"github.com/gin-gonic/gin"
	"github.com/userreksai/ecmdb-main/internal/user/internal/domain"
	"github.com/userreksai/ecmdb-main/internal/user/internal/errs"
	"github.com/userreksai/ecmdb-main/internal/user/internal/service"
	"github.com/userreksai/ecmdb-main/pkg/ginx"
)

// adminRoleCode 管理员角色编码，与 internal/role 的 AdminRole、策略服务的管理员判定保持一致。
// 这里不直接引用 role 包，避免 user ↔ role 之间产生包依赖。
const adminRoleCode = "admin"

func errResult(code errs.ErrorCode) ginx.Result {
	return ginx.Result{Code: code.Code, Msg: code.Msg}
}

// requireAdmin 校验当前登录用户是否为管理员。
// 接口本身已受 Casbin 策略保护，这里再做一次服务端校验：重置密码与删除用户属于高危操作，
// 不能只依赖菜单/策略配置。
func (h *Handler) requireAdmin(ctx *gin.Context) (domain.User, error) {
	uid, err := h.currentUID(ctx)
	if err != nil {
		return domain.User{}, fmt.Errorf("获取 Session 失败, %w", err)
	}
	current, err := h.svc.FindById(ctx, uid)
	if err != nil {
		return domain.User{}, fmt.Errorf("查询当前用户失败: %w", err)
	}
	// 以 Casbin 中的角色为准（菜单、接口鉴权都用它），用户文档里的 role_codes 可能与之不同步
	roles, err := h.svc.EffectiveRoleCodes(ctx, current)
	if err != nil {
		return current, fmt.Errorf("查询当前用户角色失败: %w", err)
	}
	if !slice.Contains(roles, adminRoleCode) {
		return current, errNotAdmin
	}
	return current, nil
}

var errNotAdmin = errors.New("当前用户不是管理员")

// ResetPassword 管理员重置用户密码（仅系统用户）
func (h *Handler) ResetPassword(ctx *gin.Context, req ResetPasswordReq) (ginx.Result, error) {
	current, err := h.requireAdmin(ctx)
	if errors.Is(err, errNotAdmin) {
		return errResult(errs.PermissionDenied), fmt.Errorf("用户 %s 尝试重置密码: %w", current.Username, err)
	}
	if err != nil {
		return systemErrorResult, err
	}
	if req.Password != req.RePassword {
		return errResult(errs.InvalidPassword), fmt.Errorf("两次输入的密码不一致")
	}

	err = h.svc.ResetPassword(ctx, req.Id, req.Password)
	switch {
	case errors.Is(err, service.ErrInvalidPassword):
		return errResult(errs.InvalidPassword), err
	case errors.Is(err, service.ErrLdapUserPassword):
		return errResult(errs.LdapUserPassword), err
	case errors.Is(err, service.ErrUserNotFound):
		return errResult(errs.UserNotFound), err
	case err != nil:
		return systemErrorResult, err
	}

	return ginx.Result{Data: true, Msg: "密码重置成功"}, nil
}

// DeleteUser 管理员删除用户（不能删除自己）
func (h *Handler) DeleteUser(ctx *gin.Context, req DeleteUserReq) (ginx.Result, error) {
	current, err := h.requireAdmin(ctx)
	if errors.Is(err, errNotAdmin) {
		return errResult(errs.PermissionDenied), fmt.Errorf("用户 %s 尝试删除用户: %w", current.Username, err)
	}
	if err != nil {
		return systemErrorResult, err
	}
	if req.Id == current.Id {
		return errResult(errs.CannotDeleteSelf), fmt.Errorf("管理员 %s 尝试删除自己", current.Username)
	}

	count, err := h.svc.DeleteUser(ctx, req.Id)
	switch {
	case errors.Is(err, service.ErrUserNotFound):
		return errResult(errs.UserNotFound), err
	case err != nil:
		return systemErrorResult, err
	}

	return ginx.Result{Data: count, Msg: "删除用户成功"}, nil
}
