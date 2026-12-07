package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gotomicro/ego/core/elog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/userreksai/ecmdb-main/internal/policy"
	"github.com/userreksai/ecmdb-main/internal/user/internal/domain"
	"github.com/userreksai/ecmdb-main/internal/user/internal/repository"
	"go.mongodb.org/mongo-driver/mongo"
)

type fakeRepo struct {
	repository.UserRepository
	users     map[int64]domain.User
	passwords map[int64]string
	deleted   []int64
}

func (f *fakeRepo) FindById(_ context.Context, id int64) (domain.User, error) {
	u, ok := f.users[id]
	if !ok {
		return domain.User{}, fmt.Errorf("解码错误，%w", mongo.ErrNoDocuments)
	}
	return u, nil
}

func (f *fakeRepo) UpdatePassword(_ context.Context, id int64, password string) error {
	f.passwords[id] = password
	return nil
}

func (f *fakeRepo) DeleteUser(_ context.Context, id int64) (int64, error) {
	if _, ok := f.users[id]; !ok {
		return 0, nil
	}
	delete(f.users, id)
	f.deleted = append(f.deleted, id)
	return 1, nil
}

type fakePolicy struct {
	policy.Service
	cleared []int64
}

func (f *fakePolicy) UpdateFilteredGrouping(_ context.Context, userId int64, roleCodes []string) (bool, error) {
	if len(roleCodes) == 0 {
		f.cleared = append(f.cleared, userId)
	}
	return true, nil
}

type fakeCrypto struct{}

func (fakeCrypto) Encrypt(s string) (string, error) { return "enc:" + s, nil }
func (fakeCrypto) Decrypt(s string) (string, error) { return s[len("enc:"):], nil }

func newAdminTestService() (*service, *fakeRepo, *fakePolicy) {
	repo := &fakeRepo{
		users: map[int64]domain.User{
			1: {Id: 1, Username: "alice", CreateType: domain.SYSTEM},
			2: {Id: 2, Username: "bob", CreateType: domain.LDAP},
		},
		passwords: map[int64]string{},
	}
	pol := &fakePolicy{}
	return &service{repo: repo, policySvc: pol, crypto: fakeCrypto{}, logger: elog.DefaultLogger}, repo, pol
}

func TestResetPassword(t *testing.T) {
	testCases := []struct {
		name     string
		id       int64
		password string
		wantErr  error
	}{
		{name: "系统用户重置成功", id: 1, password: "N3w-pass"},
		{name: "密码过短", id: 1, password: "12345", wantErr: ErrInvalidPassword},
		{name: "密码过长", id: 1, password: string(make([]rune, 65)), wantErr: ErrInvalidPassword},
		{name: "LDAP 用户不能重置", id: 2, password: "N3w-pass", wantErr: ErrLdapUserPassword},
		{name: "用户不存在", id: 9, password: "N3w-pass", wantErr: ErrUserNotFound},
		{name: "非法 ID", id: 0, password: "N3w-pass", wantErr: ErrUserNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, _ := newAdminTestService()
			err := svc.ResetPassword(context.Background(), tc.id, tc.password)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, repo.passwords, "失败时不应修改密码")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "enc:"+tc.password, repo.passwords[tc.id], "密码应加密存储，与登录校验一致")

			// 新密码可以登录：Login 使用同一加密器解密比对
			repo.users[tc.id] = domain.User{Id: tc.id, Username: "alice", Password: repo.passwords[tc.id]}
			repo.UserRepository = loginRepo{repo}
			u, err := svc.Login(context.Background(), "alice", tc.password)
			require.NoError(t, err)
			assert.Equal(t, tc.id, u.Id)
		})
	}
}

// loginRepo 让 Login 按用户名在 fakeRepo 中查找
type loginRepo struct{ *fakeRepo }

func (r loginRepo) FindByUsername(_ context.Context, username string) (domain.User, error) {
	for _, u := range r.users {
		if u.Username == username {
			return u, nil
		}
	}
	return domain.User{}, mongo.ErrNoDocuments
}

func TestDeleteUser(t *testing.T) {
	testCases := []struct {
		name    string
		id      int64
		wantErr error
	}{
		{name: "删除系统用户并清理角色绑定", id: 1},
		{name: "删除 LDAP 用户", id: 2},
		{name: "用户不存在", id: 9, wantErr: ErrUserNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, pol := newAdminTestService()
			count, err := svc.DeleteUser(context.Background(), tc.id)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, repo.deleted)
				assert.Empty(t, pol.cleared)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int64(1), count)
			assert.Equal(t, []int64{tc.id}, repo.deleted)
			assert.Equal(t, []int64{tc.id}, pol.cleared, "删除后应移除该用户的全部角色绑定")
		})
	}
}

// rolesPolicy 模拟 Casbin 中的角色绑定
type rolesPolicy struct {
	policy.Service
	roles []string
	err   error
}

func (p rolesPolicy) GetRolesForUser(_ context.Context, _ int64) ([]string, error) {
	return p.roles, p.err
}

func TestEffectiveRoleCodes(t *testing.T) {
	testCases := []struct {
		name      string
		casbin    []string
		casbinErr error
		docRoles  []string
		want      []string
		wantErr   bool
	}{
		{name: "文档 role_codes 为空时以 Casbin 为准", casbin: []string{"admin"}, want: []string{"admin"}},
		{name: "合并并去重", casbin: []string{"admin", "ops"}, docRoles: []string{"ops", "dev", ""}, want: []string{"admin", "ops", "dev"}},
		{name: "两边都没有", want: []string{}},
		{name: "Casbin 查询失败时返回文档中的值", casbinErr: errors.New("boom"), docRoles: []string{"dev"}, want: []string{"dev"}, wantErr: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &service{policySvc: rolesPolicy{roles: tc.casbin, err: tc.casbinErr}, logger: elog.DefaultLogger}
			got, err := svc.EffectiveRoleCodes(context.Background(), domain.User{Id: 1, RoleCodes: tc.docRoles})
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
