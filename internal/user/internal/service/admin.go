package service

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/gotomicro/ego/core/elog"
	"github.com/userreksai/ecmdb-main/internal/user/internal/domain"
	"go.mongodb.org/mongo-driver/mongo"
)

const (
	minPasswordLength = 6
	maxPasswordLength = 64
)

var (
	// ErrUserNotFound 用户不存在
	ErrUserNotFound = errors.New("用户不存在")
	// ErrInvalidPassword 新密码不满足长度要求
	ErrInvalidPassword = fmt.Errorf("新密码长度需为 %d-%d 位", minPasswordLength, maxPasswordLength)
	// ErrLdapUserPassword LDAP 用户的密码由 LDAP 管理
	ErrLdapUserPassword = errors.New("LDAP 用户的密码由 LDAP 管理，不能在此重置")
)

// ResetPassword 重置系统用户的登录密码。
// 密码与注册、登录保持同一套可逆加密存储（见 FindOrCreateBySystem / Login）。
func (s *service) ResetPassword(ctx context.Context, id int64, password string) error {
	if n := utf8.RuneCountInString(password); n < minPasswordLength || n > maxPasswordLength {
		return ErrInvalidPassword
	}

	u, err := s.findExisting(ctx, id)
	if err != nil {
		return err
	}
	// LDAP 用户每次登录都由 LDAP 校验密码，本地密码不生效，重置没有意义
	if u.CreateType == domain.LDAP {
		return ErrLdapUserPassword
	}

	encrypted, err := s.crypto.Encrypt(password)
	if err != nil {
		return fmt.Errorf("加密密码失败: %w", err)
	}
	if err = s.repo.UpdatePassword(ctx, id, encrypted); err != nil {
		return fmt.Errorf("更新密码失败: %w", err)
	}
	s.logger.Info("管理员重置用户密码", elog.Int64("user_id", id), elog.String("username", u.Username))
	return nil
}

// DeleteUser 删除用户，并移除其在 Casbin 中的角色绑定，避免残留授权。
// 先删除用户再清理绑定：若清理失败只会留下无主的授权记录（用户已无法登录），反之则可能出现用户仍在但权限丢失。
func (s *service) DeleteUser(ctx context.Context, id int64) (int64, error) {
	u, err := s.findExisting(ctx, id)
	if err != nil {
		return 0, err
	}

	count, err := s.repo.DeleteUser(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("删除用户失败: %w", err)
	}
	if count == 0 {
		return 0, ErrUserNotFound
	}

	if _, err = s.policySvc.UpdateFilteredGrouping(ctx, id, nil); err != nil {
		s.logger.Error("删除用户后清理角色绑定失败", elog.Int64("user_id", id), elog.FieldErr(err))
	}
	s.logger.Info("管理员删除用户", elog.Int64("user_id", id), elog.String("username", u.Username))
	return count, nil
}

// EffectiveRoleCodes 返回用户实际生效的角色编码。
// 系统的菜单与接口鉴权都以 Casbin 中的角色为准；用户文档里的 role_codes 只是冗余字段，
// 可能因历史数据或初始化方式与 Casbin 不同步，因此这里以 Casbin 为主并合并文档中的值（去重、保持顺序）。
func (s *service) EffectiveRoleCodes(ctx context.Context, u domain.User) ([]string, error) {
	casbinRoles, err := s.policySvc.GetRolesForUser(ctx, u.Id)
	if err != nil {
		return u.RoleCodes, fmt.Errorf("查询用户角色失败: %w", err)
	}
	seen := make(map[string]struct{}, len(casbinRoles)+len(u.RoleCodes))
	roles := make([]string, 0, len(casbinRoles)+len(u.RoleCodes))
	for _, code := range append(casbinRoles, u.RoleCodes...) {
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		roles = append(roles, code)
	}
	return roles, nil
}

func (s *service) findExisting(ctx context.Context, id int64) (domain.User, error) {
	if id <= 0 {
		return domain.User{}, ErrUserNotFound
	}
	u, err := s.repo.FindById(ctx, id)
	if errors.Is(err, mongo.ErrNoDocuments) || (err == nil && u.Id <= 0) {
		return domain.User{}, ErrUserNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("查询用户失败: %w", err)
	}
	return u, nil
}
