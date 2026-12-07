package errs

var (
	SystemError   = ErrorCode{Code: 503001, Msg: "系统错误"}
	UserPassError = ErrorCode{Code: 504002, Msg: "账号或密码输入不正确"}

	// 管理员用户管理（重置密码、删除用户）
	PermissionDenied = ErrorCode{Code: 504003, Msg: "仅管理员可以执行该操作"}
	InvalidPassword  = ErrorCode{Code: 504004, Msg: "新密码长度需为 6-64 位，且两次输入一致"}
	LdapUserPassword = ErrorCode{Code: 504005, Msg: "LDAP 用户的密码由 LDAP 管理，不能在此重置"}
	CannotDeleteSelf = ErrorCode{Code: 504006, Msg: "不能删除当前登录的用户"}
	UserNotFound     = ErrorCode{Code: 504007, Msg: "用户不存在"}
)

type ErrorCode struct {
	Code int
	Msg  string
}
